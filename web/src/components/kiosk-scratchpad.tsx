"use client";

import { useEffect, useState, type CSSProperties } from "react";
import { Typography } from "@/components/typography";
import { useScratchpad } from "@/features/display/hooks/use-scratchpad";

const colors = [
  { value: "#3c654c", name: "Sage" },
  { value: "#8b503c", name: "Clay" },
  { value: "#617b98", name: "Blue" },
  { value: "#5c594d", name: "Charcoal" },
  { value: "#d2a82e", name: "Sunshine" },
];

export function KioskScratchpad({
  token,
  onSaveReady,
}: {
  token: string;
  onSaveReady: (save: (() => Promise<void>) | null) => void;
}) {
  const [color, setColor] = useState(colors[0].value);
  const { canvas, strokeCount, message, saving, save, pen, undo, clear } =
    useScratchpad(token);

  useEffect(() => {
    onSaveReady(save);
    return () => onSaveReady(null);
  }, [onSaveReady, save]);

  return (
    <section className="kiosk-drawing">
      <Typography as="p" variant="dialogLabel" className="dialog-label">
        A shared place for the little things.
      </Typography>
      <div className="kiosk-drawing-tools">
        <Typography as="span" variant="caption">
          Pick a pen colour
        </Typography>
        <div role="group" aria-label="Pen colour">
          {colors.map((ink) => (
            <button
              key={ink.name}
              aria-label={`${ink.name} pen`}
              aria-pressed={color === ink.value}
              className={
                color === ink.value ? "kiosk-color selected" : "kiosk-color"
              }
              onClick={() => setColor(ink.value)}
            >
              <span
                className="kiosk-color-swatch"
                style={{ "--ink-color": ink.value } as CSSProperties}
              />
            </button>
          ))}
        </div>
        <button
          className="kiosk-tool"
          disabled={!strokeCount || saving}
          onClick={undo}
        >
          <Typography as="span" variant="caption">
            Undo line
          </Typography>
        </button>
        <button
          className="kiosk-tool"
          disabled={!strokeCount || saving}
          onClick={clear}
        >
          <Typography as="span" variant="caption">
            Clear page
          </Typography>
        </button>
      </div>
      <canvas
        ref={canvas}
        data-drawing={pen.isDrawing}
        aria-label="Draw on the family scratchpad"
        onPointerDown={(event) => pen.start(event, color)}
        onPointerMove={pen.move}
        onPointerUp={pen.lift}
        onPointerCancel={pen.lift}
      />
      <Typography as="p" variant="dialogLabel" className="dialog-label">
        Draw with a finger or stylus. Your drawing is shared with everyone at
        home.
      </Typography>
      <Typography
        as="p"
        variant="body"
        role={message.startsWith("We couldn’t save") ? "alert" : "status"}
      >
        {saving ? "Saving changes as you leave…" : message}
      </Typography>
    </section>
  );
}
