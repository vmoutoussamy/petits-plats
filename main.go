package main

import (
	"bufio"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

//go:embed static/* init/dishesHomecooked.json init/dishesProcessed.json init/dishesTakeout.json
var assets embed.FS

var initializeMu sync.Mutex

type Dish struct {
	ID             int64  `json:"id"`
	Name           string `json:"dishName"`
	Description    string `json:"dishDescription"`
	Origin         string `json:"dishOrigin"`
	HealthyScore   int    `json:"dishHealthyScore"`
	PriceScore     int    `json:"dishPriceScore"`
	Seasonality    string `json:"dishSeasonality"`
	Leftovers      bool   `json:"dishLeftovers"`
	Vegetarian     bool   `json:"dishVege"`
	Favorite       bool   `json:"dishFavorite"`
	AddedTime      string `json:"dishAddedTime"`
	Recurrence     string `json:"dishRecurrence"`
	Weekend        bool   `json:"dishWeekend"`
	HistoryEntries int    `json:"historyEntries"`
}

type meal struct {
	Date     string  `json:"date"`
	Meal     string  `json:"meal"`
	DishID   int64   `json:"dishId"`
	DishName string  `json:"dishName"`
	Origin   string  `json:"dishOrigin"`
	Healthy  int     `json:"dishHealthyScore"`
	Price    float64 `json:"dishPriceScore"`
}

type legacyDishFile struct {
	Dishes []legacyDish `json:"dishes"`
}

type legacyDish struct {
	Name        string       `json:"dishName"`
	Description string       `json:"dishDescription"`
	DateAdded   string       `json:"dateAdded"`
	Occurrences []occurrence `json:"occurence"`
	Origin      string       `json:"dishOrigin"`
	Price       int          `json:"dishPrice"`
	Healthiness int          `json:"dishHealthiness"`
	Seasonality string       `json:"dishSeasonality"`
	Leftovers   bool         `json:"dishLeftovers"`
	Vegetarian  bool         `json:"dishVege"`
	Favorite    bool         `json:"dishFavorite"`
	Recurrence  string       `json:"recurrent"`
	Weekend     bool         `json:"dishWeekend"`
}

type occurrence struct {
	Date string `json:"date"`
	Meal string `json:"meal"`
}

type server struct {
	db     *sql.DB
	logDir string
}

type configuration struct {
	HealthyTarget     int `json:"healthyTarget"`
	PriceTarget       int `json:"priceTarget"`
	HomecookedPercent int `json:"homecookedPercent"`
	ProcessedPercent  int `json:"processedPercent"`
	TakeoutPercent    int `json:"takeoutPercent"`
}

func main() {
	logFile, err := configureLogging("logs")
	if err != nil {
		fmt.Fprintf(os.Stderr, "configure application logging: %v\n", err)
		os.Exit(1)
	}
	defer logFile.Close()

	dbPath := os.Getenv("PETITS_PLATS_DB")
	if dbPath == "" {
		dbPath = "petits-plats.db"
	}
	if dir := filepath.Dir(dbPath); dir != "." {
		if err := os.MkdirAll(dir, 0755); err != nil {
			slog.Error("create database directory", "error", err)
			os.Exit(1)
		}
	}
	db, err := sql.Open("sqlite3", dbPath+"?_foreign_keys=on&_journal_mode=WAL&_busy_timeout=5000")
	if err != nil {
		slog.Error("open database", "error", err)
		os.Exit(1)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	if err := initialize(db); err != nil {
		slog.Error("initialize database", "error", err)
		os.Exit(1)
	}

	app := &server{db: db, logDir: "logs"}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/dishes", app.dishes)
	mux.HandleFunc("/api/dishes/", app.dish)
	mux.HandleFunc("/api/meals", app.meals)
	mux.HandleFunc("/api/plan", app.savePlan)
	mux.HandleFunc("/api/stats", app.stats)
	mux.HandleFunc("/api/config", app.config)
	mux.HandleFunc("/api/logs", app.logs)
	staticFiles, err := fs.Sub(assets, "static")
	if err != nil {
		slog.Error("load static assets", "error", err)
		os.Exit(1)
	}
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.FS(staticFiles))))
	index, err := assets.ReadFile("static/index.html")
	if err != nil {
		slog.Error("load application page", "error", err)
		os.Exit(1)
	}
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(index)
	})

	addr := os.Getenv("PETITS_PLATS_ADDR")
	if addr == "" {
		addr = "0.0.0.0:8080"
	}
	slog.Info("petits-plats listening", "address", addr)
	if err := http.ListenAndServe(addr, withHeaders(mux)); err != nil {
		slog.Error("HTTP server stopped", "error", err)
		os.Exit(1)
	}
}

