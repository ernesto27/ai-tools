import { useTranslation } from "react-i18next";
import type { KeyboardEvent, PointerEvent } from "react";
import { SIDEBAR_MAX_WIDTH, SIDEBAR_MIN_WIDTH } from "../hooks/useSidebarWidth";

const KEYBOARD_STEP = 16;

type Props = {
  sidebarId: string;
  width: number | null;
  onResize: (width: number) => void;
  onReset: () => void;
};

function currentWidth(sidebarId: string, width: number | null): number {
  return width ?? document.getElementById(sidebarId)?.getBoundingClientRect().width ?? SIDEBAR_MIN_WIDTH;
}

export function SidebarResizeHandle({ sidebarId, width, onResize, onReset }: Props) {
  const { t } = useTranslation();

  const startDrag = (event: PointerEvent<HTMLDivElement>) => {
    if (event.button !== 0) return;
    event.preventDefault();
    const handle = event.currentTarget;
    const startX = event.clientX;
    const startWidth = currentWidth(sidebarId, width);
    handle.setPointerCapture(event.pointerId);
    document.body.classList.add("sidebar-resizing");

    const move = (moveEvent: globalThis.PointerEvent) => onResize(startWidth + moveEvent.clientX - startX);
    const stop = () => {
      document.body.classList.remove("sidebar-resizing");
      handle.removeEventListener("pointermove", move);
      handle.removeEventListener("pointerup", stop);
      handle.removeEventListener("pointercancel", stop);
    };
    handle.addEventListener("pointermove", move);
    handle.addEventListener("pointerup", stop);
    handle.addEventListener("pointercancel", stop);
  };

  const onKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    const base = currentWidth(sidebarId, width);
    if (event.key === "ArrowLeft") onResize(base - KEYBOARD_STEP);
    else if (event.key === "ArrowRight") onResize(base + KEYBOARD_STEP);
    else if (event.key === "Home") onResize(SIDEBAR_MIN_WIDTH);
    else if (event.key === "End") onResize(SIDEBAR_MAX_WIDTH);
    else if (event.key === "Enter") onReset();
    else return;
    event.preventDefault();
  };

  return (
    <div
      role="separator"
      tabIndex={0}
      aria-orientation="vertical"
      aria-controls={sidebarId}
      aria-label={t("resizeSidebar")}
      aria-valuemin={SIDEBAR_MIN_WIDTH}
      aria-valuemax={SIDEBAR_MAX_WIDTH}
      aria-valuenow={width === null ? undefined : width}
      title={t("resizeSidebarHint")}
      data-testid="sidebar-resize-handle"
      className="sidebar-resize-handle"
      onPointerDown={startDrag}
      onDoubleClick={onReset}
      onKeyDown={onKeyDown}
    />
  );
}
