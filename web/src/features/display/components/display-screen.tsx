"use client";

import { useState, type RefObject } from "react";
import {
  DisplayDashboard,
  type DisplayDashboardProps,
} from "@/features/display/components/display-dashboard";
import { DisplayDialog } from "@/features/display/components/display-dialog";
import type {
  DisplaySelection,
  DisplayShoppingItem,
} from "@/features/display/model/display-types";
import { isNightAt } from "@/features/display/model/display-formatters";
import { mealWindowAt } from "@/lib/display-logic";

type DisplayScreenProps = Omit<
  DisplayDashboardProps,
  "isDark" | "onToggleTheme"
> & {
  selection: DisplaySelection;
  choreFeedback: string;
  shoppingFeedback: { message: string; undoItem?: DisplayShoppingItem } | null;
  token: string;
  shoppingError: string;
  reloadShopping: () => Promise<void>;
  reloadInventory: () => Promise<void>;
  dialogRef: RefObject<HTMLElement | null>;
  onClose: () => void;
  onUndoShopping: () => void;
  onScratchpadSaveReady: (save: (() => Promise<void>) | null) => void;
};

export function DisplayScreen(props: DisplayScreenProps) {
  const {
    snapshot,
    clock,
    selection,
    choreFeedback,
    shoppingFeedback,
    token,
    shoppingItems,
    shoppingError,
    reloadShopping,
    reloadInventory,
    dialogRef,
    onClose,
    onRefresh,
    onOpenApp,
    onScratchpadSaveReady,
  } = props;
  const timezone = snapshot?.timezone ?? "Europe/London";
  const [manualDarkMode, setManualDarkMode] = useState<boolean | null>(null);
  const isDark = manualDarkMode ?? isNightAt(clock, timezone);
  const toastClass = `display-toast${isDark ? " is-dark" : ""}`;
  const mealLabel = mealWindowAt(clock, timezone).label;

  return (
    <>
      <DisplayDashboard
        {...props}
        isDark={isDark}
        onToggleTheme={() => setManualDarkMode(!isDark)}
      />
      {choreFeedback && (
        <div className={toastClass} role="status">
          {choreFeedback}
        </div>
      )}
      {shoppingFeedback && (
        <div className={toastClass} role="status">
          <span>{shoppingFeedback.message}</span>
          {shoppingFeedback.undoItem && (
            <button
              className="display-toast-action"
              onClick={props.onUndoShopping}
            >
              Undo
            </button>
          )}
        </div>
      )}
      {selection && (
        <DisplayDialog
          key={selection.kind === "app" ? selection.app : selection.kind}
          selection={selection}
          snapshot={snapshot}
          shoppingItems={shoppingItems}
          shoppingError={shoppingError}
          reloadShopping={reloadShopping}
          reloadInventory={reloadInventory}
          timezone={timezone}
          mealLabel={mealLabel}
          token={token}
          clock={clock}
          dark={isDark}
          dialogRef={dialogRef}
          onClose={onClose}
          onRefresh={onRefresh}
          onOpenApp={(app) => onOpenApp(app)}
          onScratchpadSaveReady={onScratchpadSaveReady}
        />
      )}
    </>
  );
}
