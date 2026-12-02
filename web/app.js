"use strict";

const find = (id) => document.getElementById(id);
const numbers = new Intl.NumberFormat("ru-RU", { maximumFractionDigits: 2 });
const currency = new Intl.NumberFormat("ru-RU", { style: "currency", currency: "USD" });
const percent = new Intl.NumberFormat("ru-RU", { style: "percent", maximumFractionDigits: 1 });
const calendar = new Intl.DateTimeFormat("ru-RU", { day: "numeric", month: "long", year: "numeric", timeZone: "UTC" });
const plurals = new Intl.PluralRules("ru-RU");
const chart = find("load-chart");
const range = find("slot-range");
const siteLimit = find("site-limit");
const vehicleForm = find("vehicle-form");
const vehicleRows = find("vehicle-rows");
const state = {
  scenario: null,
  plan: null,
  plannedInput: null,
  selectedSlot: 0,
  editing: null,
  busy: false,
};

function energy(wh) {
  return numbers.format(wh / 1_000) + " кВт·ч";
}

function power(kw) {
  return numbers.format(kw) + " кВт";
}

function countLabel(count, one, few, many) {
  const plural = plurals.select(count);
  return count + " " + (plural === "one" ? one : plural === "few" ? few : many);
}

function timeAt(slots, index) {
  if (index < slots.length) {
    return slots[index].start.slice(11, 16);
  }
  const lastTime = slots[slots.length - 1].start.slice(11, 16);
  const [hours, minutes] = lastTime.split(":").map(Number);
  const endMinutes = hours * 60 + minutes + 15;
  const endHour = Math.floor(endMinutes / 60);
  return String(endHour).padStart(2, "0") + ":" + String(endMinutes % 60).padStart(2, "0");
}

function slotWindow(slots, from, to) {
  return timeAt(slots, from) + "–" + timeAt(slots, to);
}

function assignText(id, value) {
  find(id).textContent = value;
}

function status(message, kind) {
  const element = find("plan-status");
  element.textContent = message;
  element.dataset.kind = kind;
}

function errorAt(id, message) {
  const element = find(id);
  element.textContent = message;
  element.hidden = !message;
}

function currentInput() {
  return {
    ...state.scenario,
    site_limit_kw: siteLimit.valueAsNumber,
  };
}

function planMatchesDraft() {
  return Boolean(state.plannedInput && state.scenario
    && state.plannedInput.site_limit_kw === siteLimit.valueAsNumber
    && state.plannedInput.vehicles === state.scenario.vehicles);
}

function statusForDraft() {
  if (state.busy || !state.scenario) {
    return;
  }
  if (!planMatchesDraft()) {
    status(state.plan
      ? "Параметры изменились. На графике предыдущий расчёт."
      : "Сценарий готов к расчёту.", "dirty");
    return;
  }
  status("Расписание рассчитано. " + countLabel(state.plan.slots.length, "интервал", "интервала", "интервалов") + " по 15 минут.", "ready");
}

function updateControls() {
  const noScenario = state.busy || !state.scenario;
  siteLimit.disabled = noScenario;
  find("reset-demo").disabled = state.busy;
  find("calculate").disabled = noScenario || state.editing !== null;
  const addButton = find("add-vehicle");
  addButton.disabled = noScenario || state.editing !== null || state.scenario.vehicles.length >= 128;
  addButton.setAttribute("aria-expanded", String(state.editing === -1));
  range.disabled = !state.plan;
  for (const button of vehicleRows.querySelectorAll("button")) {
    button.disabled = noScenario || state.editing !== null;
  }
}

async function requestJSON(url, options) {
  let response;
  try {
    response = await fetch(url, options);
  } catch {
    throw new Error("Нет соединения с локальным сервером PeakShift.");
  }
  let payload;
  try {
    payload = await response.json();
  } catch {
    throw new Error("Сервер вернул ответ в неожиданном формате.");
  }
  if (!response.ok) {
    throw new Error(payload.error || "Запрос завершился ошибкой HTTP " + response.status + ".");
  }
  return payload;
}

