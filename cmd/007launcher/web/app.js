"use strict";

const $ = (id) => document.getElementById(id);
const num = (n) => n.toLocaleString();
const mb = (n) => (n >= 1e6 ? `${num(Math.round(n / 1e6))} MB` : `${num(Math.ceil(n / 1e3))} kB`);
const when = (t) => new Date(t).toLocaleString([], { dateStyle: "medium", timeStyle: "short" });

let status = null;
let update = null;
let selected = null;
let saved = null;
let paused = false;
let busy = "";

function el(tag, props = {}, ...children) {
  const node = Object.assign(document.createElement(tag), props);
  node.append(...children);
  return node;
}

async function api(method, path, body) {
  const res = await fetch(path, { method, body: method === "GET" ? undefined : JSON.stringify(body ?? {}) });
  const data = await res.json().catch(() => ({ error: `Request failed (${res.status}).` }));
  if (!res.ok) throw new Error(data.error);
  return data;
}

let toastTimer;
function toast(text, bad = false) {
  const t = $("toast");
  t.textContent = text;
  t.className = bad ? "bad" : "";
  t.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => (t.hidden = true), bad ? 10000 : 4000);
}

function ask(title, text, action) {
  $("confirm-title").textContent = title;
  $("confirm-text").textContent = text;
  $("confirm-yes").textContent = action;
  const d = $("confirm");
  d.returnValue = "no";
  d.showModal();
  return new Promise((done) => d.addEventListener("close", () => done(d.returnValue === "yes"), { once: true }));
}

function askName(title, text, initial, action) {
  $("name-title").textContent = title;
  $("name-text").textContent = text;
  $("name-input").value = initial || "";
  $("name-submit").textContent = action;
  const d = $("name-dialog");
  d.returnValue = "no";
  d.showModal();
  $("name-input").focus();
  $("name-input").select();
  return new Promise((done) => d.addEventListener("close", () => done(d.returnValue === "ok" ? $("name-input").value : null), { once: true }));
}
$("name-input").addEventListener("keydown", (e) => {
  if (e.key === "Enter") {
    e.preventDefault();
    $("name-dialog").close("ok");
  }
});

// run performs one action at a time and shows its result.
async function run(name, fn, done) {
  if (busy) return;
  busy = name;
  render();
  try {
    const result = await fn();
    if (done) toast(typeof done === "function" ? done(result) : done);
  } catch (e) {
    toast(e.message, true);
  }
  busy = "";
  try {
    status = await api("GET", "/api/status");
  } catch {
    // The event stream reports a lost launcher.
  }
  render();
}

function setState(id, text, kind = "") {
  $(id).textContent = text;
  $(id).className = `state ${kind}`;
}

function uptime(s) {
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  return h ? `${h} h ${m} min` : m ? `${m} min` : `${s} s`;
}

const serverStates = {
  running: ["Running", "good"],
  starting: ["Starting", "warn"],
  stopped: ["Stopped", ""],
  blocked: ["Port in use", "bad"],
  stale: ["Not responding", "bad"],
};

function notices() {
  const { server, game } = status;
  const out = [];
  const add = (text, label, action) => out.push([text, label, action]);
  if (status.settingsError) add(status.settingsError, "Open settings", () => (location.hash = "settings"));
  if (status.slotsError) add(status.slotsError, "Open profiles", () => (location.hash = "profiles"));
  if (!game.exists) add("The game was not found on this PC.", "Set location", () => (location.hash = "game"));
  else if (game.patchState === "unknown") add("This version of the game is not supported, so it cannot be connected to Octopussy.");
  if (server.state === "blocked") add(`Another program is using ${server.addr}. Close it to start the server.`);
  if (!server.gamePort) add(`The server is set to ${server.addr}, but the game only connects to 127.0.0.1:80.`, "Open settings", () => (location.hash = "settings"));
  if (server.needsRestart) add("Restart the server to apply your changed settings.", "Restart server", restartServer);
  if (!status.hasBlobs) add("Online content is missing, so menus will show blank art. Run the installer again to add it.");
  if (update?.newer) add(`Version ${update.latest} is available. You have ${update.current}.`, "View release", () => openFolder("release"));
  return out;
}

let noticeKey = "";
function renderNotices() {
  const list = notices();
  const key = JSON.stringify(list);
  if (key === noticeKey) return; // keep focus on an unchanged button
  noticeKey = key;
  $("notices").replaceChildren(
    ...list.map(([text, label, action]) => {
      const n = el("div", { className: "notice" }, el("span", { textContent: text }));
      if (label) n.append(el("button", { textContent: label, onclick: action }));
      return n;
    }),
  );
}

