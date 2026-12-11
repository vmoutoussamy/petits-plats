package main

import (
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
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

func TestStatsReturnsAverageScoresPerPlannedMeal(t *testing.T) {
	db, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "stats.db")+"?_foreign_keys=on")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := initialize(db); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DELETE FROM planned_meals; DELETE FROM dishes`); err != nil {
		t.Fatal(err)
	}

	for _, dish := range []struct {
		name          string
		health, price int
	}{
		{"High health", 8, 3},
		{"Low health", 2, 10},
	} {
		if _, err := db.Exec(`INSERT INTO dishes
			(dish_name, dish_origin, dish_healthy_score, dish_price_score, dish_seasonality, dish_added_time)
			VALUES (?, 'Homecooked', ?, ?, 'all', ?)`,
			dish.name, dish.health, dish.price, time.Now().Format(time.RFC3339)); err != nil {
			t.Fatal(err)
		}
	}
	today := time.Now().Format("2006-01-02")
	if _, err := db.Exec(`INSERT INTO planned_meals (planned_date, meal_type, dish_id)
		VALUES (?, 'Lunch', 1), (?, 'Dinner', 2)`, today, today); err != nil {
		t.Fatal(err)
	}

	app := &server{db: db}
	readStats := func() statistics {
		recorder := httptest.NewRecorder()
		app.stats(recorder, httptest.NewRequest("GET", "/api/stats", nil))
		if recorder.Code != 200 {
			t.Fatalf("stats returned %d: %s", recorder.Code, recorder.Body.String())
		}
		var got statistics
		if err := json.Unmarshal(recorder.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		return got
	}

	got := readStats()
	week := got.Periods["week"]
	if week.Healthy == nil || *week.Healthy != 5 || week.Price == nil || *week.Price != 7 || week.Meals != 2 {
		t.Errorf("week stats = %+v, want health 5, price 7, 2 meals", week)
	}
	currentMonth := time.Now().Format("2006-01")
	lastMonth := got.Monthly[len(got.Monthly)-1]
	if lastMonth.Month != currentMonth || lastMonth.Healthy == nil || *lastMonth.Healthy != 5 || lastMonth.Price == nil || *lastMonth.Price != 7 {
		t.Errorf("current month stats = %+v, want health 5 and price 7", lastMonth)
	}

	if _, err := db.Exec(`DELETE FROM planned_meals`); err != nil {
		t.Fatal(err)
	}
	emptyStats := readStats()
	emptyWeek := emptyStats.Periods["week"]
	if emptyWeek.Healthy != nil || emptyWeek.Price != nil || emptyWeek.Meals != 0 {
		t.Errorf("empty week stats = %+v, want no scores and zero meals", emptyWeek)
	}
	emptyMonth := emptyStats.Monthly[len(emptyStats.Monthly)-1]
	if emptyMonth.Healthy != nil || emptyMonth.Price != nil {
		t.Errorf("empty month stats = %+v, want no scores", emptyMonth)
	}
}
