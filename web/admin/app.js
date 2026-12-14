async function api(path,opt){const r=await fetch(path,opt);let d=null;try{d=await r.json()}catch{}if(!r.ok){throw d||new Error("Request failed")}return d}
function notice(msg){const n=document.getElementById("notice");n.textContent=typeof msg==="string"?msg:JSON.stringify(msg);n.classList.add("show");setTimeout(()=>n.classList.remove("show"),5000)}
async function loadApps(){const apps=await api("/api/apps");const el=document.getElementById("apps");el.innerHTML=apps.map(a=>`<div class="app-card" data-id="${a.id}"><strong>${escapeHTML(a.name)}</strong><a href="${escapeHTML(a.url)}" target="_blank">${escapeHTML(a.url)}</a><button class="toggle">${a.enabled?i18n[currentLang()].disable:i18n[currentLang()].enable}</button><button class="up">▲</button><button class="down">▼</button><button class="delete">${i18n[currentLang()].delete}</button></div>`).join("");
 el.querySelectorAll(".toggle").forEach(b=>b.onclick=async()=>{const c=b.closest(".app-card");const a=apps.find(x=>x.id===c.dataset.id);await api("/api/apps/"+a.id,{method:"PUT",headers:{"Content-Type":"application/json"},body:JSON.stringify({enabled:!a.enabled})});loadApps();loadPresets()});
 el.querySelectorAll(".delete").forEach(b=>b.onclick=async()=>{if(!confirm("削除しますか？"))return;const c=b.closest(".app-card");await api("/api/apps/"+c.dataset.id,{method:"DELETE"});loadApps();loadPresets()});
 el.querySelectorAll(".up,.down").forEach(b=>b.onclick=()=>move(apps,b.closest(".app-card").dataset.id,b.classList.contains("up")?-1:1));}
function escapeHTML(s){const d=document.createElement("div");d.textContent=s||"";return d.innerHTML}
document.addEventListener("keydown",e=>{
 if((e.key==="Enter"||e.key===" ")&&e.target instanceof HTMLElement&&e.target.matches('label[role="button"]')){
  e.preventDefault();
  e.target.querySelector('input[type="file"]')?.click();
  return;
 }
 if(e.key!=="ArrowUp"&&e.key!=="ArrowDown")return;
 const target=e.target;
 if(target instanceof HTMLElement&&target.matches("input,textarea,select,[contenteditable=true]"))return;
 const controls=[...document.querySelectorAll('a[href],button:not([disabled]),input:not([disabled]),select:not([disabled]),textarea:not([disabled]),[tabindex]:not([tabindex="-1"])')]
  .filter(el=>el instanceof HTMLElement&&el.getClientRects().length>0);
 if(!controls.length)return;
 e.preventDefault();
 const current=controls.indexOf(document.activeElement);
 const delta=e.key==="ArrowDown"?1:-1;
 const next=current<0?(delta>0?0:controls.length-1):Math.max(0,Math.min(controls.length-1,current+delta));
 controls[next].focus();
});
async function move(apps,id,delta){const i=apps.findIndex(a=>a.id===id),j=i+delta;if(j<0||j>=apps.length)return;[apps[i],apps[j]]=[apps[j],apps[i]];await api("/api/apps/reorder",{method:"PUT",headers:{"Content-Type":"application/json"},body:JSON.stringify({ids:apps.map(a=>a.id)})});loadApps()}
async function loadPresets(){const ps=await api("/api/presets");document.getElementById("presets").innerHTML=ps.map(p=>`<div class="preset"><strong>${escapeHTML(p.name)}</strong><div>${escapeHTML(p.category)}</div><button ${p.registered?"disabled":""} data-url="${escapeHTML(p.url)}">${p.registered?i18n[currentLang()].registered:i18n[currentLang()].add}</button></div>`).join("");document.querySelectorAll(".preset button").forEach(b=>b.onclick=async()=>{const d=await api("/api/apps/from-presets",{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify({urls:[b.dataset.url]})});notice(d);loadApps();loadPresets()})}
document.getElementById("appForm").onsubmit=async e=>{e.preventDefault();const f=new FormData(e.target),enabled=f.get("enabled")==="on";try{await api("/api/apps",{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify({name:f.get("name"),url:f.get("url"),icon_type:f.get("icon_type"),icon_source:f.get("icon_source"),enabled})});e.target.reset();loadApps();loadPresets()}catch(x){notice(x.error?.message||x)}};
document.getElementById("csvFile").onchange=async e=>{const fd=new FormData();fd.append("file",e.target.files[0]);try{const r=await fetch("/api/apps/import-csv",{method:"POST",body:fd});const d=await r.json();if(!r.ok)throw d;notice(d);loadApps();loadPresets()}catch(x){notice(x.error?.message||x)};e.target.value=""};
loadApps();loadPresets();
