package main

import (
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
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

func TestLeftoverDishesSplitPriceAfterTwoPlannedMeals(t *testing.T) {
	db, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "leftovers.db")+"?_foreign_keys=on")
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
	result, err := db.Exec(`INSERT INTO dishes
		(dish_name, dish_origin, dish_healthy_score, dish_price_score,
		 dish_seasonality, dish_leftovers, dish_added_time)
		VALUES ('Lasagna', 'Homecooked', 8, 6, 'all', 1, ?)`,
		time.Now().Format("2006-01-02"))
	if err != nil {
		t.Fatal(err)
	}
	dishID, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	today := time.Now().Format("2006-01-02")
	if _, err := db.Exec(`INSERT INTO planned_meals (planned_date, meal_type, dish_id)
		VALUES (?, 'Lunch', ?), (?, 'Dinner', ?)`, today, dishID, today, dishID); err != nil {
		t.Fatal(err)
	}

	app := &server{db: db}
	recorder := httptest.NewRecorder()
	app.stats(recorder, httptest.NewRequest("GET", "/api/stats", nil))
	if recorder.Code != 200 {
		t.Fatalf("stats returned %d: %s", recorder.Code, recorder.Body.String())
	}
	var got statistics
	if err := json.Unmarshal(recorder.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	week := got.Periods["week"]
	if week.Price == nil || *week.Price != 3 {
		t.Fatalf("leftover week price = %v, want 3", week.Price)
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

func TestSavePlanWithEmptySlots(t *testing.T) {
	tests := []struct {
		name       string
		lunch      string
		dinner     string
		wantStatus int
		wantMeals  int
	}{
		{"one empty slot", `"dishId":1`, `"empty":true`, 201, 1},
		{"both empty", `"empty":true`, `"empty":true`, 201, 0},
		{"unfinished slot", `"dishId":1`, `"empty":false`, 400, 0},
		{"empty with dish", `"dishId":1,"empty":true`, `"empty":true`, 400, 0},
		{"invalid dish rolls back", `"dishId":99999`, `"empty":true`, 400, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "plan.db")+"?_foreign_keys=on")
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			if err := initialize(db); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`DELETE FROM planned_meals; DELETE FROM dishes;
				INSERT INTO dishes (id, dish_name, dish_origin, dish_healthy_score, dish_price_score, dish_seasonality, dish_added_time)
				VALUES (1, 'Soup', 'Homecooked', 8, 4, 'all', '2020-01-01')`); err != nil {
				t.Fatal(err)
			}
			date := time.Now().Format("2006-01-02")
			body := `{"days":["` + date + `"],"meals":[{"date":"` + date + `","meal":"Lunch",` + tt.lunch +
				`},{"date":"` + date + `","meal":"Dinner",` + tt.dinner + `}]}`
			app := &server{db: db}
			recorder := httptest.NewRecorder()
			app.savePlan(recorder, httptest.NewRequest("POST", "/api/plan", strings.NewReader(body)))
			if recorder.Code != tt.wantStatus {
				t.Fatalf("save plan returned %d, want %d: %s", recorder.Code, tt.wantStatus, recorder.Body.String())
			}
			var count int
			if err := db.QueryRow(`SELECT COUNT(*) FROM planned_meals`).Scan(&count); err != nil {
				t.Fatal(err)
			}
			if count != tt.wantMeals {
				t.Fatalf("saved %d meals, want %d", count, tt.wantMeals)
			}
			statsResponse := httptest.NewRecorder()
			app.stats(statsResponse, httptest.NewRequest("GET", "/api/stats", nil))
			var got statistics
			if err := json.Unmarshal(statsResponse.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			week := got.Periods["week"]
			if week.Meals != tt.wantMeals {
				t.Fatalf("stats count = %d, want %d", week.Meals, tt.wantMeals)
			}
			if tt.wantMeals == 0 && (week.Healthy != nil || week.Price != nil) {
				t.Fatalf("empty plan has scores: %+v", week)
			}
			if tt.wantMeals == 1 && (week.Healthy == nil || *week.Healthy != 8 || week.Price == nil || *week.Price != 4) {
				t.Fatalf("one-meal scores = %+v, want health 8 and price 4", week)
			}
		})
	}
}

