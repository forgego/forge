import { renderHook } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { useListState } from "./useListState";

describe("useListState", () => {
  afterEach(() => {
    window.history.replaceState(null, "", "/");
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
});
