import React from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import { RecentActivityPanel } from "./RecentActivityPanel";
import type { ActivityResponse } from "../../api/types";

const mockUseActivity = vi.fn();

vi.mock("@tanstack/react-router", () => ({
  Link: ({
    to,
    children,
    className,
  }: {
    to: string;
    children: React.ReactNode;
    className?: string;
  }) => (
    <a href={to} className={className}>
      {children}
    </a>
  ),
}));

vi.mock("../../api/hooks/adminHooks", () => ({
  useActivity: (...args: unknown[]) => mockUseActivity(...args),
}));

describe("RecentActivityPanel", () => {
  beforeEach(() => {
    mockUseActivity.mockReset();
  });

  it("renders activity rows from useActivity and links to /activity", () => {
    const recentIso = new Date(Date.now() - 5 * 60 * 1000).toISOString();
    const response: ActivityResponse = {
      count: 2,
      limit: 8,
      offset: 0,
      results: [
        {
          id: 1,
          timestamp: recentIso,
          user_name: "Jonas Berg",
          action: "update",
          model_name: "Order",
          object_id: "24869",
          object_repr: "ORD-24869",
          change_stats: "status: pending -> fulfilled",
        },
        {
          id: 2,
          timestamp: recentIso,
          user_name: "Mira Roth",
          action: "created",
          model_name: "Product",
          object_id: "42",
          object_repr: "Linen overshirt",
        },
      ],
    };

    mockUseActivity.mockReturnValue({
      data: response,
      isLoading: false,
      isError: false,
      error: null,
    });

    render(<RecentActivityPanel />);

    expect(mockUseActivity).toHaveBeenCalledWith({ limit: 8 });
    expect(
      screen.getByRole("heading", { name: "Recent activity" })
    ).toBeInTheDocument();

    const viewAll = screen.getByRole("link", { name: /view all/i });
    expect(viewAll).toHaveAttribute("href", "/activity");

    expect(screen.getByText("JB")).toBeInTheDocument();
    expect(screen.getByText("Jonas Berg")).toBeInTheDocument();
    expect(screen.getByText("ORD-24869")).toBeInTheDocument();
    expect(screen.getByText("status: pending -> fulfilled")).toBeInTheDocument();

    expect(screen.getByText("MR")).toBeInTheDocument();
    expect(screen.getByText("Mira Roth")).toBeInTheDocument();
    expect(screen.getByText("Linen overshirt")).toBeInTheDocument();

    const times = document.querySelectorAll("time");
    expect(times).toHaveLength(2);
    expect(times[0].textContent).toMatch(/ago/i);
  });

  it("renders the empty state when results are empty", () => {
    mockUseActivity.mockReturnValue({
      data: { results: [], count: 0, limit: 8, offset: 0 },
      isLoading: false,
      isError: false,
      error: null,
    });

    render(<RecentActivityPanel />);

    expect(screen.getByText("No recent activity")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /view all/i })).toHaveAttribute(
      "href",
      "/activity"
    );
  });

  it("renders the empty state when the query errors (e.g. 404 on older servers)", () => {
    mockUseActivity.mockReturnValue({
      data: undefined,
      isLoading: false,
      isError: true,
      error: new Error("404 Not Found"),
    });

    render(<RecentActivityPanel />);

    expect(screen.getByText("No recent activity")).toBeInTheDocument();
    expect(screen.queryByText(/404/i)).not.toBeInTheDocument();
  });
});
