# petits-plats.app

This is a application, called petits-plats.app, written in GO, that helps you plan your meal for the
week by suggesting meals from various customisable criterias.

## Run locally

```bash
go run .
```

Open http://localhost:8080.

The app uses a local SQLite database (`petits-plats.db`) and seeds the dish library from the three
JSON files on first start.