func configureLogging(directory string) (*os.File, error) {
	if err := os.MkdirAll(directory, 0755); err != nil {
		return nil, fmt.Errorf("create log directory: %w", err)
	}
	file, err := os.OpenFile(filepath.Join(directory, "app.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return nil, fmt.Errorf("open application log: %w", err)
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(file, &slog.HandlerOptions{Level: slog.LevelWarn})))
	return file, nil
}

func initialize(db *sql.DB) error {
	initializeMu.Lock()
	defer initializeMu.Unlock()

	const schema = `
CREATE TABLE IF NOT EXISTS dishes (
	id INTEGER PRIMARY KEY,
	dish_name TEXT NOT NULL CHECK(length(dish_name) BETWEEN 1 AND 80),
	dish_description TEXT NOT NULL DEFAULT '' CHECK(length(dish_description) <= 280),
	dish_origin TEXT NOT NULL CHECK(dish_origin IN ('Homecooked', 'Processed', 'Takeout')),
	dish_healthy_score INTEGER NOT NULL CHECK(dish_healthy_score BETWEEN 1 AND 10),
	dish_price_score INTEGER NOT NULL CHECK(dish_price_score BETWEEN 1 AND 10),
	dish_seasonality TEXT NOT NULL,
	dish_leftovers INTEGER NOT NULL DEFAULT 0,
	dish_vege INTEGER NOT NULL DEFAULT 0,
	dish_favorite INTEGER NOT NULL DEFAULT 0,
	dish_added_time TEXT NOT NULL,
	dish_recurrence TEXT NOT NULL DEFAULT '' CHECK(dish_recurrence IN ('', 'weekly', 'bi-weekly', 'monthly')),
	dish_weekend INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS planned_meals (
	id INTEGER PRIMARY KEY,
	planned_date TEXT NOT NULL,
	meal_type TEXT NOT NULL CHECK(meal_type IN ('Lunch', 'Dinner')),
	dish_id INTEGER NOT NULL REFERENCES dishes(id) ON DELETE RESTRICT
);
CREATE INDEX IF NOT EXISTS planned_meals_date_idx ON planned_meals(planned_date);
CREATE INDEX IF NOT EXISTS planned_meals_dish_idx ON planned_meals(dish_id);
CREATE TABLE IF NOT EXISTS app_metadata (
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL
);
`
	if _, err := db.Exec(schema); err != nil {
		return fmt.Errorf("create database schema: %w", err)
	}
	defaults := defaultConfiguration()
	for key, value := range map[string]int{
		"healthy_target":     defaults.HealthyTarget,
		"price_target":       defaults.PriceTarget,
		"homecooked_percent": defaults.HomecookedPercent,
		"processed_percent":  defaults.ProcessedPercent,
		"takeout_percent":    defaults.TakeoutPercent,
	} {
		if _, err := db.Exec(`INSERT OR IGNORE INTO app_metadata (key, value) VALUES (?, ?)`, key, strconv.Itoa(value)); err != nil {
			return fmt.Errorf("initialize configuration %s: %w", key, err)
		}
	}

	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("begin seed import: %w", err)
	}
	defer tx.Rollback()

	var initialized string
	err = tx.QueryRow(`SELECT value FROM app_metadata WHERE key = 'initialized'`).Scan(&initialized)
	if err == nil {
		if err := tx.Rollback(); err != nil {
			return fmt.Errorf("rollback completed initialization: %w", err)
		}
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("check initialization state: %w", err)
	}

	var count int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM dishes`).Scan(&count); err != nil {
		return fmt.Errorf("count dishes: %w", err)
	}
	if count != 0 {
		if _, err := tx.Exec(`INSERT INTO app_metadata (key, value) VALUES ('initialized', 'true')`); err != nil {
			return fmt.Errorf("mark database initialized: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit initialization state: %w", err)
		}
		return nil
	}

	for _, file := range []string{"init/dishesHomecooked.json", "init/dishesProcessed.json", "init/dishesTakeout.json"} {
		data, err := assets.ReadFile(file)
		if err != nil {
			return fmt.Errorf("read seed file %s: %w", file, err)
		}
		var legacy legacyDishFile
		if err := json.Unmarshal(data, &legacy); err != nil {
			return fmt.Errorf("decode seed file %s: %w", file, err)
		}
		for _, raw := range legacy.Dishes {
			d := Dish{
				Name:         strings.TrimSpace(raw.Name),
				Description:  strings.TrimSpace(raw.Description),
				Origin:       normalizeOrigin(raw.Origin),
				HealthyScore: raw.Healthiness,
				PriceScore:   raw.Price,
				Seasonality:  normalizeSeasonality(raw.Seasonality),
				Leftovers:    raw.Leftovers,
				Vegetarian:   raw.Vegetarian,
				Favorite:     raw.Favorite,
				AddedTime:    raw.DateAdded,
				Recurrence:   normalizeRecurrence(raw.Recurrence),
				Weekend:      raw.Weekend,
			}
			if d.HealthyScore < 1 || d.HealthyScore > 10 {
				d.HealthyScore = 5
			}
			if d.PriceScore < 1 || d.PriceScore > 10 {
				d.PriceScore = 5
			}
			if _, err := validateDish(&d); err != nil {
				return fmt.Errorf("invalid seeded dish %q in %s: %w", raw.Name, file, err)
			}
			result, err := tx.Exec(`INSERT INTO dishes
				(dish_name, dish_description, dish_origin, dish_healthy_score, dish_price_score,
				dish_seasonality, dish_leftovers, dish_vege, dish_favorite, dish_added_time,
				dish_recurrence, dish_weekend)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				d.Name, d.Description, d.Origin, d.HealthyScore, d.PriceScore, d.Seasonality,
				d.Leftovers, d.Vegetarian, d.Favorite, d.AddedTime, d.Recurrence, d.Weekend)
			if err != nil {
				return fmt.Errorf("insert seeded dish %q: %w", d.Name, err)
			}
			id, err := result.LastInsertId()
			if err != nil {
				return fmt.Errorf("get seeded dish id: %w", err)
			}
			for _, entry := range raw.Occurrences {
				if _, err := time.Parse("2006-01-02", entry.Date); err != nil {
					return fmt.Errorf("invalid history date %q for %q: %w", entry.Date, d.Name, err)
				}
				if entry.Meal != "Lunch" && entry.Meal != "Dinner" {
					return fmt.Errorf("invalid history meal %q for %q", entry.Meal, d.Name)
				}
				if _, err := tx.Exec(`INSERT INTO planned_meals (planned_date, meal_type, dish_id) VALUES (?, ?, ?)`,
					entry.Date, entry.Meal, id); err != nil {
					return fmt.Errorf("import history for %q: %w", d.Name, err)
				}
			}
		}
	}
	if _, err := tx.Exec(`INSERT INTO app_metadata (key, value) VALUES ('initialized', 'true')`); err != nil {
		return fmt.Errorf("mark database initialized: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit seed import: %w", err)
	}
	return nil
}