async function loadDemo() {
  if (state.busy) {
    return;
  }
  state.busy = true;
  updateControls();
  status("Загружаем демо…", "pending");
  errorAt("plan-error", "");
  try {
    const { scenario, forecast } = await requestJSON("/api/demo");
    closeVehicleForm();
    state.scenario = scenario;
    state.plan = null;
    state.plannedInput = null;
    state.selectedSlot = 0;
    siteLimit.value = scenario.site_limit_kw;
    const start = scenario.slots[0].start;
    const date = calendar.format(new Date(start.slice(0, 10) + "T12:00:00Z"));
    const offset = start.match(/[+-]\d{2}:\d{2}$/)?.[0] || "";
    assignText("schedule-date", date + " · UTC" + offset);
    renderForecast(forecast);
    renderPlan();
  } catch (error) {
    status("Демо не загрузилось.", "error");
    errorAt("plan-error", error.message);
    return;
  } finally {
    state.busy = false;
    updateControls();
  }
  await calculatePlan();
}

async function calculatePlan() {
  if (!state.scenario || state.busy || state.editing !== null || !siteLimit.checkValidity()) {
    return;
  }
  const input = currentInput();
  state.busy = true;
  status("Рассчитываем расписание…", "pending");
  errorAt("plan-error", "");
  updateControls();

  try {
    const plan = await requestJSON("/api/plan", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(input),
    });
    if (!state.plan) {
      state.selectedSlot = Math.max(0, plan.slots.findIndex((slot) => slot.charging_kw > 0));
    }
    state.plan = plan;
    state.plannedInput = input;
  } catch (error) {
    status("Расчёт не завершился.", "error");
    errorAt("plan-error", error.message);
    return;
  } finally {
    state.busy = false;
    updateControls();
  }
  statusForDraft();
  renderPlan();
}

function renderPlan() {
  const plan = state.plan;
  assignText("delivered-value", plan ? energy(plan.delivered_wh) : "—");
  assignText("requested-value", plan ? "из " + energy(plan.delivered_wh + plan.unmet_wh) : "энергия на зарядку");
  assignText("unmet-value", plan ? energy(plan.unmet_wh) : "—");
  assignText("unmet-note", plan && plan.unmet_wh === 0 ? "хватает всем машинам" : "к моменту выезда");
  find("unmet-metric").dataset.warning = String(Boolean(plan && plan.unmet_wh > 0));
  assignText("cost-value", plan ? currency.format(plan.total_cost_millicents / 100_000) : "—");
  find("chart-empty").hidden = Boolean(plan);
  find("slot-assignments").hidden = !plan;
  if (plan) {
    range.max = plan.slots.length - 1;
    selectSlot(Math.min(state.selectedSlot, plan.slots.length - 1));
  } else {
    for (const field of ["selected-time", "selected-base", "selected-charge", "selected-tariff"]) {
      assignText(field, "—");
    }
    const context = chart.getContext("2d");
    context?.clearRect(0, 0, chart.width, chart.height);
  }
  renderFleet();
  updateControls();
}

function renderForecast(forecast) {
  const days = forecast.test_days;
  const period = countLabel(days, "день", "дня", "дней");
  const description = "Синтетические данные · " + period + " в тестовой выборке · " + forecast.model;
  assignText("forecast-description", description);
  assignText("mae-value", power(forecast.mae_kw));
  assignText("baseline-value", power(forecast.baseline_mae_kw));
  assignText("coverage-value", percent.format(forecast.p90_coverage));
}

function cell(row, value, className) {
  const element = row.insertCell();
  element.textContent = value;
  if (className) {
    element.className = className;
  }
  return element;
}

function actionButton(label, index, style, vehicleId) {
  const button = document.createElement("button");
  button.type = "button";
  button.className = "button button-quiet " + style;
  button.dataset.action = style;
  button.dataset.index = index;
  button.setAttribute("aria-label", label + " " + vehicleId);
  button.textContent = label;
  return button;
}

