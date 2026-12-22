"use client";

import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type RefObject,
} from "react";
import type { DisplaySelection } from "@/features/display/model/display-types";

const idleMilliseconds = 5 * 60_000;
const drawingRetryMilliseconds = 30_000;
const focusableControls =
  "button:not(:disabled), input:not(:disabled), select:not(:disabled), textarea:not(:disabled), [tabindex='0']";

type DialogRef = RefObject<HTMLElement | null>;
type SaveScratchpad = () => Promise<void>;

/** Tracks which dialog is open, and closes it on Escape or after a quiet spell. */
export function useDisplayDialog() {
  const [selection, select] = useState<DisplaySelection>(null);
  const dialogRef = useRef<HTMLElement>(null);
  const saveScratchpadRef = useRef<SaveScratchpad | null>(null);
  const closeInFlightRef = useRef(false);

  const registerScratchpadSave = useCallback((save: SaveScratchpad | null) => {
    saveScratchpadRef.current = save;
  }, []);
  const close = useCallback(async () => {
    if (closeInFlightRef.current || isDrawing(dialogRef)) return;
    closeInFlightRef.current = true;
    try {
      if (selection?.kind === "app" && selection.app === "Notes")
        await saveScratchpadRef.current?.();
    } finally {
      closeInFlightRef.current = false;
      select(null);
    }
  }, [selection]);

  useEffect(() => {
    if (!selection) return;
    return superviseDialog(dialogRef, () => void close());
  }, [selection, close]);

  return { selection, select, close, dialogRef, registerScratchpadSave };
}

function isDrawing(dialogRef: DialogRef) {
  return Boolean(
    dialogRef.current?.querySelector("canvas[data-drawing='true']"),
  );
}

/** Moves focus into an open dialog. The returned function gives it back. */
function superviseDialog(dialogRef: DialogRef, close: () => void) {
  const previousFocus =
    document.activeElement instanceof HTMLElement
      ? document.activeElement
      : null;
  const dialog = dialogRef.current;
  dialog?.focus();

  let timer = window.setTimeout(closeForIdle, idleMilliseconds);
  function resetIdle() {
    window.clearTimeout(timer);
    timer = window.setTimeout(closeForIdle, idleMilliseconds);
  }
  function closeForIdle() {
    if (isDrawing(dialogRef))
      timer = window.setTimeout(closeForIdle, drawingRetryMilliseconds);
    else close();
  }
  function handleKey(event: KeyboardEvent) {
    resetIdle();
    if (event.key === "Escape") {
      event.preventDefault();
      close();
    } else if (event.key === "Tab" && dialogRef.current)
      keepFocusInside(dialogRef.current, event);
  }

  dialog?.addEventListener("pointerdown", resetIdle);
  dialog?.addEventListener("input", resetIdle);
  window.addEventListener("keydown", handleKey);
  return () => {
    window.clearTimeout(timer);
    dialog?.removeEventListener("pointerdown", resetIdle);
    dialog?.removeEventListener("input", resetIdle);
    window.removeEventListener("keydown", handleKey);
    previousFocus?.focus();
  };
}

function keepFocusInside(dialog: HTMLElement, event: KeyboardEvent) {
  const controls = Array.from(
    dialog.querySelectorAll<HTMLElement>(focusableControls),
  );
  const edge = event.shiftKey ? controls.at(0) : controls.at(-1);
  if (!edge || document.activeElement !== edge) return;
  event.preventDefault();
  const oppositeEdge = event.shiftKey ? controls.at(-1) : controls.at(0);
  oppositeEdge?.focus();
}
