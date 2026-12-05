"use strict";

const storageKey = "daylist.tasks.v1";
const categories = ["Personal", "Work", "Errands"];
const starterTasks = [
  { id: 1, title: "Set weekly priorities", category: "Work", done: false },
  { id: 2, title: "Pick up groceries", category: "Errands", done: false },
  { id: 3, title: "Book a table for Friday", category: "Personal", done: false },
  { id: 4, title: "Send the project notes", category: "Work", done: true },
  { id: 5, title: "Water the plants", category: "Personal", done: true },
];
const views = {
  all: { title: "All tasks", empty: "Your list is empty. Add a task to get started." },
  active: { title: "Active tasks", empty: "You have no active tasks." },
  completed: { title: "Completed tasks", empty: "Tasks you finish will appear here." },
};

const dateLabel = document.querySelector("#today");
const progress = document.querySelector(".progress-graphic");
const progressValue = document.querySelector("#progress-value");
const progressDescription = document.querySelector("#progress-description");
const viewButtons = document.querySelectorAll("[data-view]");
const listTitle = document.querySelector("#list-title");
const listCount = document.querySelector("#list-count");
const list = document.querySelector("#task-list");
const template = document.querySelector("#task-template");
const emptyState = document.querySelector("#empty-state");
const clearButton = document.querySelector("#clear-completed");
const addForm = document.querySelector("#add-form");
const editForm = document.querySelector("#edit-form");
const editDialog = document.querySelector("#edit-dialog");
const notice = document.querySelector("#notice");
const storageWarning = document.querySelector("#storage-warning");
const storageLabel = document.querySelector("#storage-label");

let tasks = loadTasks();
let currentView = "all";
let editingTaskId;

function loadTasks() {
  try {
    const saved = localStorage.getItem(storageKey);
    if (saved === null) return starterTasks;

    const parsed = JSON.parse(saved);
    if (Array.isArray(parsed) && parsed.every(isTask)) return parsed;
  } catch {
    showStorageWarning();
  }
  return starterTasks;
}

function isTask(task) {
  return task && Number.isSafeInteger(task.id) && typeof task.title === "string" &&
    categories.includes(task.category) && typeof task.done === "boolean";
}

function showStorageWarning() {
  storageLabel.textContent = "Storage unavailable";
  storageWarning.textContent = "Changes may be lost when you close or reload this page.";
}

function saveTasks() {
  try {
    localStorage.setItem(storageKey, JSON.stringify(tasks));
    storageLabel.textContent = "Saved on this device";
    storageWarning.textContent = "";
  } catch {
    showStorageWarning();
  }
}

function render() {
  const completed = tasks.filter(task => task.done);
  const active = tasks.filter(task => !task.done);
  const tasksByView = { all: tasks, active, completed };
  const visibleTasks = tasksByView[currentView];
  const percent = tasks.length ? Math.round(completed.length / tasks.length * 100) : 0;

  progress.style.setProperty("--progress", percent + "%");
  progressValue.textContent = percent + "%";
  progressDescription.textContent = `${completed.length} of ${tasks.length} tasks completed`;

  for (const button of viewButtons) {
    const view = button.dataset.view;
    button.setAttribute("aria-pressed", String(view === currentView));
    button.querySelector(".view-count").textContent = tasksByView[view].length;
  }

  listTitle.textContent = views[currentView].title;
  listCount.textContent = visibleTasks.length;
  list.replaceChildren(...visibleTasks.map(renderTask));
  emptyState.textContent = views[currentView].empty;
  emptyState.hidden = visibleTasks.length > 0;
  clearButton.hidden = completed.length === 0 || currentView === "active";
}

function renderTask(task, index) {
  const row = template.content.firstElementChild.cloneNode(true);
  const checkbox = row.querySelector("input");
  const category = row.querySelector(".category");
  const edit = row.querySelector(".edit-task");
  const remove = row.querySelector(".delete-task");

  row.dataset.taskId = task.id;
  row.classList.toggle("is-complete", task.done);
  row.querySelector(".task-name").textContent = task.title;
  category.textContent = task.category;
  category.dataset.category = task.category.toLowerCase();
  checkbox.checked = task.done;
  checkbox.setAttribute("aria-label", task.title);
  edit.setAttribute("aria-label", `Edit task: ${task.title}`);
  remove.setAttribute("aria-label", `Delete task: ${task.title}`);

  checkbox.addEventListener("change", () => {
    task.done = checkbox.checked;
    updateTasks(task.done ? "Task completed." : "Task reopened.");
    focusRow(task.id, "input", index);
  });

  edit.addEventListener("click", () => {
    editingTaskId = task.id;
    editForm.elements.title.setCustomValidity("");
    editForm.elements.title.value = task.title;
    editForm.elements.category.value = task.category;
    editDialog.showModal();
  });

  remove.addEventListener("click", () => {
    tasks = tasks.filter(item => item.id !== task.id);
    updateTasks("Task deleted.");
    focusRow(task.id, ".delete-task", index);
  });

  return row;
}

function focusRow(taskId, selector, index) {
  const row = list.querySelector(`[data-task-id="${taskId}"]`) ??
    list.children[Math.min(index, list.children.length - 1)];
  const target = row?.querySelector(selector) ??
    document.querySelector('[data-view][aria-pressed="true"]');
  target.focus();
}

function updateTasks(message) {
  saveTasks();
  render();
  notice.textContent = message;
}

function readTitle(form) {
  const input = form.elements.title;
  const title = input.value.trim();
  if (!title) {
    input.setCustomValidity("Enter a task name.");
    input.reportValidity();
  }
  return title;
}

for (const form of [addForm, editForm]) {
  const input = form.elements.title;
  input.addEventListener("input", () => input.setCustomValidity(""));
}

for (const button of viewButtons) {
  button.addEventListener("click", () => {
    currentView = button.dataset.view;
    render();
    const count = Number(listCount.textContent);
    notice.textContent = `${views[currentView].title}, ${count} ${count === 1 ? "task" : "tasks"}.`;
  });
}

addForm.addEventListener("submit", event => {
  event.preventDefault();
  const title = readTitle(addForm);
  if (!title) return;

  const id = tasks.reduce((largestId, task) => Math.max(largestId, task.id), 0) + 1;
  tasks = [...tasks, { id, title, category: addForm.elements.category.value, done: false }];
  if (currentView === "completed") currentView = "active";
  addForm.reset();
  updateTasks("Task added.");
  addForm.elements.title.focus();
});

editForm.addEventListener("submit", event => {
  event.preventDefault();
  const title = readTitle(editForm);
  if (!title) return;

  const task = tasks.find(item => item.id === editingTaskId);
  task.title = title;
  task.category = editForm.elements.category.value;
  editDialog.close();
  updateTasks("Task updated.");
  focusRow(task.id, ".edit-task", 0);
});

document.querySelector("#cancel-edit").addEventListener("click", () => editDialog.close());

clearButton.addEventListener("click", () => {
  if (!window.confirm("Remove all completed tasks?")) return;

  tasks = tasks.filter(task => !task.done);
  updateTasks("Completed tasks cleared.");
  document.querySelector('[data-view][aria-pressed="true"]').focus();
});

const today = new Date();
dateLabel.dateTime = new Intl.DateTimeFormat("sv-SE").format(today);
dateLabel.textContent = new Intl.DateTimeFormat("en", {
  weekday: "long",
  month: "long",
  day: "numeric",
}).format(today);

render();