func TestReplacePlannedDayCanChangeDishOrLeaveSlotEmpty(t *testing.T) {
	db, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "replace-plan.db")+"?_foreign_keys=on")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := initialize(db); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DELETE FROM planned_meals; DELETE FROM dishes;
		INSERT INTO dishes (id, dish_name, dish_origin, dish_healthy_score, dish_price_score, dish_seasonality, dish_added_time)
		VALUES (1, 'Soup', 'Homecooked', 8, 4, 'all', '2020-01-01'),
		       (2, 'Salad', 'Homecooked', 7, 3, 'all', '2020-01-01')`); err != nil {
		t.Fatal(err)
	}
	date := time.Now().AddDate(0, 0, 21).Format("2006-01-02")
	if _, err := db.Exec(`INSERT INTO planned_meals (planned_date, meal_type, dish_id)
		VALUES (?, 'Lunch', 1), (?, 'Dinner', 1)`, date, date); err != nil {
		t.Fatal(err)
	}

	body := `{"replaceExisting":true,"days":["` + date + `"],"meals":[` +
		`{"date":"` + date + `","meal":"Lunch","dishId":2,"empty":false},` +
		`{"date":"` + date + `","meal":"Dinner","empty":true}]}`
	app := &server{db: db}
	recorder := httptest.NewRecorder()
	app.savePlan(recorder, httptest.NewRequest("POST", "/api/plan", strings.NewReader(body)))
	if recorder.Code != 201 {
		t.Fatalf("replace plan returned %d: %s", recorder.Code, recorder.Body.String())
	}
	var count int
	var dishID int64
	if err := db.QueryRow(`SELECT COUNT(*), COALESCE(MAX(dish_id), 0) FROM planned_meals WHERE planned_date=?`, date).Scan(&count, &dishID); err != nil {
		t.Fatal(err)
	}
	if count != 1 || dishID != 2 {
		t.Fatalf("replaced day has %d meals with dish %d, want one meal with dish 2", count, dishID)
	}
}

func TestConfigurationDefaultsPersistAndValidate(t *testing.T) {
	db, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "config.db")+"?_foreign_keys=on")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := initialize(db); err != nil {
		t.Fatal(err)
	}
	app := &server{db: db}

	requestConfig := func(method, body string) (int, configuration) {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(method, "/api/config", strings.NewReader(body))
		app.config(recorder, request)
		var got configuration
		if recorder.Code == 200 {
			if err := json.Unmarshal(recorder.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
		}
		return recorder.Code, got
	}

	status, defaults := requestConfig("GET", "")
	if status != 200 || defaults != defaultConfiguration() {
		t.Fatalf("default configuration = (%d, %+v), want (%d, %+v)", status, defaults, 200, defaultConfiguration())
	}
	status, _ = requestConfig("PUT", `{"healthyTarget":7,"priceTarget":4,"homecookedPercent":50,"processedPercent":30,"takeoutPercent":20}`)
	if status != 200 {
		t.Fatalf("valid configuration update returned %d", status)
	}
	if err := initialize(db); err != nil {
		t.Fatal(err)
	}
	status, updated := requestConfig("GET", "")
	want := configuration{HealthyTarget: 7, PriceTarget: 4, HomecookedPercent: 50, ProcessedPercent: 30, TakeoutPercent: 20}
	if status != 200 || updated != want {
		t.Fatalf("saved configuration = (%d, %+v), want (%d, %+v)", status, updated, 200, want)
	}

	status, _ = requestConfig("PUT", `{"healthyTarget":7,"priceTarget":4,"homecookedPercent":50,"processedPercent":30,"takeoutPercent":10}`)
	if status != 400 {
		t.Fatalf("configuration with percentages not totaling 100 returned %d, want 400", status)
	}
	status, afterInvalidUpdate := requestConfig("GET", "")
	if status != 200 || afterInvalidUpdate != want {
		t.Fatalf("invalid update changed configuration: (%d, %+v)", status, afterInvalidUpdate)
	}
}

func TestRecentLogLinesReturnsOnlyNewestEntries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.log")
	var content strings.Builder
	for i := 1; i <= 25; i++ {
		content.WriteString("entry ")
		content.WriteString(strconv.Itoa(i))
		content.WriteByte('\n')
	}
	if err := os.WriteFile(path, []byte(content.String()), 0600); err != nil {
		t.Fatal(err)
	}
	lines, err := recentLogLines(path, 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 20 || lines[0] != "entry 6" || lines[19] != "entry 25" {
		t.Fatalf("recent log lines = %d lines from %q through %q", len(lines), lines[0], lines[len(lines)-1])
	}
}

func TestConfigureLoggingPersistsWarningsAndErrorsOnly(t *testing.T) {
	previousLogger := slog.Default()
	defer slog.SetDefault(previousLogger)
	directory := filepath.Join(t.TempDir(), "logs")
	file, err := configureLogging(directory)
	if err != nil {
		t.Fatal(err)
	}
	slog.Info("informational message")
	slog.Warn("warning message")
	slog.Error("error message")
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	lines, err := recentLogLines(filepath.Join(directory, "app.log"), 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 {
		t.Fatalf("logged %d entries, want only warning and error", len(lines))
	}
	for i, wantLevel := range []string{"WARN", "ERROR"} {
		var entry struct {
			Level string `json:"level"`
		}
		if err := json.Unmarshal([]byte(lines[i]), &entry); err != nil {
			t.Fatal(err)
		}
		if entry.Level != wantLevel {
			t.Errorf("log entry %d has level %q, want %q", i, entry.Level, wantLevel)
		}
	}
}
