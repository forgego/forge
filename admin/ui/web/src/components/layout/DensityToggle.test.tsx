import { beforeEach, describe, expect, it } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import {
  DENSITY_STORAGE_KEY,
  DensityToggle,
} from "./DensityToggle";

describe("DensityToggle", () => {
  beforeEach(() => {
    localStorage.clear();
    document.documentElement.removeAttribute("data-density");
  });

  it("toggles data-density='compact' on html and persists to localStorage", () => {
    render(<DensityToggle />);
    const button = screen.getByTestId("density-toggle");

    expect(document.documentElement.getAttribute("data-density")).toBeNull();
    expect(button).toHaveAttribute("aria-pressed", "false");

    fireEvent.click(button);
    expect(document.documentElement.getAttribute("data-density")).toBe("compact");
    expect(localStorage.getItem(DENSITY_STORAGE_KEY)).toBe("compact");
    expect(button).toHaveAttribute("aria-pressed", "true");

    fireEvent.click(button);
    expect(document.documentElement.getAttribute("data-density")).toBeNull();
    expect(localStorage.getItem(DENSITY_STORAGE_KEY)).toBe("comfortable");
    expect(button).toHaveAttribute("aria-pressed", "false");
  });

  it("reads persisted compact density from localStorage on mount", () => {
    localStorage.setItem(DENSITY_STORAGE_KEY, "compact");

    render(<DensityToggle />);
    expect(document.documentElement.getAttribute("data-density")).toBe("compact");
    expect(screen.getByTestId("density-toggle")).toHaveAttribute(
      "aria-pressed",
      "true"
    );
  });
});
