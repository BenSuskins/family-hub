package services

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"

	ical "github.com/arran4/golang-ical"
	"github.com/bensuskins/family-hub/internal/models"
	"github.com/bensuskins/family-hub/internal/repository"
)

const binScheduleSetting = "bin_schedule"

func ParseBinSchedule(data string, now time.Time) ([]models.BinCollection, error) {
	calendar, err := ical.ParseCalendar(strings.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("parsing calendar: %w", err)
	}

	location, err := time.LoadLocation("Europe/London")
	if err != nil {
		return nil, err
	}
	today := now.In(location).Format("2006-01-02")
	collections := make([]models.BinCollection, 0, len(calendar.Events()))
	seen := map[string]bool{}
	for _, event := range calendar.Events() {
		bins := classifyBins(strings.TrimSpace(eventPropertyValue(event, ical.ComponentPropertySummary, "")))
		date, ok := collectionDate(event, location)
		if !ok || len(bins) == 0 {
			continue
		}
		if date < today {
			continue
		}
		for _, bin := range bins {
			key := date + ":" + bin.Type
			if seen[key] {
				continue
			}
			seen[key] = true
			collections = append(collections, models.BinCollection{Date: date, Type: bin.Type, Name: bin.Name})
		}
	}
	if len(collections) == 0 {
		return nil, errors.New("calendar contains no upcoming bin collection dates")
	}
	sortCollections(collections)
	return collections, nil
}

func sortCollections(collections []models.BinCollection) {
	sort.Slice(collections, func(first, second int) bool {
		if collections[first].Date != collections[second].Date {
			return collections[first].Date < collections[second].Date
		}
		return collections[first].Type < collections[second].Type
	})
}

func collectionDate(event *ical.VEvent, location *time.Location) (string, bool) {
	start := event.GetProperty(ical.ComponentPropertyDtStart)
	if start == nil {
		return "", false
	}
	if isAllDayProperty(start) {
		date, err := event.GetAllDayStartAt()
		return date.Format("2006-01-02"), err == nil
	}
	date, err := event.GetStartAt()
	return date.In(location).Format("2006-01-02"), err == nil
}

func classifyBins(summary string) []models.BinCollection {
	words := strings.FieldsFunc(strings.ToLower(summary), func(character rune) bool {
		return !unicode.IsLetter(character) && !unicode.IsNumber(character)
	})
	bins := make([]models.BinCollection, 0, 3)
	hasFood := hasBinWord(words, "food", "caddy")
	if hasFood {
		bins = append(bins, models.BinCollection{Type: "food_caddy", Name: "Food caddy"})
	}
	hasGarden := hasBinWord(words, "garden") || hasBinPhrase(words, "green waste")
	if hasGarden {
		bins = append(bins, models.BinCollection{Type: "garden", Name: "Garden bin"})
	}
	hasPaperOrCard := hasBinWord(words, "paper", "card")
	if hasPaperOrCard {
		bins = append(bins, models.BinCollection{Type: "paper_card", Name: "Paper and card recycling"})
	}
	hasExplicitGeneralWaste := hasBinPhrase(words, "general waste") || hasBinWord(words, "refuse") || hasBinPhrase(words, "non recyclable")
	hasMixedRecycling := hasBinWord(words, "mixed") || (hasBinWord(words, "recycling", "recyclable") && !hasPaperOrCard && !hasFood && !hasExplicitGeneralWaste)
	if hasMixedRecycling {
		bins = append(bins, models.BinCollection{Type: "mixed_recycling", Name: "Mixed recycling"})
	}
	hasRecognizedCollection := hasFood || hasGarden || hasPaperOrCard || hasMixedRecycling
	if hasExplicitGeneralWaste || (hasBinWord(words, "waste") && !hasRecognizedCollection) {
		bins = append(bins, models.BinCollection{Type: "grey", Name: "Non-recyclable waste"})
	}
	return bins
}

func hasBinWord(words []string, candidates ...string) bool {
	for _, word := range words {
		for _, candidate := range candidates {
			if word == candidate {
				return true
			}
		}
	}
	return false
}

func hasBinPhrase(words []string, phrase string) bool {
	phraseWords := strings.Fields(phrase)
	for start := 0; start+len(phraseWords) <= len(words); start++ {
		matches := true
		for offset, word := range phraseWords {
			if words[start+offset] != word {
				matches = false
				break
			}
		}
		if matches {
			return true
		}
	}
	return false
}

func LoadBinSchedule(ctx context.Context, settings repository.SettingsRepository) (models.BinSchedule, error) {
	schedule := models.BinSchedule{Collections: []models.BinCollection{}}
	value, err := settings.Get(ctx, binScheduleSetting)
	if errors.Is(err, sql.ErrNoRows) {
		return schedule, nil
	}
	if err != nil {
		return schedule, err
	}
	if err := json.Unmarshal([]byte(value), &schedule); err != nil {
		return schedule, err
	}
	if schedule.Collections == nil {
		schedule.Collections = []models.BinCollection{}
	}
	return schedule, nil
}