function applyTheme(theme) {
  const dark = theme === "dark" || (theme === "system" && matchMedia("(prefers-color-scheme: dark)").matches);
  document.documentElement.dataset.theme = dark ? "dark" : "light";
}

function render() {
  if (!status) return;
  const { server, game, profile } = status;
  if (!formDirty()) applyTheme(status.theme);

  const [label, kind] = serverStates[server.state];
  setState("server-state", label, kind);
  setState("nav-state", `Server ${label.toLowerCase()}`, kind);
  $("nav-version").textContent = `Version ${status.version}`;
  const meta = [server.addr];
  if (server.external) meta.push("started outside the launcher");
  else if (server.pid) meta.push(`up ${uptime(server.uptimeSec)}`, `process ${server.pid}`);
  $("server-meta").textContent = meta.join(", ");
  $("server-start").disabled = busy || server.state !== "stopped";
  $("server-restart").disabled = $("server-stop").disabled = busy || !server.pid;

  const play = $("play");
  play.textContent = busy === "launch" ? "Launching…" : game.running ? "Running" : "Play";
  play.disabled = busy || game.running || !game.exists || game.patchState === "unknown";
  $("hero-line").textContent = game.running
    ? "The game is running."
    : !game.exists
      ? "Set the game location to begin."
      : server.state === "running"
        ? "Ready to play on your local server."
        : "The server starts automatically when you play.";
  renderNotices();

  const slot = status.slot;
  $("agent-name").textContent = profile ? profile.gamertag : "Profile";
  $("agent-meta").textContent = !profile
    ? "Your progress appears here after the first time you play."
    : `${slot ? `${slot.name} · ` : ""}${profile.lastPlayed ? `Last session ${when(profile.lastPlayed)}` : "No sessions yet"}`;
  const stats = profile
    ? { Rank: profile.rank, XP: profile.xp, Intel: profile.intel, "Missions done": profile.missions, Challenges: profile.challenges, Unlockables: profile.unlockables }
    : {};
  $("agent-stats").replaceChildren(
    ...Object.entries(stats).map(([k, v]) => el("div", {}, el("dt", { textContent: k }), el("dd", { textContent: num(v) }))),
  );

  if (document.activeElement !== $("game-path") && !$("game-path").dataset.edited) $("game-path").value = game.path;
  const patch = { original: ["Not patched", ""], patched: ["Patched", "good"], unknown: ["Unsupported version", "bad"] };
  setState("patch-state", ...(patch[game.patchState] ?? ["Game not found", "bad"]));
  $("patch").disabled = busy || game.running || game.patchState !== "original";
  $("restore").disabled = busy || game.running || game.patchState !== "patched";
  $("vanilla").disabled = busy || game.running || !game.exists;
  $("game-stop").disabled = busy || !game.running;

  const serverOff = server.state === "stopped" || server.state === "blocked";
  for (const b of document.querySelectorAll("[data-reset], [data-restore]")) {
    b.disabled = Boolean(busy) || !serverOff;
    b.title = serverOff ? "" : "Stop the server first";
  }
}

const openFolder = (what) => run("open", () => api("POST", "/api/open", { what }));

// The game has to sign in again after the server's key changed.
async function serverMayStop(verb) {
  if (!status.game.running) return true;
  const settings = await api("GET", "/api/settings");
  return ask(
    `${verb} the server while the game is running?`,
    settings.stableKey && verb === "Restart"
      ? "The game loses its connection until the server is back."
      : "The game loses its connection. You will need to restart the game to play online again.",
    `${verb} server`,
  );
}

async function restartServer() {
  if (await serverMayStop("Restart")) run("server", () => api("POST", "/api/server/restart"), "Server restarted");
}

$("server-start").onclick = () => run("server", () => api("POST", "/api/server/start"), "Server started");
$("server-restart").onclick = restartServer;
$("server-stop").onclick = async () => {
  if (await serverMayStop("Stop")) run("server", () => api("POST", "/api/server/stop"), "Server stopped");
};
$("play").onclick = () => run("launch", () => api("POST", "/api/game/launch"), "Game started");
$("vanilla").onclick = () => run("launch", () => api("POST", "/api/game/launch", { vanilla: true }), "Game started without Octopussy");
$("game-stop").onclick = async () => {
  if (await ask("Force quit the game?", "Progress since the last save is lost.", "Force quit"))
    run("game", () => api("POST", "/api/game/stop"), "Game closed");
};
$("patch").onclick = () => run("patch", () => api("POST", "/api/game/patch"), "Exe patched. The original was backed up.");
$("restore").onclick = () => run("patch", () => api("POST", "/api/game/restore"), "Patch undone");

