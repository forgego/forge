import { beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import RecordPage from "./RecordPage";
import type { Metadata } from "../../api/types";

const useParamsMock = vi.hoisted(() => vi.fn());
const useNavigateMock = vi.hoisted(() => vi.fn());
const useModelMetadataMock = vi.hoisted(() => vi.fn());
const useModelDetailMock = vi.hoisted(() => vi.fn());
const useModelHistoryMock = vi.hoisted(() => vi.fn());
const toastMock = vi.hoisted(() => vi.fn());

vi.mock("@tanstack/react-router", () => ({
  useParams: () => useParamsMock(),
  useNavigate: () => useNavigateMock,
  useLocation: () => ({ pathname: "/products/42/view" }),
  Link: ({ children, to }: any) => <a href={to}>{children}</a>,
}));

vi.mock("../../api/hooks/adminHooks", () => ({
  useModelMetadata: (...args: any[]) => useModelMetadataMock(...args),
  useModelDetail: (...args: any[]) => useModelDetailMock(...args),
  useModelHistory: (...args: any[]) => useModelHistoryMock(...args),
  useCreateObject: () => ({ mutateAsync: vi.fn(), isPending: false }),
  useUpdateObject: () => ({ mutateAsync: vi.fn(), isPending: false }),
  useDeleteObject: () => ({ mutateAsync: vi.fn(), isPending: false }),
  adminKeys: {
    model: (m: string) => ["admin", "model", m],
    modelMeta: (m: string) => ["admin", "model", m, "meta"],
    modelList: (m: string, p?: any) => ["admin", "model", m, "list", p],
    modelDetail: (m: string, id: any) => ["admin", "model", m, "detail", id],
  },
}));

vi.mock("../../api/client", () => ({
  adminAPI: {
    executeAction: vi.fn(),
    getModelMetadata: vi.fn(),
    listObjects: vi.fn(),
    createObject: vi.fn(),
    updateObject: vi.fn(),
    deleteObject: vi.fn(),
  },
}));

vi.mock("../../components/layout/AdminLayout", () => ({
  default: ({ children }: { children: React.ReactNode }) => (
    <div data-testid="layout">{children}</div>
  ),
}));

vi.mock("../../hooks/use-toast", () => ({
  useToast: () => ({ toast: toastMock }),
}));

vi.mock("../../hooks/useUIComponent", () => ({
  useUIComponent: (_key: string, fallback: any) => fallback,
}));

const baseMetadata: Metadata = {
  name: "products",
  verbose_name: "Product",
  verbose_name_plural: "Products",
  fields: [
    { name: "id", label: "ID", type: "int64", widget: "number", required: true, read_only: true },
    { name: "name", label: "Name", type: "string", widget: "text", required: true, read_only: false },
    { name: "sku", label: "SKU", type: "string", widget: "text", required: true, read_only: false },
  ],
  permissions: { add: true, change: true, delete: true, view: true },
  actions: [],
  filters: [],
  list_display: ["id", "name", "sku"],
  pagination: { page_size: 20, max_page_size: 100 },
};

const sampleObject = {
  id: 42,
  name: "Field Jacket",
  sku: "FJ-104",
};

function renderPage(mode: "create" | "edit" | "detail") {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={client}>
      <RecordPage mode={mode} />
    </QueryClientProvider>
  );
}

describe("RecordPage restored view features", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    useParamsMock.mockReturnValue({ model: "products", id: "42" });
    useModelMetadataMock.mockReturnValue({
      data: baseMetadata,
      isLoading: false,
    });
    useModelDetailMock.mockReturnValue({
      data: sampleObject,
      isLoading: false,
      error: null,
    });
    useModelHistoryMock.mockReturnValue({
      data: {
        entries: [
          {
            id: 1,
            action: "change",
            user_name: "Jonas",
            timestamp: "2026-11-29T10:00:00Z",
            object_repr: "Field Jacket",
            change_stats: JSON.stringify({
              sku: { old: "FJ-100", new: "FJ-104" },
            }),
          },
        ],
      },
      isLoading: false,
    });
  });

  it("renders pretty-printed JSON and copies it with copy-json button", async () => {
    const writeTextMock = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, "clipboard", {
      value: { writeText: writeTextMock },
      configurable: true,
    });

    renderPage("detail");

    expect(screen.getByTestId("tab-overview")).toBeInTheDocument();
    expect(screen.getByTestId("tab-history")).toBeInTheDocument();
    expect(screen.getByTestId("tab-json")).toBeInTheDocument();

    const expectedJson = JSON.stringify(sampleObject, null, 2);
    expect(screen.getByTestId("record-json-payload").textContent).toBe(
      expectedJson
    );

    fireEvent.click(screen.getByTestId("copy-json"));

    await waitFor(() => {
      expect(writeTextMock).toHaveBeenCalledWith(expectedJson);
    });
    expect(toastMock).toHaveBeenCalledWith({
      title: "Copied to clipboard",
      description: "Full record JSON copied.",
    });
  });

  it("shows edit-record only in view mode with change permission and navigates to edit route", () => {
    renderPage("detail");

    const editBtn = screen.getByTestId("edit-record");
    expect(editBtn).toBeInTheDocument();
    fireEvent.click(editBtn);

    expect(useNavigateMock).toHaveBeenCalledWith({
      to: "/$model/$id",
      params: { model: "products", id: "42" },
    });
  });

  it("hides edit-record in edit mode and when change permission is false", () => {
    const { unmount } = renderPage("edit");
    expect(screen.queryByTestId("edit-record")).not.toBeInTheDocument();
    unmount();

    useModelMetadataMock.mockReturnValue({
      data: {
        ...baseMetadata,
        permissions: { add: false, change: false, delete: false, view: true },
      },
      isLoading: false,
    });

    renderPage("detail");
    expect(screen.queryByTestId("edit-record")).not.toBeInTheDocument();
  });

  it("opens full audit history dialog rendering AuditHistoryViewer", () => {
    renderPage("detail");

    expect(screen.queryByTestId("record-full-history")).not.toBeInTheDocument();

    fireEvent.click(screen.getByTestId("view-full-history"));

    const fullHistoryContainer = screen.getByTestId("record-full-history");
    expect(fullHistoryContainer).toBeInTheDocument();
    expect(fullHistoryContainer).toHaveTextContent("Audit Trail & Change History");
    expect(fullHistoryContainer).toHaveTextContent("Jonas");
    expect(fullHistoryContainer).toHaveTextContent("FJ-100");
    expect(fullHistoryContainer).toHaveTextContent("FJ-104");
  });
});
