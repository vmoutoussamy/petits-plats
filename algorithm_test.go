package main

import (
	"database/sql"
	"math/rand"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

func TestSuggestDishesUsesSeasonAndHistoryAndReturnsWeeklySeparately(t *testing.T) {
	now := time.Date(2026, time.December, 7, 12, 0, 0, 0, time.UTC)
	dishes := []Dish{
		{ID: 1, Name: "All-year", Origin: "Homecooked", HealthyScore: 4, Seasonality: "all"},
		{ID: 2, Name: "Winter", Origin: "Homecooked", HealthyScore: 4, Seasonality: "winter"},
		{ID: 3, Name: "Summer", Origin: "Homecooked", HealthyScore: 4, Seasonality: "summer"},
		{ID: 4, Name: "Weekly", Origin: "Homecooked", HealthyScore: 4, Seasonality: "all", Recurrence: "weekly"},
		{ID: 5, Name: "Recent bi-weekly", Origin: "Processed", HealthyScore: 4, Seasonality: "all", Recurrence: "bi-weekly", LastPlanned: "2026-12-03"},
		{ID: 6, Name: "Available bi-weekly", Origin: "Takeout", HealthyScore: 4, Seasonality: "all", Recurrence: "bi-weekly", LastPlanned: "2026-11-20"},
		{ID: 7, Name: "Recent monthly", Origin: "Takeout", HealthyScore: 4, Seasonality: "all", Recurrence: "monthly", LastPlanned: "2026-11-28"},
	}
	suggested, recurrent := SuggestDishes(dishes, []time.Time{now, now.AddDate(0, 0, 1)}, now, rand.New(rand.NewSource(1)))
	got := map[int64]bool{}
	for _, dish := range suggested {
		got[dish.ID] = true
	}
	if got[3] || got[4] || got[5] || got[7] {
		t.Fatalf("included ineligible dishes: %#v", suggested)
	}
	if !got[1] || !got[2] || !got[6] {
		t.Fatalf("missing eligible dishes: %#v", suggested)
	}
	if len(recurrent) != 1 || recurrent[0].ID != 4 {
		t.Fatalf("weekly dishes should be returned separately, got %#v", recurrent)
	}
}

func TestSuggestionAddsLowHealthDishesByOrigin(t *testing.T) {
	now := time.Date(2026, time.January, 12, 12, 0, 0, 0, time.UTC)
	dishes := []Dish{
		{ID: 1, Name: "healthy home", Origin: "Homecooked", HealthyScore: 5, Seasonality: "all"},
		{ID: 2, Name: "healthy processed", Origin: "Processed", HealthyScore: 5, Seasonality: "all"},
		{ID: 3, Name: "healthy takeout", Origin: "Takeout", HealthyScore: 5, Seasonality: "all"},
		{ID: 4, Name: "less healthy home", Origin: "Homecooked", HealthyScore: 2, Seasonality: "all"},
		{ID: 5, Name: "less healthy processed", Origin: "Processed", HealthyScore: 2, Seasonality: "all"},
		{ID: 6, Name: "less healthy takeout", Origin: "Takeout", HealthyScore: 2, Seasonality: "all"},
	}
	suggested, _ := SuggestDishes(dishes, []time.Time{now}, now, rand.New(rand.NewSource(2)))
	lowByOrigin := map[string]bool{}
	for _, dish := range suggested {
		if dish.HealthyScore < 3 {
			lowByOrigin[dish.Origin] = true
		}
	}
	for _, origin := range []string{"Homecooked", "Processed", "Takeout"} {
		if !lowByOrigin[origin] {
			t.Errorf("missing a lower-health suggestion for %s: %#v", origin, suggested)
		}
	}
}

func TestSeedDishNormalizesLegacyValues(t *testing.T) {
	dish := seedDish{
		Name: "Raclette", AddedAt: "2026-11-30", Origin: "processed",
		TimeScore: 6, PriceScore: 7, HealthyScore: 2,
		Seasonality: "Autumn, Winter", Recurrence: "false",
	}
	normalized := dish.toDish()
	if normalized.Origin != "Processed" || normalized.Seasonality != "winter" || normalized.Recurrence != "" {
		t.Fatalf("did not normalize legacy values: %#v", normalized)
	}
	if normalized.TimeScore != 5 || normalized.PriceScore != 5 {
		t.Fatalf("scores were not clamped to the supported range: %#v", normalized)
	}
}

func TestMonthlyRecurrenceChecksThePreviousCalendarMonthAtMonthEnd(t *testing.T) {
	now := time.Date(2026, time.March, 31, 12, 0, 0, 0, time.UTC)
	dish := Dish{LastPlanned: "2026-02-28"}
	if !plannedInPreviousMonth(dish, now) {
		t.Fatal("a dish planned last month should be excluded at month-end")
	}
	if got := addMonthsClamped(now, -1); got.Format("2006-01-02") != "2026-02-28" {
		t.Fatalf("month subtraction did not clamp at month-end: %s", got.Format("2006-01-02"))
	}
}

func TestSeedImportsBundledDishesAndHistory(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	store := &Store{db: db}
	if err := store.init(); err != nil {
		t.Fatal(err)
	}
	if err := store.seed(); err != nil {
		t.Fatal(err)
	}
	var dishes, plans int
	if err := db.QueryRow("SELECT COUNT(*) FROM dishes").Scan(&dishes); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM plans").Scan(&plans); err != nil {
		t.Fatal(err)
	}
	if dishes != 27 || plans != 15 {
		t.Fatalf("seed imported %d dishes and %d history entries, want 27 and 15", dishes, plans)
	}
	var origin, seasonality string
	if err := db.QueryRow("SELECT origin,seasonality FROM dishes WHERE name='Raclette'").Scan(&origin, &seasonality); err != nil {
		t.Fatal(err)
	}
	if origin != "Processed" || seasonality != "winter" {
		t.Fatalf("unexpected normalized seed values: origin=%q seasonality=%q", origin, seasonality)
	}
}
