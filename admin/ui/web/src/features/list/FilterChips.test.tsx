import { describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import { FilterChips } from "./FilterChips";
import type { FilterMetadata } from "../../api/types";

const FILTERS: FilterMetadata[] = [
  {
    name: "status",
    type: "choice",
    label: "Status",
    choices: [
      { value: "paid", label: "paid" },
      { value: "pending", label: "pending" },
    ],
  },
  { name: "active", type: "boolean", label: "Active" },
  { name: "price", type: "number", label: "Price" },
];

describe("FilterChips", () => {
  it("renders nothing when no search or filters are active", () => {
    const { container } = render(
      <FilterChips
        search=""
        activeFilters={{}}
        filters={FILTERS}
        onRemoveFilter={vi.fn()}
        onClearSearch={vi.fn()}
        onClearAll={vi.fn()}
      />
    );
    expect(container).toBeEmptyDOMElement();
  });

  it("renders active filter and search chips and removes individual chips", () => {
    const onRemoveFilter = vi.fn();
    const onClearSearch = vi.fn();
    const onClearAll = vi.fn();

    render(
      <FilterChips
        search="laptop"
        activeFilters={{ status: "paid", active: "true", price__gte: "10" }}
        filters={FILTERS}
        onRemoveFilter={onRemoveFilter}
        onClearSearch={onClearSearch}
        onClearAll={onClearAll}
      />
    );

    expect(screen.getByTestId("filter-chip-status")).toHaveTextContent("Status: paid");
    expect(screen.getByTestId("filter-chip-active")).toHaveTextContent("Active: Yes");
    expect(screen.getByTestId("filter-chip-price__gte")).toHaveTextContent("Price ≥: 10");
    expect(screen.getByTestId("filter-chip-search")).toHaveTextContent("Search: laptop");

    fireEvent.click(screen.getByTestId("remove-filter-status"));
    expect(onRemoveFilter).toHaveBeenCalledWith("status");

    fireEvent.click(screen.getByTestId("remove-filter-search"));
    expect(onClearSearch).toHaveBeenCalledOnce();

    fireEvent.click(screen.getByTestId("clear-all-filters"));
    expect(onClearAll).toHaveBeenCalledOnce();
  });
});
