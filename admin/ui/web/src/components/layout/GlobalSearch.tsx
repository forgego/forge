import * as React from "react";
import {
  Activity,
  Clock,
  FileText,
  LayoutDashboard,
  Loader2,
  LogOut,
  Moon,
  Network,
  Plus,
  Rows2,
  Rows3,
  Search,
  Sun,
} from "lucide-react";
import { useNavigate } from "@tanstack/react-router";
import { Command } from "cmdk";
import { ModelIcon } from "../ModelIcon";
import type { ModelListMetadata, SearchResultGroup } from "../../api/types";
import { adminAPI } from "../../api/client";
import { useDebouncedValue } from "../../hooks/useDebouncedValue";
import { cn } from "../../lib/utils";
import { stripAdminPrefix } from "../../lib/admin-prefix";
import { useRecentsStore, type RecentItem } from "../../store/recents";
import { useThemeStore } from "../../store/themeStore";
import { useDensity } from "./DensityToggle";

export interface GlobalSearchProps {
  models?: ModelListMetadata[];
  compact?: boolean;
  triggerLabel?: string;
  className?: string;
  onLogout?: () => void;
}

interface JumpDestination {
  key: string;
  label: string;
  hint?: string;
  keywords: string;
  kind: "page" | "model";
  path: string;
  model?: ModelListMetadata;
  pageIcon?: "dashboard" | "activity" | "schema";
}

interface PaletteAction {
  key: string;
  label: string;
  hint?: string;
  keywords: string;
  icon: React.ReactNode;
  run: () => void;
}

interface PaletteController {
  isOpen: () => boolean;
  open: () => void;
  close: () => void;
  toggle: () => void;
}

const activeControllers = new Set<PaletteController>();
let keyListenerAttached = false;
let pendingOpen = false;
let lastUnmountedAt = 0;

function isMacPlatform(): boolean {
  if (typeof navigator === "undefined") return false;
  const platform =
    (navigator as Navigator & { userAgentData?: { platform?: string } })
      .userAgentData?.platform ||
    navigator.platform ||
    "";
  return (
    /mac|iphone|ipad|ipod/i.test(platform) ||
    /mac os x|macintosh/i.test(navigator.userAgent || "")
  );
}

function isEditableTarget(target: EventTarget | null): boolean {
  return (
    target instanceof HTMLInputElement ||
    target instanceof HTMLTextAreaElement ||
    target instanceof HTMLSelectElement ||
    Boolean((target as HTMLElement | null)?.isContentEditable)
  );
}

function hasListSearchInput(): boolean {
  return (
    typeof document !== "undefined" &&
    Boolean(document.getElementById("list-search"))
  );
}

function handleDocumentKeyDown(e: KeyboardEvent) {
  const controller = Array.from(activeControllers).pop();
  if (!controller) {
    if (e.key === "Escape") {
      pendingOpen = false;
      return;
    }
    const isToggle = e.key.toLowerCase() === "k" && (e.metaKey || e.ctrlKey);
    const isSlash =
      e.key === "/" && !isEditableTarget(e.target) && !hasListSearchInput();
    if (
      (isToggle || isSlash) &&
      typeof window !== "undefined" &&
      !window.location.pathname.endsWith("/login") &&
      lastUnmountedAt > 0 &&
      Date.now() - lastUnmountedAt < 5000
    ) {
      e.preventDefault();
      pendingOpen = true;
    }
    return;
  }

  const isOpen = controller.isOpen();
  if (e.key === "Escape" && isOpen) {
    e.preventDefault();
    controller.close();
    return;
  }
  if (e.key.toLowerCase() === "k" && (e.metaKey || e.ctrlKey)) {
    e.preventDefault();
    controller.toggle();
    return;
  }
  if (
    e.key === "/" &&
    !isOpen &&
    !isEditableTarget(e.target) &&
    !hasListSearchInput()
  ) {
    e.preventDefault();
    controller.open();
  }
}

function ensureGlobalKeyListener() {
  if (keyListenerAttached || typeof document === "undefined") return;
  document.addEventListener("keydown", handleDocumentKeyDown);
  keyListenerAttached = true;
}

