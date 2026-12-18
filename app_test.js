const assert = require("node:assert/strict");
const { readFileSync } = require("node:fs");
const { test } = require("node:test");
const vm = require("node:vm");

function loadApp() {
  const elements = new Map();
  const context = vm.createContext({
    document: {
      querySelector(selector) {
        if (!elements.has(selector)) {
          elements.set(selector, { innerHTML: "", addEventListener() {}, classList: { toggle() {} } });
        }
        return elements.get(selector);
      },
      querySelectorAll: () => [],
    },
    fetch: () => new Promise(() => {}),
  });
  vm.runInContext(readFileSync(`${__dirname}/static/app.js`, "utf8") + `
    globalThis.app = { state, allTimeScores, makeSuggestions, renderPlanning, renderStatistics, today };
  `, context);
  return { context, app: context.app, elements };
}

function history(today) {
  return [
    { date: "2000-01-01", dishId: 1, dishHealthyScore: 10, dishPriceScore: 1 },
    { date: today, dishId: 2, dishHealthyScore: 2, dishPriceScore: 8 },
    { date: today, dishId: 2, dishHealthyScore: 2, dishPriceScore: 8 },
    { date: "9999-12-31", dishId: 1, dishHealthyScore: 10, dishPriceScore: 1 },
  ];
}

test("all-time averages count every saved occurrence equally, including future meals but excluding drafts", () => {
  const { app } = loadApp();
  app.state.meals = history(app.today);
  app.state.plan = { draft: { dishHealthyScore: 10, dishPriceScore: 1 } };
  const scores = app.allTimeScores();
  assert.equal(scores.healthy, 6);
  assert.equal(scores.price, 4.5);
  assert.equal(scores.meals, 4);
});

test("no historical meals produce absent scores, not zero", () => {
  const { app } = loadApp();
  app.state.meals = [];
  const scores = app.allTimeScores();
  assert.equal(scores.healthy, null);
  assert.equal(scores.price, null);
  assert.equal(scores.meals, 0);
  app.renderPlanning();
});

test("favorite suggestions include only all-season and current-season favorites", () => {
  const { app } = loadApp();
  const season = ["winter", "spring", "summer", "autumn"][Math.floor(((new Date().getMonth() + 1) % 12) / 3)];
  const otherSeason = { winter: "summer", spring: "autumn", summer: "winter", autumn: "spring" }[season];
  app.state.dishes = [
    { id: 1, dishFavorite: true, dishSeasonality: "all", historyEntries: 4, dishHealthyScore: 8, dishLeftovers: false, dishWeekend: false },
    { id: 2, dishFavorite: true, dishSeasonality: season, historyEntries: 2, dishHealthyScore: 8, dishLeftovers: false, dishWeekend: false },
    { id: 3, dishFavorite: true, dishSeasonality: season, historyEntries: 3, dishHealthyScore: 8, dishLeftovers: false, dishWeekend: false },
    { id: 4, dishFavorite: true, dishSeasonality: otherSeason, historyEntries: 0, dishHealthyScore: 8, dishLeftovers: false, dishWeekend: false },
  ];
  app.state.meals = [];
  assert.deepEqual(Array.from(app.makeSuggestions(0), dish => dish.id), [2, 3]);
});

test("planner top bar and dedicated statistics section display the same history averages", async () => {
  const { context, app, elements } = loadApp();
  app.state.meals = history(app.today);
  app.renderPlanning();
  const bar = elements.get("#score-bar").innerHTML;
  assert.match(bar, /Average health score: 6/);
  assert.match(bar, /Average price score: 4\.5/);
  assert.doesNotMatch(elements.get("#view-root").innerHTML, /class="score-bar"/);

  const period = { healthy: null, price: null, meals: 0 };
  context.fetch = async () => ({
    ok: true,
    json: async () => ({ monthly: [], periods: { week: period, month: period, sixMonths: period, year: period } }),
  });
  await app.renderStatistics();
  const section = elements.get("#view-root").innerHTML.match(/<section class="panel all-time-scores"[\s\S]*?<\/section>/)?.[0];
  assert.ok(section);
  assert.match(section, /All-time average scores/);
  assert.match(section, /Health score<b>6<\/b>/);
  assert.match(section, /Price score<b class="price-value">4\.5<\/b>/);
  assert.match(section, /4 meals planned/);
});

test("coming-up panel stays visible beside the meal planner and generated plan builder", () => {
  const { app, elements } = loadApp();
  app.state.meals = [{ date: app.today, meal: "Lunch", dishName: "Tomato soup", dishOrigin: "Homecooked" }];

  app.renderPlanning();
  assert.match(elements.get("#view-root").innerHTML, /class="upcoming-sidebar"[\s\S]*Coming up next[\s\S]*Tomato soup/);

  const tomorrow = new Date(`${app.today}T12:00:00`);
  tomorrow.setDate(tomorrow.getDate() + 1);
  app.state.selectedDays.add(`${tomorrow.getFullYear()}-${String(tomorrow.getMonth() + 1).padStart(2, "0")}-${String(tomorrow.getDate()).padStart(2, "0")}`);
  app.state.generated = true;
  app.renderPlanning();
  assert.match(elements.get("#view-root").innerHTML, /class="planning-grid"[\s\S]*class="upcoming-sidebar"[\s\S]*Tomato soup/);
});

test("leftover dishes are suggested twice and expose split-price planning", () => {
  const { app } = loadApp();
  app.state.dishes = [{
    id: 1,
    dishName: "Lasagna",
    dishDescription: "",
    dishOrigin: "Homecooked",
    dishHealthyScore: 8,
    dishPriceScore: 6,
    dishSeasonality: "all",
    dishLeftovers: true,
    dishRecurrence: "",
    dishFavorite: false,
    dishWeekend: false,
    historyEntries: 0,
  }];
  app.state.meals = [];
  app.state.configuration = { homecookedPercent: 60, processedPercent: 25, takeoutPercent: 15 };
  const suggestions = app.makeSuggestions(1);
  assert.equal(suggestions.filter(dish => dish.id === 1).length, 2);
});
