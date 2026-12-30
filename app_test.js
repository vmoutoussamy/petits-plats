const assert = require("node:assert/strict");
const { readFileSync } = require("node:fs");
const { test } = require("node:test");
const vm = require("node:vm");

function loadTheme({ saved = null, dark = false, storageFails = false } = {}) {
  const listeners = {};
  const attributes = {};
  const icon = {};
  const button = {
    setAttribute(name, value) { attributes[name] = value; },
    querySelector() { return icon; },
    addEventListener(type, callback) { listeners[type] = callback; },
  };
  const meta = { setAttribute(name, value) { this[name] = value; } };
  const media = { matches: dark, addEventListener(type, callback) { listeners.system = callback; } };
  const storage = {
    value: saved,
    getItem() { if (storageFails) throw new Error("unavailable"); return this.value; },
    setItem(key, value) { if (storageFails) throw new Error("unavailable"); this.value = value; },
  };
  const document = {
    documentElement: { dataset: {} },
    querySelector(selector) { return selector === "#theme-toggle" ? button : meta; },
    addEventListener(type, callback) { listeners[type] = callback; },
  };
  vm.runInNewContext(readFileSync(`${__dirname}/static/theme.js`, "utf8"), {
    document, localStorage: storage, window: { matchMedia: () => media }, console: { warn() {} },
  });
  listeners.DOMContentLoaded();
  return { document, listeners, attributes, icon, meta, media, storage };
}

test("theme follows the system until toggled, then saves and restores the choice", () => {
  const theme = loadTheme({ dark: true });
  assert.equal(theme.document.documentElement.dataset.theme, "dark");
  assert.equal(theme.attributes["aria-label"], "Switch to light theme");
  assert.equal(theme.meta.content, "#1b241e");
  theme.listeners.click();
  assert.equal(theme.storage.value, "light");
  assert.equal(theme.icon.textContent, "☾");
  theme.media.matches = false;
  theme.listeners.system();
  theme.media.matches = true;
  theme.listeners.system();
  assert.equal(theme.document.documentElement.dataset.theme, "light");
  assert.equal(loadTheme({ saved: theme.storage.value, dark: true }).document.documentElement.dataset.theme, "light");
});

test("theme follows system changes and remains usable without storage", () => {
  const theme = loadTheme({ storageFails: true });
  theme.media.matches = true;
  theme.listeners.system();
  assert.equal(theme.document.documentElement.dataset.theme, "dark");
  theme.listeners.click();
  assert.equal(theme.document.documentElement.dataset.theme, "light");
  assert.equal(theme.attributes["aria-label"], "Switch to dark theme");
});

