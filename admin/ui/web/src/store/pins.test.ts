import { beforeEach, describe, expect, it } from "vitest";
import { PINS_STORAGE_KEY, usePinsStore } from "./pins";

describe("usePinsStore", () => {
  beforeEach(() => {
    localStorage.clear();
    usePinsStore.setState({ pins: [] });
  });

  it("toggles model pins on and off", () => {
    expect(usePinsStore.getState().isPinned("orders")).toBe(false);

    usePinsStore.getState().togglePin("orders");
    expect(usePinsStore.getState().pins).toEqual(["orders"]);
    expect(usePinsStore.getState().isPinned("orders")).toBe(true);

    usePinsStore.getState().togglePin("products");
    expect(usePinsStore.getState().pins).toEqual(["orders", "products"]);

    usePinsStore.getState().togglePin("orders");
    expect(usePinsStore.getState().pins).toEqual(["products"]);
    expect(usePinsStore.getState().isPinned("orders")).toBe(false);
  });

  it("persists pins to localStorage and rehydrates them", async () => {
    usePinsStore.getState().togglePin("orders");
    usePinsStore.getState().togglePin("customers");

    const stored = localStorage.getItem(PINS_STORAGE_KEY);
    expect(stored).toBeTruthy();
    expect(JSON.parse(stored!).state.pins).toEqual(["orders", "customers"]);

    // Reset in-memory state, restore the persisted snapshot, and rehydrate.
    usePinsStore.setState({ pins: [] });
    localStorage.setItem(PINS_STORAGE_KEY, stored!);
    await usePinsStore.persist.rehydrate();
    expect(usePinsStore.getState().pins).toEqual(["orders", "customers"]);
  });
});
