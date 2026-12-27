import type { DisplayInventoryItem } from "@/features/display/model/display-types";

export function isLowStock(item: DisplayInventoryItem) {
  return item.TrackingMode === "level"
    ? item.Level <= item.LowAt
    : item.Quantity <= item.LowAt;
}