func normalizeOrigin(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "homecooked":
		return "Homecooked"
	case "processed":
		return "Processed"
	case "takeout":
		return "Takeout"
	default:
		return strings.TrimSpace(value)
	}
}

func normalizeRecurrence(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "false" || value == "none" {
		return ""
	}
	return value
}

func normalizeSeasonality(value string) string {
	lower := strings.ToLower(strings.TrimSpace(value))
	if lower == "all" {
		return "all"
	}
	for _, season := range []string{"winter", "spring", "summer", "autumn"} {
		if strings.Contains(lower, season) {
			return season
		}
	}
	return "all"
}

func validateDish(d *Dish) (int, error) {
	d.Name = strings.TrimSpace(d.Name)
	d.Description = strings.TrimSpace(d.Description)
	d.Origin = normalizeOrigin(d.Origin)
	d.Seasonality = normalizeSeasonality(d.Seasonality)
	d.Recurrence = normalizeRecurrence(d.Recurrence)
	if d.Name == "" || len([]rune(d.Name)) > 80 {
		return http.StatusBadRequest, errors.New("dish name must be between 1 and 80 characters")
	}
	if len([]rune(d.Description)) > 280 {
		return http.StatusBadRequest, errors.New("description must be 280 characters or fewer")
	}
	if d.Origin != "Homecooked" && d.Origin != "Processed" && d.Origin != "Takeout" {
		return http.StatusBadRequest, errors.New("origin must be Homecooked, Processed, or Takeout")
	}
	if d.HealthyScore < 1 || d.HealthyScore > 10 || d.PriceScore < 1 || d.PriceScore > 10 {
		return http.StatusBadRequest, errors.New("health and price scores must be between 1 and 10")
	}
	if d.Recurrence != "" && d.Recurrence != "weekly" && d.Recurrence != "bi-weekly" && d.Recurrence != "monthly" {
		return http.StatusBadRequest, errors.New("recurrence must be weekly, bi-weekly, or monthly")
	}
	if d.AddedTime == "" {
		d.AddedTime = time.Now().Format("2006-01-02")
	}
	if _, err := time.Parse("2006-01-02", d.AddedTime); err != nil {
		return http.StatusBadRequest, errors.New("added date must use YYYY-MM-DD format")
	}
	return http.StatusOK, nil
}

