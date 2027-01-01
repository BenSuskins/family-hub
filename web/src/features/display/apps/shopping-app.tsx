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
  const { pending, mutationError, undoItems, toggle, add } = useShoppingChanges(
    token,
    reload,
  );
  const visibleError = mutationError || error;

  if (!items)
    return (
      <ResourceStatus error={visibleError} onRetry={() => void reload()} />
    );
  const currentItems = items.map((item) => {
    const undo = undoItems.get(item.id);
    return undo && undo.version > item.version ? undo : item;
  });
  const remaining = currentItems.filter((item) => !item.purchased).length;
  const visibleItems = currentItems.filter(
    (item) => !item.purchased || undoItems.has(item.id) || pending.has(item.id),
  );
  return (
    <div className="kiosk-list shopping-app">
      <Typography as="p" variant="dialogLabel" className="dialog-label">
        {remaining} {remaining === 1 ? "item" : "items"} to pick up
      </Typography>
      <AddItemForm adding={pending.has(newItemKey)} onAdd={add} />
      {visibleError && (
        <Typography as="p" variant="body" role="alert">
          {visibleError}
        </Typography>
      )}
      {visibleItems.map((item) => (
        <ShoppingRow
          key={item.id}
          item={item}
          busy={pending.has(item.id)}
          onToggle={() => void toggle(item)}
        />
      ))}
      <Typography
        as="p"
        variant="body"
        className="visually-hidden"
        role="status"
      >
        {undoItems.size > 0
          ? `${undoItems.size} purchased ${undoItems.size === 1 ? "item can" : "items can"} be undone using their row.`
          : ""}
      </Typography>
      {!visibleError && visibleItems.length === 0 && (
        <Typography as="p" variant="body" role="status">
          Nothing left to pick up.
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
      {(busy || item.purchased) && (
        <Typography
          as="small"
          variant="caption"
          className={busy ? "pending-label" : "shopping-row-undo"}
        >
          {busy ? "Saving…" : "Undo"}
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
    const submitted = name;
    if (submitted.trim() && (await onAdd(submitted.trim())))
      setName((current) => (current === submitted ? "" : current));
  }

  return (
    <form className="inline-form" onSubmit={(event) => void submit(event)}>
      <label>
        <Typography as="span" variant="caption">
          Shopping item
        </Typography>
        <input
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
  const [pending, setPending] = useState<ReadonlySet<string>>(new Set());
  const pendingRef = useRef(new Set<string>());
  const [mutationError, setMutationError] = useState("");
  const [undoItems, setUndoItems] = useState<
    ReadonlyMap<string, DisplayShoppingItem>
  >(new Map());
  const timers = useRef(new Map<string, number>());
  const mounted = useRef(false);

  useEffect(() => {
    mounted.current = true;
    const activeTimers = timers.current;
    return () => {
      mounted.current = false;
      for (const timer of activeTimers.values()) window.clearTimeout(timer);
      activeTimers.clear();
    };
  }, []);

  function begin(id: string) {
    if (pendingRef.current.has(id)) return false;
    pendingRef.current.add(id);
    setPending(new Set(pendingRef.current));
    setMutationError("");
    return true;
  }

  function end(id: string) {
    pendingRef.current.delete(id);
    setPending(new Set(pendingRef.current));
  }

  function clearUndo(id: string) {
    window.clearTimeout(timers.current.get(id));
    timers.current.delete(id);
    setUndoItems((previous) => {
      const next = new Map(previous);
      next.delete(id);
      return next;
    });
  }

  function offerUndo(item: DisplayShoppingItem) {
    if (!mounted.current) return;
    window.clearTimeout(timers.current.get(item.id));
    setUndoItems((previous) => new Map(previous).set(item.id, item));
    timers.current.set(
      item.id,
      window.setTimeout(() => {
        clearUndo(item.id);
        void reload();
      }, undoMilliseconds),
    );
  }

  async function toggle(item: DisplayShoppingItem) {
    if (!begin(item.id)) return;
    try {
      const updated = await updateShoppingItem(item, !item.purchased, token);
      await reload();
      if (item.purchased) clearUndo(item.id);
      else offerUndo(updated);
    } catch {
      setMutationError(
        "We couldn’t update the shopping list. Please try again.",
      );
      await reload();
      if (item.purchased) offerUndo(item);
    } finally {
      end(item.id);
    }
  }

  async function add(name: string) {
    if (!begin(newItemKey)) return false;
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
      end(newItemKey);
    }
  }

  return { pending, mutationError, undoItems, toggle, add };
}
