const state = { dishes: [], params: null, plan: [], weekOffset: 0 };
const rangeKeys = [
  ["time", "Time", "globalTimeGuidance"],
  ["complexity", "Complexity", "globalComplexityGuidance"],
  ["budget", "Budget", "globalBudgetGuidance"],
  ["healthiness", "Healthiness", "globalHealthinessGuidance"]
];

async function init() {
  const [dishes, params] = await Promise.all([
    fetch("/api/dishes").then(r => r.json()),
    fetch("/api/parameters").then(r => r.json())
  ]);
  state.dishes = dishes;
  state.params = params;
  buildPreferences();
  buildDishGrid();
  await generatePlan();
  bindEvents();
}

function bindEvents() {
  document.querySelectorAll(".nav-item").forEach(button => {
    button.addEventListener("click", () => {
      document.querySelectorAll(".nav-item").forEach(b => b.classList.remove("active"));
      button.classList.add("active");
      document.querySelectorAll(".content").forEach(v => v.classList.add("hidden"));
      document.getElementById(button.dataset.view + "View").classList.remove("hidden");
    });
  });
  document.getElementById("generateButton").addEventListener("click", generatePlan);
  document.getElementById("applyFilters").addEventListener("click", () => {
    closeFilters();
    generatePlan();
  });
  document.getElementById("filterButton").addEventListener("click", openFilters);
  document.getElementById("closeFilters").addEventListener("click", closeFilters);
  document.getElementById("backdrop").addEventListener("click", closeFilters);
  document.getElementById("dishSearch").addEventListener("input", buildDishGrid);
  document.getElementById("previousWeek").addEventListener("click", () => changeWeek(-7));
  document.getElementById("nextWeek").addEventListener("click", () => changeWeek(7));
  document.getElementById("seasonal").addEventListener("change", generatePlan);
  document.getElementById("lunches").addEventListener("change", generatePlan);
  document.getElementById("dinners").addEventListener("change", generatePlan);
}

function buildPreferences() {
  const fields = document.getElementById("rangeFields");
  fields.innerHTML = rangeKeys.map(([key, label]) => `
    <div class="range-row">
      <label for="${key}Range">${label}</label>
      <input id="${key}Range" data-key="${key}" type="range" min="1" max="10" value="${state.params[key] || 5}" />
      <output>${state.params[key] || 5}</output>
    </div>
  `).join("");
  document.getElementById("filterContent").innerHTML = fields.innerHTML;
  document.querySelectorAll(".range-row input").forEach(input => {
    input.addEventListener("input", () => input.nextElementSibling.value = input.value);
  });
  document.querySelectorAll("#filterContent input").forEach(input => {
    input.addEventListener("input", () => input.nextElementSibling.value = input.value);
  });
}

async function generatePlan() {
  const grid = document.getElementById("weekGrid");
  grid.innerHTML = '<div class="loading">Preparing your week…</div>';
  const pref = {};
  ["time", "complexity", "budget", "healthiness"].forEach(key => {
    const visible = document.getElementById(`${key}Range`);
    pref[key] = visible ? Number(visible.value) : 5;
  });
  const request = {
    lunches: Number(document.getElementById("lunches").value),
    dinners: Number(document.getElementById("dinners").value),
    ...pref,
    seasonal: document.getElementById("seasonal").checked,
    weeks: 1
  };
  try {
    const response = await fetch("/api/plan", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(request)
    });
    const data = await response.json();
    state.plan = data.plan || [];
    renderWeek();
  } catch (error) {
    grid.innerHTML = '<div class="loading">Could not generate a plan.</div>';
  }
}

function changeWeek(days) {
  state.weekOffset += days;
  generatePlan();
}

function renderWeek() {
  const start = new Date();
  start.setHours(12, 0, 0, 0);
  const day = start.getDay();
  const mondayOffset = day === 0 ? -6 : 1 - day;
  start.setDate(start.getDate() + mondayOffset + state.weekOffset);
  const end = new Date(start);
  end.setDate(end.getDate() + 6);
  const fmt = d => d.toLocaleDateString("en-US", { month: "short", day: "numeric" });
  document.getElementById("dateRange").textContent = `${fmt(start)} – ${fmt(end)}`;
  document.getElementById("weekTitle").textContent =
    state.weekOffset === 0 ? "This week's meals" : "Your meal plan";

  const days = ["Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"];
  const grid = document.getElementById("weekGrid");
  grid.innerHTML = days.map((name, index) => {
    const date = new Date(start);
    date.setDate(date.getDate() + index);
    const items = state.plan.filter(item => item.day === name);
    return `<div class="day-column">
      <div class="day-head"><strong>${name}</strong><span>${date.getDate()}</span></div>
      ${items.map(item => {
        const dish = state.dishes.find(d => d.name === item.dishName) || {};
        const tags = [
          dish.vegetarian ? '<span class="tag">Vegetarian</span>' : "",
          dish.star ? '<span class="tag orange">Favorite</span>' : ""
        ].join("");
        return `<article class="meal-card ${item.sideName ? "side" : ""}">
          <div class="meal-label"><span>${item.meal}</span><i></i></div>
          <h3>${escapeHtml(item.dishName)}</h3>
          ${item.sideName ? `<div class="side-name">with ${escapeHtml(item.sideName)}</div>` : '<div class="side-name">&nbsp;</div>'}
          <div class="tags">${tags}</div>
        </article>`;
      }).join("")}
    </div>`;
  }).join("");
  updateBalance();
}

function buildDishGrid() {
  const search = (document.getElementById("dishSearch")?.value || "").toLowerCase();
  const filtered = state.dishes.filter(d => d.name.toLowerCase().includes(search));
  document.getElementById("dishGrid").innerHTML = filtered.map(d => `
    <article class="dish-card">
      <div class="dish-card-head">
        <div><h3>${escapeHtml(d.name)}</h3><span class="type">${escapeHtml(d.type)}</span></div>
        ${d.star ? '<span class="tag orange">Favorite</span>' : ""}
      </div>
      <div class="dish-metrics">
        <div class="metric"><span>TIME</span><strong>${d.time || 5}</strong></div>
        <div class="metric"><span>LEVEL</span><strong>${d.complexity || 5}</strong></div>
        <div class="metric"><span>BUDGET</span><strong>${d.budget || 5}</strong></div>
        <div class="metric"><span>HEALTH</span><strong>${d.healthy || 5}</strong></div>
      </div>
    </article>
  `).join("");
}

function updateBalance() {
  if (!state.plan.length) return;
  const vegetarian = state.plan.filter(item => {
    const dish = state.dishes.find(d => d.name === item.dishName);
    return dish && dish.vegetarian;
  }).length;
  const pct = Math.round(vegetarian / state.plan.length * 100);
  document.getElementById("vegBalance").textContent = pct + "%";
  document.getElementById("vegProgress").style.width = pct + "%";
}

function openFilters() {
  document.getElementById("backdrop").classList.remove("hidden");
  document.getElementById("filterPanel").classList.add("open");
}
function closeFilters() {
  document.getElementById("backdrop").classList.add("hidden");
  document.getElementById("filterPanel").classList.remove("open");
}
function escapeHtml(value) {
  const div = document.createElement("div");
  div.textContent = value || "";
  return div.innerHTML;
}

init();
