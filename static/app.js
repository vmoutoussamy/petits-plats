const state = {
  view: "planning",
  dishes: [],
  meals: [],
  month: new Date(new Date().getFullYear(), new Date().getMonth(), 1),
  selectedDays: new Set(),
  generated: false,
  replacePlannedDays: false,
  activeDate: null,
  activeMeal: "Lunch",
  plan: {},
  suggestions: [],
  pickerTab: "suggested",
  pickerQuery: "",
  filters: new Set(),
  page: 1,
  sortBy: "added",
  stats: null,
  configuration: null,
  logs: [],
};

const root = document.querySelector("#view-root");
const toast = document.querySelector("#toast");
const dialog = document.querySelector("#dish-dialog");
const dishForm = document.querySelector("#dish-form");
const fmtDay = new Intl.DateTimeFormat("en", { weekday: "long", month: "short", day: "numeric" });
const fmtShort = new Intl.DateTimeFormat("en", { month: "short", day: "numeric" });
const fmtMonth = new Intl.DateTimeFormat("en", { month: "long", year: "numeric" });
const today = dateKey(new Date());

async function api(path, options = {}) {
  const response = await fetch(path, {
    ...options,
    headers: { "Content-Type": "application/json", ...(options.headers || {}) },
  });
  if (!response.ok) {
    const body = await response.json().catch(() => ({}));
    throw new Error(body.error || `Request failed (${response.status})`);
  }
  if (response.status === 204) return null;
  return response.json();
}

function dateKey(date) {
  const local = new Date(date.getTime() - date.getTimezoneOffset() * 60000);
  return local.toISOString().slice(0, 10);
}

function parseDate(value) {
  return new Date(`${value}T12:00:00`);
}

