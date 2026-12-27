package ical

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"

	ical "github.com/arran4/golang-ical"
	"github.com/bensuskins/family-hub/internal/application/bins"
)

// BinCalendarParser reads upcoming collections from a council calendar file.
type BinCalendarParser struct{}

func (BinCalendarParser) Parse(data string, now time.Time) ([]bins.Collection, error) {
	calendar, err := ical.ParseCalendar(strings.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("parsing calendar: %w", err)
	}

	location, err := time.LoadLocation("Europe/London")
	if err != nil {
		return nil, err
	}
	today := now.In(location).Format("2006-01-02")
	collections := make([]bins.Collection, 0, len(calendar.Events()))
	seen := map[string]bool{}
	for _, event := range calendar.Events() {
		found := classifyBins(strings.TrimSpace(eventPropertyValue(event, ical.ComponentPropertySummary, "")))
		date, ok := collectionDate(event, location)
		if !ok || len(found) == 0 {
			continue
		}
		if date < today {
			continue
		}
		for _, bin := range found {
			key := date + ":" + bin.Type
			if seen[key] {
				continue
			}
			seen[key] = true
			collections = append(collections, bins.Collection{Date: date, Type: bin.Type, Name: bin.Name})
		}
	}
	if len(collections) == 0 {
		return nil, errors.New("calendar contains no upcoming bin collection dates")
	}
	sortCollections(collections)
	return collections, nil
}

func sortCollections(collections []bins.Collection) {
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

func classifyBins(summary string) []bins.Collection {
	words := strings.FieldsFunc(strings.ToLower(summary), func(character rune) bool {
		return !unicode.IsLetter(character) && !unicode.IsNumber(character)
	})
	found := make([]bins.Collection, 0, 3)
	hasFood := hasBinWord(words, "food", "caddy")
	if hasFood {
		found = append(found, bins.Collection{Type: "food_caddy", Name: "Food caddy"})
	}
	hasGarden := hasBinWord(words, "garden") || hasBinPhrase(words, "green waste")
	if hasGarden {
		found = append(found, bins.Collection{Type: "garden", Name: "Garden bin"})
	}
	hasPaperOrCard := hasBinWord(words, "paper", "card")
	if hasPaperOrCard {
		found = append(found, bins.Collection{Type: "paper_card", Name: "Paper and card recycling"})
	}
	hasExplicitGeneralWaste := hasBinPhrase(words, "general waste") || hasBinWord(words, "refuse") ||
		hasBinPhrase(words, "non recyclable")
	hasMixedRecycling := hasBinWord(words, "mixed") ||
		(hasBinWord(words, "recycling", "recyclable") && !hasPaperOrCard && !hasFood && !hasExplicitGeneralWaste)
	if hasMixedRecycling {
		found = append(found, bins.Collection{Type: "mixed_recycling", Name: "Mixed recycling"})
	}
	hasRecognizedCollection := hasFood || hasGarden || hasPaperOrCard || hasMixedRecycling
	if hasExplicitGeneralWaste || (hasBinWord(words, "waste") && !hasRecognizedCollection) {
		found = append(found, bins.Collection{Type: "grey", Name: "Non-recyclable waste"})
	}
	return found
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