$("game-path").oninput = (e) => (e.target.dataset.edited = "1");
function pathSaved() {
  delete $("game-path").dataset.edited;
  $("detected").replaceChildren();
}
const savePath = (path) =>
  run("path", async () => {
    await api("POST", "/api/game/path", { path });
    pathSaved();
  }, "Game location saved");
$("path-form").onsubmit = (e) => {
  e.preventDefault();
  savePath($("game-path").value);
};
$("browse").onclick = () =>
  run("path", async () => {
    if ((await api("POST", "/api/game/browse")).path) pathSaved();
  });
$("detect").onclick = () =>
  run("path", async () => {
    const found = await api("GET", "/api/game/detect");
    if (!found.length) throw new Error("No installed copy was found. Use Browse to select 007FirstLight.exe.");
    $("detected").replaceChildren(
      ...found.map((p) => el("button", { type: "button", textContent: `Use ${p}`, onclick: () => savePath(p) })),
    );
  });

async function loadGame() {
  const [hosts, blobs] = await Promise.all([api("GET", "/api/hosts"), api("GET", "/api/blobs")]);
  setState("hosts-state", hosts.present ? "Added" : "Not added", hosts.present ? "good" : "");
  $("hosts-add").disabled = hosts.present;
  $("hosts-remove").disabled = !hosts.present;
  const complete = blobs.cacheJson && blobs.diffJson;
  setState("blob-state", complete ? "Installed" : blobs.files ? "Incomplete" : "Missing", complete ? "good" : "bad");
  const missing = [!blobs.cacheJson && "blobcache.json", !blobs.diffJson && "blobdiff.json"].filter(Boolean);
  $("blob-meta").textContent =
    `Card art, menu images and menu data. ${num(blobs.files)} files, ${mb(blobs.bytes)}.` +
    (missing.length ? ` Missing: ${missing.join(", ")}. Run the installer again to add them.` : "");
}
for (const what of ["add", "remove"])
  $(`hosts-${what}`).onclick = () =>
    run("hosts", async () => {
      await api("POST", "/api/hosts", { what });
      await loadGame();
    }, what === "add" ? "Hosts entries added" : "Hosts entries removed");

async function loadProfiles() {
  const [slots, profiles, backups] = await Promise.all([
    api("GET", "/api/slots"),
    api("GET", "/api/profiles"),
    api("GET", "/api/backups"),
  ]);
  $("slot-rows").replaceChildren(
    ...slots.profiles.map((s) => {
      const actions = el("div", { className: "actions" });
      if (!s.active)
        actions.append(el("button", { className: "small", textContent: "Switch", onclick: () => switchSlot(s) }));
      actions.append(
        el("button", { className: "small", textContent: "Duplicate", onclick: () => duplicateSlot(s) }),
        el("button", { className: "small", textContent: "Rename", onclick: () => renameSlot(s) }),
        el("button", {
          className: "small danger",
          textContent: "Delete",
          disabled: s.active || slots.profiles.length <= 1,
          title: s.active ? "Switch to another profile first" : "",
          onclick: () => deleteSlot(s),
        }),
      );
      const tr = el(
        "tr",
        {},
        el("td", {}, el("strong", { textContent: s.name }), s.active ? el("span", { className: "badge", textContent: "Active" }) : ""),
        el("td", { textContent: s.error ? `Error: ${s.error}` : s.gamertag || (s.exists ? "No player yet" : "Not created yet") }),
        ...[s.rank, s.xp, s.intel].map((v) => el("td", { className: "num", textContent: s.gamertag ? num(v) : "—" })),
        el("td", { textContent: s.lastPlayed ? when(s.lastPlayed) : s.gamertag ? "Never" : "—" }),
        el("td", {}, actions),
      );
      tr.ariaSelected = String(s.active);
      return tr;
    }),
  );
  if (!profiles.some((p) => p.id === selected)) selected = profiles[0]?.id ?? null;
  $("profiles-empty").hidden = profiles.length > 0;
  $("profile-rows").replaceChildren(
    ...profiles.map((p) => {
      const pick = () => {
        selected = p.id;
        loadProfiles().catch((e) => toast(e.message, true));
      };
      const tr = el(
        "tr",
        {},
        el("td", {}, el("button", { className: "link", textContent: p.gamertag, onclick: pick })),
        ...[p.rank, p.xp, p.intel].map((v) => el("td", { className: "num", textContent: num(v) })),
        el("td", { textContent: p.lastPlayed ? when(p.lastPlayed) : "Never" }),
      );
      tr.ariaSelected = String(p.id === selected);
      return tr;
    }),
  );
  $("backups-empty").hidden = backups.length > 0;
  $("backup-rows").replaceChildren(
    ...backups.map((b) => {
      const restore = el("button", { textContent: "Restore", onclick: () => restoreBackup(b) });
      restore.dataset.restore = "";
      return el(
        "tr",
        {},
        el("td", { textContent: when(b.time) }),
        el("td", { className: "mono", textContent: b.name }),
        el("td", { className: "num", textContent: mb(b.size) }),
        el("td", {}, restore),
      );
    }),
  );
  $("detail").hidden = !selected;
  if (selected) {
    const d = await api("GET", `/api/profiles/${encodeURIComponent(selected)}`);
    $("detail-name").textContent = d.gamertag;
    $("detail-id").textContent = d.id;
    const fill = (name, title, rows) => {
      $(`sum-${name}`).textContent = `${title} (${num(rows.length)})`;
      $(`list-${name}`).replaceChildren(...rows.map((textContent) => el("li", { textContent })));
    };
    fill("missions", "Mission progress", d.missionRows.map((m) => `${m.missionId}  ${m.completed ? `completed ${when(m.completionTime)}` : "open"}`));
    fill("challenges", "Challenges", d.challengeRows.map((c) => `${c.challengeId}  progress ${c.progress}`));
    fill("unlockables", "Unlockables", d.unlockableRows);
  }
  render();
}

