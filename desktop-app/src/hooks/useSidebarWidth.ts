import { useCallback, useState } from "react";

export const SIDEBAR_MIN_WIDTH = 180;
export const SIDEBAR_MAX_WIDTH = 480;

export function clampSidebarWidth(width: number): number {
  return Math.round(Math.min(SIDEBAR_MAX_WIDTH, Math.max(SIDEBAR_MIN_WIDTH, width)));
}

/** Custom sidebar width in pixels for this session; `null` keeps the default font-scaled width. */
export function useSidebarWidth() {
  const [width, setWidthState] = useState<number | null>(null);

  const setWidth = useCallback((next: number) => setWidthState(clampSidebarWidth(next)), []);
  const resetWidth = useCallback(() => setWidthState(null), []);

  return { width, setWidth, resetWidth };
}