func (s *server) dishes(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		rows, err := s.db.Query(`SELECT d.id, d.dish_name, d.dish_description, d.dish_origin,
			d.dish_healthy_score, d.dish_price_score, d.dish_seasonality, d.dish_leftovers,
			d.dish_vege, d.dish_favorite, d.dish_added_time, d.dish_recurrence, d.dish_weekend,
			(SELECT COUNT(*) FROM planned_meals p WHERE p.dish_id = d.id)
			FROM dishes d ORDER BY d.dish_added_time DESC, d.id DESC`)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "load dishes")
			return
		}
		defer rows.Close()
		result := make([]Dish, 0)
		for rows.Next() {
			var d Dish
			if err := rows.Scan(&d.ID, &d.Name, &d.Description, &d.Origin, &d.HealthyScore,
				&d.PriceScore, &d.Seasonality, &d.Leftovers, &d.Vegetarian, &d.Favorite,
				&d.AddedTime, &d.Recurrence, &d.Weekend, &d.HistoryEntries); err != nil {
				writeError(w, http.StatusInternalServerError, "read dishes")
				return
			}
			result = append(result, d)
		}
		if err := rows.Err(); err != nil {
			writeError(w, http.StatusInternalServerError, "read dishes")
			return
		}
		writeJSON(w, http.StatusOK, result)
	case http.MethodPost:
		var d Dish
		if !decodeJSON(w, r, &d) {
			return
		}
		if status, err := validateDish(&d); err != nil {
			writeError(w, status, err.Error())
			return
		}
		result, err := s.db.Exec(`INSERT INTO dishes
			(dish_name, dish_description, dish_origin, dish_healthy_score, dish_price_score,
			dish_seasonality, dish_leftovers, dish_vege, dish_favorite, dish_added_time,
			dish_recurrence, dish_weekend) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			d.Name, d.Description, d.Origin, d.HealthyScore, d.PriceScore, d.Seasonality,
			d.Leftovers, d.Vegetarian, d.Favorite, d.AddedTime, d.Recurrence, d.Weekend)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "save dish")
			return
		}
		d.ID, err = result.LastInsertId()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "save dish")
			return
		}
		writeJSON(w, http.StatusCreated, d)
	default:
		methodNotAllowed(w)
	}
}

func (s *server) dish(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/api/dishes/"), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusBadRequest, "invalid dish id")
		return
	}
	switch r.Method {
	case http.MethodPut:
		var d Dish
		if !decodeJSON(w, r, &d) {
			return
		}
		if status, err := validateDish(&d); err != nil {
			writeError(w, status, err.Error())
			return
		}
		result, err := s.db.Exec(`UPDATE dishes SET dish_name=?, dish_description=?, dish_origin=?,
			dish_healthy_score=?, dish_price_score=?, dish_seasonality=?, dish_leftovers=?,
			dish_vege=?, dish_favorite=?, dish_added_time=?, dish_recurrence=?, dish_weekend=?
			WHERE id=?`, d.Name, d.Description, d.Origin, d.HealthyScore, d.PriceScore,
			d.Seasonality, d.Leftovers, d.Vegetarian, d.Favorite, d.AddedTime, d.Recurrence,
			d.Weekend, id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "update dish")
			return
		}
		changed, err := result.RowsAffected()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "update dish")
			return
		}
		if changed == 0 {
			writeError(w, http.StatusNotFound, "dish not found")
			return
		}
		d.ID = id
		writeJSON(w, http.StatusOK, d)
	case http.MethodDelete:
		result, err := s.db.Exec(`DELETE FROM dishes WHERE id=?`, id)
		if err != nil {
			writeError(w, http.StatusConflict, "dish is part of meal history and cannot be deleted")
			return
		}
		changed, err := result.RowsAffected()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "delete dish")
			return
		}
		if changed == 0 {
			writeError(w, http.StatusNotFound, "dish not found")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		methodNotAllowed(w)
	}
}

func (s *server) meals(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	query := `SELECT p.planned_date, p.meal_type, d.id, d.dish_name, d.dish_origin,
		d.dish_healthy_score,
		CASE WHEN d.dish_leftovers=1 AND
			(SELECT COUNT(*) FROM planned_meals pm WHERE pm.dish_id=d.id) >= 2
			THEN d.dish_price_score/2.0 ELSE d.dish_price_score*1.0 END
		FROM planned_meals p JOIN dishes d ON d.id=p.dish_id`
	args := []any{}
	from, to := r.URL.Query().Get("from"), r.URL.Query().Get("to")
	if from != "" {
		if _, err := time.Parse("2006-01-02", from); err != nil {
			writeError(w, http.StatusBadRequest, "from must use YYYY-MM-DD format")
			return
		}
		query += ` WHERE p.planned_date >= ?`
		args = append(args, from)
		if to != "" {
			if _, err := time.Parse("2006-01-02", to); err != nil {
				writeError(w, http.StatusBadRequest, "to must use YYYY-MM-DD format")
				return
			}
			query += ` AND p.planned_date <= ?`
			args = append(args, to)
		}
	}
	query += ` ORDER BY p.planned_date, p.meal_type, p.id`
	rows, err := s.db.Query(query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "load meals")
		return
	}
	defer rows.Close()
	result := make([]meal, 0)
	for rows.Next() {
		var m meal
		if err := rows.Scan(&m.Date, &m.Meal, &m.DishID, &m.DishName, &m.Origin, &m.Healthy, &m.Price); err != nil {
			writeError(w, http.StatusInternalServerError, "read meals")
			return
		}
		result = append(result, m)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "read meals")
		return
	}
	writeJSON(w, http.StatusOK, result)
}

type planRequest struct {
	Days            []string `json:"days"`
	ReplaceExisting bool     `json:"replaceExisting"`
	Meals           []struct {
		Date   string `json:"date"`
		Meal   string `json:"meal"`
		DishID *int64 `json:"dishId"`
		Empty  bool   `json:"empty"`
	} `json:"meals"`
}

func (s *server) savePlan(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	var request planRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if len(request.Days) == 0 || len(request.Days) > 15 {
		writeError(w, http.StatusBadRequest, "select between 1 and 15 planning days")
		return
	}
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	lastAllowed := today.AddDate(0, 0, 14)
	selected := make(map[string]bool, len(request.Days))
	for _, date := range request.Days {
		parsed, err := time.ParseInLocation("2006-01-02", date, time.Local)
		if err != nil || parsed.Before(today) || (!request.ReplaceExisting && parsed.After(lastAllowed)) {
			writeError(w, http.StatusBadRequest, "planning dates must be today through 14 days from today")
			return
		}
		if selected[date] {
			writeError(w, http.StatusBadRequest, "planning dates must be unique")
			return
		}
		selected[date] = true
	}
	if len(request.Meals) != len(request.Days)*2 {
		writeError(w, http.StatusBadRequest, "each selected day needs one lunch and one dinner")
		return
	}
	seen := make(map[string]bool)
	for _, item := range request.Meals {
		key := item.Date + "/" + item.Meal
		if !selected[item.Date] || (item.Meal != "Lunch" && item.Meal != "Dinner") || seen[key] ||
			(item.Empty && item.DishID != nil) || (!item.Empty && (item.DishID == nil || *item.DishID < 1)) {
			writeError(w, http.StatusBadRequest, "plan contains an invalid or duplicate meal")
			return
		}
		seen[key] = true
	}
	for date := range selected {
		if !seen[date+"/Lunch"] || !seen[date+"/Dinner"] {
			writeError(w, http.StatusBadRequest, "each selected day needs one lunch and one dinner")
			return
		}
	}

	tx, err := s.db.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "start plan save")
		return
	}
	defer tx.Rollback()
	for date := range selected {
		var count int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM planned_meals WHERE planned_date=?`, date).Scan(&count); err != nil {
			writeError(w, http.StatusInternalServerError, "check planned dates")
			return
		}
		if request.ReplaceExisting && count == 0 {
			writeError(w, http.StatusConflict, "one of these dates no longer has planned meals")
			return
		}
		if !request.ReplaceExisting && count > 0 {
			writeError(w, http.StatusConflict, "one of these dates already has planned meals")
			return
		}
		if request.ReplaceExisting {
			if _, err := tx.Exec(`DELETE FROM planned_meals WHERE planned_date=?`, date); err != nil {
				writeError(w, http.StatusInternalServerError, "replace planned meals")
				return
			}
		}
	}
	for _, item := range request.Meals {
		if item.Empty {
			continue
		}
		if _, err := tx.Exec(`INSERT INTO planned_meals (planned_date, meal_type, dish_id) VALUES (?, ?, ?)`,
			item.Date, item.Meal, *item.DishID); err != nil {
			writeError(w, http.StatusBadRequest, "could not save plan: check that every dish exists")
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "save plan")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"status": "saved"})
}