async function switchSlot(slot) {
  if (status?.game.running) {
    const ok = await ask(
      `Switch to "${slot.name}"?`,
      "The server will restart. Restart the game so it signs in to the new profile.",
      "Switch profile",
    );
    if (!ok) return;
  }
  run("slots", async () => {
    const r = await api("POST", "/api/slots/switch", { id: slot.id });
    selected = null;
    await loadProfiles();
    return r;
  }, (r) => (r.restarted ? "Profile switched and server restarted. Restart the game to use it." : "Profile switched."));
}

$("slot-new").onclick = async () => {
  const name = await askName("New profile", "A fresh save file. It gets its own progress the first time the game signs in.", "New profile", "Create");
  if (name === null) return;
  run("slots", async () => {
    await api("POST", "/api/slots/create", { name });
    await loadProfiles();
  }, "Profile created");
};

async function duplicateSlot(slot) {
  const name = await askName("Duplicate profile", `Copy "${slot.name}" to a new save file.`, `${slot.name} copy`, "Duplicate");
  if (name === null) return;
  run("slots", async () => {
    await api("POST", "/api/slots/duplicate", { id: slot.id, name });
    await loadProfiles();
  }, "Profile duplicated");
}

async function renameSlot(slot) {
  const name = await askName("Rename profile", "", slot.name, "Rename");
  if (name === null) return;
  run("slots", async () => {
    await api("POST", "/api/slots/rename", { id: slot.id, name });
    await loadProfiles();
  }, "Profile renamed");
}

async function deleteSlot(slot) {
  const ok = await ask("Delete profile?", `"${slot.name}" and its progress are removed. A backup is saved first.`, "Delete");
  if (!ok) return;
  run("slots", async () => {
    const r = await api("POST", "/api/slots/delete", { id: slot.id });
    await loadProfiles();
    return r;
  }, (r) => (r.backup ? `Profile deleted. Backup: ${r.backup}` : "Profile deleted"));
}

async function restoreBackup(b) {
  if (await ask("Restore this backup?", `Your progress goes back to ${when(b.time)}. The current database is backed up first.`, "Restore"))
    run("db", async () => {
      await api("POST", "/api/backups/restore", { name: b.name });
      await loadProfiles();
    }, "Backup restored");
}
$("backup").onclick = () =>
  run("db", async () => {
    const r = await api("POST", "/api/backups");
    await loadProfiles();
    return r;
  }, (r) => `Saved ${r.backup}`);

