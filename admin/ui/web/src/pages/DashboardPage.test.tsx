import React from "react";
import { describe, expect, it, vi } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import { ForgeAdmin } from "../lib/extensions/api";
import DashboardPage from "./DashboardPage";

vi.mock("@tanstack/react-router", () => ({
  useNavigate: () => vi.fn(),
  Link: ({ children }: { children: React.ReactNode }) => <>{children}</>,
}));
vi.mock("../api/hooks/adminHooks", () => ({
  useConfig: () => ({
    data: {
      dashboard: {
        Layout: {
          type: "grid",
          children: [{
          type: "chart",
          props: {
            title: "Orders by day",
            chartType: "line",
            data: [
              { name: "Mon", orders: 4 },
              { name: "Tue", orders: 7 },
            ],
          },
          }, { type: "plugin-inventory", id: "inventory", props: { title: "Inventory overview", data: 17 } }],
        },
      },
    },
    isLoading: false,
    error: null,
  }),
  useMetadata: () => ({ data: { models: [], plugins: [] }, isLoading: false }),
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
vi.mock("recharts", async (importOriginal) => {
  const actual = await importOriginal<typeof import("recharts")>();
  return {
    ...actual,
    ResponsiveContainer: ({ children }: { children: React.ReactElement }) =>
      React.cloneElement(children, { width: 640, height: 300 } as React.Attributes),
  };
});

describe("DashboardPage", () => {
  it("renders a registered widget in a nested dashboard layout", async () => {
    ForgeAdmin.registerWidget("plugin-inventory", ({ config, data }) => (
      <p>{config.title}: {data}</p>
    ));

    render(<DashboardPage />);

    expect(await screen.findByText("Inventory overview: 17")).toBeInTheDocument();
  });

  it("renders a configured Recharts analytics chart", async () => {
    const { container } = render(<DashboardPage />);

    expect(await screen.findByText("Orders by day", {}, { timeout: 5000 })).toBeInTheDocument();
    await waitFor(
      () => {
        expect(container.querySelector(".recharts-line")).toBeInTheDocument();
      },
      { timeout: 5000 },
    );
  });
});
