package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Dish struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	Meal       string `json:"meal"`
	Time       int    `json:"time"`
	Complexity int    `json:"complexity"`
	Budget     int    `json:"budget"`
	Healthy    int    `json:"healthy"`
	Season     string `json:"season"`
	Vegetarian bool   `json:"vegetarian"`
	Sidedish   string `json:"sidedish"`
	MainDish   string `json:"maindish"`
	Recurrent  string `json:"recurrent"`
	Star       bool   `json:"star"`
	Leftovers  bool   `json:"leftovers"`
}

type Parameters struct {
	Time              int  `json:"time"`
	Complexity        int  `json:"complexity"`
	Budget            int  `json:"budget"`
	Healthiness       int  `json:"healthiness"`
	Seasonal          bool `json:"seasonal"`
	MealTypeLunch     int  `json:"lunches"`
	MealTypeDinner    int  `json:"dinners"`
	AllowedFastfood   int  `json:"allowedFastfood"`
	AllowedProcessed  int  `json:"allowedProcessed"`
	AllowedRestaurant int  `json:"allowedRestaurant"`
}

type PlanRequest struct {
	Lunches     int  `json:"lunches"`
	Dinners     int  `json:"dinners"`
	Time        int  `json:"time"`
	Complexity  int  `json:"complexity"`
	Budget      int  `json:"budget"`
	Healthiness int  `json:"healthiness"`
	Seasonal    bool `json:"seasonal"`
	Weeks       int  `json:"weeks"`
}

type PlanItem struct {
	DishName string `json:"dishName"`
	SideName string `json:"sideName,omitempty"`
	Meal     string `json:"meal"`
	Day      string `json:"day"`
	Date     string `json:"date"`
}

func scalarBool(v string) bool {
	v = strings.ToLower(strings.Trim(strings.TrimSpace(v), `"`))
	return v == "yes" || v == "true"
}

func scalarInt(v string, fallback int) int {
	v = strings.Trim(strings.TrimSpace(v), `"`)
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func parseDishes(path string) ([]Dish, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(string(data), "\n")
	var dishes []Dish
	var d *Dish
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "- name:" || strings.HasPrefix(line, "- name:") {
			if d != nil {
				dishes = append(dishes, *d)
			}
			d = &Dish{Complexity: 5, Recurrent: "no"}
		}
		if d == nil {
			continue
		}
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(strings.TrimPrefix(parts[0], "-"))
		value := strings.Trim(strings.TrimSpace(parts[1]), `"`)
		switch key {
		case "name":
			d.Name = value
		case "type":
			d.Type = value
		case "meal":
			d.Meal = value
		case "time":
			d.Time = scalarInt(value, 5)
		case "complexity":
			d.Complexity = scalarInt(value, 5)
		case "budget":
			d.Budget = scalarInt(value, 5)
		case "healthy":
			d.Healthy = scalarInt(value, 5)
		case "season":
			d.Season = value
		case "sidedish":
			d.Sidedish = value
		case "maindish":
			d.MainDish = value
		case "recurrent":
			d.Recurrent = value
		case "vegetarian":
			d.Vegetarian = scalarBool(value)
		case "star":
			d.Star = scalarBool(value)
		case "leftovers":
			d.Leftovers = scalarBool(value)
		}
	}
	if d != nil {
		dishes = append(dishes, *d)
	}
	return dishes, nil
}

func parseParameters(path string) (Parameters, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Parameters{}, err
	}
	p := Parameters{Time: 5, Complexity: 5, Budget: 5, Healthiness: 5, Seasonal: true, MealTypeLunch: 7, MealTypeDinner: 7}
	for _, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "- Lunch:") {
			p.MealTypeLunch = scalarInt(strings.TrimSpace(strings.SplitN(line, ":", 2)[1]), 7)
		}
		if strings.HasPrefix(line, "- Dinner:") {
			p.MealTypeDinner = scalarInt(strings.TrimSpace(strings.SplitN(line, ":", 2)[1]), 7)
		}
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		value := strings.Trim(strings.TrimSpace(parts[1]), `"`)
		switch key {
		case "globalTimeGuidance":
			p.Time = scalarInt(value, 5)
		case "globalComplexityGuidance":
			p.Complexity = scalarInt(value, 5)
		case "globalBudgetGuidance":
			p.Budget = scalarInt(value, 5)
		case "globalHealthinessGuidance":
			p.Healthiness = scalarInt(value, 5)
		case "maxFastfood2week":
			p.AllowedFastfood = scalarInt(value, 1)
		case "maxProcessed2week":
			p.AllowedProcessed = scalarInt(value, 4)
		case "maxRestaurant2week":
			p.AllowedRestaurant = scalarInt(value, 1)
		}
	}
	return p, nil
}

func seasonalMonth(season, month string) bool {
	season = strings.ToLower(strings.TrimSpace(season))
	if season == "" || season == "all" {
		return true
	}
	month = strings.ToLower(month)
	for _, seasonName := range strings.Split(season, ",") {
		seasonName = strings.TrimSpace(seasonName)
		switch seasonName {
		case "spring":
			if month == "march" || month == "april" || month == "may" {
				return true
			}
		case "summer":
			if month == "june" || month == "july" || month == "august" {
				return true
			}
		case "autumn", "fall":
			if month == "september" || month == "october" || month == "november" {
				return true
			}
		case "winter":
			if month == "december" || month == "january" || month == "february" {
				return true
			}
		default:
			if strings.Contains(seasonName, month) {
				return true
			}
		}
	}
	return false
}

