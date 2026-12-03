const STORAGE_KEY = "daylist.tasks.v1";

const form = document.querySelector("#task-form");
const input = document.querySelector("#task-input");
const list = document.querySelector("#task-list");
const emptyState = document.querySelector("#empty-state");
const emptyTitle = document.querySelector("#empty-title");
const emptyCopy = document.querySelector("#empty-copy");
const announcements = document.querySelector("#announcements");
const clearButton = document.querySelector("#clear-completed");
const filters = [...document.querySelectorAll("[data-filter]")];

let tasks = loadTasks();
let activeFilter = "all";

function loadTasks() {
  try {
    const saved = JSON.parse(localStorage.getItem(STORAGE_KEY) ?? "[]");
    if (!Array.isArray(saved)) return [];
    return saved.filter((task) => task && typeof task.id === "string" && typeof task.text === "string")
      .map((task) => ({
        id: task.id,
        text: task.text.slice(0, 160),
        completed: Boolean(task.completed),
        createdAt: typeof task.createdAt === "string" ? task.createdAt : new Date().toISOString(),
      }));
  } catch {
    return [];
  }
}

function saveTasks() {
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(tasks));
  } catch {
    announce("Your browser could not save this change.");
  }
}

function announce(message) {
  announcements.textContent = "";
  window.setTimeout(() => { announcements.textContent = message; }, 20);
}

function formatDate(date) {
  return new Intl.DateTimeFormat(undefined, { weekday: "long", month: "long", day: "numeric" }).format(date);
}

function render() {
  const completed = tasks.filter((task) => task.completed).length;
  const active = tasks.length - completed;
  const percent = tasks.length ? Math.round((completed / tasks.length) * 100) : 0;
  document.querySelector("#all-count").textContent = tasks.length;
  document.querySelector("#active-count").textContent = active;
  document.querySelector("#completed-count").textContent = completed;
  document.querySelector("#sidebar-count").textContent = active;
  document.querySelector("#progress-value").textContent = `${percent}%`;
  document.querySelector("#progress-ring").style.setProperty("--progress", `${percent * 3.6}deg`);
  document.querySelector("#progress-copy").textContent = tasks.length === 0 ? "A fresh start" : percent === 100 ? "Beautifully done" : `${completed} of ${tasks.length} complete`;
  clearButton.hidden = completed === 0;

  const visibleTasks = tasks.filter((task) => activeFilter === "all" || (activeFilter === "active" && !task.completed) || (activeFilter === "completed" && task.completed));
  list.replaceChildren(...visibleTasks.map(createTaskRow));
  emptyState.classList.toggle("visible", visibleTasks.length === 0);
  if (tasks.length === 0) {
    emptyTitle.textContent = "A clear space to begin";
    emptyCopy.textContent = "Add a task above and take it one step at a time.";
  } else if (activeFilter === "active") {
    emptyTitle.textContent = "All caught up";
    emptyCopy.textContent = "You’ve completed everything on your list.";
  } else if (activeFilter === "completed") {
    emptyTitle.textContent = "Nothing completed yet";
    emptyCopy.textContent = "Finished tasks will find a home here.";
  } else {
    emptyTitle.textContent = "A clear space to begin";
    emptyCopy.textContent = "Add a task above and take it one step at a time.";
  }
}

function createTaskRow(task) {
  const row = document.createElement("li");
  row.className = `task-row${task.completed ? " completed" : ""}`;
  row.dataset.id = task.id;

  const toggle = document.createElement("button");
  toggle.className = "task-toggle";
  toggle.type = "button";
  toggle.setAttribute("aria-label", task.completed ? `Mark ${task.text} as to do` : `Complete ${task.text}`);
  toggle.setAttribute("aria-pressed", String(task.completed));

  const text = document.createElement("span");
  text.className = "task-text";
  text.textContent = task.text;

  const date = document.createElement("span");
  date.className = "task-date";
  date.textContent = new Intl.DateTimeFormat(undefined, { month: "short", day: "numeric" }).format(new Date(task.createdAt));
  date.setAttribute("aria-label", `Added ${date.textContent}`);

  const remove = document.createElement("button");
  remove.className = "delete-task";
  remove.type = "button";
  remove.setAttribute("aria-label", `Delete ${task.text}`);
  remove.textContent = "×";

  row.append(toggle, text, date, remove);
  return row;
}

form.addEventListener("submit", (event) => {
  event.preventDefault();
  const text = input.value.trim();
  if (!text) return;
  tasks.unshift({ id: globalThis.crypto?.randomUUID?.() ?? `${Date.now()}-${Math.random().toString(16).slice(2)}`, text, completed: false, createdAt: new Date().toISOString() });
  activeFilter = "all";
  filters.forEach((filter) => {
    const selected = filter.dataset.filter === activeFilter;
    filter.classList.toggle("selected", selected);
    filter.setAttribute("aria-selected", String(selected));
  });
  saveTasks();
  render();
  input.value = "";
  input.focus();
  announce(`Added task: ${text}`);
});

filters.forEach((filter) => filter.addEventListener("click", () => {
  activeFilter = filter.dataset.filter;
  filters.forEach((item) => {
    const selected = item === filter;
    item.classList.toggle("selected", selected);
    item.setAttribute("aria-selected", String(selected));
  });
  render();
}));

list.addEventListener("click", (event) => {
  const row = event.target.closest(".task-row");
  if (!row) return;
  const task = tasks.find((item) => item.id === row.dataset.id);
  if (!task) return;
  if (event.target.closest(".task-toggle")) {
    task.completed = !task.completed;
    saveTasks();
    render();
    announce(task.completed ? `Completed: ${task.text}` : `Reopened: ${task.text}`);
  } else if (event.target.closest(".delete-task")) {
    tasks = tasks.filter((item) => item.id !== task.id);
    saveTasks();
    render();
    announce(`Deleted: ${task.text}`);
  }
});

clearButton.addEventListener("click", () => {
  const count = tasks.filter((task) => task.completed).length;
  tasks = tasks.filter((task) => !task.completed);
  saveTasks();
  render();
  announce(`Cleared ${count} completed ${count === 1 ? "task" : "tasks"}`);
});

const today = new Date();
document.querySelector("#header-date").textContent = new Intl.DateTimeFormat(undefined, { month: "short", day: "numeric" }).format(today);
document.querySelector("#date-label").textContent = formatDate(today);
render();
