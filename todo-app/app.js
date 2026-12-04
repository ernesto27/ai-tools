"use strict";

const storageKey = "daylist.tasks.v1";
const storageStatus = document.querySelector("#storage-status");
const addForm = document.querySelector("#add-form");
const newTask = document.querySelector("#new-task");
const list = document.querySelector("#tasks");
const template = document.querySelector("#task-template");
const filterButtons = document.querySelectorAll("[data-filter]");
const clearCompleted = document.querySelector("#clear-completed");
const emptyState = document.querySelector("#empty-state");
const emptyTitle = document.querySelector("#empty-title");
const emptyMessage = document.querySelector("#empty-message");
const progressRing = document.querySelector("#progress-ring");
const progressPercent = document.querySelector("#progress-percent");
const progressCount = document.querySelector("#progress-count");
const announcement = document.querySelector("#announcement");
const editDialog = document.querySelector("#edit-dialog");
const editForm = document.querySelector("#edit-form");
const editTitle = document.querySelector("#edit-title");

const emptyCopy = {
  all: ["No tasks yet", "Add a task above to get started."],
  active: ["No active tasks", "New and reopened tasks will appear here."],
  completed: ["No completed tasks", "Check off a task to see it here."],
};

let tasks = loadTasks();
let filter = "all";
let editingTask;

const today = document.querySelector("#today");
const date = new Date();
today.dateTime = new Intl.DateTimeFormat("sv-SE").format(date);
today.textContent = new Intl.DateTimeFormat(document.documentElement.lang, {
  weekday: "long",
  month: "long",
  day: "numeric",
}).format(date);

function loadTasks() {
  try {
    const saved = JSON.parse(localStorage.getItem(storageKey));
    if (Array.isArray(saved)) {
      return saved.filter((task) =>
        typeof task?.title === "string" && task.title.trim() && typeof task.completed === "boolean"
      );
    }
  } catch (error) {
    if (!(error instanceof SyntaxError)) {
      storageStatus.textContent = "Storage unavailable";
    }
  }
  return [];
}

function saveTasks(message) {
  try {
    localStorage.setItem(storageKey, JSON.stringify(tasks));
    storageStatus.textContent = "Saved locally";
  } catch {
    storageStatus.textContent = "Changes could not be saved";
  }
  announcement.textContent = message;
}

function matchesFilter(task) {
  return filter === "all" || task.completed === (filter === "completed");
}

function render() {
  const completed = tasks.filter((task) => task.completed).length;
  const percent = tasks.length ? Math.round((completed / tasks.length) * 100) : 0;
  progressRing.style.setProperty("--progress", `${percent}%`);
  progressPercent.textContent = `${percent}%`;
  const taskLabel = tasks.length === 1 ? "task" : "tasks";
  progressCount.textContent = `${completed} of ${tasks.length} ${taskLabel} complete`;
  clearCompleted.disabled = completed === 0;

  for (const button of filterButtons) {
    button.setAttribute("aria-pressed", button.dataset.filter === filter);
  }

  const visibleTasks = tasks.filter(matchesFilter);
  list.replaceChildren(...visibleTasks.map(createRow));
  emptyState.hidden = visibleTasks.length > 0;
  [emptyTitle.textContent, emptyMessage.textContent] = emptyCopy[filter];
}

function createRow(task, index) {
  const row = template.content.firstElementChild.cloneNode(true);
  const checkbox = row.querySelector(".task-toggle");
  const editButton = row.querySelector(".edit-task");
  const deleteButton = row.querySelector(".delete-task");

  checkbox.checked = task.completed;
  row.classList.toggle("is-completed", task.completed);
  row.querySelector(".task-title").textContent = task.title;
  editButton.setAttribute("aria-label", `Edit ${task.title}`);
  deleteButton.setAttribute("aria-label", `Delete ${task.title}`);

  checkbox.addEventListener("change", () => {
    task.completed = checkbox.checked;
    saveTasks(task.completed ? "Task completed." : "Task reopened.");
    render();
    focusRowControl(index, ".task-toggle");
  });

  editButton.addEventListener("click", () => {
    editingTask = task;
    editTitle.value = task.title;
    editDialog.showModal();
    editTitle.select();
  });

  deleteButton.addEventListener("click", () => {
    tasks = tasks.filter((item) => item !== task);
    saveTasks("Task deleted.");
    render();
    focusRowControl(index, ".delete-task");
  });

  return row;
}

function focusRowControl(index, selector) {
  const row = list.children[Math.min(index, list.children.length - 1)];
  const control = row?.querySelector(selector) ?? newTask;
  control.focus();
}

addForm.addEventListener("submit", (event) => {
  event.preventDefault();
  tasks.unshift({ title: newTask.value.trim(), completed: false });
  addForm.reset();
  filter = "all";
  saveTasks("Task added.");
  render();
  newTask.focus();
});

for (const button of filterButtons) {
  button.addEventListener("click", () => {
    filter = button.dataset.filter;
    render();
    const count = list.children.length;
    announcement.textContent = `${count} ${count === 1 ? "task" : "tasks"} shown.`;
  });
}

clearCompleted.addEventListener("click", () => {
  tasks = tasks.filter((task) => !task.completed);
  saveTasks("Completed tasks cleared.");
  render();
  document.querySelector("[data-filter][aria-pressed='true']").focus();
});

editForm.addEventListener("submit", (event) => {
  event.preventDefault();
  const index = tasks.filter(matchesFilter).indexOf(editingTask);
  editingTask.title = editTitle.value.trim();
  editDialog.close();
  saveTasks("Task updated.");
  render();
  focusRowControl(index, ".edit-task");
});

document.querySelector("#cancel-edit").addEventListener("click", () => editDialog.close());
editDialog.addEventListener("close", () => { editingTask = undefined; });

render();