function renderFleet() {
  if (!state.scenario) {
    return;
  }
  const { vehicles, slots } = state.scenario;
  const total = vehicles.reduce((sum, vehicle) => sum + vehicle.energy_wh, 0);
  assignText("fleet-summary", countLabel(vehicles.length, "машина", "машины", "машин") + " · нужно " + energy(total));
  const results = planMatchesDraft() ? state.plan.vehicles : [];
  const byId = new Map(results.map((vehicle) => [vehicle.id, vehicle]));
  vehicleRows.replaceChildren();

  if (vehicles.length === 0) {
    const empty = cell(vehicleRows.insertRow(), "Автопарк пуст. Добавьте машину с окном зарядки.", "table-empty");
    empty.colSpan = 6;
    return;
  }

  vehicles.forEach((vehicle, index) => {
    const row = vehicleRows.insertRow();
    const name = document.createElement("th");
    name.scope = "row";
    name.textContent = vehicle.id;
    row.append(name);
    cell(row, slotWindow(slots, vehicle.arrival_slot, vehicle.departure_slot), "window-cell");
    cell(row, energy(vehicle.energy_wh), "quantity-cell");
    cell(row, power(vehicle.max_kw), "quantity-cell");

    const result = byId.get(vehicle.id);
    const delivered = cell(row, result ? energy(result.delivered_wh) : "—", "quantity-cell");
    if (result?.unmet_wh > 0) {
      delivered.textContent += " · дефицит " + energy(result.unmet_wh);
      delivered.classList.add("planned-shortage");
    }
    const actions = document.createElement("div");
    actions.className = "row-actions";
    actions.append(
      actionButton("Изменить", index, "edit", vehicle.id),
      actionButton("Удалить", index, "remove", vehicle.id),
    );
    row.insertCell().append(actions);
  });
  updateControls();
}

function fillTimeOptions(select, slots, first, last, selected) {
  const options = [];
  for (let index = first; index <= last; index++) {
    options.push(new Option(timeAt(slots, index), String(index), false, index === selected));
  }
  select.replaceChildren(...options);
}

function openVehicleForm(index) {
  if (!state.scenario || state.busy) {
    return;
  }
  state.editing = index;
  const { vehicles, slots } = state.scenario;
  const vehicle = vehicles[index];
  const suggested = vehicle?.id || nextVehicleId(vehicles);
  find("vehicle-id").value = suggested;
  find("vehicle-energy").value = vehicle ? vehicle.energy_wh / 1_000 : 12;
  find("vehicle-power").value = vehicle?.max_kw || 7;
  fillTimeOptions(find("vehicle-arrival"), slots, 0, slots.length - 1, vehicle?.arrival_slot ?? 0);
  fillTimeOptions(find("vehicle-departure"), slots, 1, slots.length, vehicle?.departure_slot ?? slots.length);
  assignText("vehicle-form-title", vehicle ? "Изменить машину " + vehicle.id : "Новая машина");
  errorAt("vehicle-error", "");
  vehicleForm.hidden = false;
  updateControls();
  find("vehicle-id").focus();
}

function nextVehicleId(vehicles) {
  const used = new Set(vehicles.map((vehicle) => vehicle.id));
  let number = 1;
  while (used.has("EV-" + String(number).padStart(2, "0"))) {
    number++;
  }
  return "EV-" + String(number).padStart(2, "0");
}

function closeVehicleForm() {
  state.editing = null;
  vehicleForm.hidden = true;
  errorAt("vehicle-error", "");
  updateControls();
}

function focusVehicle(index) {
  const button = vehicleRows.querySelector('button[data-action="edit"][data-index="' + index + '"]');
  (button || find("add-vehicle")).focus();
}

