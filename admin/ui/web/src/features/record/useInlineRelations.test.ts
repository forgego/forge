import * as React from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { act, renderHook, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { useInlineRelations } from "./useInlineRelations";
import { adminKeys } from "../../api/hooks/adminHooks";
import type { Metadata } from "../../api/types";

const listObjectsMock = vi.hoisted(() => vi.fn());
const getModelMetadataMock = vi.hoisted(() => vi.fn());
const createObjectMock = vi.hoisted(() => vi.fn());
const updateObjectMock = vi.hoisted(() => vi.fn());
const deleteObjectMock = vi.hoisted(() => vi.fn());

vi.mock("../../api/client", () => ({
  adminAPI: {
    listObjects: (...args: any[]) => listObjectsMock(...args),
    getModelMetadata: (...args: any[]) => getModelMetadataMock(...args),
    createObject: (...args: any[]) => createObjectMock(...args),
    updateObject: (...args: any[]) => updateObjectMock(...args),
    deleteObject: (...args: any[]) => deleteObjectMock(...args),
  },
}));

const orderMetadata: Metadata = {
  name: "orders",
  verbose_name: "Order",
  verbose_name_plural: "Orders",
  fields: [{ name: "id", label: "ID", type: "int64", widget: "number", required: true, read_only: true }],
  relations: [
    {
      name: "items",
      label: "Items",
      type: "OneToMany",
      related_model: "order_items",
      related_field: "order_id",
      inline: { related_model: "order_items", related_field: "order_id" },
    },
  ],
  permissions: { add: true, change: true, delete: true, view: true },
  actions: [],
  filters: [],
  list_display: ["id"],
  pagination: { page_size: 20, max_page_size: 100 },
};

describe("useInlineRelations", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    getModelMetadataMock.mockResolvedValue({
      name: "order_items",
      verbose_name: "Order Item",
      verbose_name_plural: "Order Items",
      fields: [{ name: "sku", label: "SKU", type: "string", widget: "text", required: true, read_only: false }],
      permissions: { add: true, change: true, delete: true, view: true },
      actions: [],
      filters: [],
      list_display: ["sku"],
      pagination: { page_size: 20, max_page_size: 100 },
    });
    updateObjectMock.mockResolvedValue({});
    createObjectMock.mockResolvedValue({});
    deleteObjectMock.mockResolvedValue(undefined);
  });

  it("resets inlineOriginalRef across objectId navigation and invalidates relatedModel queries on persist", async () => {
    listObjectsMock.mockImplementation((_model: string, params: Record<string, any>) => {
      if (params.order_id === "1") {
        return Promise.resolve({ results: [{ id: 101, sku: "ITEM-1", order_id: "1" }] });
      }
      if (params.order_id === "2") {
        return Promise.resolve({ results: [{ id: 202, sku: "ITEM-2", order_id: "2" }] });
      }
      return Promise.resolve({ results: [] });
    });

    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
    const invalidateSpy = vi.spyOn(queryClient, "invalidateQueries");
    const wrapper = ({ children }: { children: React.ReactNode }) =>
      React.createElement(QueryClientProvider, { client: queryClient }, children);

    const { result, rerender } = renderHook(
      ({ objectId }: { objectId: string }) =>
        useInlineRelations({
          modelName: "orders",
          metadata: orderMetadata,
          objectId,
          isExisting: true,
          readOnly: false,
        }),
      { initialProps: { objectId: "1" }, wrapper }
    );

    await waitFor(() => {
      expect(result.current.inlineData.items).toEqual([
        { id: 101, sku: "ITEM-1", order_id: "1" },
      ]);
    });

    rerender({ objectId: "2" });

    await waitFor(() => {
      expect(result.current.inlineData.items).toEqual([
        { id: 202, sku: "ITEM-2", order_id: "2" },
      ]);
    });
    expect(result.current.inlineOriginalData.items).toEqual([
      { id: 202, sku: "ITEM-2", order_id: "2" },
    ]);

    act(() => {
      result.current.updateInlineRow("items", 0, "sku", "ITEM-2-UPDATED");
    });

    await act(async () => {
      await result.current.persistInlineRelations("2");
    });

    expect(updateObjectMock).toHaveBeenCalledTimes(1);
    expect(updateObjectMock).toHaveBeenCalledWith("order_items", 202, {
      sku: "ITEM-2-UPDATED",
      order_id: "2",
    });
    expect(invalidateSpy).toHaveBeenCalledWith({
      queryKey: adminKeys.model("order_items"),
    });
  });
});
