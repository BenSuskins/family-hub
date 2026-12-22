"use client";

import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type PointerEvent,
} from "react";
import {
  loadDrawing,
  saveDrawing,
} from "@/features/display/api/scratchpad-api";
import {
  drawLine,
  pointAt,
  redraw,
  type Stroke,
} from "@/features/display/model/scratchpad-canvas";

/** Holds the family drawing, and its journey to and from the server. */
export function useScratchpad(token: string) {
  const { canvas, strokes, strokeCount, replaceStrokes } = useStrokes();
  const [message, setMessage] = useState("Loading the family drawing…");
  const [saving, setSaving] = useState(false);
  const dirty = useRef(false);

  useEffect(() => {
    let active = true;
    void loadDrawing(token).then((drawing) => {
      if (!active) return;
      replaceStrokes(drawing.strokes);
      dirty.current = drawing.hasUnsavedChanges;
      setMessage(drawing.message);
    });
    return () => {
      active = false;
    };
  }, [token, replaceStrokes]);

  const save = useCallback(async () => {
    if (!dirty.current) return;
    setSaving(true);
    setMessage("Saving the family drawing…");
    const saved = await saveDrawing(strokes.current, token);
    if (saved) dirty.current = false;
    setMessage(
      saved
        ? "Saved for everyone at home"
        : "We couldn’t save that. Your drawing is still here. Please try again.",
    );
    setSaving(false);
  }, [token, strokes]);

  function change(next: Stroke[]) {
    dirty.current = true;
    replaceStrokes(next);
  }
  const pen = usePen(strokes, change);

  return {
    canvas,
    strokeCount,
    message,
    saving,
    save,
    pen,
    undo: () => change(strokes.current.slice(0, -1)),
    clear: () => change([]),
  };
}

/** Strokes live in a ref, so drawing never waits for React to render. */
function useStrokes() {
  const canvas = useRef<HTMLCanvasElement>(null);
  const strokes = useRef<Stroke[]>([]);
  const [strokeCount, setStrokeCount] = useState(0);
  const [revision, setRevision] = useState(0);

  const replaceStrokes = useCallback((next: Stroke[]) => {
    strokes.current = next;
    setStrokeCount(next.length);
    setRevision((current) => current + 1);
  }, []);

  useEffect(() => {
    if (canvas.current) redraw(canvas.current, strokes.current);
  }, [revision]);

  return { canvas, strokes, strokeCount, replaceStrokes };
}

function usePen(
  strokes: { readonly current: Stroke[] },
  change: (strokes: Stroke[]) => void,
) {
  const [isDrawing, setIsDrawing] = useState(false);
  const isDown = useRef(false);

  function start(event: PointerEvent<HTMLCanvasElement>, color: string) {
    isDown.current = true;
    setIsDrawing(true);
    event.currentTarget.setPointerCapture(event.pointerId);
    change([...strokes.current, { color, points: [pointAt(event)] }]);
  }
  function move(event: PointerEvent<HTMLCanvasElement>) {
    if (!isDown.current) return;
    const stroke = strokes.current.at(-1);
    const previous = stroke?.points.at(-1);
    if (!stroke || !previous) return;
    const next = pointAt(event);
    stroke.points.push(next);
    drawLine(event.currentTarget, stroke.color, [previous, next]);
  }
  function lift() {
    isDown.current = false;
    setIsDrawing(false);
  }

  return { isDrawing, start, move, lift };
}
