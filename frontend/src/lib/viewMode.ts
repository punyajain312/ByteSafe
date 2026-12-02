import { useCallback, useSyncExternalStore } from "react";

export type ViewMode = "list" | "grid";

const KEY = "bytesafe:view";
const listeners = new Set<() => void>();

function read(): ViewMode {
  try {
    return localStorage.getItem(KEY) === "grid" ? "grid" : "list";
  } catch {
    return "list"; // storage blocked (private mode): fall back to the default
  }
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  window.addEventListener("storage", listener); // changes made in another tab
  return () => {
    listeners.delete(listener);
    window.removeEventListener("storage", listener);
  };
}

/**
 * How file lists are laid out: rows (the default) or a grid of tiles. The
 * choice is remembered on this device and shared by every page that lists
 * files, so switching it on one page switches it everywhere.
 */
export function useViewMode(): [ViewMode, (mode: ViewMode) => void] {
  const mode = useSyncExternalStore(subscribe, read, () => "list" as ViewMode);
  const set = useCallback((next: ViewMode) => {
    try {
      localStorage.setItem(KEY, next);
    } catch {
      // not remembered, but still applied for this visit via the listeners
    }
    listeners.forEach((l) => l());
  }, []);
  return [mode, set];
}
