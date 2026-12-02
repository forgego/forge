import { createElement, type ReactNode } from "react";
import { describe, it, expect, vi, beforeEach } from "vitest";
import { renderHook, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { AdminAPIClient, adminAPI } from "./client";
import { adminKeys, useActivity } from "./hooks/adminHooks";
import type { ActivityResponse } from "./types";

describe("AdminAPIClient.getActivity & useActivity", () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  it("calls GET /activity with limit, offset, and model params", async () => {
    const client = new AdminAPIClient();
    const mockResponse: ActivityResponse = {
      results: [
        {
          id: 12,
          timestamp: "2026-11-29T09:00:00Z",
          user_id: "1",
          user_name: "admin",
          model_name: "orders",
          object_id: "42",
          object_repr: "Order #42",
          action: "change",
          change_stats: '{"status":{"old":"pending","new":"paid"}}',
        },
      ],
      count: 1,
      limit: 25,
      offset: 10,
    };

    const getSpy = vi
      .spyOn(
        (client as unknown as { client: { get: (...args: unknown[]) => Promise<unknown> } }).client,
        "get"
      )
      .mockResolvedValue({ data: mockResponse });

    const res = await client.getActivity({ limit: 25, offset: 10, model: "orders" });
    expect(getSpy).toHaveBeenCalledWith("/activity", {
      params: { limit: 25, offset: 10, model: "orders" },
    });
    expect(res).toEqual(mockResponse);
  });

  it("useActivity queries adminAPI.getActivity with adminKeys.activity", async () => {
    const mockResponse: ActivityResponse = {
      results: [],
      count: 0,
      limit: 50,
      offset: 0,
    };
    const spy = vi.spyOn(adminAPI, "getActivity").mockResolvedValue(mockResponse);

    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
    const wrapper = ({ children }: { children: ReactNode }) =>
      createElement(QueryClientProvider, { client: queryClient }, children);

    const params = { limit: 10, offset: 0, model: "products" };
    const { result } = renderHook(() => useActivity(params), { wrapper });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(spy).toHaveBeenCalledWith(params);
    expect(result.current.data).toEqual(mockResponse);
    expect(queryClient.getQueryData(adminKeys.activity(params))).toEqual(mockResponse);
  });
});
