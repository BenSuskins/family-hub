"use client";

import { useCallback, useEffect, useState } from "react";
import { Typography } from "@/components/typography";
import { PairDisplay } from "@/features/display/components/pair-display";
import type {
  DisplayInventoryArea,
  DisplayShoppingItem,
} from "@/features/display/model/display-types";
import { householdDocumentTitle } from "@/lib/display-logic";

import { DisplayScreen } from "@/features/display/components/display-screen";
import { useDisplayChoreActions } from "@/features/display/hooks/use-display-chore-actions";
import { useDisplayDialog } from "@/features/display/hooks/use-display-dialog";
import { useDisplaySession } from "@/features/display/hooks/use-display-session";
import { useDisplaySnapshot } from "@/features/display/hooks/use-display-snapshot";
import { useDisplayShoppingActions } from "@/features/display/hooks/use-display-shopping-actions";
import { useKioskResource } from "@/features/display/hooks/use-kiosk-resource";

export function DisplayClient() {
  const [sessionFailures, setSessionFailures] = useState<string[]>([]);
  const reportTokenStorageFailure = useCallback(
    (message: string) => setSessionFailures([message]),
    [],
  );
  const session = useDisplaySession(reportTokenStorageFailure);
  const { mockReady, token, setToken, clock, clockRef, accept } = session;
  const clearToken = useCallback(() => {
    setSessionFailures([]);
    setToken("");
  }, [setToken]);
  const {
    data: shoppingItems,
    error: shoppingError,
    reload: reloadShopping,
  } = useKioskResource<DisplayShoppingItem[]>("/api/display/shopping", token);
  const { data: inventoryAreas, reload: reloadInventory } = useKioskResource<
    DisplayInventoryArea[]
  >("/api/display/inventory", token);
  const refreshDisplayResources = useCallback(() => {
    void Promise.all([reloadShopping(), reloadInventory()]);
  }, [reloadInventory, reloadShopping]);
  const {
    pendingShoppingId,
    feedback: shoppingFeedback,
    toggleShopping,
    undoShopping,
  } = useDisplayShoppingActions(token, reloadShopping);
  const snapshotState = useDisplaySnapshot(
    token,
    clockRef,
    clearToken,
    refreshDisplayResources,
  );
  const {
    snapshot,
    householdName,
    loading,
    failures: snapshotFailures,
    refresh,
  } = snapshotState;
  const failures = [...sessionFailures, ...snapshotFailures];
  const { selection, select, close, dialogRef, registerScratchpadSave } =
    useDisplayDialog();
  const { pendingChoreId, choreFeedback, completeAssignedChore } =
    useDisplayChoreActions(token, snapshot?.people, refresh);

  useEffect(() => {
    document.title = householdDocumentTitle(householdName);
  }, [householdName]);

  if (!mockReady)
    return (
      <main className="pair-screen">
        <Typography as="p" variant="body" role="status">
          Starting the local display…
        </Typography>
      </main>
    );
  if (!token) return <PairDisplay onClaimed={accept} />;
  if (!clock) return <main className="wall-display-shell" aria-busy="true" />;

  return (
    <DisplayScreen
      snapshot={snapshot}
      shoppingItems={shoppingItems}
      inventoryAreas={inventoryAreas}
      shoppingError={shoppingError}
      reloadShopping={reloadShopping}
      reloadInventory={reloadInventory}
      clock={clock}
      loading={loading}
      failures={failures}
      selection={selection}
      pendingChoreId={pendingChoreId}
      choreFeedback={choreFeedback}
      shoppingFeedback={shoppingFeedback}
      pendingShoppingId={pendingShoppingId}
      token={token}
      dialogRef={dialogRef}
      onOpenApp={(app) => select({ kind: "app", app })}
      onEditMeal={(meal) => select({ kind: "app", app: "Meal plan", meal })}
      onOpenEvent={(event) => select({ kind: "event", event })}
      onSelectChore={(chore) => select({ kind: "chore", chore })}
      onCompleteAssignedChore={(chore) => void completeAssignedChore(chore)}
      onToggleShopping={toggleShopping}
      onUndoShopping={undoShopping}
      onClose={() => void close()}
      onRefresh={() => void refresh()}
      onScratchpadSaveReady={registerScratchpadSave}
    />
  );
}