type periodStats struct {
	Healthy *int `json:"healthy"`
	Price   *int `json:"price"`
	Meals   int  `json:"meals"`
}

type statistics struct {
	Periods map[string]periodStats `json:"periods"`
	Monthly []struct {
		Month   string `json:"month"`
		Healthy *int   `json:"healthy"`
		Price   *int   `json:"price"`
	} `json:"monthly"`
}

func (s *server) stats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	periodStarts := map[string]time.Time{
		"week":      today.AddDate(0, 0, -6),
		"month":     today.AddDate(0, -1, 0),
		"sixMonths": today.AddDate(0, -6, 0),
		"year":      today.AddDate(-1, 0, 0),
	}
	result := statistics{Periods: make(map[string]periodStats)}
	for key, start := range periodStarts {
		var stat periodStats
		var healthy, price sql.NullInt64
		err := s.db.QueryRow(`SELECT CAST(ROUND(AVG(d.dish_healthy_score)) AS INTEGER),
			CAST(ROUND(AVG(
				CASE WHEN d.dish_leftovers=1 AND
					(SELECT COUNT(*) FROM planned_meals pm WHERE pm.dish_id=d.id) >= 2
					THEN d.dish_price_score/2.0 ELSE d.dish_price_score*1.0 END
			)) AS INTEGER), COUNT(*)
			FROM planned_meals p JOIN dishes d ON d.id=p.dish_id
			WHERE p.planned_date >= ? AND p.planned_date <= ?`,
			start.Format("2006-01-02"), today.Format("2006-01-02")).Scan(&healthy, &price, &stat.Meals)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "load statistics")
			return
		}
		if healthy.Valid {
			score := int(healthy.Int64)
			stat.Healthy = &score
		}
		if price.Valid {
			score := int(price.Int64)
			stat.Price = &score
		}
		result.Periods[key] = stat
	}
	for i := 5; i >= 0; i-- {
		start := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, today.Location()).AddDate(0, -i, 0)
		end := start.AddDate(0, 1, 0)
		var stat periodStats
		var healthy, price sql.NullInt64
		err := s.db.QueryRow(`SELECT CAST(ROUND(AVG(d.dish_healthy_score)) AS INTEGER),
			CAST(ROUND(AVG(
				CASE WHEN d.dish_leftovers=1 AND
					(SELECT COUNT(*) FROM planned_meals pm WHERE pm.dish_id=d.id) >= 2
					THEN d.dish_price_score/2.0 ELSE d.dish_price_score*1.0 END
			)) AS INTEGER), COUNT(*)
			FROM planned_meals p JOIN dishes d ON d.id=p.dish_id
			WHERE p.planned_date >= ? AND p.planned_date < ?`,
			start.Format("2006-01-02"), end.Format("2006-01-02")).Scan(&healthy, &price, &stat.Meals)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "load monthly statistics")
			return
		}
		if healthy.Valid {
			score := int(healthy.Int64)
			stat.Healthy = &score
		}
		if price.Valid {
			score := int(price.Int64)
			stat.Price = &score
		}
		result.Monthly = append(result.Monthly, struct {
			Month   string `json:"month"`
			Healthy *int   `json:"healthy"`
			Price   *int   `json:"price"`
		}{Month: start.Format("2006-01"), Healthy: stat.Healthy, Price: stat.Price})
	}
	writeJSON(w, http.StatusOK, result)
}

