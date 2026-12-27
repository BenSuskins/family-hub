package inventory

import (
	"errors"
	"math"
)

var (
	ErrInvalidStockChange = errors.New("invalid stock change")
	ErrItemNotFound       = errors.New("inventory item not found")
	ErrAreaNotFound       = errors.New("inventory area not found")
)

func ValidateStockChange(change StockChange) error {
	count := 0
	for _, value := range []*int64{change.Quantity, change.QuantityDelta, change.Level} {
		if value != nil {
			count++
		}
	}
	if count != 1 || change.Quantity != nil && *change.Quantity < 0 ||
		change.Level != nil && (*change.Level < 0 || *change.Level > 100) {
		return ErrInvalidStockChange
	}
	return nil
}

func ApplyStock(item Item, change StockChange) (Item, error) {
	if err := ValidateStockChange(change); err != nil {
		return Item{}, err
	}
	switch {
	case change.Quantity != nil:
		if item.TrackingMode != TrackingModeCount {
			return Item{}, ErrInvalidStockChange
		}
		item.Quantity = int(*change.Quantity)
	case change.QuantityDelta != nil:
		if item.TrackingMode != TrackingModeCount {
			return Item{}, ErrInvalidStockChange
		}
		quantity, err := addQuantity(int64(item.Quantity), *change.QuantityDelta)
		if err != nil {
			return Item{}, err
		}
		item.Quantity = quantity
	case change.Level != nil:
		if item.TrackingMode != TrackingModeLevel {
			return Item{}, ErrInvalidStockChange
		}
		item.Level = int(*change.Level)
	}
	return item, nil
}

// addQuantity stops at zero, and rejects a change that would overflow.
func addQuantity(quantity, delta int64) (int, error) {
	if delta > 0 && quantity > math.MaxInt64-delta {
		return 0, ErrInvalidStockChange
	}
	if delta < 0 && (quantity <= 0 || delta < -quantity) {
		return 0, nil
	}
	return int(max(quantity+delta, 0)), nil
}

func NormalizeItem(item Item) Item {
	if item.TrackingMode != TrackingModeLevel {
		item.TrackingMode = TrackingModeCount
	}
	item.Quantity = atLeast(item.Quantity, 0)
	item.Level = clamp(item.Level, 0, 100)
	if item.TrackingMode == TrackingModeLevel {
		item.LowAt = clamp(item.LowAt, 0, 100)
	} else {
		item.LowAt = atLeast(item.LowAt, 0)
	}
	return item
}

func atLeast(value, low int) int {
	if value < low {
		return low
	}
	return value
}

func clamp(value, low, high int) int {
	return atLeast(min(value, high), low)
}
