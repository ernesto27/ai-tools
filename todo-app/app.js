"use strict";

const storageKey = "daymark.tasks.v1";
const categories = new Map([
  ["work", "Work"],
  ["personal", "Personal"],
  ["errands", "Errands"],
]);

const viewTitles = new Map([
  ["all", "All tasks"],
  ["active", "Active"],
  ["completed", "Completed"],
  ...categories,
]);

const starterTasks = [
  { id: "welcome-1", title: "Review the homepage mockups", category: "work", completed: false },
  { id: "welcome-2", title: "Plan meals for the week", category: "personal", completed: false },
  { id: "welcome-3", title: "Pick up a package", category: "errands", completed: false },
  { id: "welcome-4", title: "Send the project update", category: "work", completed: false },
  { id: "welcome-5", title: "Water the plants", category: "personal", completed: true },
  { id: "welcome-6", title: "Return library books", category: "errands", completed: true },
];

const navButtons = document.querySelectorAll("[data-filter]");
const viewTitle = document.querySelector("#view-title");
const progressSummary = document.querySelector("#progress-summary");
const progressPercent = document.querySelector("#progress-percent");
const progressRing = document.querySelector(".progress-ring");
const addForm = document.querySelector("#add-form");
const addTitle = document.querySelector("#task-title");
const addCategory = document.querySelector("#task-category");
const activeSection = document.querySelector("#active-section");
const completedSection = document.querySelector("#completed-section");
const activeCount = document.querySelector("#active-count");
const completedCount = document.querySelector("#completed-count");
const activeList = document.querySelector("#active-list");
const completedList = document.querySelector("#completed-list");
const emptyState = document.querySelector("#empty-state");
const emptyTitle = document.querySelector("#empty-title");
const emptyDescription = document.querySelector("#empty-description");
const taskTemplate = document.querySelector("#task-template");
const taskStatus = document.querySelector("#task-status");
const storageMessage = document.querySelector("#storage-message");
const sidebarFooter = document.querySelector(".sidebar-footer");
const editDialog = document.querySelector("#edit-dialog");
const editForm = document.querySelector("#edit-form");
const editTitle = document.querySelector("#edit-task-title");
const editCategory = document.querySelector("#edit-task-category");

let currentView = "all";
let tasks = loadTasks();

function showStorageMessage(message) {
  storageMessage.hidden = !message;
  storageMessage.textContent = message;
  sidebarFooter.hidden = Boolean(message);
}

function loadTasks() {
  try {
    const saved = localStorage.getItem(storageKey);

    if (saved === null) {
      return starterTasks;
    }

    const records = JSON.parse(saved);
    if (!Array.isArray(records)) {
      throw new Error("Invalid task list");
    }

    return records.filter((task) => (
      task && typeof task.id === "string" && typeof task.title === "string" &&
      (task.category === "" || categories.has(task.category)) &&
      typeof task.completed === "boolean"
    ));
  } catch {
    showStorageMessage("Saved tasks could not be loaded.");
    return [];
  }
}

function saveTasks() {
  try {
    localStorage.setItem(storageKey, JSON.stringify(tasks));
    showStorageMessage("");
  } catch {
    showStorageMessage("Task changes could not be saved. They will be lost when you close or reload this page.");
  }
}

function matchesView(task) {
  switch (currentView) {
    case "all": return true;
    case "active": return !task.completed;
    case "completed": return task.completed;
    default: return task.category === currentView;
  }
}

function showView(view) {
  currentView = view;
  addCategory.value = categories.has(view) ? view : "";
  render();
}

function renderTask(task) {
  const row = taskTemplate.content.firstElementChild.cloneNode(true);
  const toggle = row.querySelector(".task-toggle");
  const editButton = row.querySelector(".edit-task");
  const deleteButton = row.querySelector(".delete-task");
  const tag = row.querySelector(".category-tag");

  row.dataset.taskId = task.id;
  row.querySelector(".task-name").textContent = task.title;
  toggle.checked = task.completed;
  editButton.setAttribute("aria-label", `Edit ${task.title}`);
  deleteButton.setAttribute("aria-label", `Delete ${task.title}`);

  if (task.category) {
    tag.textContent = categories.get(task.category);
    tag.classList.add(task.category);
    tag.hidden = false;
  }

  toggle.addEventListener("change", () => {
    updateTask(task.id, { completed: toggle.checked }, toggle.checked ? "Task completed." : "Task reopened.");
    focusTaskControl(task.id, ".task-toggle");
  });

  editButton.addEventListener("click", () => {
    editForm.dataset.taskId = task.id;
    editTitle.value = task.title;
    editTitle.setCustomValidity("");
    editCategory.value = task.category;
    editDialog.showModal();
  });

  deleteButton.addEventListener("click", () => {
    const neighbor = row.nextElementSibling || row.previousElementSibling;
    tasks = tasks.filter((item) => item.id !== task.id);
    saveTasks();
    render();
    taskStatus.textContent = "Task deleted.";
    focusTaskControl(neighbor?.dataset.taskId, ".delete-task");
  });

  return row;
}