func defaultConfiguration() configuration {
	return configuration{
		HealthyTarget:     5,
		PriceTarget:       5,
		HomecookedPercent: 60,
		ProcessedPercent:  25,
		TakeoutPercent:    15,
	}
}

func validateConfiguration(config configuration) error {
	if config.HealthyTarget < 1 || config.HealthyTarget > 10 || config.PriceTarget < 1 || config.PriceTarget > 10 {
		return errors.New("health and price targets must be between 1 and 10")
	}
	if config.HomecookedPercent < 0 || config.HomecookedPercent > 100 ||
		config.ProcessedPercent < 0 || config.ProcessedPercent > 100 ||
		config.TakeoutPercent < 0 || config.TakeoutPercent > 100 ||
		config.HomecookedPercent+config.ProcessedPercent+config.TakeoutPercent != 100 {
		return errors.New("suggestion percentages must be non-negative and total 100")
	}
	return nil
}

func (s *server) loadConfiguration() (configuration, error) {
	config := configuration{}
	for key, destination := range map[string]*int{
		"healthy_target":     &config.HealthyTarget,
		"price_target":       &config.PriceTarget,
		"homecooked_percent": &config.HomecookedPercent,
		"processed_percent":  &config.ProcessedPercent,
		"takeout_percent":    &config.TakeoutPercent,
	} {
		var value string
		if err := s.db.QueryRow(`SELECT value FROM app_metadata WHERE key = ?`, key).Scan(&value); err != nil {
			return configuration{}, fmt.Errorf("load configuration %s: %w", key, err)
		}
		parsed, err := strconv.Atoi(value)
		if err != nil {
			return configuration{}, fmt.Errorf("parse configuration %s: %w", key, err)
		}
		*destination = parsed
	}
	if err := validateConfiguration(config); err != nil {
		return configuration{}, fmt.Errorf("invalid stored configuration: %w", err)
	}
	return config, nil
}

