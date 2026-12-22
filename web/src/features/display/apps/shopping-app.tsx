"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";
import { Typography } from "@/components/typography";
import {
  sendDisplayChange,
  updateShoppingItem,
} from "@/features/display/api/display-api";
import { ResourceStatus } from "@/features/display/components/resource-status";
import type { DisplayShoppingItem } from "@/features/display/model/display-types";

const newItemKey = "new-shopping";
const undoMilliseconds = 5_000;

export function ShoppingApp({
  token,
  items,
  error,
  reload,
}: {
  token: string;
  items: DisplayShoppingItem[] | null;
  error: string;
  reload: () => Promise<void>;
}) {
  const { busy, mutationError, undoItem, toggle, add } = useShoppingChanges(
    token,
    reload,
  );
  const visibleError = mutationError || error;

  if (!items) return <ResourceStatus error={visibleError} />;
  return (
    <div className="kiosk-list shopping-app">
      <Typography as="p" variant="dialogLabel" className="dialog-label">
        {items.filter((item) => !item.purchased).length} items to pick up
      </Typography>
      <AddItemForm adding={busy === newItemKey} onAdd={add} />
      {visibleError && (
        <Typography as="p" variant="body" role="alert">
          {visibleError}
        </Typography>
      )}
      {items
        .filter((item) => !item.purchased || item.id === undoItem?.id)
        .map((item) => (
          <ShoppingRow
            key={item.id}
            item={item}
            busy={busy === item.id}
            onToggle={() => void toggle(item)}
          />
        ))}
      {undoItem && (
        <Typography
          as="p"
          variant="body"
          className="shopping-undo"
          role="status"
        >
          {undoItem.name} purchased{" "}
          <button onClick={() => void toggle(undoItem)}>
            <Typography as="span" variant="caption">
              Undo
            </Typography>
          </button>
        </Typography>
      )}
      <Typography as="p" variant="dialogLabel" className="dialog-label">
        Tap an item when it goes in the basket. Purchased items leave the list
        after five seconds.
      </Typography>
    </div>
  );
}

type ShoppingRowProps = {
  item: DisplayShoppingItem;
  busy: boolean;
  onToggle: () => void;
};

function ShoppingRow({ item, busy, onToggle }: ShoppingRowProps) {
  return (
    <button
      className={`shopping-row${item.purchased ? " purchased" : ""}`}
      disabled={busy}
      aria-label={`${item.purchased ? "Undo purchased:" : "Mark purchased:"} ${item.name}`}
      onClick={onToggle}
    >
      <span className="check-ring" aria-hidden="true">
        {item.purchased ? "✓" : ""}
      </span>
      <Typography as="span" variant="shoppingItem">
        {item.name}
      </Typography>
      {busy && (
        <Typography as="small" variant="caption" className="pending-label">
          Saving…
        </Typography>
      )}
    </button>
  );
}

type AddItemFormProps = {
  adding: boolean;
  onAdd: (name: string) => Promise<boolean>;
};

function AddItemForm({ adding, onAdd }: AddItemFormProps) {
  const [name, setName] = useState("");

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (name.trim() && (await onAdd(name.trim()))) setName("");
  }

  return (
    <form className="inline-form" onSubmit={(event) => void submit(event)}>
      <label>
        <span className="visually-hidden">Item</span>
        <input
          aria-label="Shopping item"
          value={name}
          onChange={(event) => setName(event.target.value)}
          placeholder="Add an item"
        />
      </label>
      <button className="action-button" disabled={!name.trim() || adding}>
        <Typography as="span" variant="caption">
          {adding ? "Adding…" : "Add item"}
        </Typography>
      </button>
    </form>
  );
}

function useShoppingChanges(token: string, reload: () => Promise<void>) {
  const [busy, setBusy] = useState("");
  const [mutationError, setMutationError] = useState("");
  const [undoItem, setUndoItem] = useState<DisplayShoppingItem | null>(null);
  const undoTimer = useRef<number | undefined>(undefined);
  useEffect(() => () => window.clearTimeout(undoTimer.current), []);

  function offerUndo(item: DisplayShoppingItem) {
    setUndoItem(item);
    undoTimer.current = window.setTimeout(() => {
      setUndoItem(null);
      void reload();
    }, undoMilliseconds);
  }

  async function toggle(item: DisplayShoppingItem) {
    setBusy(item.id);
    setMutationError("");
    try {
      const updated = await updateShoppingItem(item, !item.purchased, token);
      await reload();
      window.clearTimeout(undoTimer.current);
      if (item.purchased) setUndoItem(null);
      else offerUndo(updated);
    } catch {
      setMutationError(
        "We couldn’t update the shopping list. Please try again.",
      );
    } finally {
      setBusy("");
    }
  }

  async function add(name: string) {
    setBusy(newItemKey);
    setMutationError("");
    try {
      const response = await sendDisplayChange(
        "POST",
        "/api/display/shopping/items",
        token,
        { name },
      );
      if (!response.ok) throw new Error("The shopping item was not added.");
      await reload();
      return true;
    } catch {
      setMutationError("We couldn’t add that item. Please try again.");
      return false;
    } finally {
      setBusy("");
    }
  }

  return { busy, mutationError, undoItem, toggle, add };
}
