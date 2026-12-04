"use strict";

const storageKey = "daylist.tasks.v1";
const starterTasks = [
  { id: 1, text: "Plan meals for the week", done: false },
  { id: 2, text: "Water the plants", done: false },
  { id: 3, text: "Return library books", done: false },
  { id: 4, text: "Send the meeting notes", done: true },
  { id: 5, text: "Book a dentist appointment", done: true },
];

const addForm = document.querySelector("#add-form");
const newTask = document.querySelector("#new-task");
const list = document.querySelector("#task-list");
const filters = [...document.querySelectorAll("[data-filter]")];
const clearButton = document.querySelector("#clear-completed");
const empty = document.querySelector("#empty");
let tasks = loadTasks();
let filter = "all";

const now = new Date();
const today = document.querySelector("#today");
today.textContent = new Intl.DateTimeFormat(undefined, {
  weekday: "long", month: "long", day: "numeric",
}).format(now);
today.dateTime = [now.getFullYear(), now.getMonth() + 1, now.getDate()]
  .map(part => String(part).padStart(2, "0")).join("-");

function loadTasks() {
  try {
    const stored = JSON.parse(localStorage.getItem(storageKey));
    if (Array.isArray(stored) && stored.every(task =>
      task && Number.isSafeInteger(task.id) && typeof task.text === "string" &&
      typeof task.done === "boolean")) return stored;
  } catch {
    // Storage can be unavailable in private or restricted browser contexts.
  }
  return starterTasks;
}

function saveAndRender() {
  try {
    localStorage.setItem(storageKey, JSON.stringify(tasks));
  } catch {
    // Keep the list usable in memory when the browser prevents saving.
  }
  render();
}

function action(text, label, onClick, className = "") {
  const button = document.createElement("button");
  button.type = "button";
  button.className = "task-action " + className;
  button.textContent = text;
  button.setAttribute("aria-label", label);
  button.addEventListener("click", onClick);
  return button;
}

function focusTask(id, selector) {
  const row = list.querySelector('[data-id="' + id + '"]');
  const target = row?.querySelector(selector) ??
    list.querySelector(selector) ??
    newTask;
  target.focus();
}

function editTask(task, row) {
  const input = document.createElement("input");
  input.className = "edit-input";
  input.value = task.text;
  input.maxLength = newTask.maxLength;
  input.setAttribute("aria-label", "Edit task name");

  function finish(save) {
    if (save) {
      const text = input.value.trim();
      if (!text) {
        input.setCustomValidity("Enter a task name.");
        input.reportValidity();
        return;
      }
      tasks = tasks.map(item => item.id === task.id ? { ...item, text } : item);
      saveAndRender();
    } else {
      row.replaceWith(taskRow(task));
    }
    focusTask(task.id, ".edit");
  }

  input.addEventListener("input", () => input.setCustomValidity(""));
  input.addEventListener("keydown", event => {
    if (event.isComposing) return;
    if (event.key === "Enter" || event.key === "Escape") {
      event.preventDefault();
      finish(event.key === "Enter");
    }
  });
  row.replaceChildren(input, action("Save", "Save task", () => finish(true)),
    action("Cancel", "Cancel editing", () => finish(false)));
  input.select();
  input.focus();
}

function taskRow(task) {
  const row = document.createElement("li");
  row.className = "task-row";
  row.dataset.id = task.id;

  const label = document.createElement("label");
  label.className = "task-label";
  const checkbox = document.createElement("input");
  checkbox.type = "checkbox";
  checkbox.className = "task-check sr-only";
  checkbox.checked = task.done;
  checkbox.addEventListener("change", () => {
    tasks = tasks.map(item => item.id === task.id ? { ...item, done: checkbox.checked } : item);
    saveAndRender();
    focusTask(task.id, ".task-check");
  });

  const checkmark = document.createElement("span");
  checkmark.className = "checkmark";
  checkmark.setAttribute("aria-hidden", "true");
  const name = document.createElement("span");
  name.className = "task-text";
  name.textContent = task.text;
  label.append(checkbox, checkmark, name);

  row.append(label, action("Edit", "Edit " + task.text, () => editTask(task, row), "edit"),
    action("×", "Delete " + task.text, () => {
      const neighbor = row.nextElementSibling ?? row.previousElementSibling;
      tasks = tasks.filter(item => item.id !== task.id);
      saveAndRender();
      focusTask(neighbor?.dataset.id, ".delete");
    }, "delete"));
  return row;
}

function setFilter(value) {
  filter = value;
  for (const button of filters) {
    button.setAttribute("aria-pressed", String(button.dataset.filter === filter));
  }
  render();
}

function render() {
  const done = tasks.filter(task => task.done).length;
  const active = tasks.length - done;
  const visible = tasks.filter(task => filter === "all" || task.done === (filter === "completed"));
  const percent = (tasks.length ? Math.round(done / tasks.length * 100) : 0) + "%";

  list.replaceChildren(...visible.map(taskRow));
  empty.hidden = visible.length > 0;
  empty.textContent = {
    all: "Your list is empty. Add a task to get started.",
    active: "You’re all caught up.",
    completed: "No completed tasks yet.",
  }[filter];
  document.querySelector("#progress-count").textContent = done + " of " + tasks.length;
  document.querySelector("#percent").textContent = percent;
  document.querySelector(".progress-ring").style.setProperty("--progress", percent);
  document.querySelector("#remaining").textContent = active + (active === 1 ? " task left" : " tasks left");
  clearButton.disabled = done === 0;
}

addForm.addEventListener("submit", event => {
  event.preventDefault();
  const text = newTask.value.trim();
  if (!text) {
    newTask.setCustomValidity("Enter a task name.");
    newTask.reportValidity();
    return;
  }
  const id = tasks.reduce((highest, task) => Math.max(highest, task.id), 0) + 1;
  tasks = [...tasks, { id, text, done: false }];
  newTask.value = "";
  if (filter === "completed") setFilter("active");
  saveAndRender();
  newTask.focus();
});

newTask.addEventListener("input", () => newTask.setCustomValidity(""));
for (const button of filters) {
  button.addEventListener("click", () => setFilter(button.dataset.filter));
}
clearButton.addEventListener("click", () => {
  tasks = tasks.filter(task => !task.done);
  saveAndRender();
  filters.find(button => button.dataset.filter === filter).focus();
});

render();
