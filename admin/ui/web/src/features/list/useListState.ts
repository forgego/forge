import { useState, useEffect, useCallback, useRef } from "react";
import type { SavedView } from "../../api/types";
import { useDebouncedValue } from "../../hooks/useDebouncedValue";
import { isSafeKey } from "../../lib/safeRecord";

export type ListDensity = "comfortable" | "compact";

const RESERVED_PARAMS = new Set([
  "open",
  "search",
  "page",
  "page_size",
  "ordering",
  "view",
]);

const DENSITY_STORAGE_KEY = "forge.admin.density";

interface ParsedUrlState {
  openId: string | null;
  searchInput: string;
  page: number;
  pageSize: number | null;
  sortField: string | null;
  sortDir: "asc" | "desc" | null;
  selectedSavedView: string;
  activeFilters: Record<string, any>;
}

function parseUrlState(): ParsedUrlState {
  if (typeof window === "undefined") {
    return {
      openId: null,
      searchInput: "",
      page: 1,
      pageSize: null,
      sortField: null,
      sortDir: null,
      selectedSavedView: "",
      activeFilters: {},
    };
  }
  const sp = new URLSearchParams(window.location.search);
  const ordering = sp.get("ordering") || "";
  const sortDir: "asc" | "desc" | null = ordering
    ? ordering.startsWith("-")
      ? "desc"
      : "asc"
    : null;
  const sortField = ordering ? ordering.replace(/^-/, "") : null;
  const rawPage = Number(sp.get("page"));
  const rawPageSize = sp.get("page_size");
  const parsedPageSize = rawPageSize ? Number(rawPageSize) : null;

  const activeFilters: Record<string, any> = Object.fromEntries(
    Array.from(sp.entries()).filter(
      ([key, value]) =>
        !RESERVED_PARAMS.has(key) && isSafeKey(key) && value !== ""
    )
  );

  return {
    openId: sp.get("open") || null,
    searchInput: sp.get("search") || "",
    page: Number.isFinite(rawPage) && rawPage > 0 ? Math.floor(rawPage) : 1,
    pageSize:
      parsedPageSize && Number.isFinite(parsedPageSize) && parsedPageSize > 0
        ? parsedPageSize
        : null,
    sortField,
    sortDir,
    selectedSavedView: sp.get("view") || "",
    activeFilters,
  };
}

function readInitialDensity(): ListDensity {
  if (typeof window === "undefined") return "comfortable";
  try {
    return window.localStorage.getItem(DENSITY_STORAGE_KEY) === "compact"
      ? "compact"
      : "comfortable";
  } catch {
    return "comfortable";
  }
}

/**
 * Manages list query state (search, filters, sort, pagination, saved view,
 * selection, row focus, density, and inspector `?open=<id>`) with URL sync.
 */
