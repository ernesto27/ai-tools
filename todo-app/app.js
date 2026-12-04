const storageKey = 'daylist.tasks.v1';
const taskList = document.querySelector('#tasks');
const rowTemplate = document.querySelector('#task-row');
const addForm = document.querySelector('#new-task');
const titleInput = document.querySelector('#task-title');
const filterButtons = [...document.querySelectorAll('[data-filter]')];
const clearButton = document.querySelector('#clear');
const storageWarning = document.querySelector('#storage-warning');
const editDialog = document.querySelector('#edit-dialog');
const editForm = document.querySelector('#edit-form');
const editInput = document.querySelector('#edit-title');

const emptyMessages = {
  all: ['Your list is empty', 'Add a task to get started.'],
  active: ['You’re all caught up', 'There are no active tasks.'],
  completed: ['No completed tasks yet', 'Check off a task to see it here.'],
};

let tasks = loadTasks();
let filter = 'all';
let editingTask = null;

function loadTasks() {
  try {
    const saved = JSON.parse(localStorage.getItem(storageKey) ?? '[]');
    if (!Array.isArray(saved)) return [];
    return saved.filter(task =>
      task && typeof task.title === 'string' && typeof task.completed === 'boolean'
    );
  } catch {
    storageWarning.hidden = false;
    return [];
  }
}

function saveTasks() {
  try {
    localStorage.setItem(storageKey, JSON.stringify(tasks));
    storageWarning.hidden = true;
  } catch {
    storageWarning.hidden = false;
  }
}

function render() {
  const visibleTasks = tasks.filter(task =>
    filter === 'all' || task.completed === (filter === 'completed')
  );

  taskList.replaceChildren(...visibleTasks.map(createRow));
  document.querySelector('#empty').hidden = visibleTasks.length > 0;
  const [emptyTitle, emptyDetail] = emptyMessages[filter];
  document.querySelector('#empty-title').textContent = emptyTitle;
  document.querySelector('#empty-detail').textContent = emptyDetail;

  const remaining = tasks.filter(task => !task.completed).length;
  const noun = remaining === 1 ? 'task' : 'tasks';
  const count = document.querySelector('#count');
  const countText = `${remaining} ${noun} left`;
  if (count.textContent !== countText) count.textContent = countText;
  clearButton.disabled = remaining === tasks.length;

  for (const button of filterButtons) {
    button.setAttribute('aria-pressed', String(button.dataset.filter === filter));
  }
}

function createRow(task) {
  const row = rowTemplate.content.firstElementChild.cloneNode(true);
  const checkbox = row.querySelector('input');
  const editButton = row.querySelector('[data-action="edit"]');
  const deleteButton = row.querySelector('[data-action="delete"]');
  const title = row.querySelector('.task-text');

  function updateTitle() {
    title.textContent = task.title;
    editButton.setAttribute('aria-label', `Edit ${task.title}`);
    deleteButton.setAttribute('aria-label', `Delete ${task.title}`);
  }

  updateTitle();
  checkbox.checked = task.completed;
  checkbox.addEventListener('change', () => {
    task.completed = checkbox.checked;
    saveTasks();
    if (filter === 'all') {
      render();
      taskList.children[tasks.indexOf(task)].querySelector('input').focus();
    } else {
      refreshAfterRemoval(row, 'input');
    }
  });

  editButton.addEventListener('click', () => {
    editingTask = { task, updateTitle };
    editInput.value = task.title;
    editInput.setCustomValidity('');
    editDialog.showModal();
    editInput.select();
  });

  deleteButton.addEventListener('click', () => {
    tasks = tasks.filter(item => item !== task);
    saveTasks();
    refreshAfterRemoval(row, '[data-action="delete"]');
  });

  return row;
}

function refreshAfterRemoval(row, control) {
  const index = [...taskList.children].indexOf(row);
  render();
  const nextRow = taskList.children[index] ?? taskList.lastElementChild;
  const nextControl = nextRow?.querySelector(control) ?? titleInput;
  nextControl.focus();
}

function readTitle(input) {
  const title = input.value.trim();
  if (!title) {
    input.setCustomValidity('Enter a task name.');
    input.reportValidity();
  }
  return title;
}

for (const input of [titleInput, editInput]) {
  input.addEventListener('input', () => input.setCustomValidity(''));
}

addForm.addEventListener('submit', event => {
  event.preventDefault();
  const title = readTitle(titleInput);
  if (!title) return;
  tasks.push({ title, completed: false });
  if (filter === 'completed') filter = 'active';
  saveTasks();
  render();
  addForm.reset();
  titleInput.focus();
});

for (const button of filterButtons) {
  button.addEventListener('click', () => {
    filter = button.dataset.filter;
    render();
  });
}

clearButton.addEventListener('click', () => {
  tasks = tasks.filter(task => !task.completed);
  saveTasks();
  render();
  filterButtons.find(button => button.dataset.filter === filter).focus();
});

editForm.addEventListener('submit', event => {
  event.preventDefault();
  const title = readTitle(editInput);
  if (!title) return;
  editingTask.task.title = title;
  editingTask.updateTitle();
  saveTasks();
  editDialog.close();
});

document.querySelector('#cancel-edit').addEventListener('click', () => editDialog.close());
editDialog.addEventListener('close', () => { editingTask = null; });

document.querySelector('#date').textContent = new Intl.DateTimeFormat(undefined, {
  weekday: 'long', month: 'long', day: 'numeric',
}).format(new Date());

render();
