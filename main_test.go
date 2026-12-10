package main

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestSeedCompatibilityNormalization(t *testing.T) {
	tests := []struct {
		name, origin, recurrence, season, wantOrigin, wantRecurrence, wantSeason string
	}{
		{"homecooked seed", "homeCooked", "false", "all", "Homecooked", "", "all"},
		{"processed seed", "processed", "weekly", "Autumn, Winter", "Processed", "weekly", "winter"},
		{"takeout seed", "takeout", "bi-weekly", "summer", "Takeout", "bi-weekly", "summer"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := normalizeOrigin(test.origin); got != test.wantOrigin {
				t.Errorf("normalizeOrigin() = %q, want %q", got, test.wantOrigin)
			}
			if got := normalizeRecurrence(test.recurrence); got != test.wantRecurrence {
				t.Errorf("normalizeRecurrence() = %q, want %q", got, test.wantRecurrence)
			}
			if got := normalizeSeasonality(test.season); got != test.wantSeason {
				t.Errorf("normalizeSeasonality() = %q, want %q", got, test.wantSeason)
			}
		})
	}
}

func TestInitializeSeedsDatabaseOnce(t *testing.T) {
	db, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "test.db")+"?_foreign_keys=on")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := initialize(db); err != nil {
		t.Fatal(err)
	}
	var dishes, meals int
	if err := db.QueryRow(`SELECT COUNT(*) FROM dishes`).Scan(&dishes); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM planned_meals`).Scan(&meals); err != nil {
		t.Fatal(err)
	}
	if dishes != 25 {
		t.Fatalf("seeded %d dishes, want 25", dishes)
	}
	if meals == 0 {
		t.Fatal("expected historical meal occurrences from seed files")
	}
	if err := initialize(db); err != nil {
		t.Fatal(err)
	}
	var dishesAfterSecondInit int
	if err := db.QueryRow(`SELECT COUNT(*) FROM dishes`).Scan(&dishesAfterSecondInit); err != nil {
		t.Fatal(err)
	}
	if dishesAfterSecondInit != dishes {
		t.Fatalf("second initialization changed dish count from %d to %d", dishes, dishesAfterSecondInit)
	}

	if _, err := db.Exec(`DELETE FROM planned_meals`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DELETE FROM dishes`); err != nil {
		t.Fatal(err)
	}
	if err := initialize(db); err != nil {
		t.Fatal(err)
	}
	var dishesAfterResetAndInit int
	if err := db.QueryRow(`SELECT COUNT(*) FROM dishes`).Scan(&dishesAfterResetAndInit); err != nil {
		t.Fatal(err)
	}
	if dishesAfterResetAndInit != 0 {
		t.Fatalf("initialization re-seeded a database after it was already initialized: got %d dishes", dishesAfterResetAndInit)
	}
}

func TestValidateDishRejectsOutOfRangeScores(t *testing.T) {
	dish := Dish{
		Name:         "A meal",
		Origin:       "Homecooked",
		HealthyScore: 11,
		PriceScore:   3,
	}
	if status, err := validateDish(&dish); err == nil || status != 400 {
		t.Fatalf("validateDish() = (%d, %v), want a bad request", status, err)
	}
}
