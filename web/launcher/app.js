let apps=[],index=0,reorder=false,startApps=[],timer=null;
const app=document.getElementById("app");
async function load(){const r=await fetch("/api/launcher");apps=await r.json();render()}
function render(){
 if(!apps.length){const lang=currentLang();app.innerHTML=`<div class="empty"><h2>${i18n[lang].empty}</h2><div><a class="button" href="/admin/#presets">${i18n[lang].presetAdd}</a> <a class="button" href="/admin/">${i18n[lang].admin}</a></div></div>`;return}
 index=Math.max(0,Math.min(index,apps.length-1));
 app.innerHTML=`<div class="carousel">${apps.map((a,i)=>`<article class="tile ${i===index?"focused":""} ${reorder?"reorder":""}" data-index="${i}" tabindex="-1"><img src="/api/icons/default.svg" alt=""><strong>${escapeHTML(a.name)}</strong></article>`).join("")}</div>`;
 app.querySelectorAll(".tile").forEach(el=>{el.onmouseenter=()=>focusTile(+el.dataset.index);el.onclick=()=>openApp(+el.dataset.index);el.oncontextmenu=e=>e.preventDefault()});
}
function focusTile(i){
 index=i;
 let focused;
 app.querySelectorAll(".tile").forEach((el,j)=>{
  const isFocused=j===index;
  el.classList.toggle("focused",isFocused);
  if(isFocused)focused=el;
 });
 if(!focused)return;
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
const isSelectKey=e=>e.key==="Enter"||e.key===" "||e.key==="NumpadEnter";
document.addEventListener("keydown",e=>{
 if(e.repeat)return;
 if(!apps.length)return;
 if(e.key==="ArrowLeft"){e.preventDefault();focusTile((index-1+apps.length)%apps.length)}
 if(e.key==="ArrowRight"){e.preventDefault();focusTile((index+1)%apps.length)}
 if(e.key==="Escape"&&reorder){apps=[...startApps];reorder=false;render()}
 if(isSelectKey(e)){e.preventDefault();if(reorder){finishReorder()}else{timer=setTimeout(()=>{startReorder()},550)}}
});
document.addEventListener("keyup",e=>{if(isSelectKey(e)&&timer){clearTimeout(timer);timer=null;if(!reorder)openApp(index)}});
function startReorder(){startApps=[...apps];reorder=true;render()}
async function finishReorder(){reorder=false;const ids=apps.map(a=>a.id);await fetch("/api/apps/reorder",{method:"PUT",headers:{"Content-Type":"application/json"},body:JSON.stringify({ids})});render()}
load();
