function notice(message) {
  const noticeElement = document.getElementById("notice");
  noticeElement.textContent =
    typeof message === "string" ? message : JSON.stringify(message);
  noticeElement.classList.add("show");
  setTimeout(() => noticeElement.classList.remove("show"), 5000);
}

async function loadApps() {
  const apps = await api("/api/apps");
  const container = document.getElementById("apps");
  container.innerHTML = apps
    .map(
      (app) => `
        <div class="app-card" data-id="${app.id}">
          <strong>${escapeHTML(app.name)}</strong>
          <a href="${escapeHTML(app.url)}" target="_blank">${escapeHTML(app.url)}</a>
          <button class="toggle">${app.enabled ? i18n[currentLang()].disable : i18n[currentLang()].enable}</button>
          <button class="up">▲</button>
          <button class="down">▼</button>
          <button class="delete">${i18n[currentLang()].delete}</button>
        </div>`,
    )
    .join("");

  container.querySelectorAll(".toggle").forEach((button) => {
    button.onclick = async () => {
      const card = button.closest(".app-card");
      const app = apps.find((item) => item.id === card.dataset.id);
      await api(`/api/apps/${app.id}`, {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ enabled: !app.enabled }),
      });
      await Promise.all([loadApps(), loadPresets()]);
    };
  });

  container.querySelectorAll(".delete").forEach((button) => {
    button.onclick = async () => {
      if (!confirm("削除しますか？")) return;
      const card = button.closest(".app-card");
      await api(`/api/apps/${card.dataset.id}`, { method: "DELETE" });
      await Promise.all([loadApps(), loadPresets()]);
    };
  });

  container.querySelectorAll(".up,.down").forEach((button) => {
    button.onclick = () =>
      move(
        apps,
        button.closest(".app-card").dataset.id,
        button.classList.contains("up") ? -1 : 1,
      );
  });
}

document.addEventListener("keydown", (event) => {
  if (
    (event.key === "Enter" || event.key === " ") &&
    event.target instanceof HTMLElement &&
    event.target.matches('label[role="button"]')
  ) {
    event.preventDefault();
    event.target.querySelector('input[type="file"]')?.click();
    return;
  }
  if (event.key !== "ArrowUp" && event.key !== "ArrowDown") return;

  const target = event.target;
  if (
    target instanceof HTMLElement &&
    target.matches("input,textarea,select,[contenteditable=true]")
  ) return;

  const controls = [
    ...document.querySelectorAll(
      'a[href],button:not([disabled]),input:not([disabled]),select:not([disabled]),textarea:not([disabled]),[tabindex]:not([tabindex="-1"])',
    ),
  ].filter(
    (element) =>
      element instanceof HTMLElement &&
      element.getClientRects().length > 0,
  );
  if (!controls.length) return;

  event.preventDefault();
  const current = controls.indexOf(document.activeElement);
  const delta = event.key === "ArrowDown" ? 1 : -1;
  const next =
    current < 0
      ? delta > 0
        ? 0
        : controls.length - 1
      : Math.max(0, Math.min(controls.length - 1, current + delta));
  controls[next].focus();
});

async function move(apps, id, delta) {
  const index = apps.findIndex((app) => app.id === id);
  const target = index + delta;
  if (target < 0 || target >= apps.length) return;

  [apps[index], apps[target]] = [apps[target], apps[index]];
  await api("/api/apps/reorder", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ ids: apps.map((app) => app.id) }),
  });
  await loadApps();
}

async function loadPresets() {
  const presets = await api("/api/presets");
  document.getElementById("presets").innerHTML = presets
    .map(
      (preset) => `
        <div class="preset">
          <strong>${escapeHTML(preset.name)}</strong>
          <div>${escapeHTML(preset.category)}</div>
          <button ${preset.registered ? "disabled" : ""} data-url="${escapeHTML(preset.url)}">
            ${preset.registered ? i18n[currentLang()].registered : i18n[currentLang()].add}
          </button>
        </div>`,
    )
    .join("");

  document.querySelectorAll(".preset button").forEach((button) => {
    button.onclick = async () => {
      const result = await api("/api/apps/from-presets", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ urls: [button.dataset.url] }),
      });
      notice(result);
      await Promise.all([loadApps(), loadPresets()]);
    };
  });
}

document.getElementById("appForm").onsubmit = async (event) => {
  event.preventDefault();
  const formData = new FormData(event.target);
  const enabled = formData.get("enabled") === "on";
  try {
    await api("/api/apps", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        name: formData.get("name"),
        url: formData.get("url"),
        icon_type: formData.get("icon_type"),
        icon_source: formData.get("icon_source"),
        enabled,
      }),
    });
    event.target.reset();
    await Promise.all([loadApps(), loadPresets()]);
  } catch (error) {
    notice(error.error?.message || error);
  }
};

document.getElementById("csvFile").onchange = async (event) => {
  const formData = new FormData();
  formData.append("file", event.target.files[0]);
  try {
    const result = await api("/api/apps/import-csv", {
      method: "POST",
      body: formData,
    });
    notice(result);
    await Promise.all([loadApps(), loadPresets()]);
  } catch (error) {
    notice(error.error?.message || error);
  }
  event.target.value = "";
};

Promise.all([loadApps(), loadPresets()]);
