import { create } from "zustand";
import { persist } from "zustand/middleware";

export const RECENTS_STORAGE_KEY = "forge.admin.recents";
export const MAX_RECENTS = 5;

export interface RecentItem {
  path: string;
  label: string;
  subtitle?: string;
  icon?: string;
  visitedAt: number;
}

export interface RecentsState {
  recents: RecentItem[];
  addRecent: (
    item: Omit<RecentItem, "visitedAt"> & { visitedAt?: number }
  ) => void;
  clearRecents: () => void;
}

export const useRecentsStore = create<RecentsState>()(
  persist(
    (set) => ({
      recents: [],
      addRecent: (item) =>
        set((state) => {
          const next: RecentItem = {
            ...item,
            visitedAt: item.visitedAt ?? Date.now(),
          };
          const deduped = state.recents.filter(
            (existing) => existing.path !== item.path
          );
          return {
            recents: [next, ...deduped].slice(0, MAX_RECENTS),
          };
        }),
      clearRecents: () => set({ recents: [] }),
    }),
    {
      name: RECENTS_STORAGE_KEY,
    }
  )
);
