(function () {
  "use strict";

  var STORAGE_KEY = "native-js-todos-v1";
  var THEME_KEY = "native-js-todos-theme";

  var state = {
    todos: loadTodos(),
    filter: "all",
    editingId: null,
  };

  var form = document.getElementById("add-form");
  var input = document.getElementById("new-todo");
  var list = document.getElementById("todo-list");
  var emptyState = document.getElementById("empty-state");
  var summary = document.getElementById("summary");
  var clearButton = document.getElementById("clear-completed");
  var filterButtons = Array.prototype.slice.call(document.querySelectorAll(".filter"));
  var themeToggle = document.getElementById("theme-toggle");
  var themeIcon = document.getElementById("theme-icon");

  function loadTodos() {
    try {
      var raw = localStorage.getItem(STORAGE_KEY);
      if (!raw) return [];
      var parsed = JSON.parse(raw);
      if (!Array.isArray(parsed)) return [];
      return parsed
        .filter(function (item) {
          return item && typeof item.text === "string";
        })
        .map(function (item) {
          return {
            id: String(item.id || createId()),
            text: item.text,
            completed: Boolean(item.completed),
          };
        });
    } catch (error) {
      return [];
    }
  }

  function saveTodos() {
    try {
      localStorage.setItem(STORAGE_KEY, JSON.stringify(state.todos));
    } catch (error) {
      // Storage may be unavailable; the app still works in memory.
    }
  }

  function createId() {
    return Date.now().toString(36) + Math.random().toString(36).slice(2, 8);
  }

  function visibleTodos() {
    if (state.filter === "active") {
      return state.todos.filter(function (todo) {
        return !todo.completed;
      });
    }
    if (state.filter === "completed") {
      return state.todos.filter(function (todo) {
        return todo.completed;
      });
    }
    return state.todos;
  }

  function updateSummary() {
    var active = state.todos.filter(function (todo) {
      return !todo.completed;
    }).length;
    var completed = state.todos.length - active;
    if (state.todos.length === 0) {
      summary.textContent = "0 tasks";
    } else if (active === 0) {
      summary.textContent = "All " + completed + " done";
    } else {
      summary.textContent =
        active + " active" + (completed ? " · " + completed + " completed" : "");
    }
    clearButton.disabled = completed === 0;
  }

  function render() {
    list.textContent = "";
    var todos = visibleTodos();

    todos.forEach(function (todo) {
      var li = document.createElement("li");
      li.className = "todo-item" + (todo.completed ? " is-completed" : "");
      li.dataset.id = todo.id;

      var checkbox = document.createElement("input");
      checkbox.type = "checkbox";
      checkbox.className = "todo-check";
      checkbox.checked = todo.completed;
      checkbox.setAttribute("aria-label", "Mark " + todo.text + " as " + (todo.completed ? "active" : "completed"));
      checkbox.addEventListener("change", function () {
        toggleTodo(todo.id);
      });
      li.appendChild(checkbox);

      if (state.editingId === todo.id) {
        var editInput = document.createElement("input");
        editInput.type = "text";
        editInput.className = "todo-text-input";
        editInput.value = todo.text;
        editInput.maxLength = 200;
        editInput.setAttribute("aria-label", "Edit task");
        editInput.addEventListener("keydown", function (event) {
          if (event.key === "Enter") {
            event.preventDefault();
            commitEdit(todo.id, editInput.value);
          } else if (event.key === "Escape") {
            state.editingId = null;
            render();
          }
        });
        editInput.addEventListener("blur", function () {
          commitEdit(todo.id, editInput.value);
        });
        li.appendChild(editInput);

        var saveButton = document.createElement("button");
        saveButton.type = "button";
        saveButton.className = "item-action save";
        saveButton.textContent = "✓";
        saveButton.setAttribute("aria-label", "Save edit");
        saveButton.addEventListener("mousedown", function (event) {
          event.preventDefault();
          commitEdit(todo.id, editInput.value);
        });
        li.appendChild(saveButton);

        setTimeout(function () {
          editInput.focus();
          editInput.select();
        }, 0);
      } else {
        var text = document.createElement("span");
        text.className = "todo-text";
        text.textContent = todo.text;
        text.title = "Double-click to edit";
        text.addEventListener("dblclick", function () {
          startEdit(todo.id);
        });
        li.appendChild(text);

        var editButton = document.createElement("button");
        editButton.type = "button";
        editButton.className = "item-action edit";
        editButton.textContent = "✎";
        editButton.setAttribute("aria-label", "Edit " + todo.text);
        editButton.addEventListener("click", function () {
          startEdit(todo.id);
        });
        li.appendChild(editButton);
      }

      var deleteButton = document.createElement("button");
      deleteButton.type = "button";
      deleteButton.className = "item-action delete";
      deleteButton.textContent = "✕";
      deleteButton.setAttribute("aria-label", "Delete " + todo.text);
      deleteButton.addEventListener("click", function () {
        deleteTodo(todo.id);
      });
      li.appendChild(deleteButton);

      list.appendChild(li);
    });

    if (todos.length === 0) {
      emptyState.hidden = false;
      emptyState.textContent =
        state.todos.length === 0
          ? "Nothing here yet. Add a task to get started."
          : state.filter === "active"
            ? "No active tasks. Nice work!"
            : "No completed tasks yet.";
    } else {
      emptyState.hidden = true;
    }

    updateSummary();
  }

  function addTodo(text) {
    var trimmed = text.trim();
    if (!trimmed) return;
    state.todos.unshift({
      id: createId(),
      text: trimmed,
      completed: false,
    });
    if (state.filter === "completed") {
      state.filter = "all";
      syncFilterButtons();
    }
    saveTodos();
    render();
  }

  function toggleTodo(id) {
    var todo = state.todos.find(function (item) {
      return item.id === id;
    });
    if (!todo) return;
    todo.completed = !todo.completed;
    saveTodos();
    render();
  }

  function deleteTodo(id) {
    state.todos = state.todos.filter(function (item) {
      return item.id !== id;
    });
    if (state.editingId === id) state.editingId = null;
    saveTodos();
    render();
  }

  function startEdit(id) {
    state.editingId = id;
    render();
  }

  function commitEdit(id, value) {
    if (state.editingId !== id) return;
    var todo = state.todos.find(function (item) {
      return item.id === id;
    });
    var trimmed = value.trim();
    state.editingId = null;
    if (todo) {
      if (trimmed) {
        todo.text = trimmed;
        saveTodos();
      } else {
        state.todos = state.todos.filter(function (item) {
          return item.id !== id;
        });
        saveTodos();
      }
    }
    render();
  }

  function clearCompleted() {
    state.todos = state.todos.filter(function (todo) {
      return !todo.completed;
    });
    saveTodos();
    render();
  }

  function syncFilterButtons() {
    filterButtons.forEach(function (button) {
      var active = button.dataset.filter === state.filter;
      button.classList.toggle("is-active", active);
      button.setAttribute("aria-pressed", String(active));
    });
  }

  function applyTheme(theme) {
    if (theme === "dark") {
      document.documentElement.setAttribute("data-theme", "dark");
      themeIcon.textContent = "☀";
      themeToggle.setAttribute("aria-label", "Switch to light theme");
    } else {
      document.documentElement.removeAttribute("data-theme");
      themeIcon.textContent = "☾";
      themeToggle.setAttribute("aria-label", "Switch to dark theme");
    }
  }

  function initTheme() {
    var stored = null;
    try {
      stored = localStorage.getItem(THEME_KEY);
    } catch (error) {
      stored = null;
    }
    var prefersDark =
      window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches;
    applyTheme(stored || (prefersDark ? "dark" : "light"));
  }

  form.addEventListener("submit", function (event) {
    event.preventDefault();
    addTodo(input.value);
    input.value = "";
    input.focus();
  });

  filterButtons.forEach(function (button) {
    button.addEventListener("click", function () {
      state.filter = button.dataset.filter;
      syncFilterButtons();
      render();
    });
  });

  clearButton.addEventListener("click", clearCompleted);

  themeToggle.addEventListener("click", function () {
    var isDark = document.documentElement.getAttribute("data-theme") === "dark";
    var next = isDark ? "light" : "dark";
    applyTheme(next);
    try {
      localStorage.setItem(THEME_KEY, next);
    } catch (error) {
      // Ignore storage failures.
    }
  });

  initTheme();
  syncFilterButtons();
  render();
})();
