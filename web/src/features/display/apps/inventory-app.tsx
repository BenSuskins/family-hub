"use client";

import { useState } from "react";
import { Typography } from "@/components/typography";
import { sendDisplayChange } from "@/features/display/api/display-api";
import { ResourceStatus } from "@/features/display/components/resource-status";
import { useKioskResource } from "@/features/display/hooks/use-kiosk-resource";

import type {
  DisplayInventoryArea,
  DisplayInventoryItem,
} from "@/features/display/model/display-types";
import { isLowStock } from "@/features/display/model/inventory-stock";

export function InventoryApp({
  token,
  onInventoryChanged,
}: {
  token: string;
  onInventoryChanged: () => Promise<void>;
}) {
  const {
    data: areas,
    error,
    setError,
    reload,
  } = useKioskResource<DisplayInventoryArea[]>("/api/display/inventory", token);
  const [busy, setBusy] = useState("");
  const [lowOnly, setLowOnly] = useState(false);

  async function changeStock(item: DisplayInventoryItem, direction: 1 | -1) {
    setBusy(item.ID);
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
      setBusy("");
    }
  }

  if (!areas) return <ResourceStatus error={error} />;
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
              busy={busy === item.ID}
              onChangeStock={(direction) => void changeStock(item, direction)}
            />
          ))}
        </section>
      ))}
    </div>
  );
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

type InventoryRowProps = {
  item: DisplayInventoryItem;
  busy: boolean;
  onChangeStock: (direction: 1 | -1) => void;
};

function InventoryRow({ item, busy, onChangeStock }: InventoryRowProps) {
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
    </div>
  );
}
