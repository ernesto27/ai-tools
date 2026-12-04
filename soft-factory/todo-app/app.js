(() => {
  const STORAGE_KEY = 'little-list.todos.v1';
  const form = document.querySelector('#todo-form');
  const input = document.querySelector('#todo-input');
  const list = document.querySelector('#todo-list');
  const emptyState = document.querySelector('#empty-state');
  const remainingCount = document.querySelector('#remaining-count');
  const allCount = document.querySelector('#all-count');
  const clearCompleted = document.querySelector('#clear-completed');
  const today = document.querySelector('#today');
  const filters = [...document.querySelectorAll('.filter')];
  let currentFilter = 'all';
  let todos = loadTodos();

  today.textContent = new Intl.DateTimeFormat(undefined, { weekday: 'short', month: 'short', day: 'numeric' }).format(new Date());

  function loadTodos() {
    try {
      const saved = JSON.parse(localStorage.getItem(STORAGE_KEY) || '[]');
      if (!Array.isArray(saved)) return [];
      return saved.filter(todo => todo && typeof todo.id === 'string' && typeof todo.text === 'string')
        .map(todo => ({ id: todo.id, text: todo.text.slice(0, 160), completed: Boolean(todo.completed) }));
    } catch {
      return [];
    }
  }

  function saveTodos() {
    try { localStorage.setItem(STORAGE_KEY, JSON.stringify(todos)); } catch { /* The list remains usable if storage is unavailable. */ }
  }

  function render() {
    const visible = todos.filter(todo => currentFilter === 'all' || (currentFilter === 'active' ? !todo.completed : todo.completed));
    list.replaceChildren(...visible.map(createTodoElement));
    emptyState.hidden = visible.length > 0;
    allCount.textContent = String(todos.length);
    const remaining = todos.filter(todo => !todo.completed).length;
    remainingCount.textContent = `${remaining} ${remaining === 1 ? 'task' : 'tasks'} left`;
    clearCompleted.hidden = !todos.some(todo => todo.completed);
  }

  function createTodoElement(todo) {
    const item = document.createElement('li');
    item.className = `todo-item${todo.completed ? ' completed' : ''}`;

    const toggle = document.createElement('button');
    toggle.className = 'todo-toggle';
    toggle.type = 'button';
    toggle.setAttribute('aria-label', `${todo.completed ? 'Mark as not done' : 'Mark as done'}: ${todo.text}`);
    toggle.setAttribute('aria-pressed', String(todo.completed));
    if (todo.completed) toggle.innerHTML = '<svg viewBox="0 0 16 16" fill="none" aria-hidden="true"><path d="m3.5 8 3 3 6-6" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/></svg>';
    toggle.addEventListener('click', () => {
      todos = todos.map(entry => entry.id === todo.id ? { ...entry, completed: !entry.completed } : entry);
      saveTodos();
      render();
    });

    const text = document.createElement('span');
    text.className = 'todo-text';
    text.textContent = todo.text;

    const remove = document.createElement('button');
    remove.className = 'delete-button';
    remove.type = 'button';
    remove.setAttribute('aria-label', `Delete ${todo.text}`);
    remove.textContent = '×';
    remove.addEventListener('click', () => {
      todos = todos.filter(entry => entry.id !== todo.id);
      saveTodos();
      render();
    });

    item.append(toggle, text, remove);
    return item;
  }

  form.addEventListener('submit', event => {
    event.preventDefault();
    const text = input.value.trim();
    if (!text) return;
    todos.unshift({ id: crypto.randomUUID ? crypto.randomUUID() : `${Date.now()}-${Math.random()}`, text, completed: false });
    saveTodos();
    currentFilter = 'all';
    filters.forEach(button => {
      const active = button.dataset.filter === currentFilter;
      button.classList.toggle('active', active);
      button.setAttribute('aria-pressed', String(active));
    });
    input.value = '';
    render();
    input.focus();
  });

  filters.forEach(button => button.addEventListener('click', () => {
    currentFilter = button.dataset.filter;
    filters.forEach(filter => {
      const active = filter === button;
      filter.classList.toggle('active', active);
      filter.setAttribute('aria-pressed', String(active));
    });
    render();
  }));

  clearCompleted.addEventListener('click', () => {
    todos = todos.filter(todo => !todo.completed);
    saveTodos();
    render();
  });

  render();
})();
