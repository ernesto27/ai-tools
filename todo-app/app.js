(() => {
  const today = new Date();
  const dateKey = (date) => `${date.getFullYear()}-${String(date.getMonth()+1).padStart(2,'0')}-${String(date.getDate()).padStart(2,'0')}`;
  const prettyDate = (date) => date.toLocaleDateString('en-US',{month:'short',day:'numeric'});
  const dateLabel = document.querySelector('#date-label');
  dateLabel.textContent = today.toLocaleDateString('en-US',{weekday:'long',month:'long',day:'numeric'}).toUpperCase();
  const starterTasks = [
    {id:'a1',title:'Review the Q3 campaign brief',list:'Work',priority:'high',due:dateKey(today),done:false},
    {id:'a2',title:'Send the updated numbers to Olivia',list:'Work',priority:'medium',due:dateKey(today),done:false},
    {id:'a3',title:'Pick up a few things for dinner',list:'Personal',priority:'low',due:dateKey(today),done:false},
    {id:'a4',title:'Block out focus time for the new project',list:'Work',priority:'medium',due:dateKey(today),done:false},
    {id:'a5',title:'Book a table for Saturday',list:'Personal',priority:'low',due:dateKey(new Date(today.getFullYear(),today.getMonth(),today.getDate()+2)),done:false},
    {id:'a6',title:'Tidy up the project notes',list:'Work',priority:'low',due:dateKey(today),done:true}
  ];
  const defaultLists=[{name:'Work',color:'gold'},{name:'Personal',color:'blue'},{name:'Ideas',color:'rose'}];
  let tasks=JSON.parse(localStorage.getItem('daymark-tasks')||'null')||starterTasks;
  let lists=JSON.parse(localStorage.getItem('daymark-lists')||'null')||defaultLists;
  let currentView='today',selectedList='',searchText='',sortPriority=false,selectedColor='green';
  const $=(s)=>document.querySelector(s);
  const taskList=$('#task-list'),completedList=$('#completed-list');
  const persist=()=>{localStorage.setItem('daymark-tasks',JSON.stringify(tasks));localStorage.setItem('daymark-lists',JSON.stringify(lists));};
  const escapeHtml=(value)=>String(value).replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
  function visibleTasks(){let result=tasks.filter(t=>{if(currentView==='today'&&t.due!==dateKey(today))return false;if(currentView==='upcoming'&&(t.due<=dateKey(today)||t.done))return false;if(selectedList&&t.list!==selectedList)return false;if(searchText&&!t.title.toLowerCase().includes(searchText.toLowerCase()))return false;return true;});if(sortPriority){const order={high:0,medium:1,low:2};result.sort((a,b)=>order[a.priority]-order[b.priority]);}return result;}
  function taskMarkup(task, completed=false){const list=lists.find(l=>l.name===task.list);return `<article class="task-row ${completed?'done':''}" data-id="${escapeHtml(task.id)}"><button class="check-button" aria-label="${completed?'Mark incomplete':'Complete task'}" title="${completed?'Mark incomplete':'Complete task'}"><svg viewBox="0 0 16 16"><path d="m3 8 3.2 3.2L13 4.5"/></svg></button><div class="task-copy"><span class="task-name">${escapeHtml(task.title)}</span><div class="task-detail"><span>${task.due===dateKey(today)?'Today':prettyDate(new Date(`${task.due}T12:00:00`))}</span><span class="task-list-name">${escapeHtml(task.list||'Inbox')}</span></div></div><div class="task-meta"><span class="priority ${task.priority}">${task.priority}</span><div class="row-actions"><button class="row-action delete-task" aria-label="Delete task" title="Delete task">×</button></div></div></article>`;}
  function renderLists(){const nav=$('#list-nav');nav.innerHTML=lists.map(l=>`<button class="list-link ${selectedList===l.name?'active':''}" data-list="${escapeHtml(l.name)}"><span class="list-color ${l.color}"></span><span>${escapeHtml(l.name)}</span></button>`).join('');nav.querySelectorAll('[data-list]').forEach(b=>b.addEventListener('click',()=>{selectedList=b.dataset.list;currentView='list';updateNav();render();}));}
  function render(){renderLists();const items=visibleTasks(),active=items.filter(t=>!t.done),completed=items.filter(t=>t.done);taskList.innerHTML=active.map(t=>taskMarkup(t)).join('');completedList.innerHTML=completed.map(t=>taskMarkup(t,true)).join('');$('#task-total').textContent=active.length;$('#completed-count').textContent=completed.length;$('#today-count').textContent=tasks.filter(t=>!t.done&&t.due===dateKey(today)).length;$('#empty-state').hidden=active.length!==0;$('#completed-section').hidden=completed.length===0;$('#task-section-title').textContent=currentView==='upcoming'?'Coming up':currentView==='all'?'All tasks':selectedList||'Your tasks';const done=tasks.filter(t=>t.done&&t.due===dateKey(today)).length,total=tasks.filter(t=>t.due===dateKey(today)).length,pct=total?Math.round(done/total*100):0;$('#progress-percent').textContent=`${pct}%`;$('#progress-ring').style.setProperty('--progress',`${pct*3.6}deg`);$('#progress-summary').textContent=`${done} of ${total} done`;taskList.querySelectorAll('.task-row').forEach(row=>{row.querySelector('.check-button').addEventListener('click',()=>toggleTask(row.dataset.id));row.querySelector('.delete-task').addEventListener('click',()=>deleteTask(row.dataset.id));});completedList.querySelectorAll('.task-row').forEach(row=>{row.querySelector('.check-button').addEventListener('click',()=>toggleTask(row.dataset.id));});}
  function updateNav(){document.querySelectorAll('.nav-item').forEach(b=>b.classList.toggle('active',b.dataset.view===currentView&&!selectedList));$('#current-view-label').textContent=selectedList||({today:'Today',upcoming:'Upcoming',all:'All tasks'}[currentView]||'Today');$('#page-title').innerHTML=`${escapeHtml(selectedList||({today:'Today',upcoming:'Upcoming',all:'All tasks'}[currentView]||'Today'))}<span class="title-spark">✳</span>`;$('#page-subtitle').textContent=selectedList?'Everything in one place, just for you.':currentView==='today'?'A clear mind starts with a clear plan.':currentView==='upcoming'?'A little look at what’s around the corner.':'Everything on your plate, all in one place.';}
  function toggleTask(id){const task=tasks.find(t=>t.id===id);if(task)task.done=!task.done;persist();render();}
  function deleteTask(id){tasks=tasks.filter(t=>t.id!==id);persist();render();}
  document.querySelectorAll('.nav-item').forEach(b=>b.addEventListener('click',()=>{currentView=b.dataset.view;selectedList='';updateNav();render();}));
  $('#add-task-form').addEventListener('submit',e=>{e.preventDefault();const input=$('#task-input'),title=input.value.trim();if(!title){input.focus();return;}tasks.unshift({id:crypto.randomUUID(),title,list:selectedList||'Work',priority:'medium',due:dateKey(today),done:false});persist();input.value='';currentView=selectedList?'list':'today';updateNav();render();input.focus();});
  $('#sort-button').addEventListener('click',()=>{sortPriority=!sortPriority;$('#sort-button span').textContent=sortPriority?'Priority ↓':'Priority';render();});
  $('#completed-toggle').addEventListener('click',()=>$('#completed-section').classList.toggle('collapsed'));
  $('#search-toggle').addEventListener('click',()=>{$('#search-row').hidden=false;$('#search-input').focus();});
  $('#close-search').addEventListener('click',()=>{$('#search-row').hidden=true;$('#search-input').value='';searchText='';render();});
  $('#search-input').addEventListener('input',e=>{searchText=e.target.value;render();});
  $('#theme-toggle').addEventListener('click',()=>{document.documentElement.classList.toggle('dark');localStorage.setItem('daymark-dark',document.documentElement.classList.contains('dark')?'1':'0');});
  if(localStorage.getItem('daymark-dark')==='1')document.documentElement.classList.add('dark');
  const dialog=$('#list-dialog'),colorNames=['green','gold','blue','rose','violet'];
  $('#color-options').innerHTML=colorNames.map(c=>`<button type="button" aria-label="${c}" class="color-swatch ${c} ${c===selectedColor?'selected':''}" style="background:${({green:'#829c7c',gold:'#d9ad5d',blue:'#8298c0',rose:'#c8877d',violet:'#a18cb7'})[c]}"></button>`).join('');
  $('#color-options').querySelectorAll('button').forEach(b=>b.addEventListener('click',()=>{selectedColor=b.getAttribute('aria-label');$('#color-options').querySelectorAll('button').forEach(x=>x.classList.toggle('selected',x===b));}));
  $('#new-list').addEventListener('click',()=>dialog.showModal());
  $('#list-form .dialog-close').addEventListener('click',()=>dialog.close());
  $('#list-form').addEventListener('submit',e=>{if(e.submitter?.value==='cancel')return;e.preventDefault();const name=$('#list-name').value.trim();if(!name)return;if(!lists.some(l=>l.name.toLowerCase()===name.toLowerCase()))lists.push({name,color:selectedColor});persist();$('#list-name').value='';dialog.close();selectedList=name;currentView='list';updateNav();render();});
  render();updateNav();
})();
