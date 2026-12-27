package shopping

import "errors"

var ErrInvalidState = errors.New("invalid shopping item state")

type Aggregate struct{ item Item }

func New(id, name string, inventoryID *string) (Aggregate, error) {
	normalized, err := NormalizeName(name)
	if err != nil {
		return Aggregate{}, err
	}
	return Restore(Item{ID: id, Name: normalized, InventoryItemID: inventoryID})
}

func Restore(item Item) (Aggregate, error) {
	name, err := NormalizeName(item.Name)
	if item.ID == "" || err != nil || name != item.Name || item.Version < 0 ||
		(item.Purchased != (item.PurchaseID != nil)) ||
		(item.Restocked && (!item.Purchased || item.InventoryItemID == nil)) {
		return Aggregate{}, ErrInvalidState
	}
	return Aggregate{item: cloneItem(item)}, nil
}

// RestoreLegacy preserves records that predate the current invariants.
func RestoreLegacy(item Item) Aggregate { return Aggregate{item: cloneItem(item)} }
func (a Aggregate) Snapshot() Item      { return cloneItem(a.item) }
func (a Aggregate) Change(change Change, purchaseID string) (Aggregate, bool, error) {
	item, created, err := ApplyChange(a.item, change, purchaseID)
	return Aggregate{item: cloneItem(item)}, created, err
}

func (a Aggregate) CheckRestock(request Restock) (bool, error) {
	return CheckRestock(a.item, request)
}

func (a Aggregate) Saved() Aggregate {
	item := a.Snapshot()
	item.Version++
	return Aggregate{item: item}
}

func (a Aggregate) Restocked(request Restock) (Aggregate, error) {
	already, err := a.CheckRestock(request)
	if err != nil {
		return a, err
	}
	if already {
		return a, nil
	}
	item := a.Snapshot()
	item.Restocked = true
	item.Version++
	return Aggregate{item: item}, nil
}

func cloneItem(item Item) Item {
	if item.InventoryItemID != nil {
		value := *item.InventoryItemID
		item.InventoryItemID = &value
	}
	if item.PurchaseID != nil {
		value := *item.PurchaseID
		item.PurchaseID = &value
	}
	return item
}
