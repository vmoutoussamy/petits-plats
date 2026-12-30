# petits-plats

A private, local-first meal planner built with Go and SQLite. It suggests dishes from your library,
helps you fill a weekly plan, tracks meal history, and summarizes health and price scores.

## Run locally

```sh
go run .
```

Open [http://127.0.0.1:8080](http://127.0.0.1:8080) on the host, or use the host's network address
to connect from another device. The app creates `petits-plats.db` in the current directory and
imports the bundled dish data the first time it starts.

The web server listens on all network interfaces at `0.0.0.0:8080` by default. Set
`PETITS_PLATS_ADDR` to change the listen address. `PETITS_PLATS_DB` chooses another SQLite file;
SQLite runs in-process and the database file remains local to the host, not exposed as a separate
network database service. Network clients can still access the app and its data through the web
interface.

## Use

- **Theme:** use the top-right toggle to switch between light and dark. The choice is saved in
  your browser; until you choose, the app follows your system preference.
- **Meal planner:** browse months, select unplanned dates up to 14 days ahead, generate suggestions,
  then assign a dish to lunch and dinner by tapping or dragging it into a meal slot. Remove a dish
  with ×, or use the red circle to leave a slot empty; click it again to restore the slot. Use
  **Edit** in “Coming up next” to change a saved meal or leave its slot empty. Empty slots are not
  saved as meals and do not affect scores. A sticky bar
  sits flush with the top and sides of the main content area and shows all-time average health and
  price scores for saved meals, including future plans. Each planned dish counts equally, including
  repeat occurrences; unsaved selections are excluded. Scores are rounded to one decimal place, or
  shown as a dash when there is no history.
- **Dishes library:** search, filter, sort, add, and edit dishes. Scores use the 1–10 scale in the
  product requirements.
- **Statistics:** see the same all-time average scores in a dedicated section, plus health and price
  averages over the last week, month, six months, and year.
- **Configuration:** set health and price score goals and the homecooked/processed/takeout suggestion
  percentages. The percentages must total 100%; recent warnings and errors are shown below.

The database stores dishes, meal history, and configuration locally. Warning and error logs are
appended to `logs/app.log`; informational messages are not saved there. To start over, stop the app
and remove the specific `petits-plats.db` file.