function focusTaskControl(id, selector) {
  const row = id ? document.querySelector(`[data-task-id="${CSS.escape(id)}"]`) : null;
  (row?.querySelector(selector) || viewTitle).focus();
}

function updateTask(id, changes, announcement) {
  tasks = tasks.map((task) => task.id === id ? { ...task, ...changes } : task);
  saveTasks();
  render();
  taskStatus.textContent = announcement;
}

function render() {
  const completedTotal = tasks.filter((task) => task.completed).length;
  const counts = { all: tasks.length, active: tasks.length - completedTotal, completed: completedTotal };

  viewTitle.textContent = viewTitles.get(currentView);
  for (const button of navButtons) {
    const filter = button.dataset.filter;
    button.setAttribute("aria-pressed", String(filter === currentView));
    const count = button.querySelector(".nav-count");
    if (count) {
      count.textContent = counts[filter];
    }
  }

  const percent = tasks.length ? Math.round(completedTotal / tasks.length * 100) : 0;
  const taskLabel = tasks.length === 1 ? "task" : "tasks";
  progressSummary.textContent = `${completedTotal} of ${tasks.length} ${taskLabel} complete`;
  progressPercent.textContent = `${percent}%`;
  progressRing.style.setProperty("--progress", `${percent}%`);

  const visibleTasks = tasks.filter(matchesView);
  const activeTasks = visibleTasks.filter((task) => !task.completed);
  const completedTasks = visibleTasks.filter((task) => task.completed);

  activeSection.hidden = activeTasks.length === 0;
  activeCount.textContent = activeTasks.length;
  activeList.replaceChildren(...activeTasks.map(renderTask));

  completedSection.hidden = completedTasks.length === 0;
  completedCount.textContent = completedTasks.length;
  completedList.replaceChildren(...completedTasks.map(renderTask));

  emptyState.hidden = visibleTasks.length > 0;
  if (!emptyState.hidden) {
    const emptyMessages = {
      active: ["No active tasks", "Add a task or reopen one from Completed."],
      completed: ["No completed tasks", "Check off a task to see it here."],
    };
    const [title, description] = emptyMessages[currentView] ?? ["No tasks yet", "Add a task to get started."];
    emptyTitle.textContent = title;
    emptyDescription.textContent = description;
  }
}

function validatedTitle(field) {
  const title = field.value.trim();
  if (!title) {
    field.setCustomValidity("Enter a task name.");
    field.reportValidity();
  }
  return title;
}

for (const field of [addTitle, editTitle]) {
  field.addEventListener("input", () => field.setCustomValidity(""));
}

for (const button of navButtons) {
  button.addEventListener("click", () => showView(button.dataset.filter));
}

addForm.addEventListener("submit", (event) => {
  event.preventDefault();
  const title = validatedTitle(addTitle);
  if (!title) {
    return;
  }

  const task = {
    id: crypto.getRandomValues(new Uint32Array(4)).join("-"),
    title,
    category: addCategory.value,
    completed: false,
  };
  tasks = [task, ...tasks];
  saveTasks();
  addTitle.value = "";
  showView(matchesView(task) ? currentView : "all");
  taskStatus.textContent = "Task added.";
  addTitle.focus();
});

document.querySelector("#cancel-edit").addEventListener("click", () => editDialog.close());

editForm.addEventListener("submit", (event) => {
  event.preventDefault();
  const title = validatedTitle(editTitle);
  if (!title) {
    return;
  }

  const id = editForm.dataset.taskId;
  editDialog.close();
  updateTask(id, { title, category: editCategory.value }, "Task updated.");
  focusTaskControl(id, ".edit-task");
});

const now = new Date();
const date = document.querySelector("#today");
const [year, month, day] = [now.getFullYear(), now.getMonth() + 1, now.getDate()];
date.dateTime = [year, String(month).padStart(2, "0"), String(day).padStart(2, "0")].join("-");
date.textContent = new Intl.DateTimeFormat("en", {
  weekday: "long",
  month: "long",
  day: "numeric",
}).format(now);

render();