func isMainCandidate(d Dish) bool {
	return d.MainDish == ""
}

func dishAllowedForMeal(d Dish, meal string) bool {
	return d.Meal == meal || strings.Contains(d.Meal, meal)
}

func inList(value, list string) bool {
	for _, item := range strings.Split(list, ",") {
		if strings.EqualFold(strings.TrimSpace(item), strings.TrimSpace(value)) {
			return true
		}
	}
	return false
}

func generatePlan(dishes []Dish, req PlanRequest, start time.Time) []PlanItem {
	totalDays := 7
	if req.Weeks > 1 {
		totalDays = req.Weeks * 7
	}
	if req.Weeks < 1 {
		req.Weeks = 1
	}
	if req.Lunches < 0 {
		req.Lunches = 0
	}
	if req.Dinners < 0 {
		req.Dinners = 0
	}

	countPerWeek := map[string]int{}
	occurrence := map[string]int{}
	typeCounts := map[string]int{}
	recentByDish := map[string]map[int]bool{}
	sideByName := map[string]Dish{}
	for _, d := range dishes {
		sideByName[strings.ToLower(d.Name)] = d
	}

	var plan []PlanItem
	month := strings.ToLower(start.Format("January"))
	dayNames := []string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"}

	for day := 0; day < totalDays; day++ {
		date := start.AddDate(0, 0, day)
		week := day / 7
		for _, meal := range []string{"Lunch", "Dinner"} {
			max := req.Dinners
			if meal == "Lunch" {
				max = req.Lunches
			}
			if max == 0 {
				continue
			}
			// Distribute requested meals evenly across the 7-day week.
			perDayIndex := day % 7
			if perDayIndex >= max {
				continue
			}
			candidates := make([]Dish, 0)
			for _, d := range dishes {
				if !dishAllowedForMeal(d, meal) || !isMainCandidate(d) {
					continue
				}
				if req.Seasonal && d.Season != "all" && !seasonalMonth(d.Season, month) {
					continue
				}
				recentDays := recentByDish[strings.ToLower(d.Name)]
				if recentDays != nil {
					repeated := false
					for priorDay := range recentDays {
						if day-priorDay < 7 {
							repeated = true
							break
						}
					}
					if repeated {
						continue
					}
				}
				candidates = append(candidates, d)
			}
			sort.Slice(candidates, func(i, j int) bool {
				wi := dishScore(candidates[i], req, occurrence, countPerWeek, week)
				wj := dishScore(candidates[j], req, occurrence, countPerWeek, week)
				return wi > wj
			})
			if len(candidates) == 0 {
				continue
			}
			d := candidates[0]
			sideName := ""
			if d.Sidedish != "" {
				var sides []Dish
				for _, name := range strings.Split(d.Sidedish, ",") {
					name = strings.TrimSpace(name)
					if side, ok := sideByName[strings.ToLower(name)]; ok {
						sides = append(sides, side)
					}
				}
				if len(sides) > 0 {
					sort.Slice(sides, func(i, j int) bool {
						return occurrence[sides[i].Name] < occurrence[sides[j].Name]
					})
					sideName = sides[0].Name
				}
			}
			occurrence[d.Name]++
			typeCounts[d.Type]++
			countPerWeek[fmt.Sprintf("%d/%s", week, d.Name)]++
			if recentByDish[strings.ToLower(d.Name)] == nil {
				recentByDish[strings.ToLower(d.Name)] = map[int]bool{}
			}
			recentByDish[strings.ToLower(d.Name)][day] = true
			plan = append(plan, PlanItem{
				DishName: d.Name,
				SideName: sideName,
				Meal:     meal,
				Day:      dayNames[day%7],
				Date:     date.Format("2006-01-02"),
			})
		}
	}
	return plan
}

func dishScore(d Dish, req PlanRequest, occurrence map[string]int, countPerWeek map[string]int, week int) float64 {
	score := 12 - float64(occurrence[d.Name])
	if d.Star {
		score += 5
	}
	if d.Vegetarian {
		score += 3
	}
	score -= float64(abs(d.Time-req.Time)) * 0.8
	score -= float64(abs(d.Complexity-req.Complexity)) * 0.7
	score -= float64(abs(d.Budget-req.Budget)) * 0.8
	score -= float64(abs(d.Healthy-req.Healthiness)) * 0.7
	switch d.Recurrent {
	case "weekly":
		score += 1
	case "bi-weekly":
		score += 2
	}
	score -= float64(countPerWeek[fmt.Sprintf("%d/%s", week, d.Name)]) * 6
	return score
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func main() {
	dishes, err := parseDishes("dishes.yml")
	if err != nil {
		log.Fatal(err)
	}
	params, err := parseParameters("parameters.yml")
	if err != nil {
		log.Fatal(err)
	}

	http.Handle("/", http.FileServer(http.Dir("static")))
	http.HandleFunc("/api/dishes", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(dishes)
	})
	http.HandleFunc("/api/parameters", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(params)
	})
	http.HandleFunc("/api/plan", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req PlanRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if req.Weeks < 1 {
			req.Weeks = 1
		}
		if req.Weeks > 3 {
			req.Weeks = 3
		}
		plan := generatePlan(dishes, req, time.Now())
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"plan": plan})
	})

	log.Println("Petits Plats is running at http://localhost:8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}
