"use client";

import { useRef, useState } from "react";
import { Typography } from "@/components/typography";
import { sendDisplayChange } from "@/features/display/api/display-api";
import { ResourceStatus } from "@/features/display/components/resource-status";
import { useKioskResource } from "@/features/display/hooks/use-kiosk-resource";

import type {
  DisplayInventoryArea,
  DisplayInventoryItem,
  DisplayShoppingItem,
} from "@/features/display/model/display-types";
import { isLowStock } from "@/features/display/model/inventory-stock";

type InventoryAppProps = {
  token: string;
  onInventoryChanged: () => Promise<void>;
  initialLowOnly: boolean;
  shoppingItems: DisplayShoppingItem[] | null;
  shoppingError: string;
  onShoppingChanged: () => Promise<void>;
};

export function InventoryApp({
  token,
  onInventoryChanged,
  initialLowOnly,
  shoppingItems,
  shoppingError,
  onShoppingChanged,
}: InventoryAppProps) {
  const {
    data: areas,
    error,
    setError,
    reload,
  } = useKioskResource<DisplayInventoryArea[]>("/api/display/inventory", token);
  const [lowOnly, setLowOnly] = useState(initialLowOnly);
  const shoppingAvailable = shoppingItems !== null && !shoppingError;
  const { busy, shoppingFeedback, addToShopping, changeStock } =
    useInventoryChanges({
      token,
      setError,
      reload,
      onInventoryChanged,
      shoppingItems,
      shoppingAvailable,
      onShoppingChanged,
    });

  if (!areas)
    return <ResourceStatus error={error} onRetry={() => void reload()} />;
  const lowAreas = areas
    .map((area) => ({
      ...area,
      Items: area.Items.filter(isLowStock),
    }))
    .filter((area) => area.Items.length > 0);
  const lowCount = lowAreas.reduce(
    (count, area) => count + area.Items.length,
    0,
  );
  const visibleAreas = lowOnly ? lowAreas : areas;
  return (
    <div className="kiosk-list inventory-list">
      <InventoryFilter
        lowOnly={lowOnly}
        lowCount={lowCount}
        onChange={setLowOnly}
      />
      {lowOnly && lowCount > 0 && !shoppingAvailable && (
        <Typography as="p" variant="body" role="status">
          Shopping list unavailable. Stock can still be updated.
        </Typography>
      )}
      {shoppingFeedback && (
        <Typography
          as="p"
          variant="body"
          role={shoppingFeedback.error ? "alert" : "status"}
        >
          {shoppingFeedback.text}
        </Typography>
      )}
      {!error && lowOnly && lowCount === 0 && (
        <Typography as="p" variant="body" role="status">
          No items are at or below their low-stock threshold.
        </Typography>
      )}
      {!error && !lowOnly && areas.every((area) => area.Items.length === 0) && (
        <Typography as="p" variant="body">
          Add inventory items in Family Hub on your phone to see them here.
        </Typography>
      )}
      {error && (
        <Typography as="p" variant="body" role="alert">
          {error}
        </Typography>
      )}
      {visibleAreas.map((area) => (
        <section className="inventory-area" key={area.ID}>
          <Typography as="h3" variant="areaHeading" className="area-heading">
            {area.Name}
          </Typography>
          {area.Items.map((item) => (
            <InventoryRow
              key={item.ID}
              item={item}
              busy={busy}
              shoppingAction={shoppingActionFor(
                item,
                lowOnly && shoppingAvailable,
                shoppingItems,
              )}
              onAddToShopping={() => void addToShopping(item)}
              onChangeStock={(direction) => void changeStock(item, direction)}
            />
          ))}
        </section>
      ))}
    </div>
  );
}

