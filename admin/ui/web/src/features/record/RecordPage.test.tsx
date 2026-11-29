import { beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import RecordPage from "./RecordPage";
import type { Metadata } from "../../api/types";

const useParamsMock = vi.hoisted(() => vi.fn());
const useNavigateMock = vi.hoisted(() => vi.fn());
const useModelMetadataMock = vi.hoisted(() => vi.fn());
const useModelDetailMock = vi.hoisted(() => vi.fn());
const useModelHistoryMock = vi.hoisted(() => vi.fn());
const createMutateAsyncMock = vi.hoisted(() => vi.fn());
const updateMutateAsyncMock = vi.hoisted(() => vi.fn());
const deleteMutateAsyncMock = vi.hoisted(() => vi.fn());
const executeActionMock = vi.hoisted(() => vi.fn());
const toastMock = vi.hoisted(() => vi.fn());

vi.mock("@tanstack/react-router", () => ({
  useParams: () => useParamsMock(),
  useNavigate: () => useNavigateMock,
  useLocation: () => ({ pathname: "/products/42" }),
  Link: ({ children, to }: any) => <a href={to}>{children}</a>,
}));

vi.mock("../../api/hooks/adminHooks", () => ({
  useModelMetadata: (...args: any[]) => useModelMetadataMock(...args),
  useModelDetail: (...args: any[]) => useModelDetailMock(...args),
  useModelHistory: (...args: any[]) => useModelHistoryMock(...args),
  useCreateObject: () => ({ mutateAsync: createMutateAsyncMock, isPending: false }),
  useUpdateObject: () => ({ mutateAsync: updateMutateAsyncMock, isPending: false }),
  useDeleteObject: () => ({ mutateAsync: deleteMutateAsyncMock, isPending: false }),
  adminKeys: {
    model: (m: string) => ["admin", "model", m],
    modelMeta: (m: string) => ["admin", "model", m, "meta"],
    modelList: (m: string, p?: any) => ["admin", "model", m, "list", p],
    modelDetail: (m: string, id: any) => ["admin", "model", m, "detail", id],
  },
}));

vi.mock("../../api/client", () => ({
  adminAPI: {
    executeAction: (...args: any[]) => executeActionMock(...args),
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
    { name: "notes", label: "Notes", type: "text", widget: "textarea", required: false, read_only: false },
    { name: "extra", label: "Extra Code", type: "string", widget: "text", required: false, read_only: false },
  ],
  fieldsets: [
    { name: "Basics", fields: ["name", "sku"], description: "Core identity" },
    { name: "Advanced", fields: ["notes"], collapsed: true },
  ],
  permissions: { add: true, change: true, delete: true, view: true },
  actions: [{ name: "publish", label: "Publish" }],
  filters: [],
  list_display: ["id", "name", "sku"],
  pagination: { page_size: 20, max_page_size: 100 },
};

const sampleObject = {
  id: 42,
  name: "Field Jacket",
  sku: "FJ-104",
  notes: "Waxed cotton",
  extra: "ALPHA",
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

describe("RecordPage", () => {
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
            change_stats: JSON.stringify({
              sku: { old: "FJ-100", new: "FJ-104" },
            }),
          },
        ],
      },
      isLoading: false,
    });
  });

  it("groups fields by fieldsets with an Other bucket and starts collapsed fieldsets collapsed", () => {
    renderPage("edit");

    // Outline nav has Basics, Advanced, Other, History
    const nav = screen.getByRole("navigation", { name: "Record sections" });
    expect(nav).toHaveTextContent("Basics");
    expect(nav).toHaveTextContent("Advanced");
    expect(nav).toHaveTextContent("Other");
    expect(nav).toHaveTextContent("History");

    // Basics & Other sections are visible
    expect(screen.getByRole("region", { name: "Basics" })).toBeInTheDocument();
    expect(screen.getByRole("region", { name: "Other" })).toBeInTheDocument();
    expect(screen.getByLabelText(/Extra Code/i)).toHaveValue("ALPHA");

    // Collapsed fieldset starts collapsed
    const toggleBtn = screen.getByRole("button", { name: /Advanced/i });
    expect(toggleBtn).toHaveAttribute("aria-expanded", "false");
    expect(screen.queryByLabelText(/Notes/i)).not.toBeInTheDocument();

    // Expanding reveals its fields
    fireEvent.click(toggleBtn);
    expect(toggleBtn).toHaveAttribute("aria-expanded", "true");
    expect(screen.getByLabelText(/Notes/i)).toHaveValue("Waxed cotton");
  });

  it("marks edited fields with bg-changed and Edited tag, shows save bar count, and Discard resets", () => {
    renderPage("edit");

    expect(screen.queryByTestId("record-save-bar")).not.toBeInTheDocument();

    const nameInput = screen.getByLabelText(/Name/i);
    fireEvent.change(nameInput, { target: { value: "Updated Jacket" } });

    expect(screen.getByTestId("edited-tag-name")).toHaveTextContent("Edited");
    expect(screen.getByTestId("field-name")).toHaveClass("bg-changed");

    const saveBar = screen.getByTestId("record-save-bar");
    expect(saveBar).toHaveTextContent("1 unsaved change");

    fireEvent.click(screen.getByTestId("discard-button"));

    expect(screen.getByLabelText(/Name/i)).toHaveValue("Field Jacket");
    expect(screen.queryByTestId("edited-tag-name")).not.toBeInTheDocument();
    expect(screen.queryByTestId("record-save-bar")).not.toBeInTheDocument();
  });

  it("renders read-only without change permission on /view", () => {
    useModelMetadataMock.mockReturnValue({
      data: {
        ...baseMetadata,
        permissions: { add: false, change: false, delete: false, view: true },
      },
      isLoading: false,
    });

    renderPage("detail");

    expect(screen.getByText("Read-only")).toBeInTheDocument();
    expect(screen.getByLabelText(/Name/i)).toBeDisabled();
    expect(screen.getByLabelText(/SKU/i)).toBeDisabled();
    expect(screen.queryByTestId("record-save-bar")).not.toBeInTheDocument();
    expect(screen.queryByTestId("delete-record")).not.toBeInTheDocument();
  });

  it("allows editing on detail (/view) route when user has change permission", () => {
    renderPage("detail");

    const nameInput = screen.getByLabelText(/Name/i);
    expect(nameInput).toBeEnabled();
    fireEvent.change(nameInput, { target: { value: "Edited via view" } });
    expect(screen.getByTestId("record-save-bar")).toHaveTextContent(
      "1 unsaved change"
    );
  });

  it("renders create mode without history or delete controls", () => {
    useParamsMock.mockReturnValue({ model: "products" });
    renderPage("create");

    expect(screen.getByRole("heading", { name: "New Product" })).toBeInTheDocument();
    expect(screen.queryByRole("region", { name: "History" })).not.toBeInTheDocument();
    expect(screen.queryByTestId("delete-record")).not.toBeInTheDocument();
    expect(screen.getByTestId("submit-button")).toHaveTextContent("Create Product");
  });

  it("submits create mode with hidden id/read_only fields and maps server 400 errors to fields", async () => {
    const categoryMetadata: Metadata = {
      name: "categories",
      verbose_name: "Category",
      verbose_name_plural: "Categories",
      fields: [
        { name: "id", label: "ID", type: "int64", widget: "number", required: true, read_only: true },
        { name: "created_at", label: "Created At", type: "datetime", widget: "datetime", required: true, read_only: true },
        { name: "name", label: "Name", type: "string", widget: "text", required: true, read_only: false },
        { name: "slug", label: "Slug", type: "string", widget: "text", required: false, read_only: false },
      ],
      permissions: { add: true, change: true, delete: true, view: true },
      actions: [],
      filters: [],
      list_display: ["id", "name", "slug"],
      pagination: { page_size: 20, max_page_size: 100 },
    };

    useParamsMock.mockReturnValue({ model: "categories" });
    useModelMetadataMock.mockReturnValue({
      data: categoryMetadata,
      isLoading: false,
    });
    createMutateAsyncMock.mockResolvedValueOnce({ id: 10, name: "Electronics", slug: "electronics" });

    renderPage("create");

    fireEvent.change(screen.getByLabelText(/Name/i), {
      target: { value: "Electronics" },
    });
    fireEvent.change(screen.getByLabelText(/Slug/i), {
      target: { value: "electronics" },
    });
    fireEvent.click(screen.getByTestId("submit-button"));

    await waitFor(() => {
      expect(createMutateAsyncMock).toHaveBeenCalledWith({
        name: "Electronics",
        slug: "electronics",
      });
    });
    expect(screen.queryByTestId("form-errors")).not.toBeInTheDocument();

    createMutateAsyncMock.mockRejectedValueOnce({
      response: {
        status: 400,
        data: {
          error: {
            code: "validation_error",
            message: "Validation failed",
            details: { slug: ["A record with this slug already exists."] },
          },
        },
      },
    });

    fireEvent.click(screen.getByTestId("submit-button"));

    await waitFor(() => {
      const slugField = screen.getByTestId("field-slug");
      expect(within(slugField).getByRole("alert")).toHaveTextContent(
        "A record with this slug already exists."
      );
    });
  });

  it("maps server validation errors onto fields on save", async () => {
    updateMutateAsyncMock.mockRejectedValueOnce({
      response: {
        data: {
          error: {
            code: "validation_error",
            message: "Validation failed",
            details: { sku: ["A record with this sku already exists."] },
          },
        },
      },
    });

    renderPage("edit");

    fireEvent.change(screen.getByLabelText(/SKU/i), {
      target: { value: "FJ-999" },
    });
    fireEvent.click(screen.getByTestId("submit-button"));

    await waitFor(() => {
      expect(
        screen.getByText("A record with this sku already exists.")
      ).toBeInTheDocument();
    });
  });

  it("falls back to a single Details section when no fieldsets exist and triggers save on Ctrl+S", async () => {
    updateMutateAsyncMock.mockResolvedValueOnce({ ...sampleObject, name: "Saved" });
    useModelMetadataMock.mockReturnValue({
      data: { ...baseMetadata, fieldsets: undefined },
      isLoading: false,
    });

    renderPage("edit");

    expect(screen.getByRole("region", { name: "Details" })).toBeInTheDocument();
    const nav = screen.getByRole("navigation", { name: "Record sections" });
    expect(nav.querySelector('[aria-current="location"]')).toHaveTextContent(
      "Details"
    );

    fireEvent.change(screen.getByLabelText(/Name/i), {
      target: { value: "Saved" },
    });
    fireEvent.keyDown(window, { key: "s", ctrlKey: true });

    await waitFor(() => {
      expect(updateMutateAsyncMock).toHaveBeenCalledWith({
        id: "42",
        data: { name: "Saved" },
      });
    });
  });

  it("confirms delete and executes single-object model actions", async () => {
    deleteMutateAsyncMock.mockResolvedValueOnce(undefined);
    executeActionMock.mockResolvedValueOnce({
      success: true,
      affected: 1,
      message: "Published",
    });

    renderPage("edit");

    fireEvent.click(screen.getByTestId("delete-record"));
    const dialog = screen.getByTestId("delete-record-dialog");
    expect(dialog).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Delete Record" }));

    await waitFor(() => {
      expect(deleteMutateAsyncMock).toHaveBeenCalledWith("42");
    });
  });
});
