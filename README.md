# petits-plats

A private, local-first meal planner built with Go and SQLite. It suggests dishes from your library,
helps you fill a weekly plan, tracks meal history, and summarizes health and price scores.

## Run locally

```sh
go run .
```

Open [http://127.0.0.1:8080](http://127.0.0.1:8080). The app creates `petits-plats.db` in the
current directory and imports the bundled dish data the first time it starts.

Set `PETITS_PLATS_DB` to choose another SQLite file and `PETITS_PLATS_ADDR` to change the local
listen address. The default listen address is `127.0.0.1:8080`; no external service is required.

## Use

- **Meal planner:** browse months, select unplanned dates up to 14 days ahead, generate suggestions,
  then assign a dish to lunch and dinner by tapping or dragging it into a meal slot.
- **Dishes library:** search, filter, sort, add, and edit dishes. Scores use the 1–10 scale in the
  product requirements.
- **Statistics:** review health and price point totals over the last week, month, six months, and year.

The database stores dishes and meal history locally. To start over, stop the app and remove the
specific `petits-plats.db` file.