function saveVehicle(event) {
  event.preventDefault();
  if (state.editing === null || state.busy) {
    return;
  }
  const vehicle = {
    id: find("vehicle-id").value.trim(),
    arrival_slot: Number(find("vehicle-arrival").value),
    departure_slot: Number(find("vehicle-departure").value),
    energy_wh: Math.round(find("vehicle-energy").valueAsNumber * 1_000),
    max_kw: find("vehicle-power").valueAsNumber,
  };
  const vehicles = state.scenario.vehicles;
  let message = "";
  if (!vehicle.id || new TextEncoder().encode(vehicle.id).length > 64) {
    message = "Укажите непустой идентификатор длиной до 64 байт.";
  } else if (vehicles.some((other, index) => other.id === vehicle.id && index !== state.editing)) {
    message = "Этот идентификатор уже есть в автопарке.";
  } else if (vehicle.arrival_slot >= vehicle.departure_slot) {
    message = "Выезд должен быть позже прибытия хотя бы на один интервал.";
  }
  if (message) {
    errorAt("vehicle-error", message);
    return;
  }
  const index = state.editing < 0 ? vehicles.length : state.editing;
  const updated = vehicles.slice();
  updated[index] = vehicle;
  state.scenario.vehicles = updated;
  closeVehicleForm();
  draftChanged();
  focusVehicle(index);
}

function draftChanged() {
  errorAt("plan-error", "");
  renderFleet();
  statusForDraft();
}

function selectSlot(index) {
  const { slots } = state.plan;
  const slot = slots[index];
  state.selectedSlot = index;
  const window = slotWindow(slots, index, index + 1);
  range.value = index;
  range.setAttribute("aria-valuetext", window + ", зарядка " + power(slot.charging_kw) + ", здание " + power(slot.base_load_kw));
  assignText("selected-time", window);
  assignText("selected-base", power(slot.base_load_kw));
  assignText("selected-charge", power(slot.charging_kw));
  assignText("selected-tariff", numbers.format(slot.tariff_cents_per_kwh) + " ¢/кВт·ч");
  const assignments = slot.assignments.map((assignment) => assignment.vehicle_id + " · " + power(assignment.kw));
  const items = (assignments.length ? assignments : ["Нет машин"]).map((label) => {
    const item = document.createElement("li");
    item.textContent = label;
    return item;
  });
  find("selected-vehicles").replaceChildren(...items);
  drawChart();
}

function chartFrame(width, height) {
  const left = width < 490 ? 41 : 48;
  const right = width - 17;
  const top = 21;
  const bottom = height - 30;
  return { left, right, top, bottom, width: right - left, height: bottom - top };
}

function gridStep(peak) {
  const target = peak / 4;
  const magnitude = 10 ** Math.floor(Math.log10(target));
  return [1, 2, 2.5, 5, 10].find((unit) => unit * magnitude >= target) * magnitude;
}