function loadApp() {
  const elements = new Map();
  const groups = new Map();
  const makeElement = () => ({
    innerHTML: "", listeners: {},
    addEventListener(type, listener) { this.listeners[type] = listener; },
    classList: { toggle() {}, add() {}, remove() {} },
  });
  const context = vm.createContext({
    document: {
      querySelector(selector) {
        if (!elements.has(selector)) {
          elements.set(selector, makeElement());
        }
        return elements.get(selector);
      },
      querySelectorAll: selector => groups.get(selector) || [],
    },
    fetch: () => new Promise(() => {}),
    setTimeout() {},
    clearTimeout() {},
  });
  vm.runInContext(readFileSync(`${__dirname}/static/app.js`, "utf8") + `
    globalThis.app = { state, allTimeScores, makeSuggestions, renderPlanning, renderStatistics, assignDish, editUpcomingSlot, savePlan, dishCard, today };
  `, context);
  return { context, app: context.app, elements, groups, makeElement };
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

test("dish cards place logo-only tags under the name and omit the dish type from the title", () => {
  const { app } = loadApp();
  const html = app.dishCard({
    id: 1,
    dishName: "Garden pasta",
    dishDescription: "Pasta with seasonal vegetables",
    dishOrigin: "Homecooked",
    dishHealthyScore: 8,
    dishPriceScore: 4,
    dishSeasonality: "summer",
    dishVege: true,
    dishLeftovers: true,
    dishRecurrence: "bi-weekly",
    dishFavorite: true,
    historyEntries: 2,
  });

  assert.match(html, /<h3>Garden pasta<\/h3><div class="dish-tags">[\s\S]*?<\/div><p>Pasta with seasonal vegetables<\/p>/);
  assert.doesNotMatch(html, /<p>Homecooked<\/p>/);
  assert.match(html, /aria-label="Summer" title="Summer">☀️/);
  assert.match(html, /aria-label="Vegetarian" title="Vegetarian">🥬/);
  assert.match(html, /aria-label="Leftovers" title="Leftovers">♻️/);
  assert.match(html, /class="tag tag-recurrence" role="img" aria-label="bi-weekly" title="bi-weekly">⏰ 2W/);
  assert.match(html, /aria-label="Favorite" title="Favorite">★/);
  const tagContents = [...html.matchAll(/<span class="tag(?: tag-recurrence)?"[^>]*>(.*?)<\/span>/g)].map(([, content]) => content);
  assert.deepEqual(tagContents, ["☀️", "🥬", "♻️", "⏰ 2W", "★"]);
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

test("calendar displays Lunch above Dinner with distinct meal colors", () => {
  const { app, elements } = loadApp();
  app.state.meals = [
    { date: app.today, meal: "Dinner", dishName: "Roast vegetables" },
    { date: app.today, meal: "Lunch", dishName: "Tomato soup" },
  ];

  app.renderPlanning();
  const calendar = elements.get("#view-root").innerHTML;
  const lunchIndex = calendar.indexOf('class="meal-chip lunch">L · Tomato soup');
  const dinnerIndex = calendar.indexOf('class="meal-chip dinner">D · Roast vegetables');
  assert.notEqual(lunchIndex, -1);
  assert.notEqual(dinnerIndex, -1);
  assert.ok(lunchIndex < dinnerIndex);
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

test("coming-up meals open an editable day with its current dishes preselected", () => {
  const { app, elements, groups, makeElement } = loadApp();
  const dish = { id: 1, dishName: "Tomato soup", dishOrigin: "Homecooked", dishSeasonality: "all", dishHealthyScore: 8, dishPriceScore: 4 };
  app.state.dishes = [dish];
  app.state.meals = [{ date: app.today, meal: "Lunch", dishId: 1, dishName: dish.dishName, dishOrigin: dish.dishOrigin }];
  const editButton = Object.assign(makeElement(), { dataset: { editUpcoming: `${app.today}/Lunch` } });
  groups.set("[data-edit-upcoming]", [editButton]);

  app.renderPlanning();
  assert.match(elements.get("#view-root").innerHTML, /data-edit-upcoming=/);
  editButton.listeners.click();

  assert.equal(app.state.replacePlannedDays, true);
  assert.equal(app.state.plan[`${app.today}/Lunch`].id, 1);
  assert.equal(app.state.plan[`${app.today}/Dinner`], null);
  assert.match(elements.get("#view-root").innerHTML, /Your meal slots/);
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

test("slot actions return suggestion occurrences and toggle intentional empty slots", () => {
  const { app, elements, groups, makeElement } = loadApp();
  const dish = { id: 1, dishName: "Lasagna", dishOrigin: "Homecooked", dishSeasonality: "all", dishHealthyScore: 8, dishPriceScore: 6, dishLeftovers: true };
  const lunch = `${app.today}/Lunch`;
  const dinner = `${app.today}/Dinner`;
  app.state.dishes = [dish];
  app.state.suggestions = [dish, dish];
  app.state.selectedDays.add(app.today);
  app.state.generated = true;
  const remove = Object.assign(makeElement(), { dataset: { removeSlot: lunch } });
  const empty = Object.assign(makeElement(), { dataset: { emptySlot: dinner } });
  groups.set("[data-remove-slot]", [remove]);
  groups.set("[data-empty-slot]", [empty]);
  const click = button => button.listeners.click({ stopPropagation() {} });
  const html = () => elements.get("#view-root").innerHTML;

  app.assignDish(1, lunch);
  assert.match(html(), /1 suggestions/);
  assert.match(html(), /aria-label="Remove Lunch dish"/);
  click(empty);
  assert.equal(app.state.plan[dinner], null);
  assert.match(html(), /aria-label="Restore Dinner slot"/);
  assert.match(html(), /id="save-plan" >Save/);
  click(remove);
  assert.equal(app.state.plan[lunch], undefined);
  assert.match(html(), /2 suggestions/);
  assert.match(html(), /id="save-plan" disabled/);
  click(empty);
  assert.equal(app.state.plan[dinner], undefined);
  app.assignDish(1, dinner);
  click(empty);
  assert.equal(app.state.plan[dinner], null);
  assert.match(html(), /2 suggestions/);
});

test("saving a plan sends empty slots without a dish and keeps unfinished slots distinct", async () => {
  const { context, app } = loadApp();
  const dish = { id: 1, dishName: "Soup" };
  app.state.selectedDays.add(app.today);
  app.state.replacePlannedDays = true;
  app.state.plan[`${app.today}/Lunch`] = dish;
  app.state.plan[`${app.today}/Dinner`] = null;
  let payload;
  context.fetch = async (path, options) => {
    if (path === "/api/plan") {
      payload = JSON.parse(options.body);
      return { ok: true, json: async () => ({ status: "saved" }) };
    }
    return { ok: true, json: async () => path === "/api/config" ? {} : [] };
  };
  await app.savePlan();
  assert.equal(payload.replaceExisting, true);
  assert.deepEqual(payload.meals, [
    { date: app.today, meal: "Lunch", dishId: 1, empty: false },
    { date: app.today, meal: "Dinner", empty: true },
  ]);
});
