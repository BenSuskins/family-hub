"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { updateShoppingItem } from "@/features/display/api/display-api";
import type { DisplayShoppingItem } from "@/features/display/model/display-types";

export type DisplayShoppingFeedback = {
  message: string;
  undoItem?: DisplayShoppingItem;
};

function useShoppingFeedback() {
  const [feedback, setFeedback] = useState<DisplayShoppingFeedback | null>(
    null,
  );
  const timer = useRef<number | undefined>(undefined);

  useEffect(() => () => window.clearTimeout(timer.current), []);

  const clearFeedback = useCallback(() => {
    window.clearTimeout(timer.current);
    setFeedback(null);
  }, []);
  const showFeedback = useCallback(
    (message: string, undoItem?: DisplayShoppingItem) => {
      window.clearTimeout(timer.current);
      setFeedback({ message, undoItem });
      timer.current = window.setTimeout(
        () => setFeedback(null),
        undoItem ? 5_000 : 4_500,
      );
    },
    [],
  );

  return { feedback, showFeedback, clearFeedback };
}

export function useDisplayShoppingActions(
  token: string,
  reloadShopping: () => Promise<void>,
) {
  const [pendingShoppingId, setPendingShoppingId] = useState("");
  const { feedback, showFeedback, clearFeedback } = useShoppingFeedback();

  const setPurchased = useCallback(
    async (item: DisplayShoppingItem, purchased: boolean) => {
      if (pendingShoppingId) return;
      setPendingShoppingId(item.id);
      clearFeedback();
      try {
        const updated = await updateShoppingItem(item, purchased, token);
        await reloadShopping();
        showFeedback(
          purchased
            ? `${item.name} purchased`
            : `${item.name} returned to the list`,
          purchased ? updated : undefined,
        );
      } catch {
        showFeedback(
          purchased
            ? "We couldn’t update the shopping list. Please try again."
            : "We couldn’t undo that purchase. Please refresh the list.",
        );
      } finally {
        setPendingShoppingId("");
      }
    },
    [clearFeedback, pendingShoppingId, reloadShopping, showFeedback, token],
  );

  const toggleShopping = useCallback(
    (item: DisplayShoppingItem) => void setPurchased(item, !item.purchased),
    [setPurchased],
  );
  const undoShopping = useCallback(() => {
    if (feedback?.undoItem) void setPurchased(feedback.undoItem, false);
  }, [feedback, setPurchased]);

  return {
    pendingShoppingId,
    feedback,
    toggleShopping,
    undoShopping,
  };
}
