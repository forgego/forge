import { create } from "zustand";
import { persist } from "zustand/middleware";

export const PINS_STORAGE_KEY = "gosaz.admin.pins";

export interface PinsState {
  pins: string[];
  togglePin: (model: string) => void;
  isPinned: (model: string) => boolean;
}

export const usePinsStore = create<PinsState>()(
  persist(
    (set, get) => ({
      pins: [],
      togglePin: (model: string) =>
        set((state) => ({
          pins: state.pins.includes(model)
            ? state.pins.filter((name) => name !== model)
            : [...state.pins, model],
        })),
      isPinned: (model: string) => get().pins.includes(model),
    }),
    {
      name: PINS_STORAGE_KEY,
    }
  )
);
