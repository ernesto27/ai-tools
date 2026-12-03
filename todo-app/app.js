const STORAGE_KEY = 'daymark.tasks.v1';
const THEME_KEY = 'daymark.theme.v1';
const today = new Date();
const dateKey = (date) => `${date.getFullYear()}-${String(date.getMonth()+1).padStart(2,'0')}-${String(date.getDate()).padStart(2,'0')}`;
const shiftDate = (amount) => { const d = new Date(today); d.setDate(d.getDate()+amount); return dateKey(d); };
const seedTasks = [
  {id:'seed-1',title:'Review the product roadmap',category:'Work',date:dateKey(today),priority:'high',done:false},
  {id:'seed-2',title:'Send the updated proposal to Maya',category:'Work',date:dateKey(today),priority:'normal',done:false},
  {id:'seed-3',title:'Pick up a few things for dinner',category:'Personal',date:dateKey(today),priority:'low',done:false},
  {id:'seed-4',title:'Book a dentist appointment',category:'Personal',date:dateKey(today),priority:'normal',done:true},
  {id:'seed-5',title:'Sketch ideas for the weekend project',category:'Ideas',date:shiftDate(1),priority:'low',done:false}
];
let tasks;
try { tasks = JSON.parse(localStorage.getItem(STORAGE_KEY)) || seedTasks; } catch { tasks = seedTasks; }
let currentView = 'today';
let currentCategory = '';
let currentFilter = 'all';
let sortByPriority = false;
let query = '';
let toastTimer;
const $ = (selector) => document.querySelector(selector);
const list = $('#task-list');

