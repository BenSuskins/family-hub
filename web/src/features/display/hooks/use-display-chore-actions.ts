"use client";

import { useState } from "react";
import { sendDisplayChange } from "@/features/display/api/display-api";
import type {
  DisplayChore,
  DisplayPerson,
} from "@/features/display/model/display-types";

const completionError = "The chore could not be completed. Try again.";

export function useDisplayChoreActions(
  token: string,
  people: DisplayPerson[] | undefined,
  refresh: () => Promise<void>,
) {
  const [pendingChoreId, setPendingChoreId] = useState("");
  const [choreFeedback, setChoreFeedback] = useState("");

  function showFeedback(message: string) {
    setChoreFeedback(message);
    window.setTimeout(() => setChoreFeedback(""), 4_500);
  }

  async function completeAssignedChore(chore: DisplayChore) {
    const userID = chore.AssignedToUserID;
    if (!userID || pendingChoreId) return;
    setPendingChoreId(chore.ID);
    setChoreFeedback("");
    try {
      const response = await sendDisplayChange(
        "POST",
        `/api/display/chores/${encodeURIComponent(chore.ID)}/complete`,
        token,
        { userID },
      );
      if (!response.ok)
        throw new Error(
          response.status === 409
            ? "This chore was already completed."
            : completionError,
        );
      const person = people?.find((item) => item.id === userID);
      showFeedback(`Completed for ${person?.name ?? "Assigned member"}`);
      void refresh();
    } catch (reason) {
      showFeedback(reason instanceof Error ? reason.message : completionError);
    } finally {
      setPendingChoreId("");
    }
  }

  return { pendingChoreId, choreFeedback, completeAssignedChore };
}