export function GlobalSearch({
  models = [],
  compact = false,
  triggerLabel = "Search or jump to…",
  className,
  onLogout,
}: GlobalSearchProps) {
  const navigate = useNavigate();
  const [open, setOpen] = React.useState(() => pendingOpen);
  const openRef = React.useRef(open);
  const [query, setQuery] = React.useState("");
  const [results, setResults] = React.useState<SearchResultGroup[]>([]);
  // Last query the server answered; loading is derived from it so no
  // synchronous setState-in-effect is needed.
  const [loadedQuery, setLoadedQuery] = React.useState<string | null>(null);
  const inputRef = React.useRef<HTMLInputElement>(null);

  const recents = useRecentsStore((state) => state.recents);
  const addRecent = useRecentsStore((state) => state.addRecent);
  const resolvedTheme = useThemeStore((state) => state.resolvedTheme);
  const setTheme = useThemeStore((state) => state.setTheme);
  const [density, toggleDensity] = useDensity();

  const isMac = isMacPlatform();
  const shortcutLabel = isMac ? "⌘K" : "Ctrl K";

  const trimmedQuery = query.trim();
  const normalizedQuery = trimmedQuery.toLowerCase();
  const debouncedQuery = useDebouncedValue(trimmedQuery, 250);
  const isLoading = open && debouncedQuery !== "" && loadedQuery !== debouncedQuery;

  const openPalette = React.useCallback(() => {
    pendingOpen = false;
    setOpen(true);
    setLoadedQuery(null);
  }, []);

  const closePalette = React.useCallback(() => {
    pendingOpen = false;
    setOpen(false);
    setQuery("");
    setResults([]);
    setLoadedQuery(null);
  }, []);

  React.useLayoutEffect(() => {
    openRef.current = open;
  }, [open]);

  React.useEffect(() => {
    if (!open) return;
    const frame = requestAnimationFrame(() => inputRef.current?.focus());
    return () => cancelAnimationFrame(frame);
  }, [open]);

  const onQueryChange = (value: string) => {
    setQuery(value);
    if (value.trim() === "") {
      setResults([]);
      setLoadedQuery(null);
    }
  };

  // Expose an imperative opener so other pages (dashboard Quick Find)
  // can launch the palette without synthesizing keyboard events.
  React.useEffect(() => {
    (window as any).__gosazOpenSearch = openPalette;
    return () => {
      if ((window as any).__gosazOpenSearch === openPalette) {
        delete (window as any).__gosazOpenSearch;
      }
    };
  }, [openPalette]);

  React.useLayoutEffect(() => {
    pendingOpen = false;
    ensureGlobalKeyListener();
    const controller: PaletteController = {
      isOpen: () => openRef.current,
      open: openPalette,
      close: closePalette,
      toggle: () => {
        if (openRef.current) closePalette();
        else openPalette();
      },
    };
    activeControllers.add(controller);

    return () => {
      activeControllers.delete(controller);
      if (activeControllers.size === 0) {
        lastUnmountedAt = Date.now();
      }
    };
  }, [openPalette, closePalette]);

  React.useEffect(() => {
    if (!open || debouncedQuery === "") {
      return;
    }
    let cancelled = false;
    adminAPI
      .globalSearch({ query: debouncedQuery })
      .then((res) => {
        if (cancelled) return;
        setResults(res.results || []);
        setLoadedQuery(debouncedQuery);
      })
      .catch((err) => {
        if (cancelled) return;
        console.error("Search failed:", err);
        setLoadedQuery(debouncedQuery);
      });
    return () => {
      cancelled = true;
    };
  }, [open, debouncedQuery]);

  const modelLabelByName = React.useMemo(() => {
    const map = new Map<string, string>();
    (models ?? []).forEach((m) => {
      if (m?.name) {
        map.set(m.name, m.verbose_name_plural ?? m.verbose_name ?? m.name);
      }
    });
    return map;
  }, [models]);

  const jumpDestinations = React.useMemo<JumpDestination[]>(() => {
    const modelDestinations: JumpDestination[] = models.map((m) => ({
      key: `model-${m.name}`,
      label: m.verbose_name_plural,
      hint:
        typeof m.count === "number"
          ? `${m.count.toLocaleString()} records`
          : undefined,
      keywords: `${m.name} ${m.verbose_name} ${m.verbose_name_plural}`.toLowerCase(),
      kind: "model",
      path: `/${m.name}`,
      model: m,
    }));

    const pageDestinations: JumpDestination[] = [
      {
        key: "page-dashboard",
        label: "Dashboard",
        hint: "Overview",
        keywords: "dashboard overview home",
        kind: "page",
        path: "/",
        pageIcon: "dashboard",
      },
      {
        key: "page-activity",
        label: "Activity",
        hint: "Audit log",
        keywords: "activity audit log history",
        kind: "page",
        path: "/activity",
        pageIcon: "activity",
      },
      {
        key: "page-schema",
        label: "Schema",
        hint: "Model registry",
        keywords: "schema registry metadata models",
        kind: "page",
        path: "/registry",
        pageIcon: "schema",
      },
    ];

    const all = [...modelDestinations, ...pageDestinations];
    if (normalizedQuery === "") {
      return [...modelDestinations.slice(0, 8), ...pageDestinations];
    }
    return all.filter(
      (item) =>
        item.label.toLowerCase().includes(normalizedQuery) ||
        item.keywords.includes(normalizedQuery)
    );
  }, [models, normalizedQuery]);

  const recordItems = React.useMemo(() => {
    if (debouncedQuery === "") return [];
    const items: Array<{ key: string; label: string; sub: string; url: string }> = [];
    for (const group of results) {
      for (const item of group.items) {
        items.push({
          key: `record-${group.model}-${item.id}`,
          label: item.title,
          sub: modelLabelByName.get(group.model) ?? group.model,
          url: item.url,
        });
      }
    }
    return items;
  }, [results, debouncedQuery, modelLabelByName]);

  const handleSelectJump = React.useCallback(
    (dest: JumpDestination) => {
      if (dest.kind === "model" && dest.model) {
        addRecent({
          path: `/${dest.model.name}`,
          label: dest.model.verbose_name_plural,
          subtitle: "Model",
          icon: dest.model.icon,
        });
        navigate({ to: "/$model", params: { model: dest.model.name } });
      } else {
        addRecent({
          path: dest.path,
          label: dest.label,
          subtitle: dest.hint,
        });
        navigate({ to: dest.path } as any);
      }
      closePalette();
    },
    [addRecent, navigate, closePalette]
  );

  const handleSelectRecord = React.useCallback(
    (item: { label: string; sub: string; url: string }) => {
      const to = stripAdminPrefix(item.url) || "/";
      addRecent({
        path: to,
        label: item.label,
        subtitle: item.sub,
      });
      navigate({ to } as any);
      closePalette();
    },
    [addRecent, navigate, closePalette]
  );

  const handleSelectRecent = React.useCallback(
    (item: RecentItem) => {
      addRecent({
        path: item.path,
        label: item.label,
        subtitle: item.subtitle,
        icon: item.icon,
      });
      navigate({ to: item.path } as any);
      closePalette();
    },
    [addRecent, navigate, closePalette]
  );

  const handleLogoutAction = React.useCallback(() => {
    closePalette();
    if (onLogout) {
      onLogout();
      return;
    }
    try {
      localStorage.removeItem("admin_token");
    } catch {
      // ignore
    }
    navigate({ to: "/login" } as any);
  }, [closePalette, onLogout, navigate]);

  const actionItems = React.useMemo<PaletteAction[]>(() => {
    const isDark = resolvedTheme === "dark";
    const isCompact = density === "compact";

    const createActions: PaletteAction[] = models
      .filter((m) => m.permissions?.add)
      .map((m) => ({
        key: `action-new-${m.name}`,
        label: `New ${m.verbose_name}`,
        hint: "Create",
        keywords: `new create add ${m.name} ${m.verbose_name} ${m.verbose_name_plural}`.toLowerCase(),
        icon: <Plus className="h-4 w-4 shrink-0 text-subtle-foreground" aria-hidden />,
        run: () => {
          addRecent({
            path: `/${m.name}/create`,
            label: `New ${m.verbose_name}`,
            subtitle: m.verbose_name_plural,
            icon: m.icon,
          });
          navigate({ to: "/$model/create", params: { model: m.name } });
          closePalette();
        },
      }));

    const commandActions: PaletteAction[] = [
      {
        key: "action-toggle-theme",
        label: isDark ? "Switch to light theme" : "Switch to dark theme",
        hint: "Theme",
        keywords: "toggle theme dark light mode appearance",
        icon: isDark ? (
          <Sun className="h-4 w-4 shrink-0 text-subtle-foreground" aria-hidden />
        ) : (
          <Moon className="h-4 w-4 shrink-0 text-subtle-foreground" aria-hidden />
        ),
        run: () => {
          setTheme(isDark ? "light" : "dark");
          closePalette();
        },
      },
      {
        key: "action-toggle-density",
        label: isCompact
          ? "Switch to comfortable density"
          : "Switch to compact density",
        hint: "Density",
        keywords: "toggle density compact comfortable spacing rows",
        icon: isCompact ? (
          <Rows2 className="h-4 w-4 shrink-0 text-subtle-foreground" aria-hidden />
        ) : (
          <Rows3 className="h-4 w-4 shrink-0 text-subtle-foreground" aria-hidden />
        ),
        run: () => {
          toggleDensity();
          closePalette();
        },
      },
      {
        key: "action-logout",
        label: "Log out",
        hint: "Session",
        keywords: "log out logout sign out exit",
        icon: <LogOut className="h-4 w-4 shrink-0 text-subtle-foreground" aria-hidden />,
        run: handleLogoutAction,
      },
    ];

    const all = [...createActions, ...commandActions];
    if (normalizedQuery === "") {
      return [...createActions.slice(0, 5), ...commandActions];
    }
    return all.filter(
      (action) =>
        action.label.toLowerCase().includes(normalizedQuery) ||
        action.keywords.includes(normalizedQuery)
    );
  }, [
    models,
    resolvedTheme,
    density,
    normalizedQuery,
    addRecent,
    navigate,
    closePalette,
    setTheme,
    toggleDensity,
    handleLogoutAction,
  ]);

  const showRecents = normalizedQuery === "" && recents.length > 0;
  const hasAnyResults =
    showRecents ||
    jumpDestinations.length > 0 ||
    recordItems.length > 0 ||
    actionItems.length > 0;

  const handleInputKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.key === "Escape") {
      e.preventDefault();
      closePalette();
    }
  };

  const renderPageIcon = (pageIcon?: JumpDestination["pageIcon"]) => {
    switch (pageIcon) {
      case "dashboard":
        return (
          <LayoutDashboard
            className="h-4 w-4 shrink-0 text-subtle-foreground"
            aria-hidden
          />
        );
      case "activity":
        return (
          <Activity
            className="h-4 w-4 shrink-0 text-subtle-foreground"
            aria-hidden
          />
        );
      case "schema":
        return (
          <Network
            className="h-4 w-4 shrink-0 text-subtle-foreground"
            aria-hidden
          />
        );
      default:
        return null;
    }
  };

  return (
    <div className={cn("relative", className)}>
      <button
        type="button"
        data-testid="global-search-trigger"
        className={cn(
          "flex items-center gap-2 rounded border border-border bg-surface-2 text-body text-subtle-foreground transition-colors duration-fast hover:border-border-strong hover:text-muted-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
          compact
            ? "h-8 w-8 justify-center p-0"
            : "h-8 w-8 justify-center p-0 sm:w-56 md:w-64 sm:justify-start sm:px-2.5"
        )}
        onClick={openPalette}
        aria-label="Open search"
        title={`Search or jump to (${isMac ? "⌘K" : "Ctrl+K"})`}
      >
        <Search className="h-3.5 w-3.5 shrink-0" aria-hidden />
        {!compact && (
          <>
            <span className="hidden sm:block flex-1 truncate text-left">
              {triggerLabel}
            </span>
            <kbd
              aria-hidden="true"
              className="hidden sm:inline-flex shrink-0 whitespace-nowrap items-center rounded-sm border border-border bg-surface-sunken px-1.5 py-0.5 font-mono text-micro text-muted-foreground"
            >
              {shortcutLabel}
            </kbd>
          </>
        )}
      </button>

      {open && (
        <div
          className="fixed inset-0 z-[100] bg-foreground/35 backdrop-blur-xs"
          onMouseDown={(e) => {
            if (e.target === e.currentTarget) closePalette();
          }}
        >
          <div className="flex items-start justify-center px-4 pt-[12vh]">
            <div
              role="dialog"
              aria-modal="true"
              aria-label="Global search"
              className="w-full max-w-[640px] overflow-hidden rounded-lg border border-border bg-surface-3 shadow-dialog"
            >
              <Command
                shouldFilter={false}
                className="[&_[cmdk-group-heading]]:px-2.5 [&_[cmdk-group-heading]]:pb-1 [&_[cmdk-group-heading]]:pt-2.5 [&_[cmdk-group-heading]]:text-micro [&_[cmdk-group-heading]]:font-semibold [&_[cmdk-group-heading]]:uppercase [&_[cmdk-group-heading]]:tracking-[0.08em] [&_[cmdk-group-heading]]:text-subtle-foreground"
              >
                <div className="flex items-center gap-2.5 border-b border-border px-4">
                  <Search
                    className="h-4 w-4 shrink-0 text-subtle-foreground"
                    aria-hidden
                  />
                  <Command.Input
                    ref={inputRef}
                    data-testid="global-search-input"
                    aria-label="Search models, records, and commands"
                    value={query}
                    onValueChange={onQueryChange}
                    onKeyDown={handleInputKeyDown}
                    placeholder="Search models, records and commands"
                    autoComplete="off"
                    className="h-[52px] w-full bg-transparent text-ui text-foreground outline-none placeholder:text-subtle-foreground"
                  />
                  {isLoading ? (
                    <Loader2
                      className="h-4 w-4 shrink-0 animate-spin text-subtle-foreground"
                      aria-label="Searching"
                    />
                  ) : (
                    <kbd
                      aria-hidden="true"
                      className="shrink-0 rounded-sm border border-border bg-surface-sunken px-1.5 py-0.5 font-mono text-micro text-muted-foreground"
                    >
                      esc
                    </kbd>
                  )}
                </div>

                <Command.List
                  id="global-search-results"
                  className="max-h-[min(420px,55vh)] overflow-y-auto p-1.5"
                >
                  {!isLoading && !hasAnyResults && (
                    <Command.Empty className="px-4 py-7 text-center text-meta text-subtle-foreground">
                      {trimmedQuery === ""
                        ? "No models registered."
                        : `Nothing matches “${trimmedQuery}”.`}
                    </Command.Empty>
                  )}
                  {isLoading && !hasAnyResults && (
                    <Command.Empty className="px-4 py-7 text-center text-meta text-subtle-foreground">
                      {""}
                    </Command.Empty>
                  )}

                  {showRecents && (
                    <Command.Group heading="Recent">
                      {recents.map((item) => (
                        <Command.Item
                          key={`recent-${item.path}`}
                          value={`recent-${item.path}`}
                          onSelect={() => handleSelectRecent(item)}
                          className="flex h-[38px] w-full cursor-pointer items-center gap-2.5 rounded px-2.5 text-left text-body text-muted-foreground transition-colors duration-fast data-[selected=true]:bg-surface-sunken data-[selected=true]:text-foreground aria-selected:bg-surface-sunken aria-selected:text-foreground"
                        >
                          <Clock
                            className="h-4 w-4 shrink-0 text-subtle-foreground"
                            aria-hidden
                          />
                          <span className="flex-1 truncate font-medium">
                            {item.label}
                          </span>
                          {item.subtitle && (
                            <span className="shrink-0 text-meta text-subtle-foreground">
                              {item.subtitle}
                            </span>
                          )}
                        </Command.Item>
                      ))}
                    </Command.Group>
                  )}

                  {jumpDestinations.length > 0 && (
                    <Command.Group heading="Jump to">
                      {jumpDestinations.map((dest) => (
                        <Command.Item
                          key={dest.key}
                          value={dest.key}
                          onSelect={() => handleSelectJump(dest)}
                          className="flex h-[38px] w-full cursor-pointer items-center gap-2.5 rounded px-2.5 text-left text-body text-muted-foreground transition-colors duration-fast data-[selected=true]:bg-surface-sunken data-[selected=true]:text-foreground aria-selected:bg-surface-sunken aria-selected:text-foreground"
                        >
                          {dest.kind === "model" && dest.model ? (
                            <ModelIcon
                              name={dest.model.icon}
                              className="h-4 w-4 shrink-0 text-subtle-foreground"
                            />
                          ) : (
                            renderPageIcon(dest.pageIcon)
                          )}
                          <span className="flex-1 truncate font-medium">
                            {dest.label}
                          </span>
                          {dest.hint && (
                            <span className="shrink-0 font-mono text-meta tabular-nums text-subtle-foreground">
                              {dest.hint}
                            </span>
                          )}
                        </Command.Item>
                      ))}
                    </Command.Group>
                  )}

                  {recordItems.length > 0 && (
                    <Command.Group heading="Records">
                      {recordItems.map((item) => (
                        <Command.Item
                          key={item.key}
                          value={item.key}
                          onSelect={() => handleSelectRecord(item)}
                          className="flex h-[38px] w-full cursor-pointer items-center gap-2.5 rounded px-2.5 text-left text-body text-muted-foreground transition-colors duration-fast data-[selected=true]:bg-surface-sunken data-[selected=true]:text-foreground aria-selected:bg-surface-sunken aria-selected:text-foreground"
                        >
                          <FileText
                            className="h-4 w-4 shrink-0 text-subtle-foreground"
                            aria-hidden
                          />
                          <span className="flex-1 truncate font-mono font-medium">
                            {item.label}
                          </span>
                          <span className="shrink-0 font-mono text-meta tabular-nums text-subtle-foreground">
                            {item.sub}
                          </span>
                        </Command.Item>
                      ))}
                    </Command.Group>
                  )}

                  {actionItems.length > 0 && (
                    <Command.Group heading="Actions">
                      {actionItems.map((action) => (
                        <Command.Item
                          key={action.key}
                          value={action.key}
                          onSelect={action.run}
                          className="flex h-[38px] w-full cursor-pointer items-center gap-2.5 rounded px-2.5 text-left text-body text-muted-foreground transition-colors duration-fast data-[selected=true]:bg-surface-sunken data-[selected=true]:text-foreground aria-selected:bg-surface-sunken aria-selected:text-foreground"
                        >
                          {action.icon}
                          <span className="flex-1 truncate font-medium">
                            {action.label}
                          </span>
                          {action.hint && (
                            <span className="shrink-0 text-meta text-subtle-foreground">
                              {action.hint}
                            </span>
                          )}
                        </Command.Item>
                      ))}
                    </Command.Group>
                  )}
                </Command.List>

                <div className="flex flex-wrap items-center gap-3.5 border-t border-border px-4 py-2 text-meta text-subtle-foreground">
                  <span className="flex items-center gap-1">
                    <kbd
                      aria-hidden="true"
                      className="rounded-sm border border-border bg-surface-sunken px-1 py-0.5 font-mono text-micro text-muted-foreground"
                    >
                      ↑
                    </kbd>
                    <kbd
                      aria-hidden="true"
                      className="rounded-sm border border-border bg-surface-sunken px-1 py-0.5 font-mono text-micro text-muted-foreground"
                    >
                      ↓
                    </kbd>
                    <span>move</span>
                  </span>
                  <span className="flex items-center gap-1">
                    <kbd
                      aria-hidden="true"
                      className="rounded-sm border border-border bg-surface-sunken px-1 py-0.5 font-mono text-micro text-muted-foreground"
                    >
                      ↵
                    </kbd>
                    <span>open</span>
                  </span>
                  <span className="flex items-center gap-1">
                    <kbd
                      aria-hidden="true"
                      className="rounded-sm border border-border bg-surface-sunken px-1 py-0.5 font-mono text-micro text-muted-foreground"
                    >
                      esc
                    </kbd>
                    <span>close</span>
                  </span>
                </div>
              </Command>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