function escapeHTML(value = "") {
  return String(value).replace(/[&<>"']/g, char => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[char]);
}

function showToast(message, isError = false) {
  toast.textContent = message;
  toast.classList.toggle("error", isError);
  toast.classList.add("show");
  clearTimeout(showToast.timer);
  showToast.timer = setTimeout(() => toast.classList.remove("show"), 2800);
}

function originEmoji(origin) {
  return ({ Homecooked: "🥘", Processed: "🥫", Takeout: "🍕" })[origin] || "🥘";
}

function seasonEmoji(season) {
  return ({ all: "🌲", winter: "❄️", spring: "🌸", summer: "☀️", autumn: "🍁" })[season] || "🌲";
}

function historyFor(dish) {
  return state.meals.filter(meal => meal.dishId === dish.id);
}

function allTimeScores() {
  const meals = state.meals;
  const average = key => meals.length
    ? Math.round(meals.reduce((total, meal) => total + meal[key], 0) / meals.length * 10) / 10
    : null;
  return { healthy: average("dishHealthyScore"), price: average("dishPriceScore"), meals: meals.length };
}

function formatScore(score) {
  return score === null ? "—" : score;
}

async function refreshData() {
  const [dishes, meals, configuration] = await Promise.all([api("/api/dishes"), api("/api/meals"), api("/api/config")]);
  state.dishes = dishes;
  state.meals = meals;
  state.configuration = configuration;
}

async function navigate(view) {
  state.view = view;
  document.querySelectorAll(".nav-link").forEach(button => button.classList.toggle("active", button.dataset.view === view));
  if (view === "statistics") state.stats = await api("/api/stats");
  if (view === "configuration") {
    [state.configuration, state.logs] = await Promise.all([api("/api/config"), api("/api/logs")]);
  }
  render();
}

document.querySelectorAll(".nav-link").forEach(button => button.addEventListener("click", () => navigate(button.dataset.view).catch(error => showToast(error.message, true))));
document.querySelector("#new-dish-shortcut").addEventListener("click", () => openDishDialog());

function render() {
  document.querySelector("#score-bar").classList.toggle("hidden", state.view !== "planning");
  if (state.view === "planning") renderPlanning();
  if (state.view === "library") renderLibrary();
  if (state.view === "statistics") renderStatistics();
  if (state.view === "configuration") renderConfiguration();
}

function renderPlanning() {
  const year = state.month.getFullYear();
  const month = state.month.getMonth();
  const first = new Date(year, month, 1);
  const offset = (first.getDay() + 6) % 7;
  const daysInMonth = new Date(year, month + 1, 0).getDate();
  const cells = [];
  for (let i = 0; i < offset; i++) cells.push(`<div class="day-cell empty"></div>`);
  for (let day = 1; day <= daysInMonth; day++) {
    const date = new Date(year, month, day);
    const key = dateKey(date);
    const daily = ["Lunch", "Dinner"].flatMap(type => state.meals.filter(meal => meal.date === key && meal.meal === type));
    const minKey = today;
    const max = new Date();
    max.setDate(max.getDate() + 14);
    const selectable = key >= minKey && key <= dateKey(max) && daily.length === 0;
    const classes = ["day-cell", key === today ? "today" : "", daily.length ? "planned" : "", selectable ? "selectable" : "", state.selectedDays.has(key) ? "selected" : "", key < today ? "muted" : ""].filter(Boolean).join(" ");
    const chips = daily.map(meal => `<span class="meal-chip ${meal.meal === "Lunch" ? "lunch" : "dinner"}">${meal.meal === "Lunch" ? "L" : "D"} · ${escapeHTML(meal.dishName)}</span>`).join("");
    cells.push(`<button class="${classes}" data-date="${key}" ${selectable ? "" : "disabled"} aria-label="${escapeHTML(fmtDay.format(date))}${daily.length ? ", planned" : ""}">
      <span class="day-number">${day}</span>${chips}</button>`);
  }
  while (cells.length % 7) cells.push(`<div class="day-cell empty"></div>`);
  const selectedDates = [...state.selectedDays].sort();
  const currentMeals = selectedDates.flatMap(date => ["Lunch", "Dinner"].map(meal => ({ date, meal, dish: state.plan[`${date}/${meal}`] || null })));
  const scores = allTimeScores();
  const plannerContent = state.generated ? renderPlanBuilder(selectedDates, currentMeals) : "";

  document.querySelector("#score-bar").innerHTML = `
    <span class="score-bar-item" aria-label="Average health score: ${formatScore(scores.healthy)}"><span aria-hidden="true">🥦</span> ${formatScore(scores.healthy)}</span>
    <span class="score-bar-item price" aria-label="Average price score: ${formatScore(scores.price)}"><span aria-hidden="true">€</span> ${formatScore(scores.price)}</span>
  `;
  root.innerHTML = `
    <div class="planner-layout">
      <div class="planner-main">
        <div class="page-heading"><div><h1>Plan your meals</h1></div></div>
        <section class="calendar-card">
          <div class="calendar-head"><span class="month-title">${fmtMonth.format(state.month)}</span><div class="month-actions"><button class="icon-button" id="prev-month" aria-label="Previous month">‹</button><button class="icon-button" id="next-month" aria-label="Next month">›</button><button class="today-button" id="today-month">Today</button></div></div>
          <div class="weekday-row">${["MON", "TUE", "WED", "THU", "FRI", "SAT", "SUN"].map(day => `<span>${day}</span>`).join("")}</div>
          <div class="calendar-grid">${cells.join("")}</div>
          <div class="calendar-legend"><span><i class="legend-dot"></i> Available to plan</span><span>Tap a day within the next two weeks</span></div>
        </section>
        <div class="planner-toolbar"><div><h2>${selectedDates.length ? `${selectedDates.length} day${selectedDates.length > 1 ? "s" : ""} selected` : "Coming up"}</h2><p>${selectedDates.length ? "Choose your meals for each selected day." : ""}</p></div>
          <div class="planner-tools">${selectedDates.length ? `<button class="button button-quiet" id="clear-selection">Clear</button><button class="button button-primary" id="generate-plan">${state.generated ? "Refresh suggestions" : "Generate plan"} <span>↗</span></button>` : ""}</div></div>
        ${plannerContent}
      </div>
      <aside class="upcoming-sidebar" aria-label="Coming up next">${renderUpcoming()}</aside>
    </div>
  `;
  document.querySelector("#prev-month").addEventListener("click", () => { state.month = new Date(year, month - 1, 1); renderPlanning(); });
  document.querySelector("#next-month").addEventListener("click", () => { state.month = new Date(year, month + 1, 1); renderPlanning(); });
  document.querySelector("#today-month").addEventListener("click", () => { state.month = new Date(new Date().getFullYear(), new Date().getMonth(), 1); renderPlanning(); });
  document.querySelectorAll(".day-cell.selectable").forEach(button => button.addEventListener("click", () => {
    const key = button.dataset.date;
    if (state.selectedDays.has(key)) state.selectedDays.delete(key); else state.selectedDays.add(key);
    state.generated = false; state.replacePlannedDays = false;
    state.plan = {};
    renderPlanning();
  }));
  document.querySelector("#clear-selection")?.addEventListener("click", () => { state.selectedDays.clear(); state.generated = false; state.replacePlannedDays = false; state.plan = {}; renderPlanning(); });
  document.querySelector("#generate-plan")?.addEventListener("click", () => {
    state.generated = true;
    state.suggestions = makeSuggestions(selectedDates.length);
    state.activeDate = selectedDates[0];
    state.activeMeal = "Lunch";
    state.pickerTab = "suggested";
    renderPlanning();
  });
  document.querySelectorAll("[data-edit-upcoming]").forEach(button => button.addEventListener("click", () => editUpcomingSlot(button.dataset.editUpcoming)));
  if (state.generated) bindPlanBuilder(selectedDates);
}

function renderUpcoming() {
  const future = state.meals.filter(meal => meal.date >= today).sort((a, b) => a.date.localeCompare(b.date)).slice(0, 8);
  if (!future.length) {
    return `<section class="panel"><div class="panel-title"><h3>Coming up next</h3></div><div class="empty-state">No meals on the calendar yet. Pick a day above to start planning your week.</div></section>`;
  }
  const grouped = Object.groupBy ? Object.groupBy(future, meal => meal.date) : future.reduce((groups, meal) => ((groups[meal.date] ||= []).push(meal), groups), {});
  return `<section class="panel"><div class="panel-title"><h3>Coming up next</h3><small>${future.length} planned meals</small></div><div class="meal-list">${Object.entries(grouped).map(([date, meals]) =>
    `<div class="meal-row"><span class="meal-date">${escapeHTML(fmtDay.format(parseDate(date)))}</span>${["Lunch", "Dinner"].map(type => { const meal = meals.find(item => item.meal === type); return `<div class="meal-slot ${meal ? "filled" : ""}"><b>${type}</b>${meal ? `<span class="inline-logo">${originEmoji(meal.dishOrigin)}</span> ${escapeHTML(meal.dishName)}` : "Not planned"}<button type="button" class="upcoming-edit" data-edit-upcoming="${escapeHTML(`${date}/${type}`)}" aria-label="Edit ${type} on ${escapeHTML(fmtDay.format(parseDate(date)))}">Edit</button></div>`; }).join("")}</div>`
  ).join("")}</div></section>`;
}

function editUpcomingSlot(slot) {
  if (state.selectedDays.size) {
    showToast("Save or clear your current plan before editing a meal.", true);
    return;
  }
  const [date, meal] = slot.split("/");
  if (!date || !["Lunch", "Dinner"].includes(meal)) return;
  state.selectedDays = new Set([date]);
  state.plan = {};
  for (const type of ["Lunch", "Dinner"]) {
    const planned = state.meals.find(item => item.date === date && item.meal === type);
    state.plan[`${date}/${type}`] = planned ? state.dishes.find(dish => dish.id === planned.dishId) : null;
  }
  state.replacePlannedDays = true;
  state.generated = true;
  state.suggestions = makeSuggestions(1);
  state.activeDate = date;
  state.activeMeal = meal;
  state.pickerTab = "suggested";
  state.month = new Date(parseDate(date).getFullYear(), parseDate(date).getMonth(), 1);
  renderPlanning();
}

function renderPlanBuilder(selectedDates, currentMeals) {
  const assigned = Object.values(state.plan).filter(Boolean);
  const remaining = new Map();
  for (const dish of assigned) remaining.set(dish.id, (remaining.get(dish.id) || 0) + 1);
  const suggestions = state.suggestions.filter(dish => {
    const count = remaining.get(dish.id) || 0;
    if (!count) return true;
    remaining.set(dish.id, count - 1);
    return false;
  });
  const recurrent = state.dishes.filter(dish => dish.dishRecurrence === "weekly");
  let available = state.dishes;
  if (state.pickerTab === "suggested") available = suggestions;
  if (state.pickerTab === "recurrent") available = recurrent;
  if (state.pickerTab === "custom") available = state.dishes.filter(dish => dish.dishName.toLowerCase().includes(state.pickerQuery.toLowerCase()));
  const cards = available.map(dish => pickerCard(dish)).join("") || `<div class="empty-state">No dishes here yet. Add one to your library.</div>`;
  return `<div class="planning-grid">
    <section class="panel"><div class="panel-title"><h3>Your meal slots</h3><small>Tap a slot, then pick a dish</small></div>
      <div class="meal-list">${selectedDates.map(date => `<div class="meal-row"><span class="meal-date">${escapeHTML(fmtDay.format(parseDate(date)))}</span>${["Lunch", "Dinner"].map(type => {
        const key = `${date}/${type}`;
        const chosen = state.plan[key];
        const empty = chosen === null;
        const active = state.activeDate === date && state.activeMeal === type;
        return `<div class="meal-slot ${chosen ? "filled" : ""} ${empty ? "skipped-slot" : ""} ${active ? "active-slot" : ""}" data-slot="${escapeHTML(key)}" tabindex="0"><div class="slot-actions">${chosen ? `<button type="button" class="slot-action" data-remove-slot="${escapeHTML(key)}" aria-label="Remove ${type} dish" title="Remove dish">×</button>` : ""}<button type="button" class="slot-action" data-empty-slot="${escapeHTML(key)}" aria-label="${empty ? "Restore" : "Set empty"} ${type} slot" aria-pressed="${empty}" title="${empty ? "Restore slot" : "Set slot empty"}">${empty ? "●" : "○"}</button></div><b>${type}</b>${chosen ? `<span class="inline-logo">${originEmoji(chosen.dishOrigin)}</span> ${escapeHTML(chosen.dishName)}` : empty ? "Empty" : "Choose a dish"}</div>`;
      }).join("")}</div>`).join("")}</div>
      <div class="save-row"><button class="button button-primary" id="save-plan" ${currentMeals.every(item => state.plan[`${item.date}/${item.meal}`] !== undefined) ? "" : "disabled"}>Save plan <span>↗</span></button></div>
    </section>
    <section class="panel"><div class="panel-title"><h3>Find your dishes</h3><small>${suggestions.length} suggestions</small></div>
      <div class="selection-guide">Select a slot, then pick or drag a dish. Use ○ to leave a slot empty.</div>
      <div class="section-tabs"><button class="section-tab ${state.pickerTab === "suggested" ? "active" : ""}" data-tab="suggested">Suggested</button><button class="section-tab ${state.pickerTab === "recurrent" ? "active" : ""}" data-tab="recurrent">Recurrent</button><button class="section-tab ${state.pickerTab === "custom" ? "active" : ""}" data-tab="custom">Custom</button></div>
      ${state.pickerTab === "custom" ? `<input class="search-input picker-search" id="picker-search" placeholder="Search your dishes…" value="${escapeHTML(state.pickerQuery)}">` : ""}
      <div class="dish-picker" id="dish-picker">${cards}</div>
    </section>
  </div>`;
}

function pickerCard(dish) {
  const leftoverNote = dish.dishLeftovers ? `<small>♻️</small>` : "";
  return `<button class="picker-card" draggable="true" data-dish-id="${dish.id}">
    <span class="dish-emoji">${originEmoji(dish.dishOrigin)}</span>
    <span class="picker-info"><strong>${escapeHTML(dish.dishName)}</strong><small><span class="inline-logo">${seasonEmoji(dish.dishSeasonality)}</span></small>${leftoverNote}</span>
    <span class="picker-metrics"><span class="inline-logo">🥦</span> ${dish.dishHealthyScore} · <span class="inline-logo">€</span> ${dish.dishLeftovers ? Number(dish.dishPriceScore / 2).toFixed(dish.dishPriceScore % 2 ? 1 : 0) : dish.dishPriceScore}</span>
  </button>`;
}

function makeSuggestions(dayCount) {
  const now = new Date();
  const season = ["winter", "spring", "summer", "autumn"][Math.floor(((now.getMonth() + 1) % 12) / 3)];
  const weekStart = date => {
    const start = new Date(date.getFullYear(), date.getMonth(), date.getDate());
    start.setDate(start.getDate() - ((start.getDay() + 6) % 7));
    return dateKey(start);
  };
  const previousWeek = weekStart(new Date(now.getFullYear(), now.getMonth(), now.getDate() - 7));
  const previousMonth = new Date(now.getFullYear(), now.getMonth() - 1, 1);
  const historyEligible = dish => {
    const history = historyFor(dish).map(entry => parseDate(entry.date));
    if (dish.dishRecurrence === "bi-weekly" && history.some(date => weekStart(date) === previousWeek)) return false;
    if (dish.dishRecurrence === "monthly" && history.some(date =>
      date.getFullYear() === previousMonth.getFullYear() && date.getMonth() === previousMonth.getMonth()
    )) return false;
    return true;
  };
  const temp = state.dishes.filter(dish =>
    (dish.dishSeasonality === "all" || dish.dishSeasonality === season) &&
    dish.dishRecurrence !== "weekly" && historyEligible(dish)
  ).sort((a, b) => a.historyEntries - b.historyEntries);
  const suggestions = [];
  const used = new Set();
  const take = (predicate, count) => {
    for (const dish of temp) {
      if (count <= 0) break;
      if (!used.has(dish.id) && predicate(dish)) {
        suggestions.push(dish);
        used.add(dish.id);
        count--;
      }
    }
  };
  const meals = dayCount * 2;
  const mix = state.configuration || { homecookedPercent: 60, processedPercent: 25, takeoutPercent: 15 };
  take(dish => dish.dishOrigin === "Homecooked" && dish.dishHealthyScore >= 3, Math.floor(meals * mix.homecookedPercent / 100));
  take(dish => dish.dishOrigin === "Processed" && dish.dishHealthyScore >= 3, Math.floor(meals * mix.processedPercent / 100));
  take(dish => dish.dishOrigin === "Takeout", Math.floor(meals * mix.takeoutPercent / 100));
  const available = temp.filter(dish => !used.has(dish.id));
  for (const dish of [...available].sort(() => Math.random() - .5).slice(0, Math.floor(meals * .33))) {
    suggestions.push(dish);
    used.add(dish.id);
  }
  take(dish => dish.dishWeekend, 1);
  for (const origin of ["Homecooked", "Processed", "Takeout"]) {
    if (!suggestions.some(dish => dish.dishOrigin === origin && dish.dishHealthyScore < 3)) {
      take(dish => dish.dishOrigin === origin && dish.dishHealthyScore < 3, 1);
    }
  }
  for (const dish of temp) if (dish.dishLeftovers && used.has(dish.id)) suggestions.push(dish);
  const favorites = state.dishes
    .filter(dish => dish.dishFavorite && (dish.dishSeasonality === "all" || dish.dishSeasonality === season))
    .sort((a, b) => a.historyEntries - b.historyEntries)
    .slice(0, 2);
  for (const favorite of favorites) if (!suggestions.some(dish => dish.id === favorite.id)) suggestions.push(favorite);
  return suggestions;
}

function bindPlanBuilder(selectedDates) {
  document.querySelectorAll(".meal-slot[data-slot]").forEach(slot => {
    const activate = () => {
      const [date, meal] = slot.dataset.slot.split("/");
      state.activeDate = date; state.activeMeal = meal;
      renderPlanning();
    };
    slot.addEventListener("click", activate);
    slot.addEventListener("keydown", event => { if (event.target === slot && (event.key === "Enter" || event.key === " ")) { event.preventDefault(); activate(); } });
    slot.addEventListener("dragover", event => { event.preventDefault(); slot.classList.add("active-slot"); });
    slot.addEventListener("dragleave", () => slot.classList.remove("active-slot"));
    slot.addEventListener("drop", event => { event.preventDefault(); assignDish(Number(event.dataTransfer.getData("dishId")), slot.dataset.slot); });
  });
  document.querySelectorAll("[data-remove-slot]").forEach(button => button.addEventListener("click", event => {
    event.stopPropagation();
    delete state.plan[button.dataset.removeSlot];
    renderPlanning();
  }));
  document.querySelectorAll("[data-empty-slot]").forEach(button => button.addEventListener("click", event => {
    event.stopPropagation();
    const slot = button.dataset.emptySlot;
    if (state.plan[slot] === null) delete state.plan[slot];
    else state.plan[slot] = null;
    renderPlanning();
  }));
  document.querySelectorAll(".picker-card").forEach(card => {
    card.addEventListener("click", () => assignDish(Number(card.dataset.dishId), `${state.activeDate}/${state.activeMeal}`));
    card.addEventListener("dragstart", event => event.dataTransfer.setData("dishId", card.dataset.dishId));
  });
  document.querySelectorAll(".section-tab").forEach(button => button.addEventListener("click", () => { state.pickerTab = button.dataset.tab; renderPlanning(); }));
  document.querySelector("#picker-search")?.addEventListener("input", event => {
    state.pickerQuery = event.target.value;
    const position = event.target.selectionStart;
    renderPlanning();
    const search = document.querySelector("#picker-search");
    search.focus(); search.setSelectionRange(position, position);
  });
  document.querySelector("#save-plan").addEventListener("click", savePlan);
}

function assignDish(id, slot) {
  const dish = state.dishes.find(item => item.id === id);
  if (!dish || !slot || slot.startsWith("undefined")) {
    showToast("Choose a meal slot first.", true);
    return;
  }
  state.plan[slot] = dish;
  renderPlanning();
}

async function savePlan() {
  const days = [...state.selectedDays];
  const meals = days.flatMap(date => ["Lunch", "Dinner"].map(meal => {
    const dish = state.plan[`${date}/${meal}`];
    return { date, meal, dishId: dish?.id, empty: dish === null };
  }));
  try {
    await api("/api/plan", { method: "POST", body: JSON.stringify({ days, meals, replaceExisting: state.replacePlannedDays }) });
    await refreshData();
    state.selectedDays.clear(); state.generated = false; state.replacePlannedDays = false; state.plan = {};
    showToast("Your meal plan is saved.");
    renderPlanning();
  } catch (error) {
    showToast(error.message, true);
  }
}

const filterOptions = [
  ["Homecooked", "Homecooked"], ["Processed", "Processed"], ["Takeout", "Takeout"], ["Favorite", "favorite"],
  ["Winter", "winter"], ["Spring", "spring"], ["Summer", "summer"], ["Autumn", "autumn"],
  ["Vegetarian", "vegetarian"], ["Weekly", "weekly"], ["Bi-weekly", "bi-weekly"], ["Monthly", "monthly"], ["Leftovers", "leftovers"],
];

function renderLibrary() {
  let dishes = state.dishes.filter(dish => {
    const query = state.libraryQuery || "";
    if (query && !`${dish.dishName} ${dish.dishDescription}`.toLowerCase().includes(query.toLowerCase())) return false;
    return [...state.filters].every(filter => {
      if (filter === "favorite") return dish.dishFavorite;
      if (filter === "vegetarian") return dish.dishVege;
      if (filter === "leftovers") return dish.dishLeftovers;
      if (["weekly", "bi-weekly", "monthly"].includes(filter)) return dish.dishRecurrence === filter;
      if (["Homecooked", "Processed", "Takeout"].includes(filter)) return dish.dishOrigin === filter;
      return dish.dishSeasonality === filter;
    });
  });
  if (state.sortBy === "healthy") dishes.sort((a, b) => b.dishHealthyScore - a.dishHealthyScore);
  if (state.sortBy === "price") dishes.sort((a, b) => a.dishPriceScore - b.dishPriceScore);
  if (state.sortBy === "history") dishes.sort((a, b) => b.historyEntries - a.historyEntries);
  if (state.sortBy === "added") dishes.sort((a, b) => b.dishAddedTime.localeCompare(a.dishAddedTime));
  const totalPages = Math.max(1, Math.ceil(dishes.length / 20));
  state.page = Math.min(state.page, totalPages);
  const pageDishes = dishes.slice((state.page - 1) * 20, state.page * 20);
  root.innerHTML = `
    <div class="page-heading"><div><h1>Dishes library</h1></div></div>
    <div class="library-toolbar"><input class="search-input" id="library-search" placeholder="⌕  Search a dish…" value="${escapeHTML(state.libraryQuery || "")}"><select class="sort-select" id="dish-sort"><option value="added">Recently added</option><option value="healthy">Health score</option><option value="price">Price score</option><option value="history">Most planned</option></select></div>
    <div class="filter-wrap">${filterOptions.map(([label, key]) => `<button class="filter-chip ${state.filters.has(key) ? "active" : ""}" data-filter="${key}">${label}</button>`).join("")}</div>
    <div class="planner-toolbar"><div><h2>Your dishes <span style="color:#a0a99f;font-weight:500">(${dishes.length})</span></h2><p>Sorted by ${state.sortBy === "added" ? "recent addition" : state.sortBy === "healthy" ? "health score" : state.sortBy === "price" ? "price score" : "plan history"}.</p></div></div>
    ${pageDishes.length ? `<div class="dish-grid">${pageDishes.map(dishCard).join("")}</div>` : `<section class="panel"><div class="empty-state">No dishes match those filters. Try changing your search or add a new dish.</div></section>`}
    ${totalPages > 1 ? `<div class="pagination"><button id="page-prev" ${state.page <= 1 ? "disabled" : ""}>← Previous</button><span>Page ${state.page} of ${totalPages}</span><button id="page-next" ${state.page >= totalPages ? "disabled" : ""}>Next →</button></div>` : ""}
  `;
  document.querySelector("#dish-sort").value = state.sortBy;
  document.querySelector("#dish-sort").addEventListener("change", event => { state.sortBy = event.target.value; state.page = 1; renderLibrary(); });
  document.querySelector("#library-search").addEventListener("input", event => { state.libraryQuery = event.target.value; state.page = 1; renderLibrary(); const input = document.querySelector("#library-search"); input.focus(); input.setSelectionRange(event.target.selectionStart, event.target.selectionStart); });
  document.querySelectorAll(".filter-chip").forEach(button => button.addEventListener("click", () => {
    if (state.filters.has(button.dataset.filter)) state.filters.delete(button.dataset.filter); else state.filters.add(button.dataset.filter);
    state.page = 1; renderLibrary();
  }));
  document.querySelectorAll(".edit-dish").forEach(button => button.addEventListener("click", () => {
    const dish = state.dishes.find(item => item.id === Number(button.dataset.id));
    openDishDialog(dish);
  }));
  document.querySelector("#page-prev")?.addEventListener("click", () => { state.page--; renderLibrary(); });
  document.querySelector("#page-next")?.addEventListener("click", () => { state.page++; renderLibrary(); });
}

function dishCard(dish) {
  const tags = [
    { label: dish.dishSeasonality === "all" ? "All year" : `${dish.dishSeasonality[0].toUpperCase()}${dish.dishSeasonality.slice(1)}`, logo: seasonEmoji(dish.dishSeasonality) },
    dish.dishVege ? { label: "Vegetarian", logo: "🥬" } : null,
    dish.dishLeftovers ? { label: "Leftovers", logo: "♻️" } : null,
    dish.dishRecurrence ? { label: dish.dishRecurrence, logo: `⏰ ${({ weekly: "W", "bi-weekly": "2W", monthly: "M" })[dish.dishRecurrence]}` } : null,
    dish.dishFavorite ? { label: "Favorite", logo: "★" } : null,
  ].filter(Boolean);
  return `<article class="dish-card"><div class="dish-card-head"><span class="dish-emoji">${originEmoji(dish.dishOrigin)}</span><div class="dish-card-title"><h3>${escapeHTML(dish.dishName)}</h3><div class="dish-tags">${tags.map(({ label, logo }) => `<span class="tag${["weekly", "bi-weekly", "monthly"].includes(label) ? " tag-recurrence" : ""}" role="img" aria-label="${escapeHTML(label)}" title="${escapeHTML(label)}">${logo}</span>`).join("")}</div><p>${escapeHTML(dish.dishDescription || "")}</p></div><button class="edit-dish" data-id="${dish.id}" aria-label="Edit ${escapeHTML(dish.dishName)}">···</button></div>
    <div class="dish-card-foot"><span><span class="inline-logo">🥦</span> <b>${dish.dishHealthyScore}</b> &nbsp; · &nbsp; <span class="inline-logo">€</span> <b>${dish.dishPriceScore}</b></span><span>${dish.historyEntries} planned</span></div></article>`;
}

function openDishDialog(dish = null) {
  dishForm.reset();
  dishForm.elements.id.value = dish?.id || "";
  document.querySelector("#dish-dialog-title").textContent = dish ? "Edit this dish" : "Add a dish";
  if (dish) {
    for (const key of ["dishName", "dishDescription", "dishOrigin", "dishHealthyScore", "dishPriceScore", "dishSeasonality", "dishRecurrence"]) {
      dishForm.elements[key].value = dish[key] ?? "";
    }
    dishForm.elements.dishVege.checked = dish.dishVege;
    dishForm.elements.dishLeftovers.checked = dish.dishLeftovers;
    dishForm.elements.dishFavorite.checked = dish.dishFavorite;
    dishForm.elements.dishWeekend.checked = dish.dishWeekend;
  }
  dialog.showModal();
  dishForm.elements.dishName.focus();
}

document.querySelector("#close-dialog").addEventListener("click", () => dialog.close());
document.querySelector("#cancel-dialog").addEventListener("click", () => dialog.close());
dishForm.addEventListener("submit", async event => {
  event.preventDefault();
  const form = new FormData(dishForm);
  const id = form.get("id");
  const dish = {
    dishName: form.get("dishName"),
    dishDescription: form.get("dishDescription"),
    dishOrigin: form.get("dishOrigin"),
    dishHealthyScore: Number(form.get("dishHealthyScore")),
    dishPriceScore: Number(form.get("dishPriceScore")),
    dishSeasonality: form.get("dishSeasonality"),
    dishRecurrence: form.get("dishRecurrence"),
    dishVege: form.has("dishVege"),
    dishLeftovers: form.has("dishLeftovers"),
    dishFavorite: form.has("dishFavorite"),
    dishWeekend: form.has("dishWeekend"),
  };
  try {
    await api(id ? `/api/dishes/${id}` : "/api/dishes", { method: id ? "PUT" : "POST", body: JSON.stringify(dish) });
    await refreshData();
    dialog.close();
    showToast(id ? "Dish updated." : "Dish added to your library.");
    render();
  } catch (error) {
    showToast(error.message, true);
  }
});

async function renderStatistics() {
  root.innerHTML = `<div class="empty-state">Gathering your meal history…</div>`;
  try {
    state.stats = await api("/api/stats");
    const periods = [
      ["week", "Last 7 days"],
      ["month", "Last month"],
      ["sixMonths", "Last 6 months"],
      ["year", "Last year"],
    ];
    const monthly = state.stats.monthly;
    const scores = allTimeScores();
    root.innerHTML = `<div class="page-heading"><div><h1>Your statistics</h1></div></div>
      <section class="panel all-time-scores" aria-labelledby="all-time-scores-title">
        <h2 id="all-time-scores-title">All-time average scores</h2>
        <p class="subtitle">Every saved meal, including future plans, with each planned dish counted equally.</p>
        <div class="stat-values"><span><span class="inline-logo">🥦</span> Health score<b>${formatScore(scores.healthy)}</b></span><span><span class="inline-logo">€</span> Price score<b class="price-value">${formatScore(scores.price)}</b></span></div>
        <div class="score-foot">${scores.meals} meals planned · Same averages as the planner's top bar</div>
      </section>
      <div class="stats-grid">${periods.map(([key, title]) => { const stat = state.stats.periods[key]; return `<article class="stat-card"><h3>${title}</h3><div class="stat-values"><span><span class="inline-logo">🥦</span> Health score<b>${formatScore(stat.healthy)}</b></span><span><span class="inline-logo">€</span> Price score<b class="price-value">${formatScore(stat.price)}</b></span></div><div class="score-foot">${stat.meals} meals planned</div></article>`; }).join("")}</div>
      <section class="chart-panel"><h2>Your last six months</h2><p class="chart-subtitle">A monthly view of your planned-meal scores.</p><div class="chart">${monthly.map(item => `<div class="chart-month">${item.healthy === null ? "" : `<div class="bar" title="Health score ${formatScore(item.healthy)} / 10" style="height:${Math.max(3, item.healthy / 10 * 100)}%"></div>`}${item.price === null ? "" : `<div class="bar price-bar" title="Price score ${formatScore(item.price)} / 10" style="height:${Math.max(3, item.price / 10 * 100)}%"></div>`}<label>${new Intl.DateTimeFormat("en", { month: "short" }).format(parseDate(`${item.month}-01`))}</label></div>`).join("")}</div><div class="chart-legend"><span><i></i> <span class="inline-logo">🥦</span> Health score</span><span><i class="price-key"></i> <span class="inline-logo">€</span> Price score</span></div></section>`;
  } catch (error) {
    root.innerHTML = `<section class="panel"><div class="empty-state">${escapeHTML(error.message)}</div></section>`;
  }
}

function renderConfiguration() {
  const config = state.configuration;
  root.innerHTML = `<div class="page-heading"><div><h1>Configuration</h1><p class="subtitle">Set your meal score goals and suggestion mix.</p></div></div>
    <section class="panel configuration-panel">
      <div class="panel-title"><h3>Meal goals</h3><small>Scores from 1 to 10</small></div>
      <form id="configuration-form">
        <div class="configuration-grid">
          <label>Health score goal <span class="field-hint">🥦</span><input name="healthyTarget" type="number" min="1" max="10" value="${config.healthyTarget}" required></label>
          <label>Price score goal <span class="field-hint">€</span><input name="priceTarget" type="number" min="1" max="10" value="${config.priceTarget}" required></label>
        </div>
        <div class="panel-title configuration-section-title"><h3>Suggested dish mix</h3><small>Percentages must total 100%</small></div>
        <div class="configuration-grid">
          <label>Homecooked <input name="homecookedPercent" type="number" min="0" max="100" value="${config.homecookedPercent}" required></label>
          <label>Processed <input name="processedPercent" type="number" min="0" max="100" value="${config.processedPercent}" required></label>
          <label>Takeout <input name="takeoutPercent" type="number" min="0" max="100" value="${config.takeoutPercent}" required></label>
        </div>
        <div class="dialog-actions"><button class="button button-primary" type="submit">Save configuration <span>↗</span></button></div>
      </form>
    </section>
    <section class="panel log-panel">
      <div class="panel-title"><h3>Recent logs</h3><small>Warnings and errors · last 20 entries</small></div>
      ${state.logs.length ? `<ol class="log-list">${state.logs.map(line => `<li><code>${escapeHTML(line)}</code></li>`).join("")}</ol>` : `<div class="empty-state">No warnings or errors have been logged.</div>`}
    </section>`;

  document.querySelector("#configuration-form").addEventListener("submit", async event => {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    const updated = Object.fromEntries([...form].map(([key, value]) => [key, Number(value)]));
    try {
      state.configuration = await api("/api/config", { method: "PUT", body: JSON.stringify(updated) });
      showToast("Configuration saved.");
      renderConfiguration();
    } catch (error) {
      showToast(error.message, true);
    }
  });
}

refreshData().then(render).catch(error => {
  root.innerHTML = `<section class="panel"><div class="empty-state">We couldn't load your data: ${escapeHTML(error.message)}. Restart the app to try again.</div></section>`;
});