function useInventoryChanges({
  token,
  setError,
  reload,
  onInventoryChanged,
  shoppingItems,
  shoppingAvailable,
  onShoppingChanged,
}: {
  token: string;
  setError: (error: string) => void;
  reload: () => Promise<void>;
  onInventoryChanged: () => Promise<void>;
  shoppingItems: DisplayShoppingItem[] | null;
  shoppingAvailable: boolean;
  onShoppingChanged: () => Promise<void>;
}) {
  const busyRef = useRef(false);
  const [busy, setBusy] = useState(false);
  const [shoppingFeedback, setShoppingFeedback] = useState<{
    text: string;
    error: boolean;
  } | null>(null);

  function beginChange() {
    if (busyRef.current) return false;
    busyRef.current = true;
    setBusy(true);
    return true;
  }

  function finishChange() {
    busyRef.current = false;
    setBusy(false);
  }

  async function addToShopping(item: DisplayInventoryItem) {
    if (
      !shoppingAvailable ||
      onShoppingList(item, shoppingItems) ||
      !beginChange()
    )
      return;
    setShoppingFeedback(null);
    try {
      const response = await sendDisplayChange(
        "POST",
        "/api/display/shopping/items",
        token,
        {
          name: item.Name,
          inventoryItemID: item.ID,
        },
      );
      if (!response.ok) throw new Error();
      setShoppingFeedback({
        text: `${item.Name} added to the shopping list.`,
        error: false,
      });
      await onShoppingChanged();
    } catch {
      setShoppingFeedback({
        text: `Could not add ${item.Name}. Please try again.`,
        error: true,
      });
    } finally {
      finishChange();
    }
  }

  async function changeStock(item: DisplayInventoryItem, direction: 1 | -1) {
    if (!beginChange()) return;
    setError("");
    const change =
      item.TrackingMode === "level"
        ? { level: Math.max(0, Math.min(100, item.Level + direction * 25)) }
        : { quantityDelta: direction };
    try {
      const response = await sendDisplayChange(
        "PUT",
        `/api/display/inventory/items/${encodeURIComponent(item.ID)}/stock`,
        token,
        change,
      );
      if (!response.ok) throw new Error();
      await reload();
      await onInventoryChanged();
    } catch {
      setError("Inventory could not be updated. Please try again.");
    } finally {
      finishChange();
    }
  }

  return { busy, shoppingFeedback, addToShopping, changeStock };
}

function shoppingActionFor(
  item: DisplayInventoryItem,
  canAdd: boolean,
  shoppingItems: DisplayShoppingItem[] | null,
) {
  if (!canAdd) return null;
  return onShoppingList(item, shoppingItems) ? "listed" : "add";
}

function InventoryFilter({
  lowOnly,
  lowCount,
  onChange,
}: {
  lowOnly: boolean;
  lowCount: number;
  onChange: (lowOnly: boolean) => void;
}) {
  return (
    <div
      className="inventory-filter"
      role="group"
      aria-label="Filter inventory"
    >
      <button aria-pressed={!lowOnly} onClick={() => onChange(false)}>
        All items
      </button>
      <button aria-pressed={lowOnly} onClick={() => onChange(true)}>
        Low stock ({lowCount})
      </button>
    </div>
  );
}

function onShoppingList(
  item: DisplayInventoryItem,
  shoppingItems: DisplayShoppingItem[] | null,
) {
  return (
    shoppingItems?.some(
      (shopping) =>
        !shopping.purchased &&
        (shopping.inventoryItemID === item.ID ||
          (!shopping.inventoryItemID &&
            shopping.name.trim().toLowerCase() ===
              item.Name.trim().toLowerCase())),
    ) ?? false
  );
}

type InventoryRowProps = {
  item: DisplayInventoryItem;
  busy: boolean;
  shoppingAction: "listed" | "add" | null;
  onAddToShopping: () => void;
  onChangeStock: (direction: 1 | -1) => void;
};

function InventoryRow({
  item,
  busy,
  shoppingAction,
  onAddToShopping,
  onChangeStock,
}: InventoryRowProps) {
  const isLevel = item.TrackingMode === "level";
  const amount = isLevel ? item.Level : item.Quantity;
  const isLow = isLowStock(item);
  const isFull = isLevel && amount >= 100;
  const unitLabel = item.Unit ? `${item.Unit} of ` : "";
  return (
    <div className="inventory-row">
      <span>
        <Typography as="span" variant="inventoryItem">
          {item.Name}
        </Typography>
        <Typography as="small" variant="cardHint">
          {isLow ? "Getting low" : "In the cupboard"}
        </Typography>
      </span>
      <span className="inventory-step">
        <button
          aria-label={`Use one ${unitLabel}${item.Name}`}
          disabled={busy || amount <= 0}
          onClick={() => onChangeStock(-1)}
        >
          −
        </button>
        <Typography as="strong" variant="inventoryQuantity">
          {isLevel ? `${amount}%` : amount}
        </Typography>
        <button
          aria-label={`Add one ${unitLabel}${item.Name}`}
          disabled={busy || isFull}
          onClick={() => onChangeStock(1)}
        >
          +
        </button>
      </span>
      <Typography as="small" variant="inventoryUnit" className="inventory-unit">
        {isLevel ? "level" : item.Unit}
      </Typography>
      {shoppingAction === "listed" && (
        <Typography
          as="small"
          variant="cardHint"
          className="inventory-shopping-status"
        >
          On shopping list
        </Typography>
      )}
      {shoppingAction === "add" && (
        <button
          className="inventory-shopping-action"
          disabled={busy}
          onClick={onAddToShopping}
          aria-label={`Add ${item.Name} to shopping list`}
        >
          Add to shopping list
        </button>
      )}
    </div>
  );
}
