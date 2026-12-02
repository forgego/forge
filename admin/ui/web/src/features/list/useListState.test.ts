import { act, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import {
  DENSITY_EVENT,
  DENSITY_STORAGE_KEY,
  setDensity as setGlobalDensity,
} from "../../components/layout/DensityToggle";
import { useListState } from "./useListState";

describe("useListState", () => {
  beforeEach(() => {
    localStorage.clear();
    delete document.documentElement.dataset.density;
  });

  afterEach(() => {
    window.history.replaceState(null, "", "/");
    localStorage.clear();
    delete document.documentElement.dataset.density;
  });

  it("ignores prototype-polluting URL query keys and keeps safe filters", () => {
    window.history.replaceState(
      null,
      "",
      "/?__proto__=x&constructor=y&prototype=z&status=a"
    );

    const { result } = renderHook(() => useListState("products"));

    expect(result.current.activeFilters).toEqual({ status: "a" });
    expect(
      Object.prototype.hasOwnProperty.call(
        result.current.activeFilters,
        "__proto__"
      )
    ).toBe(false);
    expect(
      Object.prototype.hasOwnProperty.call(
        result.current.activeFilters,
        "constructor"
      )
    ).toBe(false);
    expect(
      Object.prototype.hasOwnProperty.call(
        result.current.activeFilters,
        "prototype"
      )
    ).toBe(false);
    expect(Object.getPrototypeOf(result.current.activeFilters)).toBe(
      Object.prototype
    );
    expect(({} as Record<string, unknown>).x).toBeUndefined();
  });

  it("syncs density via forge.density, documentElement.dataset.density, and forge:density-change", () => {
    const events: string[] = [];
    const listener = (e: Event) => {
      events.push((e as CustomEvent<string>).detail);
    };
    window.addEventListener(DENSITY_EVENT, listener);

    const { result } = renderHook(() => useListState("products"));
    expect(result.current.density).toBe("comfortable");
    expect(document.documentElement.dataset.density).toBeUndefined();

    act(() => {
      result.current.setDensity("compact");
    });

    expect(result.current.density).toBe("compact");
    expect(localStorage.getItem(DENSITY_STORAGE_KEY)).toBe("compact");
    expect(document.documentElement.dataset.density).toBe("compact");
    expect(events).toEqual(["compact"]);

    act(() => {
      setGlobalDensity("comfortable");
    });

    expect(result.current.density).toBe("comfortable");
    expect(localStorage.getItem(DENSITY_STORAGE_KEY)).toBe("comfortable");
    expect(document.documentElement.dataset.density).toBeUndefined();
    expect(events).toEqual(["compact", "comfortable"]);

    window.removeEventListener(DENSITY_EVENT, listener);
  });
});
