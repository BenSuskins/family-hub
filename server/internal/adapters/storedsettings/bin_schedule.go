package storedsettings

import (
	"context"
	"encoding/json"

	"github.com/bensuskins/family-hub/internal/application/bins"
)

type binCollectionRecord struct {
	Date string `json:"date"`
	Type string `json:"type"`
	Name string `json:"name"`
}

type binScheduleRecord struct {
	Collections []binCollectionRecord `json:"collections"`
	Enabled     bool                  `json:"enabled"`
	UploadedAt  string                `json:"uploaded_at"`
}

type BinSchedule struct{ settings Store }

func NewBinSchedule(settings Store) *BinSchedule {
	return &BinSchedule{settings: settings}
}

func (b *BinSchedule) Load(ctx context.Context) (bins.Schedule, error) {
	schedule := bins.Schedule{Collections: []bins.Collection{}}
	value, found, err := b.settings.Load(ctx, binScheduleSetting)
	if err != nil || !found {
		return schedule, err
	}
	var record binScheduleRecord
	if err := json.Unmarshal([]byte(value), &record); err != nil {
		return schedule, err
	}
	schedule.Enabled, schedule.UploadedAt = record.Enabled, record.UploadedAt
	for _, item := range record.Collections {
		schedule.Collections = append(schedule.Collections, bins.Collection(item))
	}
	return schedule, nil
}

func (b *BinSchedule) Save(ctx context.Context, schedule bins.Schedule) error {
	record := binScheduleRecord{
		Collections: make([]binCollectionRecord, len(schedule.Collections)),
		Enabled:     schedule.Enabled,
		UploadedAt:  schedule.UploadedAt,
	}
	for index, item := range schedule.Collections {
		record.Collections[index] = binCollectionRecord(item)
	}
	value, err := json.Marshal(record)
	if err != nil {
		return err
	}
	return b.settings.Set(ctx, binScheduleSetting, string(value))
}