func (s *server) config(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		config, err := s.loadConfiguration()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "load configuration")
			return
		}
		writeJSON(w, http.StatusOK, config)
	case http.MethodPut:
		var config configuration
		if !decodeJSON(w, r, &config) {
			return
		}
		if err := validateConfiguration(config); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		tx, err := s.db.Begin()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "save configuration")
			return
		}
		defer tx.Rollback()
		for key, value := range map[string]int{
			"healthy_target":     config.HealthyTarget,
			"price_target":       config.PriceTarget,
			"homecooked_percent": config.HomecookedPercent,
			"processed_percent":  config.ProcessedPercent,
			"takeout_percent":    config.TakeoutPercent,
		} {
			if _, err := tx.Exec(`INSERT INTO app_metadata (key, value) VALUES (?, ?)
				ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, strconv.Itoa(value)); err != nil {
				writeError(w, http.StatusInternalServerError, "save configuration")
				return
			}
		}
		if err := tx.Commit(); err != nil {
			writeError(w, http.StatusInternalServerError, "save configuration")
			return
		}
		writeJSON(w, http.StatusOK, config)
	default:
		methodNotAllowed(w)
	}
}

func (s *server) logs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	directory := s.logDir
	if directory == "" {
		directory = "logs"
	}
	lines, err := recentLogLines(filepath.Join(directory, "app.log"), 20)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "load application logs")
		return
	}
	writeJSON(w, http.StatusOK, lines)
}

func recentLogLines(path string, limit int) ([]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open application log: %w", err)
	}
	defer file.Close()

	lines := make([]string, 0, limit)
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if len(lines) == limit {
			copy(lines, lines[1:])
			lines[len(lines)-1] = line
		} else {
			lines = append(lines, line)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read application log: %w", err)
	}
	return lines, nil
}

func decodeJSON(w http.ResponseWriter, r *http.Request, destination any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return false
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeError(w, http.StatusBadRequest, "request body must contain one JSON value")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		slog.Error("encode HTTP response", "error", err)
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func methodNotAllowed(w http.ResponseWriter) {
	w.Header().Set("Allow", "GET, POST, PUT, DELETE")
	writeError(w, http.StatusMethodNotAllowed, "method not allowed")
}

func withHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		recorder := &statusRecorder{ResponseWriter: w}
		next.ServeHTTP(recorder, r)
		if recorder.status >= http.StatusInternalServerError {
			slog.Error("HTTP request failed", "method", r.Method, "path", r.URL.Path, "status", recorder.status)
		} else if recorder.status >= http.StatusBadRequest {
			slog.Warn("HTTP request rejected", "method", r.Method, "path", r.URL.Path, "status", recorder.status)
		}
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	if r.status != 0 {
		return
	}
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Write(data []byte) (int, error) {
	if r.status == 0 {
		r.WriteHeader(http.StatusOK)
	}
	return r.ResponseWriter.Write(data)
}
