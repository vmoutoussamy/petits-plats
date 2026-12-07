const state = {
  today: new Date(), month: new Date(new Date().getFullYear(), new Date().getMonth(), 1),
  selected: new Set(), plans: {}, dishes: [], suggested: [], recurrent: [], assignments: {},
  page: 1, filter: '', season: '', period: 'week', searchTimer: null
};
const $ = (selector, root = document) => root.querySelector(selector);
const $$ = (selector, root = document) => [...root.querySelectorAll(selector)];
const dateKey = date => `${date.getFullYear()}-${String(date.getMonth()+1).padStart(2,'0')}-${String(date.getDate()).padStart(2,'0')}`;
const monthKey = date => `${date.getFullYear()}-${String(date.getMonth()+1).padStart(2,'0')}`;
const esc = value => String(value ?? '').replace(/[&<>"']/g, char => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[char]));
async function api(url, options = {}) {
  const response = await fetch(url, {headers:{'Content-Type':'application/json'}, ...options});
  if (!response.ok) throw new Error((await response.text()) || `Request failed (${response.status})`);
  return response.status === 204 ? null : response.json();
}
function toast(message) {
  const box = $('#toast'); box.textContent = message; box.classList.add('show');
  setTimeout(() => box.classList.remove('show'), 2500);
}
function showView(name) {
  $$('.view').forEach(section => section.hidden = section.id !== `${name}-view`);
  $$('.nav-button').forEach(button => button.classList.toggle('active', button.dataset.view === name));
  if (name === 'planning') { loadCalendar(); loadMonthStats(); }
  if (name === 'library') loadDishes();
  if (name === 'statistics') loadStats();
}
$$('.nav-button').forEach(button => button.addEventListener('click', () => showView(button.dataset.view)));

async function loadCalendar() {
  $('#month-title').textContent = state.month.toLocaleDateString(undefined, {month:'long',year:'numeric'});
  try {
    const data = await api(`/api/calendar?month=${monthKey(state.month)}`);
    state.plans = {};
    for (const meal of data.meals) (state.plans[meal.date] ||= {})[meal.meal] = meal.dish;
    renderCalendar();
  } catch (error) { toast(error.message); }
}
function renderCalendar() {
  const container = $('#calendar-days'); container.innerHTML = '';
  const first = new Date(state.month.getFullYear(), state.month.getMonth(), 1);
  const start = new Date(first); start.setDate(1 - ((first.getDay()+6)%7));
  const today = new Date(state.today.getFullYear(),state.today.getMonth(),state.today.getDate());
  const endSelectable = new Date(today); endSelectable.setDate(today.getDate()+13);
  for (let index=0; index<42; index++) {
    const date = new Date(start); date.setDate(start.getDate()+index);
    const key = dateKey(date), sameMonth = date.getMonth() === state.month.getMonth();
    const button = document.createElement('button');
    const isPast = date < today, selectable = date >= today && date <= endSelectable;
    button.className = `calendar-day${sameMonth?'':' outside'}${isPast?' past':''}${date.toDateString()===today.toDateString()?' today':''}${state.selected.has(key)?' selected':''}`;
    button.disabled = !selectable;
    const planned = state.plans[key] || {};
    button.innerHTML = `<span class="day-number">${date.getDate()}</span><span class="meal-dots">${['Lunch','Dinner'].filter(meal=>planned[meal]).map(meal=>`<span title="${esc(meal)}: ${esc(planned[meal].name)}">${meal==='Lunch'?'☀':'☾'} ${esc(planned[meal].name)}</span>`).join('')}</span>`;
    if (selectable) button.addEventListener('click', () => {
      state.selected.has(key) ? state.selected.delete(key) : state.selected.add(key);
      renderCalendar(); renderSelected();
    });
    container.append(button);
  }
  renderSelected();
}
function renderSelected() {
  const dates = [...state.selected].sort();
  $('#selection-title').textContent = dates.length ? `${dates.length} day${dates.length===1?'':'s'} in the mix` : 'Start with a day';
  $('#selection-copy').textContent = dates.length ? 'Your chosen dates are ready for a little inspiration.' : 'Select a date on the calendar to begin planning.';
  $('#generate-button').hidden = !dates.length;
  $('#selected-days').innerHTML = dates.map(date => `<div class="selected-day-row"><span>${new Date(`${date}T12:00:00`).toLocaleDateString(undefined,{weekday:'short',month:'short',day:'numeric'})}</span><button aria-label="Remove ${date}" data-remove="${date}">×</button></div>`).join('');
  $$('[data-remove]').forEach(button=>button.addEventListener('click',()=>{state.selected.delete(button.dataset.remove);renderCalendar()}));
}
$('#prev-month').addEventListener('click',()=>{state.month.setMonth(state.month.getMonth()-1);loadCalendar()});
$('#next-month').addEventListener('click',()=>{state.month.setMonth(state.month.getMonth()+1);loadCalendar()});
$('#today-button').addEventListener('click',()=>{state.month=new Date(state.today.getFullYear(),state.today.getMonth(),1);loadCalendar()});
$('#generate-button').addEventListener('click', async () => {
  try {
    const data = await api('/api/suggestions',{method:'POST',body:JSON.stringify({dates:[...state.selected].sort()})});
    state.suggested=data.suggested||[]; state.recurrent=data.recurrent||[]; state.assignments={};
    $('#plan-builder').hidden=false; renderSlots(); renderDishChips('#suggested-list',state.suggested); renderDishChips('#recurrent-list',state.recurrent);
    $('#plan-builder').scrollIntoView({behavior:'smooth',block:'start'});
  } catch(error) { toast(error.message); }
});
function renderDishChips(selector,dishes) {
  const container=$(selector);
  container.innerHTML=dishes.length?dishes.map(d=>`<button class="dish-chip" draggable="true" data-dish-id="${d.id}" data-name="${esc(d.name)}">${esc(d.name)}<small>${esc(d.origin)} · 🥦 ${d.healthyScore} · € ${d.priceScore}</small></button>`).join(''):'<p class="muted">No dishes available for this section.</p>';
  $$('.dish-chip',container).forEach(chip=>{
    chip.addEventListener('dragstart',event=>event.dataTransfer.setData('text/plain',chip.dataset.dishId));
    chip.addEventListener('click',()=>assignByPrompt(Number(chip.dataset.dishId),chip.dataset.name));
  });
}
function assignByPrompt(id,name) {
  const available=$$('.meal-slot').filter(slot=>!state.assignments[slot.dataset.slot]);
  if(!available.length){toast('All meal slots are filled.');return}
  const labels=available.map(slot=>`${new Date(`${slot.dataset.date}T12:00:00`).toLocaleDateString(undefined,{weekday:'short',month:'short',day:'numeric'})} ${slot.dataset.meal}`);
  const index=available.length===1?0:Number(prompt(`Add ${name} to which slot?\n${labels.map((label,i)=>`${i+1}. ${label}`).join('\n')}`))-1;
  if(Number.isInteger(index)&&available[index]){state.assignments[available[index].dataset.slot]=id;renderSlots()}
}
function renderSlots() {
  const container=$('#meal-slots');container.innerHTML='';
  [...state.selected].sort().forEach(date=>['Lunch','Dinner'].forEach(meal=>{
    const key=`${date}|${meal}`,dishId=state.assignments[key],dish=[...state.suggested,...state.recurrent].find(d=>d.id===dishId);
    const slot=document.createElement('div');slot.className=`meal-slot${dish?' filled':''}`;slot.dataset.slot=key;slot.dataset.date=date;slot.dataset.meal=meal;
    slot.innerHTML=`<div class="slot-heading">${meal==='Lunch'?'☀':'☾'} ${meal}<span class="slot-date">${new Date(`${date}T12:00:00`).toLocaleDateString(undefined,{weekday:'short',month:'short',day:'numeric'})}</span></div><div class="slot-content${dish?' filled':''}">${dish?`${esc(dish.name)} <button class="text-button delete" data-clear="${esc(key)}">Remove</button>`:'Drop a dish here'}</div>`;
    slot.addEventListener('dragover',event=>{event.preventDefault();slot.classList.add('drag-over')});
    slot.addEventListener('dragleave',()=>slot.classList.remove('drag-over'));
    slot.addEventListener('drop',event=>{event.preventDefault();slot.classList.remove('drag-over');const id=Number(event.dataTransfer.getData('text/plain'));if([...state.suggested,...state.recurrent].some(d=>d.id===id)){state.assignments[key]=id;renderSlots()}});
    container.append(slot);
  }));
  $$('[data-clear]').forEach(button=>button.addEventListener('click',()=>{delete state.assignments[button.dataset.clear];renderSlots()}));
  $('#save-plan').disabled=$$('.meal-slot').some(slot=>!state.assignments[slot.dataset.slot]);
}
$('#save-plan').addEventListener('click',async()=>{
  const meals=$$('.meal-slot').map(slot=>({date:slot.dataset.date,meal:slot.dataset.meal,dishId:state.assignments[slot.dataset.slot]}));
  try{await api('/api/plan',{method:'POST',body:JSON.stringify(meals)});toast('Your plan is saved. Enjoy!');state.selected.clear();$('#plan-builder').hidden=true;await loadCalendar();loadMonthStats()}catch(error){toast(error.message)}
});
async function loadMonthStats(){
  try{const data=await api('/api/stats?period=month');$('#month-score').innerHTML=`🥦 ${data.healthyScore}&nbsp; · &nbsp;€ ${data.priceScore} <small>last month</small>`}catch(error){toast(error.message)}
}

function filterParams() {
  const params=new URLSearchParams({page:String(state.page)});
  if($('#dish-search').value.trim())params.set('q',$('#dish-search').value.trim());
  if(state.filter==='Homecooked'||state.filter==='Processed'||state.filter==='Takeout')params.set('origin',state.filter);
  if(state.filter==='favorite')params.set('favorite','true');
  if(state.filter==='vegetarian')params.set('vegetarian','true');
  if(state.season)params.set('season',state.season);
  return params;
}
async function loadDishes() {
  try{
    const data=await api(`/api/dishes?${filterParams()}`);state.dishes=data.dishes;
    $('#dish-list').innerHTML=state.dishes.length?state.dishes.map(d=>`<article class="dish-card"><div class="dish-card-top"><div><h3>${esc(d.name)}</h3><p>${esc(d.description)}</p></div>${d.favorite?'<span class="dish-label">♥ Favorite</span>':''}</div><div class="dish-meta"><span>${d.origin==='Homecooked'?'🥘':d.origin==='Processed'?'🥫':'🍕'} ${esc(d.origin)}</span><span>🥦 ${d.healthyScore}</span><span>€ ${d.priceScore}</span><span>⏳ ${d.timeScore}</span></div><div class="dish-meta" style="margin-top:8px"><span>${d.vegetarian?'🌿 Vegetarian':' '}</span><span>${esc(d.seasonality)}</span><span>${d.historyCount} planned</span></div><div class="dish-actions"><button class="text-button" data-edit="${d.id}">Edit dish</button><button class="text-button delete" data-delete="${d.id}">Delete</button></div></article>`).join(''):'<p class="muted">No dishes found. Try another search, or add a new dish.</p>';
    $('#page-label').textContent=`Page ${data.page} · ${data.total} dishes`;$('#previous-page').disabled=state.page===1;$('#next-page').disabled=state.page*data.pageSize>=data.total;
    $$('[data-edit]').forEach(button=>button.addEventListener('click',()=>openDishDialog(state.dishes.find(d=>d.id===Number(button.dataset.edit)))));
    $$('[data-delete]').forEach(button=>button.addEventListener('click',async()=>{if(!confirm('Delete this dish?'))return;try{await api(`/api/dishes/${button.dataset.delete}`,{method:'DELETE'});toast('Dish deleted.');loadDishes()}catch(error){toast(error.message)}}));
  }catch(error){toast(error.message)}
}
$('#dish-search').addEventListener('input',()=>{clearTimeout(state.searchTimer);state.searchTimer=setTimeout(()=>{state.page=1;loadDishes()},180)});
$('#filters').addEventListener('click',event=>{const button=event.target.closest('[data-filter]');if(!button)return;state.filter=button.dataset.filter;state.page=1;$$('[data-filter]').forEach(item=>item.classList.toggle('active',item===button));loadDishes()});
$('#season-filter').addEventListener('change',event=>{state.season=event.target.value;state.page=1;loadDishes()});
$('#previous-page').addEventListener('click',()=>{if(state.page>1){state.page--;loadDishes()}});
$('#next-page').addEventListener('click',()=>{state.page++;loadDishes()});
$('#add-dish-button').addEventListener('click',()=>openDishDialog());
function openDishDialog(dish) {
  const form=$('#dish-form');form.reset();$('#form-error').textContent='';
  $('#dialog-title').textContent=dish?'Edit a dish':'Add a dish';
  for(const field of form.elements){if(!field.name)continue;const value=dish?.[field.name];if(field.type==='checkbox')field.checked=Boolean(value);else if(value!==undefined)field.value=value}
  $('#dish-dialog').showModal();
}
$('#close-dialog').addEventListener('click',()=>$('#dish-dialog').close());
$('#dish-form').addEventListener('submit',async event=>{
  event.preventDefault();const form=event.currentTarget,data=new FormData(form),dish={};
  for(const [key,value]of data.entries())dish[key]=value;
  for(const field of ['healthyScore','priceScore','timeScore'])dish[field]=Number(dish[field]);
  for(const field of ['vegetarian','leftovers','favorite','weekend'])dish[field]=form.elements[field].checked;
  const id=dish.id;delete dish.id;
  if(id)dish.addedAt=state.dishes.find(item=>item.id===Number(id)).addedAt;
  try{await api(id?`/api/dishes/${id}`:'/api/dishes',{method:id?'PUT':'POST',body:JSON.stringify(dish)});$('#dish-dialog').close();toast(id?'Dish updated.':'Dish added.');loadDishes()}
  catch(error){$('#form-error').textContent=error.message}
});
async function loadStats(){
  try{
    const data=await api(`/api/stats?period=${state.period}`);$('#health-total').textContent=data.healthyScore;$('#price-total').textContent=data.priceScore;$('#meal-total').textContent=data.meals;$('#stats-range').textContent=`from ${data.from}`;
    $('#stats-days').innerHTML=data.days.length?data.days.map(day=>`<div class="history-row"><span>${new Date(`${day.date}T12:00:00`).toLocaleDateString(undefined,{weekday:'short',month:'short',day:'numeric'})}</span><span>🥦 ${day.healthyScore} &nbsp; · &nbsp; € ${day.priceScore}</span><span>${day.meals} meal${day.meals===1?'':'s'}</span></div>`).join(''):'<p class="muted">No meals recorded for this period yet.</p>';
  }catch(error){toast(error.message)}
}
$$('[data-period]').forEach(button=>button.addEventListener('click',()=>{state.period=button.dataset.period;$$('[data-period]').forEach(item=>item.classList.toggle('active',item===button));loadStats()}));

loadCalendar();loadMonthStats();
