const i18n={
 ja:{title:"アプリランチャー",admin:"管理画面",launcher:"ランチャー",adminTitle:"アプリ管理",addApp:"アプリを追加",presets:"標準プリセット",add:"追加",csvTemplate:"CSVテンプレート",backup:"バックアップJSON",appList:"登録アプリ",empty:"アプリがまだ登録されていません",presetAdd:"標準プリセットから追加",registered:"登録済み",enable:"有効",disable:"無効",edit:"編集",delete:"削除"},
 en:{title:"TV App Launcher",admin:"Admin",launcher:"Launcher",adminTitle:"App Management",addApp:"Add App",presets:"Standard Presets",add:"Add",csvTemplate:"CSV Template",backup:"Backup JSON",appList:"Registered Apps",empty:"No apps are registered yet",presetAdd:"Add from presets",registered:"Registered",enable:"Enable",disable:"Disable",edit:"Edit",delete:"Delete"}
};
function currentLang(){const saved=localStorage.getItem("tv-launcher-lang");if(saved)return saved;return navigator.language&&navigator.language.startsWith("ja")?"ja":"en"}
function applyI18n(){const lang=currentLang();document.documentElement.lang=lang;document.querySelectorAll("[data-i18n]").forEach(el=>{const k=el.dataset.i18n;if(i18n[lang][k])el.textContent=i18n[lang][k]})}
document.addEventListener("DOMContentLoaded",()=>{applyI18n();const b=document.getElementById("langToggle");if(b)b.onclick=()=>{const lang=currentLang()==="ja"?"en":"ja";localStorage.setItem("tv-launcher-lang",lang);applyI18n()}});
