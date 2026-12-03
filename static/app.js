const $ = (s) => document.querySelector(s);
const $$ = (s) => [...document.querySelectorAll(s)];
let dishes = [];
let plans = [];
let goals = { healthy:3, price:3, time:3, homecooked:60, processed:25, takeout:15 };
let currentOffset = 0;
let selectedDates = [];
let selectedMeals = [];

const icons={homecooked:'🥘',processed:'🥫',takeout:'🍜'};
const emoji={time:'⏳',price:'€',healthy:'🥦'};
const pad=n=>String(n).padStart(2,'0');
const iso=d=>`${d.getFullYear()}-${pad(d.getMonth()+1)}-${pad(d.getDate())}`;
const today=()=>new Date();

async function api(path,opt={}) {
  const res=await fetch(path,{...opt,headers:{'Content-Type':'application/json',...(opt.headers||{})}});
  if(!res.ok) throw new Error(await res.text());
  return res.status===204?null:res.json();
}
async function init(){
  [dishes,goals,plans]=await Promise.all([api('/api/dishes'),api('/api/goals'),api('/api/plans')]);
  $('#todayLabel').textContent=today().toLocaleDateString('en-US',{weekday:'long',month:'long',day:'numeric'});
  setupNavigation();
  setupModal();
  setupPlanning();
  renderDishes();
  renderStats();
}
function setupNavigation(){
  $$('.nav-item').forEach(btn=>btn.addEventListener('click',()=>{
    $$('.nav-item').forEach(b=>b.classList.remove('active'));btn.classList.add('active');
    $$('.screen').forEach(s=>s.classList.remove('active'));$('#'+btn.dataset.screen).classList.add('active');
    $('#pageTitle').textContent={planning:'Plan your week',statistics:'Your statistics',dishes:'Dish library'}[btn.dataset.screen];
  }));
}
function setupPlanning(){
  renderDates();
  $('#prevWeek').addEventListener('click',()=>{currentOffset-=7;renderDates();});
  $('#generateBtn').addEventListener('click',generatePlan);
  $('#shuffleBtn').addEventListener('click',generateSuggestions);
  $('#saveBtn').addEventListener('click',savePlan);
  generatePlan();
}
function renderDates(){
  const base=today();base.setDate(base.getDate()+currentOffset);
  const strip=$('#dateStrip');strip.innerHTML='';
  selectedDates=[];
  for(let i=0;i<7;i++){
    const d=new Date(base);d.setDate(base.getDate()+i);const date=iso(d);selectedDates.push(date);
    const el=document.createElement('button');el.className='date-card'+(i===0?' selected':'');el.innerHTML=`<span>${d.toLocaleDateString('en-US',{weekday:'short'}).slice(0,2)}</span><strong>${d.getDate()}</strong>`;el.onclick=()=>el.classList.toggle('selected');strip.appendChild(el);
  }
  if(selectedMeals.length===0)renderEmptyMeals();
}
function renderEmptyMeals(){
  const grid=$('#mealGrid');grid.innerHTML='';
  for(let i=0;i<4;i++)grid.innerHTML+=`<div class="meal-card empty"><span>＋ Choose a dish</span></div>`;
  $('#mealCount').textContent='7 meals';
}
function generatePlan(){
  generateSuggestions();
  const grid=$('#mealGrid');grid.innerHTML='';
  selectedMeals=[];
  selectedDates.forEach((date,idx)=>{
    if(idx>=7)return;
  });
  for(let i=0;i<4;i++){
    const d=dishes[(i+Math.floor(Math.random()*dishes.length))%dishes.length];
    if(!d)continue;
    const date=selectedDates[i%selectedDates.length];
    const meal=i%2?'Dinner':'Lunch';
    selectedMeals.push({date,meal,dishID:d.id,dishName:d.name,dish:d});
  }
  renderMealCards();
  renderPlanScores();
}
function renderMealCards(){
  const grid=$('#mealGrid');grid.innerHTML='';
  selectedMeals.forEach((m,i)=>{
    const date=new Date(m.date+'T12:00:00');
    const card=document.createElement('div');card.className='meal-card';
    card.innerHTML=`<div class="meal-icon">${icons[m.dish.origin]||'🍽️'}</div><div class="meal-info"><small>${date.toLocaleDateString('en-US',{weekday:'short'})} · ${m.meal}</small><h3>${m.dishName}</h3><div class="meal-tags"><span>⏳ ${m.dish.time}</span><span>€ ${m.dish.price}</span><span>🥦 ${m.dish.healthy}</span></div></div><button title="Remove">×</button>`;
    card.querySelector('button').onclick=()=>{selectedMeals.splice(i,1);renderMealCards();renderPlanScores();};
    grid.appendChild(card);
  });
  for(let i=selectedMeals.length;i<4;i++)grid.innerHTML+=`<div class="meal-card empty"><span>＋ Choose a dish</span></div>`;
  $('#mealCount').textContent=`${Math.max(selectedMeals.length,7)} meals`;
}
function generateSuggestions(){
  const favorites=dishes.filter(d=>d.star);
  const recurrent=dishes.filter(d=>d.recurrent);
  let pool=[...favorites,...recurrent,...dishes].filter((d,i,a)=>a.findIndex(x=>x.id===d.id)===i);
  pool.sort((a,b)=>0.5-Math.random());
  pool=pool.slice(0,4);
  $('#suggestionList').innerHTML=pool.map(d=>`<div class="suggestion-row"><div class="thumb">${icons[d.origin]||'🍽️'}</div><div><b>${d.name}</b><small>⏳ ${d.time} · € ${d.price} · 🥦 ${d.healthy}</small></div><button data-id="${d.id}" title="Add dish">＋</button></div>`).join('');
  $$('#suggestionList button').forEach(btn=>btn.onclick=()=>{
    const d=dishes.find(x=>x.id===Number(btn.dataset.id));if(!d)return;
    const date=selectedDates[0],meal='Lunch';
    selectedMeals.push({date,meal,dishID:d.id,dishName:d.name,dish:d});
    renderMealCards();renderPlanScores();
  });
}
function scoreBar(values,key){return ' '.repeat(0)+emoji[key].repeat(values[key]||3);}
function renderPlanScores(){
  const avg=type=>selectedMeals.length?Math.round(selectedMeals.reduce((n,m)=>n+m.dish[type],0)/selectedMeals.length):3;
  const scores={time:avg('time'),price:avg('price'),healthy:avg('healthy')};
  $('#planScores').innerHTML=`<div class="score-card"><span>⏳</span><strong>${scoreBar(scores,'time')}</strong><small>Time</small></div><div class="score-card"><span>€</span><strong>${scoreBar(scores,'price')}</strong><small>Budget</small></div><div class="score-card"><span>🥦</span><strong>${scoreBar(scores,'healthy')}</strong><small>Health</small></div>`;
  const diff=Math.abs(scores.time-goals.time)+Math.abs(scores.price-goals.price)+Math.abs(scores.healthy-goals.healthy);
  const pct=Math.max(20,100-diff*14);$('#balanceBar').style.width=pct+'%';$('#balanceText').textContent=pct>75?'Excellent':pct>55?'Good':'Improve';
}
async function savePlan(){
  if(!selectedMeals.length)return showToast('Generate a plan first');
  await api('/api/plans',{method:'POST',body:JSON.stringify({meals:selectedMeals})});
  showToast('Meal plan saved');
}
function showToast(text){const t=$('#toast');t.textContent=text;t.classList.add('show');setTimeout(()=>t.classList.remove('show'),2200);}
function setupModal(){
  $('#addDishBtn').onclick=()=>openDish();
  $('#closeModal').onclick=()=>$('#dishModal').classList.remove('open');
  $('#dishModal').onclick=e=>{if(e.target===e.currentTarget)e.currentTarget.classList.remove('open')};
  $$('.stepper button').forEach(b=>b.onclick=()=>{
    const field=b.closest('.stepper').dataset.field,el=$('#'+field+'Value');
    el.textContent=Math.min(5,Math.max(1,Number(el.textContent)+Number(b.dataset.step)));
  });
  $('#dishForm').onsubmit=async e=>{
    e.preventEvent; // guarded below
  };
  $('#dishForm').onsubmit=saveDish;
  $('#dishSearch').oninput=renderDishes;
}
function openDish(d){
  $('#dishForm').reset();$('#dishId').value=d?.id||'';$('#modalTitle').textContent=d?'Edit dish':'Add a dish';
  $('#dishName').value=d?.name||'';$('#dishDescription').value=d?.description||'';
  $('#dishOrigin').value=d?.origin||'homecooked';$('#dishSeason').value=d?.season||'all';
  $('#timeValue').textContent=d?.time||3;$('#priceValue').textContent=d?.price||3;$('#healthyValue').textContent=d?.healthy||3;
  $('#dishVeg').checked=!!d?.vegetarian;$('#dishStar').checked=!!d?.star;$('#dishLeftovers').checked=!!d?.leftovers;$('#dishWeekend').checked=!!d?.weekend;
  $('#dishModal').classList.add('open');
}
async function saveDish(e){
  e.preventDefault();
  const d={id:Number($('#dishId').value)||0,name:$('#dishName').value.trim(),description:$('#dishDescription').value.trim(),origin:$('#dishOrigin').value,season:$('#dishSeason').value,time:Number($('#timeValue').textContent),price:Number($('#priceValue').textContent),healthy:Number($('#healthyValue').textContent),vegetarian:$('#dishVeg').checked,star:$('#dishStar').checked,leftovers:$('#dishLeftovers').checked,weekend:$('#dishWeekend').checked,dateAdded:new Date().toISOString().slice(0,10),occurence:[],recurrent:''};
  if(!d.name)return;
  const saved=await api('/api/dishes',{method:d.id?'PUT':'POST',body:JSON.stringify(d)});
  if(d.id)dishes=dishes.map(x=>x.id===d.id?saved:x);else dishes.push(saved);
  $('#dishModal').classList.remove('open');renderDishes();showToast(d.id?'Dish updated':'Dish added');
}
function renderDishes(){
  const search=$('#dishSearch');
  const q=(search?.value||'').toLowerCase().trim();
  const filtered=dishes.filter(d=>d.name.toLowerCase().includes(q));
  $('#dishRows').innerHTML=filtered.map(d=>{
    const time=Math.min(5,Math.max(1,d.time||3));
    const price=Math.min(5,Math.max(1,d.price||3));
    const healthy=Math.min(5,Math.max(1,d.healthy||3));
    return `
    <div class="dish-row">
      <div class="dish-name"><div class="thumb">${icons[d.origin]||'🍽️'}</div><div><b>${d.name}</b><small>${d.recurrent?d.recurrent:'Everyday'}</small></div></div>
      <span class="origin-pill">${d.origin}</span>
      <div class="score-emojis" title="Time, budget, health">⏳${'●'.repeat(time)}${'○'.repeat(5-time)} €${'●'.repeat(price)}${'○'.repeat(5-price)} 🥦${'●'.repeat(healthy)}${'○'.repeat(5-healthy)}</div>
      <div class="tag-list">${d.vegetarian?' <span>Vegetarian</span>':''}${d.star?' <span>★ Favorite</span>':''}${d.leftovers?' <span>Leftovers</span>':''}</div>
      <button class="row-menu" data-id="${d.id}" title="Edit dish">•••</button>
    </div>`;
  }).join('');
  $$('.row-menu').forEach(b=>b.onclick=()=>openDish(dishes.find(d=>d.id===Number(b.dataset.id))));
}
function renderStats(){
  const labels=[['healthy','Healthiness','🥦'],['price','Budget','€'],['time','Time','⏳']];
  $('#goalControls').innerHTML=labels.map(([key,label,icon])=>`<div class="goal-row"><label>${icon} ${label}</label><input type="range" min="1" max="5" value="${goals[key]}" data-goal="${key}"><output>${'🥦'.repeat(goals[key])}</output></div>`).join('');
  $$('#goalControls input').forEach(input=>{
    input.oninput=()=>{
      const key=input.dataset.goal;goals[key]=Number(input.value);
      input.nextElementSibling.textContent= key==='healthy'?'🥦'.repeat(goals[key]):goals[key];
    };
    input.onchange=async()=>{await api('/api/goals',{method:'PUT',body:JSON.stringify(goals)});renderPlanScores();};
  });
  $('#originChart').innerHTML=`<div class="origin-bar" style="height:${goals.homecooked}%">${goals.homecooked}%<br>Home</div><div class="origin-bar processed" style="height:${goals.processed}%">${goals.processed}%<br>Processed</div><div class="origin-bar takeout" style="height:${goals.takeout}%">${goals.takeout}%<br>Takeout</div>`;
  const bars=[44,64,52,78,58,88,70,96,82,64,92,76];
  $('#historyBars').innerHTML=bars.map(h=>`<i style="height:${h}%"></i>`).join('');
}
init();