function save() { localStorage.setItem(STORAGE_KEY, JSON.stringify(tasks)); }
function prettyDate(value) {
  if (!value) return 'No date';
  const date = new Date(`${value}T12:00:00`);
  const d = dateKey(today);
  if (value === d) return 'Today';
  if (value === shiftDate(1)) return 'Tomorrow';
  return new Intl.DateTimeFormat('en', {month:'short',day:'numeric'}).format(date);
}
function showToast(message) {
  const toast = $('#toast'); toast.textContent = message; toast.classList.add('show');
  clearTimeout(toastTimer); toastTimer = setTimeout(() => toast.classList.remove('show'), 1800);
}
function visibleTasks() {
  let result = [...tasks];
  if (currentCategory) result = result.filter((task) => task.category === currentCategory);
  else if (currentView === 'today') result = result.filter((task) => task.date === dateKey(today));
  else if (currentView === 'upcoming') result = result.filter((task) => task.date > dateKey(today));
  else if (currentView === 'completed') result = result.filter((task) => task.done);
  if (currentFilter === 'active') result = result.filter((task) => !task.done);
  if (currentFilter === 'completed') result = result.filter((task) => task.done);
  if (query) result = result.filter((task) => `${task.title} ${task.category}`.toLowerCase().includes(query.toLowerCase()));
  if (sortByPriority) result.sort((a,b) => ({high:0,normal:1,low:2}[a.priority] - {high:0,normal:1,low:2}[b.priority]));
  else result.sort((a,b) => Number(a.done)-Number(b.done));
  return result;
}
function taskRow(task) {
  const row = document.createElement('article'); row.className = `task-row${task.done ? ' done' : ''}`; row.dataset.id = task.id;
  const check = document.createElement('button'); check.className = 'task-check'; check.type = 'button'; check.setAttribute('aria-label', task.done ? 'Mark task active' : 'Complete task'); check.innerHTML = '<svg viewBox="0 0 12 12" aria-hidden="true"><path d="m2 6 2.5 2.5L10 3"/></svg>'; check.addEventListener('click', () => toggleTask(task.id));
  const main = document.createElement('div'); main.className = 'task-main';
  const title = document.createElement('span'); title.className = 'task-title'; title.textContent = task.title;
  const meta = document.createElement('div'); meta.className = 'task-meta';
  const category = document.createElement('span'); category.className = 'category-tag'; category.dataset.category = task.category; category.textContent = task.category;
  const date = document.createElement('span'); date.className = 'task-date'; date.textContent = prettyDate(task.date); if (task.date < dateKey(today) && !task.done) date.classList.add('overdue');
  const priority = document.createElement('span'); priority.className = `priority-mark ${task.priority}`; priority.innerHTML = '<i></i>' + ({high:'High priority',normal:'Priority',low:'Low priority'}[task.priority]);
  meta.append(category,date,priority); main.append(title,meta);
  const actions = document.createElement('div'); actions.className = 'task-actions';
  const priorityButton = document.createElement('button'); priorityButton.className = 'task-action'; priorityButton.type = 'button'; priorityButton.title = 'Change priority'; priorityButton.setAttribute('aria-label','Change priority'); priorityButton.textContent = '⚑'; priorityButton.addEventListener('click', () => cyclePriority(task.id));
  const deleteButton = document.createElement('button'); deleteButton.className = 'task-action delete'; deleteButton.type = 'button'; deleteButton.title = 'Delete task'; deleteButton.setAttribute('aria-label','Delete task'); deleteButton.textContent = '×'; deleteButton.addEventListener('click', () => deleteTask(task.id));
  actions.append(priorityButton,deleteButton); row.append(check,main,actions); return row;
}
function render() {
  const visible = visibleTasks(); list.replaceChildren(...visible.map(taskRow));
  $('#empty-state').hidden = visible.length > 0;
  $('#visible-count').textContent = String(visible.length);
  $('#clear-completed').hidden = !tasks.some((task) => task.done);
  $('#today-count').textContent = tasks.filter((task) => task.date === dateKey(today) && !task.done).length;
  document.querySelectorAll('[data-list-count]').forEach((el) => { el.textContent = tasks.filter((task) => task.category === el.dataset.listCount && !task.done).length; });
  const todayTasks = tasks.filter((task) => task.date === dateKey(today));
  const doneToday = todayTasks.filter((task) => task.done).length;
  const percent = todayTasks.length ? Math.round(doneToday / todayTasks.length * 100) : 0;
  $('#summary-todo').textContent = todayTasks.filter((task) => !task.done).length;
  $('#summary-completed').textContent = doneToday;
  $('#summary-progress').textContent = `${percent}%`;
  $('#focus-progress').style.width = `${percent}%`;
  $('#focus-label').textContent = `${doneToday} of ${todayTasks.length} complete`;
  $('#focus-percent').textContent = `${percent}%`;
  const heading = currentCategory || ({today:'My tasks',upcoming:'Coming up',all:'All tasks',completed:'Completed tasks'}[currentView] || 'My tasks');
  $('#list-heading').textContent = heading;
  $('#view-breadcrumb').textContent = currentCategory || ({today:'Today',upcoming:'Upcoming',all:'All tasks',completed:'Completed'}[currentView] || 'Today');
  $('#page-title').innerHTML = currentView === 'today' && !currentCategory ? `Good ${today.getHours() < 12 ? 'morning' : today.getHours() < 18 ? 'afternoon' : 'evening'}, Alex <span class="wave">✳</span>` : heading;
  $('#page-subtitle').textContent = currentView === 'today' && !currentCategory ? 'Make today count. One thing at a time.' : `${visible.length} ${visible.length === 1 ? 'task' : 'tasks'} in this view.`;
  $('#current-date').textContent = new Intl.DateTimeFormat('en-US',{weekday:'long',month:'long',day:'numeric'}).format(today).toUpperCase();
}
function toggleTask(id) {
  const task = tasks.find((item) => item.id === id); if (!task) return;
  task.done = !task.done; save(); render(); showToast(task.done ? 'Nice work. Task completed!' : 'Task moved back to your list.');
}
function deleteTask(id) { tasks = tasks.filter((task) => task.id !== id); save(); render(); showToast('Task deleted.'); }
function cyclePriority(id) { const task = tasks.find((item) => item.id === id); if (!task) return; task.priority = ({low:'normal',normal:'high',high:'low'})[task.priority]; save(); render(); showToast('Priority updated.'); }
function addTask(event) {
  event.preventDefault(); const input = $('#task-input'); const title = input.value.trim(); if (!title) { input.focus(); return; }
  tasks.unshift({id:`task-${Date.now()}`,title,category:$('#task-category').value,date:dateKey(today),priority:'normal',done:false});
  currentView = 'today'; currentCategory = ''; currentFilter = 'all'; updateNavigation(); input.value = ''; save(); render(); showToast('Task added to your day.'); input.focus();
}
function updateNavigation() {
  document.querySelectorAll('.nav-item[data-view]').forEach((button) => button.classList.toggle('active', !currentCategory && button.dataset.view === currentView));
  document.querySelectorAll('.nav-item[data-category]').forEach((button) => button.classList.toggle('active', button.dataset.category === currentCategory));
  document.querySelectorAll('.filter-chip').forEach((button) => button.classList.toggle('selected', button.dataset.filter === currentFilter));
}
document.querySelectorAll('.nav-item[data-view]').forEach((button) => button.addEventListener('click', () => {currentView=button.dataset.view;currentCategory='';currentFilter='all';updateNavigation();render();}));
document.querySelectorAll('.nav-item[data-category]').forEach((button) => button.addEventListener('click', () => {currentCategory=button.dataset.category;currentView='all';currentFilter='all';updateNavigation();render();}));
document.querySelectorAll('.filter-chip').forEach((button) => button.addEventListener('click', () => {currentFilter=button.dataset.filter;updateNavigation();render();}));
$('#task-form').addEventListener('submit',addTask);
$('#search-input').addEventListener('input',(event)=>{query=event.target.value.trim();render();});
$('#sort-button').addEventListener('click',()=>{sortByPriority=!sortByPriority;render();showToast(sortByPriority?'Sorted by priority.':'Sorted by completion.');});
$('#clear-completed').addEventListener('click',()=>{tasks=tasks.filter((task)=>!task.done);save();render();showToast('Completed tasks cleared.');});
$('#theme-toggle').addEventListener('click',()=>{document.body.classList.toggle('dark');localStorage.setItem(THEME_KEY,document.body.classList.contains('dark')?'dark':'light');});
$('.add-list').addEventListener('click',()=>showToast('Your lists are ready to organize.'));
document.addEventListener('keydown',(event)=>{if((event.metaKey||event.ctrlKey)&&event.key.toLowerCase()==='k'){event.preventDefault();$('#search-input').focus();}});
if(localStorage.getItem(THEME_KEY)==='dark') document.body.classList.add('dark');
updateNavigation(); render();
