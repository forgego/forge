import { describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import { parseChangeStats } from "../../components/history/AuditHistoryViewer";
import { HistorySection } from "../../components/form/HistorySection";

describe("parseChangeStats & HistorySection", () => {
  it("parses {field:{old,new}} objects and legacy flat maps", () => {
    const structured = parseChangeStats(
      JSON.stringify({
        status: { old: "pending", new: "fulfilled" },
        price: { from: 10, to: 15 },
      })
    );
    expect(structured).toEqual([
      { field: "status", oldValue: "pending", newValue: "fulfilled" },
      { field: "price", oldValue: "10", newValue: "15" },
    ]);

    const legacy = parseChangeStats(
      JSON.stringify({
        status: "active",
        stock: 42,
      })
    );
    expect(legacy).toEqual([
      { field: "status", rawText: "active" },
      { field: "stock", rawText: "42" },
    ]);
  });

  it("renders {field:{old,new}} as 'field: old → new' and legacy flat maps as 'field → new'", () => {
    render(
      <HistorySection
        historyLoading={false}
        historyData={{
          entries: [
            {
              id: 1,
              action: "change",
              user_name: "Jonas",
              timestamp: "2026-11-29T10:00:00Z",
              change_stats: JSON.stringify({
                status: { old: "pending", new: "fulfilled" },
              }),
            },
            {
              id: 2,
              action: "add",
              user_name: "Ada",
              timestamp: "2026-11-28T10:00:00Z",
              change_stats: JSON.stringify({
                title: "Initial Title",
              }),
            },
          ],
        }}
      />
    );

    const section = screen.getByRole("region", { name: "History" });
    expect(section).toBeInTheDocument();
    expect(section).toHaveTextContent("status: pending → fulfilled");
    expect(section).toHaveTextContent("title → Initial Title");
  });
});
