import React from "react";
import { describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import DashboardPage from "./DashboardPage";

vi.mock("@tanstack/react-router", () => ({
  useNavigate: () => vi.fn(),
  Link: ({ children }: { children: React.ReactNode }) => <>{children}</>,
}));
vi.mock("../api/hooks/adminHooks", () => ({
  useConfig: () => ({ data: {}, isLoading: false, error: null }),
  useMetadata: () => ({
    data: {
      models: [
        {
          name: "orders",
          verbose_name: "Order",
          verbose_name_plural: "Orders",
          count: 7,
          permissions: { view: true, add: true, change: true, delete: true },
        },
      ],
      plugins: [],
    },
    isLoading: false,
  }),
  useActivity: () => ({
    data: { results: [], count: 0, limit: 8, offset: 0 },
    isLoading: false,
    isError: false,
    error: null,
  }),
}));
vi.mock("../components/layout/AdminLayout", () => ({
  default: ({ children }: { children: React.ReactNode }) => <main>{children}</main>,
}));

describe("Default dashboard", () => {
  it("shows model and record summaries without an analytics chart", () => {
    const { container } = render(<DashboardPage />);
    expect(screen.getByText("Total records")).toBeInTheDocument();
    expect(screen.getAllByText("Orders").length).toBeGreaterThanOrEqual(1);
    expect(screen.getAllByText("7").length).toBeGreaterThanOrEqual(1);
    expect(container.querySelector(".recharts-wrapper")).toBeNull();
  });

  it("opens the command palette from the Create action and filters models", () => {
    const openSearch = vi.fn();
    (window as Window & { __forgeOpenSearch?: () => void }).__forgeOpenSearch =
      openSearch;

    render(<DashboardPage />);

    fireEvent.click(screen.getByRole("button", { name: /create/i }));
    expect(openSearch).toHaveBeenCalledTimes(1);

    const filterInput = screen.getByLabelText("Filter models");
    fireEvent.change(filterInput, { target: { value: "nonexistent" } });
    expect(screen.getByText("No matching models")).toBeInTheDocument();

    delete (window as Window & { __forgeOpenSearch?: () => void })
      .__forgeOpenSearch;
  });
});