function drawChart() {
  if (!state.plan) {
    return;
  }
  const width = chart.clientWidth;
  const height = chart.clientHeight;
  if (width < 100 || height < 100) {
    return;
  }
  const pixelRatio = Math.min(window.devicePixelRatio || 1, 2);
  const pixelWidth = Math.round(width * pixelRatio);
  const pixelHeight = Math.round(height * pixelRatio);
  if (chart.width !== pixelWidth || chart.height !== pixelHeight) {
    chart.width = pixelWidth;
    chart.height = pixelHeight;
  }
  const context = chart.getContext("2d");
  if (!context) {
    return;
  }
  context.setTransform(pixelRatio, 0, 0, pixelRatio, 0, 0);
  context.clearRect(0, 0, width, height);

  const frame = chartFrame(width, height);
  const limit = state.plannedInput.site_limit_kw;
  const { slots } = state.plan;
  const peak = Math.max(limit, ...slots.map((slot) => slot.base_load_kw + slot.charging_kw));
  const step = gridStep(Math.max(1, peak * 1.08));
  const ticks = Math.ceil(peak * 1.08 / step);
  const maxValue = ticks * step;
  const barWidth = frame.width / slots.length;
  const barGap = Math.min(1.2, barWidth * .16);
  const yAt = (kw) => frame.bottom - kw / maxValue * frame.height;
  const activeX = frame.left + state.selectedSlot * barWidth;
  context.fillStyle = "#ebf4ef";
  context.fillRect(activeX, frame.top, barWidth, frame.height);

  context.font = '11px "Segoe UI", sans-serif';
  context.textBaseline = "middle";
  context.textAlign = "right";
  for (let index = 0; index <= ticks; index++) {
    const kw = index * step;
    const y = yAt(kw);
    context.strokeStyle = "#dee7ed";
    context.beginPath();
    context.moveTo(frame.left, y);
    context.lineTo(frame.right, y);
    context.stroke();
    context.fillStyle = "#4e6576";
    context.fillText(numbers.format(kw), frame.left - 7, y);
  }
  context.textAlign = "left";
  context.fillText("кВт", frame.left, 8);

  slots.forEach((slot, index) => {
    const x = frame.left + index * barWidth + barGap / 2;
    const y = yAt(slot.base_load_kw);
    const totalY = yAt(slot.base_load_kw + slot.charging_kw);
    const selected = index === state.selectedSlot;
    context.fillStyle = selected ? "#547994" : "#94acc1";
    context.fillRect(x, y, barWidth - barGap, frame.bottom - y);
    context.fillStyle = selected ? "#0d6652" : "#2b9172";
    context.fillRect(x, totalY, barWidth - barGap, y - totalY);
  });

  context.beginPath();
  context.setLineDash([5, 4]);
  context.lineWidth = 1.55;
  context.strokeStyle = "#95541d";
  context.moveTo(frame.left, yAt(limit));
  context.lineTo(frame.right, yAt(limit));
  context.stroke();
  context.setLineDash([]);
  context.lineWidth = 1;

  const targetLabels = width < 490 ? 4 : 8;
  const interval = Math.max(1, Math.ceil(slots.length / targetLabels));
  context.fillStyle = "#4e6576";
  for (let index = 0; index < slots.length; index += interval) {
    const x = frame.left + index * barWidth;
    context.textAlign = index === 0 ? "left" : "center";
    context.fillText(timeAt(slots, index), x, frame.bottom + 15);
  }
  context.textAlign = "right";
  if (slots.length % interval === 0 || slots.length > targetLabels) {
    context.fillText(timeAt(slots, slots.length), frame.right, frame.bottom + 15);
  }
}

find("reset-demo").addEventListener("click", loadDemo);
find("plan-form").addEventListener("submit", (event) => {
  event.preventDefault();
  void calculatePlan();
});
siteLimit.addEventListener("input", draftChanged);
find("add-vehicle").addEventListener("click", () => openVehicleForm(-1));
find("cancel-vehicle").addEventListener("click", () => {
  const index = state.editing;
  closeVehicleForm();
  focusVehicle(index);
});
vehicleForm.addEventListener("submit", saveVehicle);
vehicleRows.addEventListener("click", (event) => {
  const button = event.target.closest("button[data-action]");
  if (!button || button.disabled || !state.scenario) {
    return;
  }
  const index = Number(button.dataset.index);
  if (button.dataset.action === "edit") {
    openVehicleForm(index);
    return;
  }
  state.scenario.vehicles = state.scenario.vehicles.filter((_, position) => position !== index);
  draftChanged();
  focusVehicle(Math.min(index, state.scenario.vehicles.length - 1));
});
range.addEventListener("input", () => selectSlot(Number(range.value)));
chart.addEventListener("pointermove", (event) => {
  if (!state.plan) {
    return;
  }
  const bounds = chart.getBoundingClientRect();
  const frame = chartFrame(bounds.width, bounds.height);
  const column = (event.clientX - bounds.left - frame.left) / frame.width;
  if (column < 0 || column >= 1) {
    return;
  }
  const index = Math.floor(column * state.plan.slots.length);
  if (index !== state.selectedSlot) {
    selectSlot(index);
  }
});
new ResizeObserver(drawChart).observe(chart);
void loadDemo();
