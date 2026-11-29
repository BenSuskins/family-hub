package models

import "strings"

func NormalizeDisplayStationCode(value string) string {
	return strings.ToUpper(strings.TrimSpace(value))
}

func IsDisplayStationCode(value string) bool {
	if len(value) != 3 {
		return false
	}
	for _, character := range value {
		if character < 'A' || character > 'Z' {
			return false
		}
	}
	return true
}
