let apps=[],index=0,reorder=false,startApps=[],timer=null,focusZone="tiles",headerIndex=0;
const app=document.getElementById("app");
async function load(){const r=await fetch("/api/launcher");apps=await r.json();render()}
function render(){
 if(!apps.length){const lang=currentLang();app.innerHTML=`<div class="empty"><h2>${i18n[lang].empty}</h2><div><a class="button" href="/admin/#presets">${i18n[lang].presetAdd}</a> <a class="button" href="/admin/">${i18n[lang].admin}</a></div></div>`;return}
 index=Math.max(0,Math.min(index,apps.length-1));
 app.innerHTML=`<div class="carousel">${apps.map((a,i)=>`<article class="tile ${i===index?"focused":""} ${reorder?"reorder":""}" data-index="${i}" tabindex="${i===index?0:-1}"><img src="/api/icons/default.svg" alt=""><strong>${escapeHTML(a.name)}</strong></article>`).join("")}</div>`;
 app.querySelectorAll(".tile").forEach(el=>{el.onmouseenter=()=>focusTile(+el.dataset.index);el.onclick=()=>openApp(+el.dataset.index);el.oncontextmenu=e=>e.preventDefault()});
}
function headerControls(){return [...document.querySelectorAll(".topbar a[href],.topbar button:not(:disabled)")]}
function focusHeader(i=0){
 const controls=headerControls();
 if(!controls.length)return false;
 focusZone="header";
 headerIndex=(i+controls.length)%controls.length;
 controls[headerIndex].focus();
 return true;
}
function focusTiles(){
 focusZone="tiles";
 if(document.activeElement instanceof HTMLElement)document.activeElement.blur();
 const tile=app.querySelector(`.tile[data-index="${index}"]`);
 tile?.focus();
}
function focusTile(i,moveDOMFocus=false){
 index=i;
 let focused;
 app.querySelectorAll(".tile").forEach((el,j)=>{
  const isFocused=j===index;
  el.classList.toggle("focused",isFocused);
  el.tabIndex=isFocused?0:-1;
  if(isFocused)focused=el;
 });
 if(!focused)return;
 if(moveDOMFocus)focused.focus();
 const carousel=focused.parentElement;
 const tileRect=focused.getBoundingClientRect();
 const carouselRect=carousel.getBoundingClientRect();
 const edge=16;
 const left=carouselRect.left+edge-tileRect.left;
 const right=tileRect.right-(carouselRect.right-edge);
 if(left>0)carousel.scrollBy({left:-left,behavior:"smooth"});
 else if(right>0)carousel.scrollBy({left:right,behavior:"smooth"});
}
function escapeHTML(s){const d=document.createElement("div");d.textContent=s||"";return d.innerHTML}
function openApp(i){if(reorder)return;window.open(apps[i].url,"tv_player")}
function moveTile(delta){
 if(reorder){
  const target=(index+delta+apps.length)%apps.length;
  [apps[index],apps[target]]=[apps[target],apps[index]];
  index=target;
  render();
  app.querySelector(`.tile[data-index="${index}"]`)?.focus();
  return;
 }
 focusTile((index+delta+apps.length)%apps.length,true);
}
document.querySelector(".topbar")?.addEventListener("focusin",e=>{
 const controls=headerControls();
 const i=controls.indexOf(e.target);
 if(i>=0){focusZone="header";headerIndex=i}
});
app.addEventListener("focusin",e=>{if(e.target instanceof HTMLElement&&e.target.matches(".tile")){focusZone="tiles";index=+e.target.dataset.index}});
const isSelectKey=e=>e.key==="Enter"||e.key===" "||e.key==="NumpadEnter";
document.addEventListener("keydown",e=>{
 if(e.key==="Tab"&&apps.length){
  e.preventDefault();
  const controls=headerControls();
  if(focusZone==="tiles")focusHeader(0);
  else if(e.shiftKey)headerIndex>0?focusHeader(headerIndex-1):focusTiles();
  else headerIndex<controls.length-1?focusHeader(headerIndex+1):focusTiles();
  return;
 }
 if(e.key==="ArrowUp"||e.key==="ArrowDown"){
  e.preventDefault();
  if(e.key==="ArrowUp"&&focusZone==="tiles")focusHeader(0);
  else if(e.key==="ArrowDown"&&focusZone==="header")focusTiles();
  return;
 }
 if(e.key==="ArrowLeft"||e.key==="ArrowRight"){
  e.preventDefault();
  const delta=e.key==="ArrowLeft"?-1:1;
  if(focusZone==="header"){
   const controls=headerControls();
   if(controls.length)focusHeader((headerIndex+delta+controls.length)%controls.length);
  }else if(apps.length)moveTile(delta);
  return;
 }
 if(e.repeat)return;
 if(!apps.length)return;
 if(e.key==="Escape"&&reorder){apps=[...startApps];reorder=false;render();app.querySelector(`.tile[data-index="${index}"]`)?.focus()}
 if(isSelectKey(e)){
  if(focusZone==="header")return;
  e.preventDefault();
  if(reorder)finishReorder();
  else timer=setTimeout(()=>{startReorder()},550);
 }
});
document.addEventListener("keyup",e=>{if(isSelectKey(e)&&timer){clearTimeout(timer);timer=null;if(!reorder&&focusZone==="tiles")openApp(index)}});
function startReorder(){startApps=[...apps];reorder=true;render();app.querySelector(`.tile[data-index="${index}"]`)?.focus()}
async function finishReorder(){reorder=false;const ids=apps.map(a=>a.id);await fetch("/api/apps/reorder",{method:"PUT",headers:{"Content-Type":"application/json"},body:JSON.stringify({ids})});render();app.querySelector(`.tile[data-index="${index}"]`)?.focus()}
load();
