import { apiBase, sendDisplayChange } from "@/features/display/api/display-api";
import type { Stroke } from "@/features/display/model/scratchpad-canvas";

const scratchpadPath = "/api/display/scratchpad";
const draftKey = "family-hub-display-scratchpad-draft";
const unavailable = "The family drawing is unavailable right now.";

type LoadedDrawing = {
  strokes: Stroke[];
  hasUnsavedChanges: boolean;
  message: string;
};

function readDraft() {
  const draft = localStorage.getItem(draftKey);
  return draft ? (JSON.parse(draft) as Stroke[] | null) : null;
}

/** Loads the shared drawing. A draft that never reached the server wins. */
export async function loadDrawing(token: string): Promise<LoadedDrawing> {
  try {
    const response = await fetch(apiBase + scratchpadPath, {
      headers: { Authorization: `Bearer ${token}` },
    });
    if (!response.ok)
      throw new Error("The family drawing could not be loaded.");
    const shared = (await response.json()) as { strokes: Stroke[] };
    const draft = readDraft();
    return {
      strokes: draft ?? shared.strokes,
      hasUnsavedChanges: draft !== null,
      message: draft
        ? "Unsynced changes restored"
        : "Shared with everyone at home",
    };
  } catch {
    return loadDraftOnly();
  }
}

function loadDraftOnly(): LoadedDrawing {
  let strokes: Stroke[] = [];
  try {
    strokes = readDraft() ?? [];
  } catch {
    localStorage.removeItem(draftKey);
  }
  const hasDraft = strokes.length > 0;
  return {
    strokes,
    hasUnsavedChanges: hasDraft,
    message: hasDraft ? "Showing your saved local draft" : unavailable,
  };
}

/** Saves the drawing for everyone, or keeps it as a draft on this device. */
export async function saveDrawing(strokes: Stroke[], token: string) {
  try {
    const response = await sendDisplayChange("PUT", scratchpadPath, token, {
      strokes,
    });
    if (!response.ok) throw new Error("The family drawing was not saved.");
    localStorage.removeItem(draftKey);
    return true;
  } catch {
    localStorage.setItem(draftKey, JSON.stringify(strokes));
    return false;
  }
}
