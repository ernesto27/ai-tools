import { useEffect, useState } from "react";

const DEFAULT_FONT_SCALE = 1.25;
const MIN_FONT_SCALE = 0.85;
const MAX_FONT_SCALE = 2;
const FONT_SCALE_STEP = 0.1;

function clampFontScale(value: number): number {
  const clamped = Math.min(MAX_FONT_SCALE, Math.max(MIN_FONT_SCALE, value));
  return Math.round(clamped * 100) / 100;
}

export function useFontScale() {
  const [scale, setScale] = useState(DEFAULT_FONT_SCALE);

  useEffect(() => {
    document.documentElement.style.setProperty("--font-scale", String(scale));
  }, [scale]);

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (!(event.ctrlKey || event.metaKey) || event.altKey) return;
      let next: ((current: number) => number) | null = null;
      if (event.key === "+" || event.key === "=" || event.code === "NumpadAdd") {
        next = (current) => clampFontScale(current + FONT_SCALE_STEP);
      } else if (event.key === "-" || event.key === "_" || event.code === "NumpadSubtract") {
        next = (current) => clampFontScale(current - FONT_SCALE_STEP);
      } else if (event.key === "0" || event.code === "Numpad0") {
        next = () => DEFAULT_FONT_SCALE;
      }
      if (!next) return;
      event.preventDefault();
      setScale(next);
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, []);

  return scale;
}
