"use client";

import { useState } from "react";
import { Typography } from "@/components/typography";
import { sendDisplayChange } from "@/features/display/api/display-api";
import { ResourceStatus } from "@/features/display/components/resource-status";
import { useKioskResource } from "@/features/display/hooks/use-kiosk-resource";

type InventoryItem = {
  ID: string;
  Name: string;
  TrackingMode: string;
  Quantity: number;
  Level: number;
  Unit: string;
};
type InventoryArea = { ID: string; Name: string; Items: InventoryItem[] };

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
  } = useKioskResource<InventoryArea[]>("/api/display/inventory", token);
  const [busy, setBusy] = useState("");

  async function changeStock(item: InventoryItem, direction: 1 | -1) {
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
  return (
    <div className="kiosk-list inventory-list">
      <Typography as="p" variant="dialogLabel" className="dialog-label">
        Browse by area.
      </Typography>
      {error && (
        <Typography as="p" variant="body" role="alert">
          {error}
        </Typography>
      )}
      {areas.map((area) => (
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

type InventoryRowProps = {
  item: InventoryItem;
  busy: boolean;
  onChangeStock: (direction: 1 | -1) => void;
};

function InventoryRow({ item, busy, onChangeStock }: InventoryRowProps) {
  const isLevel = item.TrackingMode === "level";
  const amount = isLevel ? item.Level : item.Quantity;
  const isLow = isLevel ? amount <= 25 : amount <= 1;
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
