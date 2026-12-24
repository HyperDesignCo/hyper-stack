"use strict";
// The small panel that opens from the tray icon: what runs, and a switch for each project.

let state = null;
let job = null;
let mine = "";     // id of the operation started here
let working = "";  // the project it is about
let order = [];    // the list keeps its order while the panel is open
let shown = "";

const busy = () => !!job && job.status === "running";
const tell = (msg) => Theme.tell(msg);

function problem(text) {
  $("problem").textContent = text;
  $("problem").hidden = !text;
  size();
}

// Running projects first, as they were when the panel opened.
function sorted() {
  const place = (s) => { const i = order.indexOf(s.root); return i < 0 ? order.length : i; };
  if (!order.length) order = [...state.sites].sort((a, b) => b.online - a.online).map((s) => s.root);
  return [...state.sites].sort((a, b) => place(a) - place(b));
}

function row(s) {
  const now = busy() && working === s.name;
  const broken = s.error ? "Problem" : !s.root_exists ? "Folder missing" : "";
  const note = now ? (s.online ? "Stopping..." : "Starting...") : broken;
  return h("div", { title: s.error || null },
    h("span", { class: "name" }, h("span", { title: s.name }, s.name), note && h("span", { class: "sub" + (now ? "" : " bad") }, note)),
    s.online && !now && h("button", { class: "link", "data-key": "open " + s.root, "aria-label": "Open " + s.name, onclick: () => open(s.name) }, "Open"),
    h("button", { class: "switch", role: "switch", "data-key": "flip " + s.root, "aria-checked": String(s.online !== now), "aria-label": s.name,
      disabled: busy() || (!!broken && !s.online), onclick: () => flip(s) }, h("span")));
}

function draw() {
  if (!state) return;
  const on = state.sites.filter((s) => s.online).length;
  $("title").textContent = !state.installed ? "Not installed yet" : !state.sites.length ? "No projects yet"
    : on ? `${on} project${on === 1 ? "" : "s"} running` : "Everything is stopped";
  $("stopall").disabled = busy() || !state.any_running;
  $("stopall").hidden = $("mail").hidden = !state.installed;
  $("mail").disabled = busy();
  const key = JSON.stringify([state.sites, busy(), working]);
  if (key === shown) return;
  shown = key;
  const active = document.activeElement && document.activeElement.dataset.key;
  if (active) draw.focus = active;
  $("projects").replaceChildren(...(state.installed ? sorted().map(row) : []));
  const el = [...document.querySelectorAll("[data-key]")].find((x) => x.dataset.key === draw.focus);
  if (el && document.activeElement === document.body) el.focus({ preventScroll: true });
  size();
}

// The native window is as tall as this says, up to a limit; then the list scrolls.
function size() {
  const list = $("projects");
  const tall = (els) => [...els].reduce((n, x) => n + x.offsetHeight, 0);
  const parts = [...document.body.children].filter((x) => x.offsetHeight);
  const height = tall(parts.filter((x) => x !== list)) + tall(list.children) + 12 * (parts.length - 1) + 32;
  if (height !== size.last) tell("height:" + (size.last = height));
}

async function refresh() {
  try {
    state = await api("/api/state");
    draw();
    if (!refresh.told) { refresh.told = true; tell("ready:" + $("title").textContent); }
  } catch (_) { /* asked again soon */ }
}

async function watch() {
  const before = busy();
  job = await api("/api/jobs/current").catch(() => job);
  if (before && !busy()) {
    if (job && job.id === mine && job.status === "failed") problem(job.error || "That did not work.");
    working = "";
    await refresh();
  }
  draw();
}

async function run(path, body, name) {
  problem("");
  try {
    mine = (await api(path, body)).job;
    working = name || "";
    await watch();
    return true;
  } catch (e) {
    // The window shows the commands of a first start and asks.
    if (e.status === 409 && e.data && e.data.root) tell("review:" + e.data.root);
    else problem(e.message);
    return false;
  }
}

const flip = (s) => (s.online ? run("/api/stop", { name: s.name }, s.name) : run("/api/up", { path: s.root }, s.name));

async function open(name) {
  try { await api("/api/open", { name }); tell("hide"); } catch (e) { problem(e.message); }
}

$("stopall").onclick = () => run("/api/stop-all", {});
$("mail").onclick = async () => { if (await run("/api/mail", {})) tell("hide"); };
$("show").onclick = () => tell("show");
$("quit").onclick = () => tell("quit");
document.addEventListener("keydown", (e) => { if (e.key === "Escape") tell("hide"); });

// A closed panel asks for nothing. Opening it starts afresh.
document.addEventListener("visibilitychange", () => {
  if (document.hidden) return;
  order = [];
  shown = "";
  $("projects").scrollTop = 0;
  if (!busy()) problem("");
  Theme.sync();
  watch().then(refresh);
});
async function loop(fn, slow, fast) {
  if (!document.hidden) await fn();
  setTimeout(loop, busy() ? fast : slow, fn, slow, fast);
}
refresh();
setTimeout(loop, 4000, refresh, 4000, 4000);
loop(watch, 2000, 600);
