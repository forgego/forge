import { useEffect, useState } from "react";
import { Rows2, Rows3 } from "lucide-react";
import { cn } from "../../lib/utils";

export const DENSITY_STORAGE_KEY = "forge.density";
const DENSITY_EVENT = "forge:density-change";

export type Density = "comfortable" | "compact";

export function getStoredDensity(): Density {
  if (typeof window === "undefined") return "comfortable";
  try {
    return localStorage.getItem(DENSITY_STORAGE_KEY) === "compact"
      ? "compact"
      : "comfortable";
  } catch {
    return "comfortable";
  }
}

export function applyDensityAttribute(density: Density): void {
  if (typeof document === "undefined") return;
  if (density === "compact") {
    document.documentElement.setAttribute("data-density", "compact");
  } else {
    document.documentElement.removeAttribute("data-density");
  }
}

export function setDensity(density: Density): void {
  applyDensityAttribute(density);
  if (typeof window !== "undefined") {
    try {
      localStorage.setItem(DENSITY_STORAGE_KEY, density);
    } catch {
      // Ignore storage quota / privacy mode failures
    }
    window.dispatchEvent(new CustomEvent<Density>(DENSITY_EVENT, { detail: density }));
  }
}

export function toggleDensity(): Density {
  const next: Density =
    getStoredDensity() === "compact" ? "comfortable" : "compact";
  setDensity(next);
  return next;
}

// Apply persisted density preference on module boot.
applyDensityAttribute(getStoredDensity());

export function useDensity(): [Density, () => void] {
  const [density, setLocalDensity] = useState<Density>(() => getStoredDensity());

  useEffect(() => {
    const stored = getStoredDensity();
    applyDensityAttribute(stored);
    // eslint-disable-next-line react-hooks/set-state-in-effect -- sync state with persisted localStorage on mount
    setLocalDensity((prev) => (prev === stored ? prev : stored));

    const onDensityChange = (event: Event) => {
      const custom = event as CustomEvent<Density>;
      const next = custom.detail ?? getStoredDensity();
      setLocalDensity(next);
    };
    window.addEventListener(DENSITY_EVENT, onDensityChange);
    return () => window.removeEventListener(DENSITY_EVENT, onDensityChange);
  }, []);

  const toggle = () => {
    const next = toggleDensity();
    setLocalDensity(next);
  };

  return [density, toggle];
}

export interface DensityToggleProps {
  className?: string;
}

export function DensityToggle({ className }: DensityToggleProps) {
  const [density, toggle] = useDensity();
  const isCompact = density === "compact";

  return (
    <button
      type="button"
      data-testid="density-toggle"
      onClick={toggle}
      aria-label={isCompact ? "Switch to comfortable density" : "Switch to compact density"}
      aria-pressed={isCompact}
      title={isCompact ? "Density: Compact" : "Density: Comfortable"}
      className={cn(
        "grid h-8 w-8 place-items-center rounded-sm text-muted-foreground transition-colors duration-fast hover:bg-surface-sunken hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
        isCompact && "bg-primary-soft text-primary-ink hover:bg-primary-soft hover:text-primary-ink",
        className
      )}
    >
      {isCompact ? (
        <Rows3 className="h-4 w-4" aria-hidden />
      ) : (
        <Rows2 className="h-4 w-4" aria-hidden />
      )}
    </button>
  );
}
