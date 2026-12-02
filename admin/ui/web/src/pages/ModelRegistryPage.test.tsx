import { describe, expect, it, vi, beforeEach } from "vitest";
import { render, screen, fireEvent, within } from "@testing-library/react";
import ModelRegistryPage from "./ModelRegistryPage";

const useMetadataMock = vi.hoisted(() => vi.fn());
const useModelMetadataMock = vi.hoisted(() => vi.fn());
const useNavigateMock = vi.hoisted(() => vi.fn());
const useSearchMock = vi.hoisted(() => vi.fn());

vi.mock("@tanstack/react-router", () => ({
  Link: ({ children, to, params }: any) => {
    const href = params?.model ? to.replace("$model", params.model) : to;
    return <a href={href}>{children}</a>;
  },
  useNavigate: () => useNavigateMock,
  useSearch: () => useSearchMock(),
  useLocation: () => ({ pathname: "/registry" }),
  useParams: () => ({}),
}));

vi.mock("../api/hooks/adminHooks", () => ({
  useMetadata: () => useMetadataMock(),
  useModels: () => useMetadataMock(),
  useModelMetadata: (...args: any[]) => useModelMetadataMock(...args),
  useConfig: () => ({ data: {} }),
  useLogout: () => ({ mutate: vi.fn(), isPending: false }),
}));

describe("ModelRegistryPage", () => {
  const mockModels = [
    {
      name: "products",
      verbose_name: "Product",
      verbose_name_plural: "Products",
      count: 42,
      permissions: { view: true, add: true, change: true, delete: true },
    },
    {
      name: "orders",
      verbose_name: "Order",
      verbose_name_plural: "Orders",
      count: 15,
      permissions: { view: true, add: false, change: true, delete: false },
    },
  ];

  const mockProductDetail = {
    contract_version: 1,
    name: "products",
    verbose_name: "Product",
    verbose_name_plural: "Products",
    fields: [
      {
        name: "id",
        type: "integer",
        label: "ID",
        required: false,
        read_only: true,
        primary: true,
        widget: "number",
      },
      {
        name: "sku",
        type: "string",
        label: "SKU",
        required: true,
        read_only: false,
        unique: true,
        widget: "text",
      },
      {
        name: "status",
        type: "string",
        label: "Status",
        required: true,
        read_only: false,
        widget: "select",
      },
    ],
    relations: [
      {
        name: "brand",
        type: "foreign_key",
        related_model: "brands",
        label: "Brand",
      },
    ],
    fieldsets: [
      {
        name: "Basics",
        fields: ["sku", "status"],
        description: "Core product attributes",
      },
    ],
    permissions: { view: true, add: true, change: true, delete: true },
    actions: [
      { name: "publish", label: "Publish" },
      { name: "purge", label: "Purge selected", dangerous: true },
    ],
    filters: [{ name: "status", type: "choice", label: "Status" }],
    list_display: ["id", "sku"],
    search_fields: ["sku"],
    pagination: { page_size: 20, max_page_size: 100 },
  };

  const mockOrderDetail = {
    contract_version: 1,
    name: "orders",
    verbose_name: "Order",
    verbose_name_plural: "Orders",
    fields: [
      {
        name: "id",
        type: "integer",
        label: "ID",
        required: false,
        read_only: true,
        widget: "number",
      },
    ],
    permissions: { view: true, add: false, change: true, delete: false },
    actions: [],
    filters: [],
    list_display: ["id"],
    pagination: { page_size: 20, max_page_size: 100 },
  };

  beforeEach(() => {
    vi.clearAllMocks();
    useSearchMock.mockReturnValue({});
    useMetadataMock.mockReturnValue({
      data: { models: mockModels, plugins: [] },
      isLoading: false,
      error: null,
      refetch: vi.fn(),
    });
    useModelMetadataMock.mockImplementation((modelName: string) => ({
      data: modelName === "orders" ? mockOrderDetail : mockProductDetail,
      isLoading: false,
      error: null,
      refetch: vi.fn(),
    }));
  });

  it("renders two-pane schema explorer with model nav, fields, relations, fieldsets, permissions, actions, and endpoints", () => {
    render(<ModelRegistryPage />);

    const modelsNav = screen.getByRole("navigation", { name: "Models" });
    expect(within(modelsNav).getByText("Products")).toBeInTheDocument();
    expect(within(modelsNav).getByText("Orders")).toBeInTheDocument();
    expect(within(modelsNav).getByText("42")).toBeInTheDocument();

    const main = within(screen.getByRole("main"));
    expect(
      main.getByRole("heading", { level: 1, name: "Product" })
    ).toBeInTheDocument();
    expect(main.getByText("42 records")).toBeInTheDocument();
    expect(main.getByRole("link", { name: /New Product/i })).toHaveAttribute(
      "href",
      "/products/create"
    );
    expect(main.getByRole("link", { name: /Open list/i })).toHaveAttribute(
      "href",
      "/products"
    );

    // Flags strictly derived from metadata
    expect(main.getByText("primary")).toBeInTheDocument();
    expect(main.getByText("readonly")).toBeInTheDocument();
    expect(main.getByText("unique")).toBeInTheDocument();
    expect(main.getByText("searchable")).toBeInTheDocument();
    expect(main.getByText("hidden-in-list")).toBeInTheDocument();
    expect(main.getByText("filterable")).toBeInTheDocument();

    // Relations, fieldsets, actions, endpoints
    expect(main.getByText("brands")).toBeInTheDocument();
    expect(main.getByText("Basics")).toBeInTheDocument();
    expect(main.getByText("Purge selected · dangerous")).toBeInTheDocument();
    expect(main.getAllByText("/admin/api/products/{id}")).toHaveLength(3);
    expect(main.getAllByText("/admin/api/products")).toHaveLength(2);
  });

  it("filters models in the Models navigation", () => {
    render(<ModelRegistryPage />);

    const modelsNav = screen.getByRole("navigation", { name: "Models" });
    const searchInput = within(modelsNav).getByLabelText("Filter models");
    fireEvent.change(searchInput, { target: { value: "prod" } });

    expect(within(modelsNav).getByText("Products")).toBeInTheDocument();
    expect(within(modelsNav).queryByText("Orders")).not.toBeInTheDocument();
  });

  it("selecting a model updates ?model and respects add permission on selected model", () => {
    const { rerender } = render(<ModelRegistryPage />);

    const modelsNav = screen.getByRole("navigation", { name: "Models" });
    fireEvent.click(within(modelsNav).getByRole("button", { name: /Orders/i }));

    expect(useNavigateMock).toHaveBeenCalledWith({
      to: "/registry",
      search: { model: "orders" },
    });

    useSearchMock.mockReturnValue({ model: "orders" });
    rerender(<ModelRegistryPage />);

    const main = within(screen.getByRole("main"));
    expect(
      main.getByRole("heading", { level: 1, name: "Order" })
    ).toBeInTheDocument();
    expect(
      main.queryByRole("link", { name: /New Order/i })
    ).not.toBeInTheDocument();
  });
});
