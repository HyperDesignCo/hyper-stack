"use strict";

const $ = (id) => document.getElementById(id);

// Build DOM without innerHTML so project names, paths and logs can never inject markup.
function h(tag, props, ...kids) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(props || {})) {
    if (k.startsWith("on")) el.addEventListener(k.slice(2), v);
    else if (v === true) el.setAttribute(k, "");
    else if (v !== false && v != null) el.setAttribute(k, v);
  }
  el.append(...kids.flat().filter((x) => x != null && x !== false));
  return el;
}

function icon(d) {
  const ns = "http://www.w3.org/2000/svg";
  const svg = document.createElementNS(ns, "svg");
  svg.setAttribute("viewBox", "0 0 24 24");
  svg.setAttribute("aria-hidden", "true");
  svg.append(document.createElementNS(ns, "path"));
  svg.firstChild.setAttribute("d", d);
  return svg;
}

async function api(path, body) {
  const res = await fetch(path, body === undefined ? {} : {
    method: "POST", headers: { "Content-Type": "application/json", "X-Hyper": "1" }, body: JSON.stringify(body),
  });
  let data = null;
  try { data = await res.json(); } catch (_) { /* empty body */ }
  if (!res.ok) throw Object.assign(new Error((data && data.error) || res.statusText || "Request failed"), { status: res.status, data });
  return data;
}

let state = null;
let job = null;      // the operation being shown
let hidden = "";     // the finished operation the user closed
let working = "";    // name of the project the running operation is about
let shown = "";      // what is on the page, to redraw only when it changes

