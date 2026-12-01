import { beforeEach, describe, expect, it, vi } from "vitest";
import { AdminAPIClient } from "./client";

describe("AdminAPIClient URL path encoding", () => {
  let client: AdminAPIClient;

  beforeEach(() => {
    client = new AdminAPIClient("/admin/api");
  });

  it("encodes path segments in getObject", async () => {
    const getSpy = vi
      .spyOn(
        (
          client as unknown as {
            client: { get: (...args: unknown[]) => Promise<unknown> };
          }
        ).client,
        "get"
      )
      .mockResolvedValue({ data: { id: "a/../b" } });

    await client.getObject("products", "a/../b");

    expect(getSpy).toHaveBeenCalledWith("/products/a%2F..%2Fb");
  });

  it("encodes model and action segments across client methods", async () => {
    const axiosClient = (
      client as unknown as {
        client: {
          get: (...args: unknown[]) => Promise<unknown>;
          post: (...args: unknown[]) => Promise<unknown>;
          delete: (...args: unknown[]) => Promise<unknown>;
        };
      }
    ).client;

    const getSpy = vi.spyOn(axiosClient, "get").mockResolvedValue({ data: {} });
    const postSpy = vi.spyOn(axiosClient, "post").mockResolvedValue({ data: {} });
    const deleteSpy = vi
      .spyOn(axiosClient, "delete")
      .mockResolvedValue({ status: 204, data: "" });

    await client.getModelMetadata("a/b");
    expect(getSpy).toHaveBeenCalledWith("/meta/a%2Fb");

    await client.executeAction("products", "../danger", { ids: [1] });
    expect(postSpy).toHaveBeenCalledWith("/products/action/..%2Fdanger", {
      ids: [1],
    });

    await client.deleteSavedView("products", "v/1");
    expect(deleteSpy).toHaveBeenCalledWith("/saved-views/products/v%2F1");

    expect(client.getExportURL("a/b", "csv")).toBe(
      "/admin/api/a%2Fb/export?format=csv"
    );
    expect(client.getObjectURL("products", "a/../b")).toBe(
      "/admin/api/products/a%2F..%2Fb"
    );
  });

  it("rejects empty or dot-only segments", async () => {
    await expect(client.getObject("products", "..")).rejects.toThrowError(
      "invalid path segment"
    );
    await expect(client.getModelMetadata(".")).rejects.toThrowError(
      "invalid path segment"
    );
    await expect(client.listObjects("")).rejects.toThrowError(
      "invalid path segment"
    );
  });
});
