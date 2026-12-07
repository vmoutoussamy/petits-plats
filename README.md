# petits-plats.app

Petits Plats is a private, local-first meal planner written in Go. It suggests seasonal dishes,
keeps your planning history in SQLite, and helps you balance home-cooked, processed, and takeout
meals.

## Run locally

Install Go 1.27 or newer, then run:

```sh
go run .
```

Open [http://127.0.0.1:8080](http://127.0.0.1:8080). The bundled JSON files seed the SQLite database
on first launch. By default, the database is `petits-plats.db` in the current directory; set
`DB_PATH` to choose another location and `LISTEN_ADDR` to change the local listen address.

The app supports calendar planning, seasonal dish suggestions, a searchable and editable dish
library, and meal-history statistics. For development, run `go test ./...` and `go build ./...`.