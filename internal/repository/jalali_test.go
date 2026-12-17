package repository

import (
	"testing"
	"time"
)

func TestJalaliBirthdayOrdinal(t *testing.T) {
	for date, want := range map[string]int{
		"2021-03-20": 365,
		"2023-03-21": 0,
		"2024-03-19": 364,
		"2024-03-20": 0,
		"2024-09-22": 186,
		"2025-03-20": 365,
		"2025-03-21": 0,
		"2026-03-21": 0,
	} {
		d, err := time.Parse("2006-01-02", date)
		if err != nil {
			t.Fatal(err)
		}
		if got := jalaliDay(d); got != want {
			t.Errorf("%s: got %d, want %d", date, got, want)
		}
	}
}
