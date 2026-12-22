import type { PointerEvent } from "react";

/** A position on the page, from 0 to 1 in each direction. */
export type Point = { x: number; y: number };
export type Stroke = { color: string; points: Point[] };

export function pointAt(event: PointerEvent<HTMLCanvasElement>): Point {
  const bounds = event.currentTarget.getBoundingClientRect();
  const clamp = (value: number) => Math.max(0, Math.min(1, value));
  return {
    x: clamp((event.clientX - bounds.left) / bounds.width),
    y: clamp((event.clientY - bounds.top) / bounds.height),
  };
}

/** Sizes the canvas for the screen, then draws every stroke from scratch. */
export function redraw(canvas: HTMLCanvasElement, strokes: Stroke[]) {
  const bounds = canvas.getBoundingClientRect();
  const ratio = window.devicePixelRatio || 1;
  canvas.width = Math.round(bounds.width * ratio);
  canvas.height = Math.round(bounds.height * ratio);
  canvas.getContext("2d")?.scale(ratio, ratio);
  for (const stroke of strokes) drawLine(canvas, stroke.color, stroke.points);
}

export function drawLine(
  canvas: HTMLCanvasElement,
  color: string,
  points: Point[],
) {
  const context = canvas.getContext("2d");
  if (!context || !points.length) return;
  const { width, height } = canvas.getBoundingClientRect();
  const [first, ...rest] = points;
  context.strokeStyle = color;
  context.lineWidth = 4;
  context.lineCap = "round";
  context.lineJoin = "round";
  context.beginPath();
  context.moveTo(first.x * width, first.y * height);
  for (const point of rest) context.lineTo(point.x * width, point.y * height);
  context.stroke();
}
