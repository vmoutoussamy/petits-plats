package main

import (
	"math/rand"
	"sort"
	"strings"
	"time"
)

func SuggestDishes(dishes []Dish, dates []time.Time, now time.Time, rng *rand.Rand) (suggested, recurrent []Dish) {
	if len(dates) == 0 {
		return nil, nil
	}
	if rng == nil {
		rng = rand.New(rand.NewSource(now.UnixNano()))
	}
	season := seasonFor(now.Month())
	candidates := make([]Dish, 0, len(dishes))
	for _, dish := range dishes {
		if dish.Recurrence == "weekly" {
			recurrent = append(recurrent, dish)
			continue
		}
		if dish.Seasonality != "all" && dish.Seasonality != season {
			continue
		}
		if dish.Recurrence == "bi-weekly" && plannedInPreviousWeek(dish, now) {
			continue
		}
		if dish.Recurrence == "monthly" && plannedInPreviousMonth(dish, now) {
			continue
		}
		candidates = append(candidates, dish)
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].HistoryCount == candidates[j].HistoryCount {
			return strings.ToLower(candidates[i].Name) < strings.ToLower(candidates[j].Name)
		}
		return candidates[i].HistoryCount < candidates[j].HistoryCount
	})
	meals := len(dates) * 2
	used := make(map[int64]bool)
	addOrigin := func(origin string, count int, healthyOnly bool) {
		for _, dish := range candidates {
			if count == 0 {
				return
			}
			if used[dish.ID] || dish.Origin != origin || (healthyOnly && dish.HealthyScore < 3) {
				continue
			}
			suggested = append(suggested, dish)
			used[dish.ID] = true
			count--
		}
	}
	addOrigin("Homecooked", meals*60/100, true)
	addOrigin("Processed", meals*25/100, true)
	addOrigin("Takeout", meals*15/100, false)

	remaining := make([]Dish, 0, len(candidates))
	for _, dish := range candidates {
		if !used[dish.ID] {
			remaining = append(remaining, dish)
		}
	}
	rng.Shuffle(len(remaining), func(i, j int) { remaining[i], remaining[j] = remaining[j], remaining[i] })
	for i := 0; i < meals*33/100 && i < len(remaining); i++ {
		suggested = append(suggested, remaining[i])
		used[remaining[i].ID] = true
	}
	for _, dish := range candidates {
		if dish.Weekend && !used[dish.ID] {
			suggested = append(suggested, dish)
			used[dish.ID] = true
			break
		}
	}
	for _, origin := range []string{"Homecooked", "Processed", "Takeout"} {
		hasLowHealthy := false
		for _, dish := range suggested {
			if dish.Origin == origin && dish.HealthyScore < 3 {
				hasLowHealthy = true
				break
			}
		}
		if !hasLowHealthy {
			for _, dish := range candidates {
				if dish.Origin == origin && dish.HealthyScore < 3 && !used[dish.ID] {
					suggested = append(suggested, dish)
					used[dish.ID] = true
					break
				}
			}
		}
	}
	return suggested, recurrent
}

func seasonFor(month time.Month) string {
	switch month {
	case time.December, time.January, time.February:
		return "winter"
	case time.March, time.April, time.May:
		return "spring"
	case time.June, time.July, time.August:
		return "summer"
	default:
		return "autumn"
	}
}

func plannedInPreviousWeek(d Dish, now time.Time) bool {
	if d.LastPlanned == "" {
		return false
	}
	last, err := time.Parse("2006-01-02", d.LastPlanned)
	if err != nil {
		return false
	}
	last = time.Date(last.Year(), last.Month(), last.Day(), 0, 0, 0, 0, now.Location())
	currentWeekStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	currentWeekStart = currentWeekStart.AddDate(0, 0, -(int(currentWeekStart.Weekday())+6)%7)
	previousWeekStart := currentWeekStart.AddDate(0, 0, -7)
	return !last.Before(previousWeekStart) && last.Before(currentWeekStart)
}

func plannedInPreviousMonth(d Dish, now time.Time) bool {
	if d.LastPlanned == "" {
		return false
	}
	last, err := time.Parse("2006-01-02", d.LastPlanned)
	if err != nil {
		return false
	}
	previous := time.Date(now.Year(), now.Month()-1, 1, 0, 0, 0, 0, now.Location())
	return last.Year() == previous.Year() && last.Month() == previous.Month()
}

func addMonthsClamped(date time.Time, months int) time.Time {
	firstOfTargetMonth := time.Date(date.Year(), date.Month()+time.Month(months), 1, date.Hour(), date.Minute(), date.Second(), date.Nanosecond(), date.Location())
	lastDay := time.Date(firstOfTargetMonth.Year(), firstOfTargetMonth.Month()+1, 0, 0, 0, 0, 0, date.Location()).Day()
	day := date.Day()
	if day > lastDay {
		day = lastDay
	}
	return time.Date(firstOfTargetMonth.Year(), firstOfTargetMonth.Month(), day, date.Hour(), date.Minute(), date.Second(), date.Nanosecond(), date.Location())
}
