package main

import (
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed web/* dishesHomecooked.json dishesProcessed.json dishesTakeout.json
var appFiles embed.FS

func main() {
	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = "petits-plats.db"
	}
	if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil && filepath.Dir(dbPath) != "." {
		log.Fatal(err)
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	store := &Store{db: db}
	if err := store.init(); err != nil {
		log.Fatal(err)
	}
	if err := store.seed(); err != nil {
		log.Fatal(err)
	}
	static, err := fs.Sub(appFiles, "web")
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServer(http.FS(static)))
	mux.HandleFunc("GET /api/dishes", store.handleDishes)
	mux.HandleFunc("POST /api/dishes", store.handleCreateDish)
	mux.HandleFunc("PUT /api/dishes/{id}", store.handleUpdateDish)
	mux.HandleFunc("DELETE /api/dishes/{id}", store.handleDeleteDish)
	mux.HandleFunc("GET /api/calendar", store.handleCalendar)
	mux.HandleFunc("POST /api/suggestions", store.handleSuggestions)
	mux.HandleFunc("POST /api/plan", store.handleSavePlan)
	mux.HandleFunc("GET /api/stats", store.handleStats)

	address := os.Getenv("LISTEN_ADDR")
	if address == "" {
		address = "127.0.0.1:8080"
	}
	log.Printf("petits-plats listening at http://%s", address)
	log.Fatal(http.ListenAndServe(address, mux))
}

type Store struct {
	db *sql.DB
}

func (s *Store) init() error {
	_, err := s.db.Exec(`
		PRAGMA foreign_keys = ON;
		CREATE TABLE IF NOT EXISTS dishes (
			id INTEGER PRIMARY KEY,
			name TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			origin TEXT NOT NULL CHECK(origin IN ('Homecooked','Processed','Takeout')),
			healthy_score INTEGER NOT NULL CHECK(healthy_score BETWEEN 1 AND 5),
			price_score INTEGER NOT NULL CHECK(price_score BETWEEN 1 AND 5),
			time_score INTEGER NOT NULL CHECK(time_score BETWEEN 1 AND 5),
			seasonality TEXT NOT NULL DEFAULT 'all',
			leftovers INTEGER NOT NULL DEFAULT 0,
			vegetarian INTEGER NOT NULL DEFAULT 0,
			favorite INTEGER NOT NULL DEFAULT 0,
			added_at TEXT NOT NULL,
			recurrence TEXT NOT NULL DEFAULT '',
			weekend INTEGER NOT NULL DEFAULT 0
		);
		CREATE TABLE IF NOT EXISTS plans (
			id INTEGER PRIMARY KEY,
			dish_id INTEGER NOT NULL REFERENCES dishes(id) ON DELETE CASCADE,
			meal_date TEXT NOT NULL,
			meal TEXT NOT NULL CHECK(meal IN ('Lunch','Dinner')),
			UNIQUE(meal_date, meal)
		);
		CREATE INDEX IF NOT EXISTS plans_date_idx ON plans(meal_date);
	`)
	return err
}

func (s *Store) seed() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var count int
	if err := tx.QueryRow("SELECT COUNT(*) FROM dishes").Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	for _, file := range []string{"dishesHomecooked.json", "dishesProcessed.json", "dishesTakeout.json"} {
		data, err := appFiles.ReadFile(file)
		if err != nil {
			return fmt.Errorf("read seed file %s: %w", file, err)
		}
		var payload struct {
			Dishes []seedDish `json:"dishes"`
		}
		if err := json.Unmarshal(data, &payload); err != nil {
			return fmt.Errorf("decode seed file %s: %w", file, err)
		}
		for _, d := range payload.Dishes {
			dish := d.toDish()
			if err := validateDish(dish); err != nil {
				return fmt.Errorf("invalid seed dish %q: %w", dish.Name, err)
			}
			result, err := tx.Exec(`INSERT INTO dishes(name,description,origin,healthy_score,price_score,time_score,seasonality,leftovers,vegetarian,favorite,added_at,recurrence,weekend)
				VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`, dish.Name, dish.Description, dish.Origin, dish.HealthyScore, dish.PriceScore, dish.TimeScore, dish.Seasonality, boolInt(dish.Leftovers), boolInt(dish.Vegetarian), boolInt(dish.Favorite), dish.AddedAt, dish.Recurrence, boolInt(dish.Weekend))
			if err != nil {
				return err
			}
			id, err := result.LastInsertId()
			if err != nil {
				return err
			}
			for _, occurrence := range d.Occurrences {
				date, err := time.Parse("2006-01-02", occurrence.Date)
				if err != nil {
					return fmt.Errorf("invalid occurrence date for %q: %w", dish.Name, err)
				}
				meal := canonicalMeal(occurrence.Meal)
				if meal == "" {
					return fmt.Errorf("invalid occurrence meal %q for %q", occurrence.Meal, dish.Name)
				}
				if _, err := tx.Exec("INSERT OR IGNORE INTO plans(dish_id, meal_date, meal) VALUES(?,?,?)", id, date.Format("2006-01-02"), meal); err != nil {
					return err
				}
			}
		}
	}
	return tx.Commit()
}

type seedDish struct {
	Name         string           `json:"dishName"`
	Description  string           `json:"dishDescription"`
	AddedAt      string           `json:"dateAdded"`
	Occurrences  []seedOccurrence `json:"occurence"`
	Origin       string           `json:"dishOrigin"`
	TimeScore    int              `json:"dishTime"`
	PriceScore   int              `json:"dishPrice"`
	HealthyScore int              `json:"dishHealthiness"`
	Seasonality  string           `json:"dishSeasonality"`
	Leftovers    bool             `json:"dishLeftovers"`
	Vegetarian   bool             `json:"dishVege"`
	Favorite     bool             `json:"dishFavorite"`
	Recurrence   string           `json:"recurrent"`
}

type seedOccurrence struct {
	Date string `json:"date"`
	Meal string `json:"meal"`
}

func (d seedDish) toDish() Dish {
	season := strings.ToLower(strings.TrimSpace(d.Seasonality))
	if strings.Contains(season, ",") {
		parts := strings.Split(season, ",")
		season = strings.TrimSpace(parts[len(parts)-1])
	}
	return Dish{
		Name: d.Name, Description: d.Description, Origin: canonicalOrigin(d.Origin),
		HealthyScore: clampScore(d.HealthyScore), PriceScore: clampScore(d.PriceScore),
		TimeScore: clampScore(d.TimeScore), Seasonality: season, Leftovers: d.Leftovers,
		Vegetarian: d.Vegetarian, Favorite: d.Favorite, AddedAt: d.AddedAt,
		Recurrence: canonicalRecurrence(d.Recurrence),
	}
}

func (s *Store) insertDish(d Dish) (sql.Result, error) {
	return s.db.Exec(`INSERT INTO dishes(name,description,origin,healthy_score,price_score,time_score,seasonality,leftovers,vegetarian,favorite,added_at,recurrence,weekend)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`, d.Name, d.Description, d.Origin, d.HealthyScore, d.PriceScore, d.TimeScore, d.Seasonality, boolInt(d.Leftovers), boolInt(d.Vegetarian), boolInt(d.Favorite), d.AddedAt, d.Recurrence, boolInt(d.Weekend))
}

type Dish struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	Origin       string `json:"origin"`
	HealthyScore int    `json:"healthyScore"`
	PriceScore   int    `json:"priceScore"`
	TimeScore    int    `json:"timeScore"`
	Seasonality  string `json:"seasonality"`
	Leftovers    bool   `json:"leftovers"`
	Vegetarian   bool   `json:"vegetarian"`
	Favorite     bool   `json:"favorite"`
	AddedAt      string `json:"addedAt"`
	Recurrence   string `json:"recurrence"`
	Weekend      bool   `json:"weekend"`
	HistoryCount int    `json:"historyCount,omitempty"`
	LastPlanned  string `json:"lastPlanned,omitempty"`
}

func validateDish(d Dish) error {
	if strings.TrimSpace(d.Name) == "" || len([]rune(d.Name)) > 80 {
		return errors.New("name is required and must be at most 80 characters")
	}
	if len([]rune(d.Description)) > 280 {
		return errors.New("description must be at most 280 characters")
	}
	if d.Origin != "Homecooked" && d.Origin != "Processed" && d.Origin != "Takeout" {
		return errors.New("origin must be Homecooked, Processed, or Takeout")
	}
	if d.HealthyScore < 1 || d.HealthyScore > 5 || d.PriceScore < 1 || d.PriceScore > 5 || d.TimeScore < 1 || d.TimeScore > 5 {
		return errors.New("scores must be between 1 and 5")
	}
	if !validSeason(d.Seasonality) {
		return errors.New("seasonality must be all, winter, spring, summer, or autumn")
	}
	if d.Recurrence != "" && d.Recurrence != "weekly" && d.Recurrence != "bi-weekly" && d.Recurrence != "monthly" {
		return errors.New("recurrence must be weekly, bi-weekly, or monthly")
	}
	if _, err := time.Parse("2006-01-02", d.AddedAt); err != nil {
		return errors.New("addedAt must be YYYY-MM-DD")
	}
	return nil
}

func canonicalOrigin(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "homecooked":
		return "Homecooked"
	case "processed":
		return "Processed"
	case "takeout":
		return "Takeout"
	default:
		return value
	}
}

func canonicalMeal(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "lunch":
		return "Lunch"
	case "dinner":
		return "Dinner"
	default:
		return ""
	}
}

func canonicalRecurrence(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "weekly", "bi-weekly", "monthly":
		return strings.ToLower(strings.TrimSpace(value))
	default:
		return ""
	}
}

func clampScore(score int) int {
	if score < 1 {
		return 1
	}
	if score > 5 {
		return 5
	}
	return score
}

func validSeason(value string) bool {
	switch value {
	case "all", "winter", "spring", "summer", "autumn":
		return true
	default:
		return false
	}
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func parseBool(value string) bool {
	return value == "true" || value == "1"
}

func parseInt(value string, fallback int) int {
	v, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return v
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("encode response: %v", err)
	}
}

func decodeJSON(r *http.Request, destination any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	return decoder.Decode(destination)
}

func (s *Store) handleDishes(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	origin := canonicalOrigin(r.URL.Query().Get("origin"))
	season := strings.ToLower(r.URL.Query().Get("season"))
	favorite := r.URL.Query().Get("favorite")
	vegetarian := r.URL.Query().Get("vegetarian")
	page := parseInt(r.URL.Query().Get("page"), 1)
	if page < 1 {
		page = 1
	}
	args := []any{"%" + query + "%", "%" + query + "%"}
	where := "(name LIKE ? COLLATE NOCASE OR description LIKE ? COLLATE NOCASE)"
	if origin != "" {
		where += " AND origin = ?"
		args = append(args, origin)
	}
	if validSeason(season) && season != "all" {
		where += " AND (seasonality = 'all' OR seasonality = ?)"
		args = append(args, season)
	}
	if favorite == "true" {
		where += " AND favorite = 1"
	}
	if vegetarian == "true" {
		where += " AND vegetarian = 1"
	}
	var total int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM dishes WHERE "+where, args...).Scan(&total); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	rows, err := s.db.Query(`SELECT d.id,d.name,d.description,d.origin,d.healthy_score,d.price_score,d.time_score,d.seasonality,d.leftovers,d.vegetarian,d.favorite,d.added_at,d.recurrence,d.weekend,
		COUNT(p.id),COALESCE(MAX(p.meal_date),'') FROM dishes d LEFT JOIN plans p ON p.dish_id=d.id WHERE `+where+`
		GROUP BY d.id ORDER BY d.added_at DESC,d.name COLLATE NOCASE LIMIT 20 OFFSET ?`, append(args, (page-1)*20)...)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	dishes := []Dish{}
	for rows.Next() {
		var d Dish
		var leftovers, vegetarian, favorite, weekend int
		if err := rows.Scan(&d.ID, &d.Name, &d.Description, &d.Origin, &d.HealthyScore, &d.PriceScore, &d.TimeScore, &d.Seasonality, &leftovers, &vegetarian, &favorite, &d.AddedAt, &d.Recurrence, &weekend, &d.HistoryCount, &d.LastPlanned); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		d.Leftovers, d.Vegetarian, d.Favorite, d.Weekend = leftovers != 0, vegetarian != 0, favorite != 0, weekend != 0
		dishes = append(dishes, d)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"dishes": dishes, "total": total, "page": page, "pageSize": 20})
}

func (s *Store) handleCreateDish(w http.ResponseWriter, r *http.Request) {
	var d Dish
	if err := decodeJSON(r, &d); err != nil {
		http.Error(w, "invalid dish: "+err.Error(), http.StatusBadRequest)
		return
	}
	d.Origin = canonicalOrigin(d.Origin)
	d.Seasonality = strings.ToLower(d.Seasonality)
	d.Recurrence = canonicalRecurrence(d.Recurrence)
	if d.AddedAt == "" {
		d.AddedAt = time.Now().Format("2006-01-02")
	}
	if err := validateDish(d); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	result, err := s.insertDish(d)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	d.ID, err = result.LastInsertId()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusCreated, d)
}

func (s *Store) handleUpdateDish(w http.ResponseWriter, r *http.Request) {
	id := parseInt(r.PathValue("id"), 0)
	if id < 1 {
		http.Error(w, "invalid dish id", http.StatusBadRequest)
		return
	}
	var d Dish
	if err := decodeJSON(r, &d); err != nil {
		http.Error(w, "invalid dish: "+err.Error(), http.StatusBadRequest)
		return
	}
	d.Origin = canonicalOrigin(d.Origin)
	d.Seasonality = strings.ToLower(d.Seasonality)
	d.Recurrence = canonicalRecurrence(d.Recurrence)
	if err := validateDish(d); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	result, err := s.db.Exec(`UPDATE dishes SET name=?,description=?,origin=?,healthy_score=?,price_score=?,time_score=?,seasonality=?,leftovers=?,vegetarian=?,favorite=?,added_at=?,recurrence=?,weekend=? WHERE id=?`,
		d.Name, d.Description, d.Origin, d.HealthyScore, d.PriceScore, d.TimeScore, d.Seasonality, boolInt(d.Leftovers), boolInt(d.Vegetarian), boolInt(d.Favorite), d.AddedAt, d.Recurrence, boolInt(d.Weekend), id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	affected, err := result.RowsAffected()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if affected == 0 {
		http.NotFound(w, r)
		return
	}
	d.ID = int64(id)
	writeJSON(w, http.StatusOK, d)
}

func (s *Store) handleDeleteDish(w http.ResponseWriter, r *http.Request) {
	id := parseInt(r.PathValue("id"), 0)
	result, err := s.db.Exec("DELETE FROM dishes WHERE id=?", id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	affected, err := result.RowsAffected()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if affected == 0 {
		http.NotFound(w, r)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type PlannedMeal struct {
	Date   string `json:"date"`
	Meal   string `json:"meal"`
	DishID int64  `json:"dishId"`
}

func (s *Store) handleCalendar(w http.ResponseWriter, r *http.Request) {
	month := r.URL.Query().Get("month")
	parsed, err := time.Parse("2006-01", month)
	if err != nil {
		http.Error(w, "month must be YYYY-MM", http.StatusBadRequest)
		return
	}
	start, end := parsed.Format("2006-01-02"), parsed.AddDate(0, 1, 0).Format("2006-01-02")
	rows, err := s.db.Query(`SELECT p.meal_date,p.meal,d.id,d.name,d.origin,d.healthy_score,d.price_score
		FROM plans p JOIN dishes d ON d.id=p.dish_id WHERE p.meal_date>=? AND p.meal_date<? ORDER BY p.meal_date,p.meal`, start, end)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	meals := []map[string]any{}
	for rows.Next() {
		var date, meal, name, origin string
		var id int64
		var healthy, price int
		if err := rows.Scan(&date, &meal, &id, &name, &origin, &healthy, &price); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		meals = append(meals, map[string]any{"date": date, "meal": meal, "dish": map[string]any{"id": id, "name": name, "origin": origin, "healthyScore": healthy, "priceScore": price}})
	}
	if err := rows.Err(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"month": month, "meals": meals})
}

func (s *Store) handleSuggestions(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Dates []string `json:"dates"`
	}
	if err := decodeJSON(r, &request); err != nil || len(request.Dates) == 0 || len(request.Dates) > 14 {
		http.Error(w, "provide 1 to 14 planned dates", http.StatusBadRequest)
		return
	}
	dates := make([]time.Time, 0, len(request.Dates))
	for _, raw := range request.Dates {
		date, err := time.Parse("2006-01-02", raw)
		if err != nil {
			http.Error(w, "dates must use YYYY-MM-DD", http.StatusBadRequest)
			return
		}
		dates = append(dates, date)
	}
	dishes, err := s.allDishesWithHistory()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	suggested, recurrent := SuggestDishes(dishes, dates, time.Now(), nil)
	writeJSON(w, http.StatusOK, map[string]any{"suggested": suggested, "recurrent": recurrent})
}

func (s *Store) allDishesWithHistory() ([]Dish, error) {
	rows, err := s.db.Query(`SELECT d.id,d.name,d.description,d.origin,d.healthy_score,d.price_score,d.time_score,d.seasonality,d.leftovers,d.vegetarian,d.favorite,d.added_at,d.recurrence,d.weekend,COUNT(p.id),COALESCE(MAX(p.meal_date),'')
		FROM dishes d LEFT JOIN plans p ON p.dish_id=d.id GROUP BY d.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var dishes []Dish
	for rows.Next() {
		var d Dish
		var leftovers, vegetarian, favorite, weekend int
		if err := rows.Scan(&d.ID, &d.Name, &d.Description, &d.Origin, &d.HealthyScore, &d.PriceScore, &d.TimeScore, &d.Seasonality, &leftovers, &vegetarian, &favorite, &d.AddedAt, &d.Recurrence, &weekend, &d.HistoryCount, &d.LastPlanned); err != nil {
			return nil, err
		}
		d.Leftovers, d.Vegetarian, d.Favorite, d.Weekend = leftovers != 0, vegetarian != 0, favorite != 0, weekend != 0
		dishes = append(dishes, d)
	}
	return dishes, rows.Err()
}

func (s *Store) handleSavePlan(w http.ResponseWriter, r *http.Request) {
	var meals []PlannedMeal
	if err := decodeJSON(r, &meals); err != nil || len(meals) == 0 || len(meals) > 56 {
		http.Error(w, "provide 1 to 56 planned meals", http.StatusBadRequest)
		return
	}
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	lastSelectable := today.AddDate(0, 0, 13)
	for _, meal := range meals {
		date, err := time.Parse("2006-01-02", meal.Date)
		if err != nil || canonicalMeal(meal.Meal) == "" || meal.DishID < 1 {
			http.Error(w, "each meal requires a valid date, Lunch or Dinner, and dishId", http.StatusBadRequest)
			return
		}
		date = time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, now.Location())
		if date.Before(today) || date.After(lastSelectable) {
			http.Error(w, "plans can only be saved for today or the next 13 days", http.StatusBadRequest)
			return
		}
	}
	tx, err := s.db.Begin()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()
	for _, meal := range meals {
		_, err := tx.Exec(`INSERT INTO plans(dish_id,meal_date,meal) VALUES(?,?,?)
			ON CONFLICT(meal_date,meal) DO UPDATE SET dish_id=excluded.dish_id`, meal.DishID, meal.Date, canonicalMeal(meal.Meal))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Store) handleStats(w http.ResponseWriter, r *http.Request) {
	period := r.URL.Query().Get("period")
	now := time.Now()
	var start time.Time
	switch period {
	case "week":
		start = now.AddDate(0, 0, -7)
	case "month":
		start = time.Date(now.Year(), now.Month()-1, 1, 0, 0, 0, 0, now.Location())
	case "6months":
		start = addMonthsClamped(now, -6)
	case "year":
		start = addMonthsClamped(now, -12)
	default:
		http.Error(w, "period must be week, month, 6months, or year", http.StatusBadRequest)
		return
	}
	end := now
	if period == "month" {
		end = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()).AddDate(0, 0, -1)
	}
	rows, err := s.db.Query(`SELECT p.meal_date, SUM(d.healthy_score), SUM(d.price_score), COUNT(*)
		FROM plans p JOIN dishes d ON d.id=p.dish_id WHERE p.meal_date BETWEEN ? AND ? GROUP BY p.meal_date ORDER BY p.meal_date`, start.Format("2006-01-02"), end.Format("2006-01-02"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	var healthyTotal, priceTotal, meals int
	var daily []map[string]any
	for rows.Next() {
		var date string
		var healthy, price, count int
		if err := rows.Scan(&date, &healthy, &price, &count); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		healthyTotal += healthy
		priceTotal += price
		meals += count
		daily = append(daily, map[string]any{"date": date, "healthyScore": healthy, "priceScore": price, "meals": count})
	}
	if err := rows.Err(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"period": period, "from": start.Format("2006-01-02"), "healthyScore": healthyTotal, "priceScore": priceTotal, "meals": meals, "days": daily})
}