export function useListState(modelName: string) {
  const [initial] = useState<ParsedUrlState>(parseUrlState);

  const [searchInput, setSearchInput] = useState(initial.searchInput);
  const debouncedSearch = useDebouncedValue(searchInput, 350);
  const [page, setPage] = useState(initial.page);
  const [pageSize, setPageSize] = useState<number | null>(initial.pageSize);
  const [selectedIds, setSelectedIds] = useState<(string | number)[]>([]);
  const [activeFilters, setActiveFilters] = useState<Record<string, any>>(
    initial.activeFilters
  );
  const [sortField, setSortField] = useState<string | null>(initial.sortField);
  const [sortDir, setSortDir] = useState<"asc" | "desc" | null>(
    initial.sortDir
  );
  const [selectedSavedView, setSelectedSavedView] = useState<string>(
    initial.selectedSavedView
  );
  const [isFilterOpen, setIsFilterOpen] = useState(false);
  const [openId, setOpenId] = useState<string | null>(initial.openId);
  const [focusedIndex, setFocusedIndex] = useState<number>(-1);
  const [density, setDensity] = useState<ListDensity>(readInitialDensity);

  const prevModelRef = useRef(modelName);
  useEffect(() => {
    if (prevModelRef.current === modelName) return;
    prevModelRef.current = modelName;
    const next = parseUrlState();
    setSearchInput(next.searchInput);
    setPage(next.page);
    setPageSize(next.pageSize);
    setSelectedIds([]);
    setActiveFilters(next.activeFilters);
    setSortField(next.sortField);
    setSortDir(next.sortDir);
    setSelectedSavedView(next.selectedSavedView);
    setIsFilterOpen(false);
    setOpenId(next.openId);
    setFocusedIndex(-1);
  }, [modelName]);

  const ordering =
    sortField && sortDir
      ? sortDir === "desc"
        ? `-${sortField}`
        : sortField
      : undefined;

  // Sync state to URL search params without clobbering router state.
  useEffect(() => {
    if (typeof window === "undefined") return;
    const sp = new URLSearchParams();
    if (openId) sp.set("open", openId);
    if (debouncedSearch) sp.set("search", debouncedSearch);
    if (page > 1) sp.set("page", String(page));
    if (pageSize !== null) sp.set("page_size", String(pageSize));
    if (ordering) sp.set("ordering", ordering);
    if (selectedSavedView) sp.set("view", selectedSavedView);
    Object.entries(activeFilters).forEach(([key, value]) => {
      if (value !== "" && value !== null && value !== undefined) {
        sp.set(key, String(value));
      }
    });
    const nextQuery = sp.toString();
    const currentUrl = `${window.location.pathname}${window.location.search}${window.location.hash}`;
    const nextUrl = `${window.location.pathname}${nextQuery ? `?${nextQuery}` : ""}${window.location.hash}`;
    if (nextUrl !== currentUrl) {
      window.history.replaceState(window.history.state, "", nextUrl);
    }
  }, [
    openId,
    debouncedSearch,
    page,
    pageSize,
    ordering,
    selectedSavedView,
    activeFilters,
  ]);

  useEffect(() => {
    if (typeof window === "undefined") return;
    try {
      window.localStorage.setItem(DENSITY_STORAGE_KEY, density);
    } catch {
      // Ignore storage quota / privacy mode errors.
    }
  }, [density]);

  const resetPage = useCallback(() => {
    setPage(1);
    setFocusedIndex(-1);
  }, []);

  const handleSearchChange = useCallback(
    (value: string) => {
      setSearchInput(value);
      resetPage();
    },
    [resetPage]
  );

  const removeFilter = useCallback(
    (key: string) => {
      setActiveFilters((prev) => {
        const next = { ...prev };
        delete next[key];
        return next;
      });
      resetPage();
    },
    [resetPage]
  );

  const clearSearchAndFilters = useCallback(() => {
    setSearchInput("");
    setActiveFilters({});
    setSortField(null);
    setSortDir(null);
    setSelectedSavedView("");
    resetPage();
  }, [resetPage]);

  const handleToggleSort = useCallback(
    (fieldName: string) => {
      if (sortField !== fieldName) {
        setSortField(fieldName);
        setSortDir("asc");
      } else if (sortDir === "asc") {
        setSortDir("desc");
      } else {
        setSortField(null);
        setSortDir(null);
      }
      resetPage();
    },
    [sortField, sortDir, resetPage]
  );

  const handleSelectAll = useCallback(
    (checked: boolean, pageIds: (string | number)[]) => {
      if (checked) {
        setSelectedIds((prev) => [
          ...prev,
          ...pageIds.filter((id) => !prev.includes(id)),
        ]);
      } else {
        setSelectedIds((prev) => prev.filter((id) => !pageIds.includes(id)));
      }
    },
    []
  );

  const toggleSelect = useCallback((id: string | number) => {
    setSelectedIds((prev) =>
      prev.includes(id) ? prev.filter((i) => i !== id) : [...prev, id]
    );
  }, []);

  const applySavedView = useCallback(
    (viewId: string, savedViews: SavedView[]) => {
      setSelectedSavedView(viewId);
      const view = savedViews.find((item) => item.id === viewId);
      if (!view) {
        setActiveFilters({});
        setSortField(null);
        setSortDir(null);
        resetPage();
        return;
      }
      setActiveFilters(view.filters || {});
      const firstOrdering = view.ordering?.[0];
      if (firstOrdering) {
        setSortDir(firstOrdering.startsWith("-") ? "desc" : "asc");
        setSortField(firstOrdering.replace(/^-/, ""));
      } else {
        setSortField(null);
        setSortDir(null);
      }
      resetPage();
    },
    [resetPage]
  );

  const openInspector = useCallback(
    (id: string | number, rowIndex?: number) => {
      setOpenId(String(id));
      if (typeof rowIndex === "number" && rowIndex >= 0) {
        setFocusedIndex(rowIndex);
      }
    },
    []
  );

  const closeInspector = useCallback(() => {
    setOpenId(null);
  }, []);

  return {
    searchInput,
    debouncedSearch,
    handleSearchChange,
    page,
    setPage,
    pageSize,
    setPageSize,
    resetPage,
    selectedIds,
    setSelectedIds,
    handleSelectAll,
    toggleSelect,
    activeFilters,
    setActiveFilters,
    removeFilter,
    clearSearchAndFilters,
    sortField,
    sortDir,
    ordering,
    handleToggleSort,
    selectedSavedView,
    setSelectedSavedView,
    applySavedView,
    isFilterOpen,
    setIsFilterOpen,
    openId,
    setOpenId,
    openInspector,
    closeInspector,
    focusedIndex,
    setFocusedIndex,
    density,
    setDensity,
  };
}
