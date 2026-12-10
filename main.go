package main

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"

	_ "modernc.org/sqlite"
)

type Dish struct {
	ID          int64    `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Origin      string   `json:"origin"`
	Time        int      `json:"time"`
	Price       int      `json:"price"`
	Healthy     int      `json:"healthy"`
	Season      string   `json:"season"`
	Leftovers   bool     `json:"leftovers"`
	Veg         bool     `json:"vegetarian"`
	Star        bool     `json:"star"`
	DateAdded   string   `json:"dateAdded"`
	Occurence   []string `json:"occurence"`
	Recurrent   string   `json:"recurrent"`
	Weekend     bool     `json:"weekend"`
}

var db *sql.DB

func main() {
	var err error
	db, err = sql.Open("sqlite", "petits-plats.db")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	initDB()

	http.Handle("/", http.FileServer(http.Dir("static")))
	http.HandleFunc("/api/dishes", dishesHandler)
	http.HandleFunc("/api/goals", goalsHandler)
	http.HandleFunc("/api/plans", plansHandler)
	http.HandleFunc("/api/stats", statsHandler)

	log.Println("petits-plats is running at http://localhost:8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}

func initDB() {
	schema := `
	CREATE TABLE IF NOT EXISTS dishes (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL, description TEXT, origin TEXT,
		time INTEGER, price INTEGER, healthy INTEGER, season TEXT,
		leftovers INTEGER, vegetarian INTEGER, star INTEGER,
		dateAdded TEXT, occurence TEXT, recurrent TEXT, weekend INTEGER
	);
	CREATE TABLE IF NOT EXISTS goals (
		id INTEGER PRIMARY KEY CHECK(id=1),
		healthy INTEGER, price INTEGER, time INTEGER,
		homeCooked INTEGER, processed INTEGER, takeout INTEGER
	);
	CREATE TABLE IF NOT EXISTS plans (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		date TEXT, meal TEXT, dishName TEXT, dishID INTEGER
	);`
	if _, err := db.Exec(schema); err != nil {
		log.Fatal(err)
	}
	db.Exec(`INSERT OR IGNORE INTO goals(id,healthy,price,time,homeCooked,processed,takeout)
		VALUES(1,3,3,3,60,25,15)`)

	var count int
	db.QueryRow("SELECT COUNT(*) FROM dishes").Scan(&count)
	if count == 0 {
		seedDishes()
	}
}

func seedDishes() {
	files := []string{"dishesHomecooked.json", "dishesProcessed.json", "dishesTakeout.json"}
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		var payload struct {
			Dishes []map[string]any `json:"dishes"`
		}
		if json.Unmarshal(raw, &payload) != nil {
			continue
		}
		for _, m := range payload.Dishes {
			name, _ := m["dishName"].(string)
			if name == "" {
				name, _ = m["name"].(string)
			}
			origin, _ := m["dishOrigin"].(string)
			if origin == "" {
				origin, _ = m["type"].(string)
				if origin == "fastfood" || origin == "restaurant" {
					origin = "takeout"
				}
			}
			origin = strings.ReplaceAll(origin, " ", "")
			if strings.EqualFold(origin, "takeout") {
				origin = "takeout"
			} else if strings.EqualFold(origin, "processed") {
				origin = "processed"
			} else {
				origin = "homecooked"
			}
			n := func(keys ...string) int {
				for _, k := range keys {
					if v, ok := m[k].(float64); ok {
						return int(v)
					}
				}
				return 3
			}
			b := func(keys ...string) bool {
				for _, k := range keys {
					if v, ok := m[k].(bool); ok {
						return v
					}
				}
				return false
			}
			season, _ := m["dishSeasonality"].(string)
			if season == "" {
				season, _ = m["season"].(string)
			}
			if season == "" {
				season = "all"
			}
			recurrent, _ := m["recurrent"].(string)
			occurence, _ := json.Marshal(m["occurence"])
			date, _ := m["dateAdded"].(string)
			db.Exec(`INSERT INTO dishes(name,description,origin,time,price,healthy,season,leftovers,vegetarian,star,dateAdded,occurence,recurrent,weekend)
				VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
				name, "", origin, n("dishTime", "time"), n("dishPrice", "budget", "budget"), n("dishHealthiness", "healthy"),
				season, b("leftovers"), b("vegetarian"), b("star"), date, string(occurence), recurrent, b("weekend"))
		}
	}
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(value)
}

func dishesHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "GET":
		rows, err := db.Query(`SELECT id,name,COALESCE(description,''),origin,time,price,healthy,season,leftovers,vegetarian,star,dateAdded,COALESCE(occurence,'[]'),COALESCE(recurrent,''),weekend FROM dishes ORDER BY id`)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		defer rows.Close()
		dishes := []Dish{}
		for rows.Next() {
			var d Dish
			var occurrence string
			if err := rows.Scan(&d.ID, &d.Name, &d.Description, &d.Origin, &d.Time, &d.Price, &d.Healthy, &d.Season, &d.Leftovers, &d.Veg, &d.Star, &d.DateAdded, &occurrence, &d.Recurrent, &d.Weekend); err == nil {
				json.Unmarshal([]byte(occurrence), &d.Occurence)
				dishes = append(dishes, d)
			}
		}
		writeJSON(w, dishes)
	case "POST":
		var d Dish
		if json.NewDecoder(r.Body).Decode(&d) != nil {
			http.Error(w, "invalid dish", 400)
			return
		}
		if d.Name == "" {
			http.Error(w, "name is required", 400)
			return
		}
		if d.Season == "" {
			d.Season = "all"
		}
		if d.Origin == "" {
			d.Origin = "homecooked"
		}
		if d.Time == 0 {
			d.Time = 3
		}
		if d.Price == 0 {
			d.Price = 3
		}
		if d.Healthy == 0 {
			d.Healthy = 3
		}
		occurrence, _ := json.Marshal(d.Occurence)
		res, err := db.Exec(`INSERT INTO dishes(name,description,origin,time,price,healthy,season,leftovers,vegetarian,star,dateAdded,occurence,recurrent,weekend)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, d.Name, d.Description, d.Origin, d.Time, d.Price, d.Healthy, d.Season, d.Leftovers, d.Veg, d.Star, d.DateAdded, string(occurrence), d.Recurrent, d.Weekend)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		d.ID, _ = res.LastInsertId()
		writeJSON(w, d)
	case "PUT":
		var d Dish
		if json.NewDecoder(r.Body).Decode(&d) != nil || d.ID == 0 {
			http.Error(w, "invalid dish", 400)
			return
		}
		occurrence, _ := json.Marshal(d.Occurence)
		_, err := db.Exec(`UPDATE dishes SET name=?,description=?,origin=?,time=?,price=?,healthy=?,season=?,leftovers=?,vegetarian=?,star=?,dateAdded=?,occurence=?,recurrent=?,weekend=? WHERE id=?`,
			d.Name, d.Description, d.Origin, d.Time, d.Price, d.Healthy, d.Season, d.Leftovers, d.Veg, d.Star, d.DateAdded, string(occurrence), d.Recurrent, d.Weekend, d.ID)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		writeJSON(w, d)
	default:
		http.Error(w, "method not allowed", 405)
	}
}

func goalsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		var g struct {
			Healthy    int `json:"healthy"`
			Price      int `json:"price"`
			Time       int `json:"time"`
			HomeCooked int `json:"homecooked"`
			Processed  int `json:"processed"`
			Takeout    int `json:"takeout"`
		}
		db.QueryRow(`SELECT healthy,price,time,homeCooked,processed,takeout FROM goals WHERE id=1`).Scan(&g.Healthy, &g.Price, &g.Time, &g.HomeCooked, &g.Processed, &g.Takeout)
		writeJSON(w, g)
		return
	}
	if r.Method == "PUT" {
		var g struct {
			Healthy    int `json:"healthy"`
			Price      int `json:"price"`
			Time       int `json:"time"`
			HomeCooked int `json:"homecooked"`
			Processed  int `json:"processed"`
			Takeout    int `json:"takeout"`
		}
		if json.NewDecoder(r.Body).Decode(&g) != nil {
			http.Error(w, "invalid goals", 400)
			return
		}
		db.Exec(`UPDATE goals SET healthy=?,price=?,time=?,homeCooked=?,processed=?,takeout=? WHERE id=1`, g.Healthy, g.Price, g.Time, g.HomeCooked, g.Processed, g.Takeout)
		writeJSON(w, g)
		return
	}
	http.Error(w, "method not allowed", 405)
}

func plansHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method == "POST" {
		var payload struct {
			Meals []struct {
				Date     string `json:"date"`
				Meal     string `json:"meal"`
				DishID   int64  `json:"dishID"`
				DishName string `json:"dishName"`
			} `json:"meals"`
		}
		if json.NewDecoder(r.Body).Decode(&payload) != nil {
			http.Error(w, "invalid plan", 400)
			return
		}
		tx, _ := db.Begin()
		for _, m := range payload.Meals {
			tx.Exec(`INSERT INTO plans(date,meal,dishName,dishID) VALUES(?,?,?,?)`, m.Date, m.Meal, m.DishName, m.DishID)
		}
		tx.Commit()
		writeJSON(w, map[string]bool{"ok": true})
		return
	}
	if r.Method == "GET" {
		rows, _ := db.Query(`SELECT date,meal,dishName,dishID FROM plans ORDER BY date,meal`)
		defer rows.Close()
		meals := []map[string]any{}
		for rows.Next() {
			var date, meal, name string
			var id int64
			rows.Scan(&date, &meal, &name, &id)
			meals = append(meals, map[string]any{"date": date, "meal": meal, "dishName": name, "dishID": id})
		}
		writeJSON(w, meals)
		return
	}
	http.Error(w, "method not allowed", 405)
}

func statsHandler(w http.ResponseWriter, r *http.Request) {
	rows, _ := db.Query(`SELECT dishID FROM plans`)
	defer rows.Close()
	counts := map[int64]int{}
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		counts[id]++
	}
	writeJSON(w, map[string]any{"counts": counts})
}

func atoi(s string) int { v, _ := strconv.Atoi(s); return v }
