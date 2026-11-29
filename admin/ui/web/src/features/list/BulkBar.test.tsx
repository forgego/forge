import { describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import { BulkBar } from "./BulkBar";

describe("BulkBar", () => {
  it("does not render when nothing is selected", () => {
    const { container } = render(
      <BulkBar
        selectedIds={[]}
        onClear={vi.fn()}
        actions={[{ name: "publish", label: "Publish" }]}
        permissions={{ add: true, change: true, delete: true, view: true }}
        onActionClick={vi.fn()}
        actionLoading={false}
        onBulkDelete={vi.fn()}
        bulkDeletePending={false}
      />
    );
    expect(container).toBeEmptyDOMElement();
  });

  it("shows selected count, clear, actions, and delete trigger", () => {
    const onClear = vi.fn();
    const onActionClick = vi.fn();
    const onBulkDelete = vi.fn();
    const action = { name: "publish", label: "Publish", dangerous: true };

    render(
      <BulkBar
        selectedIds={[1, 2, 3]}
        onClear={onClear}
        actions={[action]}
        permissions={{ add: true, change: true, delete: true, view: true }}
        onActionClick={onActionClick}
        actionLoading={false}
        onBulkDelete={onBulkDelete}
        bulkDeletePending={false}
      />
    );

    expect(screen.getByRole("toolbar", { name: "Bulk actions" })).toBeInTheDocument();
    expect(screen.getByText("3 selected")).toBeInTheDocument();

    fireEvent.click(screen.getByTestId("bulk-action-publish"));
    expect(onActionClick).toHaveBeenCalledWith(action);

    fireEvent.click(screen.getByTestId("bulk-delete-button"));
    expect(onBulkDelete).toHaveBeenCalledOnce();

    fireEvent.click(screen.getByTestId("bulk-cancel"));
    expect(onClear).toHaveBeenCalledOnce();
  });
});