const resets = {
  missions: ["Reset missions?", "Every mission and escalation tier becomes uncompleted. XP, Intel and unlockables stay.", "Reset missions"],
  challenges: ["Reset challenges?", "All challenge progress is removed. XP, Intel and unlockables stay. Story challenges come back at the next sign-in while the Finished campaign setting is on.", "Reset challenges"],
  all: ["Reset the whole profile?", "Rank, XP, Intel, unlockables, missions and challenges are removed. A new profile is created the next time you play.", "Reset profile"],
};
for (const b of document.querySelectorAll("[data-reset]"))
  b.onclick = async () => {
    const id = selected;
    if (await ask(...resets[b.dataset.reset]))
      run("db", async () => {
        const r = await api("POST", `/api/profiles/${encodeURIComponent(id)}/reset`, { what: b.dataset.reset });
        await loadProfiles();
        return r;
      }, (r) => `Reset done. Backup: ${r.backup}`);
  };

let logKey = "";
async function loadLogs() {
  const levels = [...$("levels").querySelectorAll(":checked")].map((c) => c.value).join(",");
  const t = await api("GET", `/api/logs?levels=${levels}`);
  $("log-file").textContent = t.file ? `${t.file}, ${mb(t.size)}` : "";
  const key = `${t.file}|${t.size}|${levels}`;
  if (key === logKey) return;
  logKey = key;
  const box = $("log");
  const atEnd = box.scrollHeight - box.scrollTop - box.clientHeight < 40;
  box.replaceChildren(
    ...t.entries.map((e) =>
      el("div", { className: e.level }, el("time", { textContent: e.time }), el("b", { textContent: e.level }), el("span", { textContent: e.text })),
    ),
  );
  if (!t.entries.length) box.append(el("p", { className: "muted", textContent: t.file ? "No entries at the selected levels." : "No logs yet. Start the server to create one." }));
  if (atEnd) box.scrollTop = box.scrollHeight;
}
$("levels").onchange = () => loadLogs().catch((e) => toast(e.message, true));
$("log-pause").onclick = (e) => {
  paused = !paused;
  e.target.textContent = paused ? "Resume" : "Pause";
  e.target.ariaPressed = String(paused);
};
$("diag").onclick = () =>
  run("diag", async () => navigator.clipboard.writeText((await api("GET", "/api/diagnostics")).text), "Diagnostics copied. They include folder paths from your PC.");
setInterval(() => {
  if (page === "logs" && !paused && !document.hidden) loadLogs().catch(() => {});
}, 3000);

const form = $("settings-form");
const fields = () => [...form.elements].filter((f) => f.name);
const readForm = () => Object.fromEntries(fields().map((f) => [f.name, f.type === "checkbox" ? f.checked : f.value]));
const formDirty = () => saved !== null && Object.entries(readForm()).some(([k, v]) => v !== saved[k]);
function formChanged() {
  $("savebar").hidden = !formDirty();
  applyTheme(form.elements.theme.value);
}
function fillForm() {
  for (const f of fields()) f[f.type === "checkbox" ? "checked" : "value"] = saved[f.name];
  formChanged();
}
async function loadSettings() {
  if (formDirty()) return;
  saved = await api("GET", "/api/settings");
  fillForm();
}
form.oninput = formChanged;
$("discard").onclick = fillForm;
form.onsubmit = (e) => {
  e.preventDefault();
  run("settings", async () => {
    await api("PUT", "/api/settings", readForm());
    saved = await api("GET", "/api/settings");
    fillForm();
  }, () => "Settings saved");
};

for (const b of document.querySelectorAll("[data-open]")) b.onclick = () => openFolder(b.dataset.open);

const loaders = { game: loadGame, profiles: loadProfiles, logs: loadLogs, settings: loadSettings };
let page = "";
function navigate() {
  const id = location.hash.slice(1);
  page = document.querySelector(`main > section#${CSS.escape(id || "home")}`) ? id || "home" : "home";
  for (const s of document.querySelectorAll("main > section")) s.hidden = s.id !== page;
  for (const a of document.querySelectorAll("nav a")) {
    if (a.hash === `#${page}`) a.setAttribute("aria-current", "page");
    else a.removeAttribute("aria-current");
  }
  document.querySelector("main").scrollTop = 0;
  loaders[page]?.().catch((e) => toast(e.message, true));
}
addEventListener("hashchange", navigate);
matchMedia("(prefers-color-scheme: dark)").addEventListener("change", render);

applyTheme("system");
navigate();
const events = new EventSource("/api/events");
events.onmessage = (e) => {
  $("lost").hidden = true;
  if (busy) return;
  status = JSON.parse(e.data);
  render();
};
events.onerror = () => ($("lost").hidden = false);

api("GET", "/api/settings")
  .then(async (s) => {
    if (!s.checkUpdates) return;
    update = await api("GET", "/api/update");
    render();
  })
  .catch(() => {}); // offline: no update notice