const busy = () => !!job && job.status === "running";
const host = (s) => (s.domain ? s.url : s.root).replace(/^https?:\/\//, "").replace(/\/$/, "");

function toast(msg) {
  $("toast").textContent = msg;
  $("toast").hidden = false;
  clearTimeout(toast.t);
  toast.t = setTimeout(() => ($("toast").hidden = true), 6000);
}

/* ---------- what each thing is called ---------- */

function status(s) {
  if (busy() && working === s.name) return ["", s.online ? "Stopping..." : "Starting..."];
  if (s.error) return ["bad", "Problem"];
  if (s.online) return ["on", s.share_url ? "Running, shared" : "Running"];
  if (!s.root_exists) return ["bad", "Folder missing"];
  return ["", s.discovered ? "Not started yet" : "Stopped"];
}

// One entry per service; all PHP versions share one.
function services(st) {
  const out = [];
  let php = null;
  for (const s of st.services) {
    const v = /^php-?(\d+\.\d+)/i.exec(s.name);
    if (v) {
      if (!php) out.push(php = { name: "PHP", on: false, all: [], up: [] });
      php.all.push(v[1]);
      if (s.running) { php.on = true; php.up.push(v[1]); }
      continue;
    }
    const names = { nginx: "Web server", caddy: "Web server", mysql: "MySQL", redis: "Redis", mailpit: "Mailpit" };
    const web = names[s.name.toLowerCase()] === "Web server";
    out.push({
      name: names[s.name.toLowerCase()] || s.name, on: s.running,
      note: !s.running ? "Stopped" : web ? `Ports ${st.settings.http_port}, ${st.settings.https_port}` : s.port ? "Port " + s.port : "Running",
    });
  }
  if (php) out.splice(1, 0, ...out.splice(out.indexOf(php), 1)); // right after the web server
  if (php) php.note = php.on ? php.up.join(", ") : "Stopped";
  return out;
}

/* ---------- drawing ---------- */

const dot = (kind) => h("span", { class: "dot " + kind, "aria-hidden": "true" });

function draw() {
  if (!state) return;
  if (Project.root && !state.sites.some((s) => s.root === Project.root)) go(""); // removed meanwhile
  Project.draw();
  Settings.draw();
  Add.draw();
  const key = JSON.stringify([state, busy(), working, Project.root, $("find").value]);
  if (key === shown) return;
  shown = key;
  keepFocus(drawAll);
}

// Runs a drawing that replaces elements, and puts the focus back where it was.
// A button that is off while an operation runs gets it back afterwards.
let lost = "";
function keepFocus(paint) {
  const active = document.activeElement;
  const key = active && active !== document.body ? active.dataset.key : lost;
  paint();
  if (!key) return;
  const el = [...document.querySelectorAll("[data-key]")].find((x) => x.dataset.key === key);
  if (el) el.focus({ preventScroll: true });
  lost = el && document.activeElement === el ? "" : key;
}

function drawAll() {
  const sites = state.sites;
  const on = sites.filter((s) => s.online).length;

  $("title").textContent = !state.installed ? "Hyper Stack is not installed yet"
    : sites.length === 0 ? "No projects yet"
    : `${on} of ${sites.length} project${sites.length === 1 ? "" : "s"} running`;
  $("stopall").disabled = busy() || !state.any_running;
  $("startall").disabled = busy() || !state.installed || sites.length === 0;
  $("mail").disabled = busy() || !state.installed;
  $("empty").hidden = state.installed && sites.length > 0;
  $("empty").textContent = state.installed ? "Download one from Git, start a new Laravel, or use a folder you already have."
    : "Open All other tools to choose a folder and install it.";

  $("first").hidden = !state.installed || sites.length > 0;
  $("plus").hidden = !state.installed || sites.length === 0;

  $("services").hidden = !state.installed;
  $("services").replaceChildren(...services(state).map((s) =>
    h("div", null, dot(s.on ? "on" : ""), h("span", null, h("b", null, s.name), h("span", { class: "sub" }, s.note)))));

  $("table").hidden = sites.length === 0;
  $("rows").replaceChildren(...sites.map((s) => {
    const [kind, word] = status(s);
    return h("tr", { title: s.error || null },
      h("th", { scope: "row" }, h("button", { class: "name", "data-key": "row " + s.root, onclick: () => go(s.root) }, h("span", null, s.name), h("span", { class: "sub" }, host(s)))),
      h("td", null, s.php),
      h("td", null, h("span", { class: "state" }, dot(kind), word)),
      h("td", null, h("div", { class: "cell" },
        s.online && h("button", { class: "link", "data-key": "open " + s.name, "aria-label": "Open " + s.name, onclick: () => open({ name: s.name }) }, "Open site"),
        h("button", { class: "btn", "data-key": "flip " + s.name, "aria-label": (s.online ? "Stop " : "Start ") + s.name, disabled: busy() || (!s.root_exists || !!s.error) && !s.online,
          onclick: () => (s.online ? run("/api/stop", { name: s.name }, s.name) : run("/api/up", { path: s.root }, s.name)) }, s.online ? "Stop" : "Start"))));
  }));

  const q = $("find").value.trim().toLowerCase();
  // Without the ending: every address has the same one (.test).
  const found = sites.filter((s) => (s.name + " " + host(s).replace(/\.[^.]*$/, "")).toLowerCase().includes(q));
  $("none").hidden = found.length > 0 || sites.length === 0;
  $("list").replaceChildren(...found.map((s) => h("button", { class: "item", "data-key": "pick " + s.root, "aria-current": s.root === Project.root ? "page" : null, onclick: () => go(s.root) },
    dot(status(s)[0]), h("span", { class: "name", title: s.name }, s.name), h("span", { class: "sub" }, s.php ? "PHP " + s.php : ""))));
}

// Shows the page of the project in a folder, another page ("settings" or
// "add"), or the home page.
function go(root, page) {
  lost = "";
  $("overview").hidden = !!root || !!page;
  $("project").hidden = !root;
  $("settings").hidden = page !== "settings";
  $("add").hidden = page !== "add";
  current($("home"), !root && page !== "settings"); // adding a project starts from the home page
  current($("gear"), page === "settings");
  $("main").scrollTop = 0;
  Project.open(root);
  if (page === "settings") Settings.open();
  if (page === "add") Add.open();
  draw();
}
function current(el, on) {
  if (on) el.setAttribute("aria-current", "page");
  else el.removeAttribute("aria-current");
}

function drawJob() {
  const el = $("job");
  el.hidden = !job || job.id === hidden;
  if (el.hidden) return;
  el.className = job.status;
  const lines = job.log.trim().split("\n");
  $("job-title").textContent = job.title;
  $("job-note").textContent = job.status === "failed" ? job.error || "Failed" : job.status === "done" ? "Done" : lines[lines.length - 1] || "Working...";
  $("job-close").hidden = busy();
  const log = $("job-log");
  const atEnd = log.scrollTop + log.clientHeight >= log.scrollHeight - 24;
  log.textContent = job.log;
  if (atEnd) log.scrollTop = log.scrollHeight;
}

/* ---------- talking to the program ---------- */

let failures = 0;
async function refresh() {
  try {
    state = await api("/api/state");
    failures = 0;
    draw();
    if (!refresh.told) { refresh.told = true; Theme.tell("ready:" + $("title").textContent + (Theme.isDark() ? ", dark" : ", light")); }
  } catch (e) {
    if (++failures === 3) toast("Hyper Stack does not answer: " + e.message);
  }
}

async function watch() {
  const before = busy();
  const next = await api("/api/jobs/current").catch(() => job);
  // An operation that ended before this window opened is old news.
  if (!job && next && next.status !== "running" && !watch.expect) hidden = next.id;
  watch.expect = false;
  job = next;
  drawJob();
  if (before && !busy()) {
    working = "";
    await refresh();
    if (Project.root) Project.load();
    Settings.check();
    Add.ended();
    if (job.status === "done") setTimeout((id) => { if (job && job.id === id && $("job-log").hidden) { hidden = id; drawJob(); } }, 4000, job.id);
  }
  draw();
}

async function run(path, body, name) {
  try {
    await api(path, body);
    working = name || "";
    watch.expect = true;
    await watch();
  } catch (e) {
    if (e.status === 409 && e.data && e.data.root) ask(e.data, name);
    else toast(e.message);
  }
}

function open(what) { api("/api/open", what).catch((e) => toast(e.message)); }

function confirmBox(title, body, yes, then) {
  $("ask-title").textContent = title;
  $("ask-body").replaceChildren(...body);
  $("ask-yes").textContent = yes;
  $("ask-yes").onclick = then; // the form closes the box itself
  $("ask").showModal();
  ($("ask-body").querySelector("input") || $("ask-yes")).focus();
}

function ask(ins, name) {
  confirmBox("Start " + ins.name + "?", [
    h("p", null, "The first start runs these commands from the project's own settings file:"),
    h("pre", { tabindex: "0" }, (ins.setup || []).join("\n")),
  ], "Run and start", () => run("/api/up", { path: ins.root, confirm: true }, name));
}

/* ---------- start ---------- */

function drawTheme() {
  const dark = Theme.isDark();
  const name = dark ? "Use light mode" : "Use dark mode";
  $("theme").title = name;
  $("theme").setAttribute("aria-label", name);
  $("theme-icon").setAttribute("d", dark
    ? "M12 7.5a4.5 4.5 0 1 0 0 9 4.5 4.5 0 0 0 0-9zM12 2v2M12 20v2M2 12h2M20 12h2M5 5l1.4 1.4M17.6 17.6L19 19M19 5l-1.4 1.4M6.4 17.6L5 19"
    : "M20 14.5A8.5 8.5 0 1 1 9.5 4 7 7 0 0 0 20 14.5z");
}

$("theme").onclick = Theme.flip;
Theme.onChange(() => { drawTheme(); Settings.draw(); });
drawTheme();
$("home").onclick = () => go("");
$("gear").onclick = $("warning-go").onclick = () => go("", "settings");
$("plus").onclick = $("first").onclick = () => go("", "add");
$("find").oninput = draw;
$("startall").onclick = () => run("/api/up-all", {});
$("stopall").onclick = () => run("/api/stop-all", {});
$("mail").onclick = () => run("/api/mail", {});
$("full").onclick = () => open({ dashboard: true });
$("ask-no").onclick = () => $("ask").close();
$("job-close").onclick = () => { hidden = job.id; drawJob(); };
$("job-more").onclick = () => {
  const show = $("job-log").hidden;
  $("job-log").hidden = !show;
  $("job-more").setAttribute("aria-expanded", String(show));
  drawJob();
};

// A hidden window asks for nothing.
async function loop(fn, slow, fast) {
  if (!document.hidden) await fn();
  setTimeout(loop, busy() ? fast : slow, fn, slow, fast);
}
document.addEventListener("visibilitychange", () => { if (!document.hidden) { refresh(); watch(); } });
loop(refresh, 4000, 4000);
loop(watch, 2000, 600);
loop(async () => { if (Project.root && Project.tab === "logs") await Project.load(); }, 4000, 4000);
setTimeout(() => { Settings.check(); Settings.look(); }, 1000);
