import { beforeEach, describe, expect, it } from "vitest";
import { MAX_RECENTS, RECENTS_STORAGE_KEY, useRecentsStore } from "./recents";

describe("useRecentsStore", () => {
  beforeEach(() => {
    localStorage.clear();
    useRecentsStore.setState({ recents: [] });
  });

  it("caps recent items at 5 in most-recent-first order", () => {
    for (let i = 1; i <= 7; i++) {
      useRecentsStore.getState().addRecent({
        path: `/model-${i}`,
        label: `Model ${i}`,
        visitedAt: i * 1000,
      });
    }

    const recents = useRecentsStore.getState().recents;
    expect(recents).toHaveLength(MAX_RECENTS);
    expect(recents.map((item) => item.path)).toEqual([
      "/model-7",
      "/model-6",
      "/model-5",
      "/model-4",
      "/model-3",
    ]);
  });

  it("dedupes items by path and promotes the revisited item to the top", () => {
    useRecentsStore.getState().addRecent({
      path: "/orders",
      label: "Orders",
      visitedAt: 1000,
    });
    useRecentsStore.getState().addRecent({
      path: "/products",
      label: "Products",
      visitedAt: 2000,
    });
    useRecentsStore.getState().addRecent({
      path: "/orders",
      label: "Orders",
      subtitle: "Model",
      visitedAt: 3000,
    });

    const recents = useRecentsStore.getState().recents;
    expect(recents).toHaveLength(2);
    expect(recents[0]).toMatchObject({
      path: "/orders",
      label: "Orders",
      subtitle: "Model",
      visitedAt: 3000,
    });
    expect(recents[1].path).toBe("/products");
  });

  it("persists recents to localStorage and rehydrates them", async () => {
    useRecentsStore.getState().addRecent({
      path: "/registry",
      label: "Schema",
      visitedAt: 5000,
    });

    const raw = localStorage.getItem(RECENTS_STORAGE_KEY);
    expect(raw).toBeTruthy();
    expect(JSON.parse(raw!).state.recents[0].path).toBe("/registry");

    // Reset in-memory state, restore the persisted snapshot, and rehydrate.
    useRecentsStore.setState({ recents: [] });
    localStorage.setItem(RECENTS_STORAGE_KEY, raw!);
    await useRecentsStore.persist.rehydrate();
    expect(useRecentsStore.getState().recents).toHaveLength(1);
    expect(useRecentsStore.getState().recents[0].path).toBe("/registry");
  });
});
