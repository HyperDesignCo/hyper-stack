"use strict";
// The settings page. It is built once and then kept up to date in place, so a
// refresh never touches what is being typed.
const Settings = (() => {
  const mac = navigator.platform.startsWith("Mac");
  const system = mac ? "macOS" : "Windows";
  const PHP = [
    ["memory_mb", "Memory limit (MB)", 64, 65536],
    ["upload_mb", "Largest upload (MB)", 1, 16384],
    ["max_seconds", "Time limit (seconds)", 0, 86400, "0 means no limit"],
    ["max_input_vars", "Form fields", 1000, 1000000, "Raise it if a very long form loses fields"],
  ];
  const PORTS = [["http", "HTTP"], ["https", "HTTPS"], ["mysql", "MySQL"]];

  let built = false;
  let checks = null, checking = false;
  let update = null, looking = false;
  const el = {};
  const saved = {}; // the values each form was last filled with

  const row = (id, name, note, control) => h("div", { class: "row" },
    h("span", null, h("label", { for: id }, name), h("span", { class: "sub", id: id + "-note" }, note || "")), control);
  const flip = (id, onclick) => el[id] = h("button", { id, class: "switch", role: "switch", "aria-checked": "false", "aria-describedby": id + "-note", onclick }, h("span"));
  const number = (id, min, max) => el[id] = h("input", { id, class: "field num", type: "number", min, max, required: true, oninput: buttons });
  const select = (id, options, onchange) => el[id] = h("select", { id, class: "field", onchange }, ...options.map(([v, t]) => h("option", { value: v }, t)));

  function build() {
    built = true;
    $("settings").replaceChildren(
      h("header", null, h("h1", null, "Settings")),
      h("div", { class: "cols" },
        h("section", null, h("h2", null, "General"),
          row("s-login", "Start when I sign in", "Opens quietly next to the clock, with the projects you chose", flip("s-login", () => toggleLogin())),
          row("s-lan", "Let other devices open my projects", "Only on a network you trust. phpMyAdmin always stays on this computer.", flip("s-lan", () => run("/api/network", { enabled: !state.settings.lan_sites }))),
          row("s-theme", "Appearance", "", select("s-theme", [["", "Same as " + system], ["light", "Light"], ["dark", "Dark"]], (e) => Theme.set(e.target.value))),
          h("div", { class: "row" }, h("span", null, el.version = h("span"), el.updateNote = h("span", { class: "sub", role: "status" })), el.update = h("button", { class: "btn small", onclick: updateClick }, "Check again")),
          h("div", { class: "row" }, h("span", null, "Projects folder", el.www = h("span", { class: "sub" })), h("button", { class: "btn small", onclick: () => api("/api/open-www", {}).catch((e) => toast(e.message)) }, "Open"))),
        el.phpForm = h("form", { onsubmit: savePHP }, h("h2", null, "PHP, for every project"),
          ...PHP.map(([id, name, min, max, note]) => row("s-" + id, name, note, number("s-" + id, min, max))),
          el.xdebug = row("s-xdebug", "Xdebug", "Slows PHP down. Your editor listens on port 9003.", select("s-xdebug", [["off", "Off"], ["trigger", "When asked"], ["always", "Every request"]], buttons)),
          h("div", { class: "acts" }, el.phpSave = h("button", { class: "btn main" }, "Save PHP settings")))),
      h("div", { class: "cols" },
        h("section", null, h("div", { class: "titled" }, h("h2", null, "This computer"),
          h("div", { class: "acts" }, el.fix = h("button", { class: "btn small", hidden: true, onclick: () => run("/api/doctor-fix", {}) }, "Fix it"),
            el.recheck = h("button", { class: "btn small", onclick: () => check() }, "Check again"))),
          el.checks = h("ul", { class: "checks" })),
        el.portForm = h("form", { onsubmit: savePorts }, h("h2", null, "Ports"),
          h("p", { class: "quiet" }, "Change them only if another program, such as Laragon or XAMPP, uses the same ones."),
          ...PORTS.map(([id, name]) => row("s-" + id, name, "", number("s-" + id, 1, 65535))),
          h("div", { class: "acts" }, el.portSave = h("button", { class: "btn main" }, "Save ports")))));
  }

  // Fills a form when the saved values change, and not on every refresh.
  function fill(form, values) {
    const key = JSON.stringify(values);
    if (saved[form] === key) return;
    saved[form] = key;
    for (const [id, v] of Object.entries(values)) el["s-" + id].value = v;
  }
  const read = (form) => Object.fromEntries(Object.keys(JSON.parse(saved[form])).map((id) => [id, id === "xdebug" ? el["s-xdebug"].value : +el["s-" + id].value]));
  const changed = (form) => !!saved[form] && JSON.stringify(read(form)) !== saved[form];

  function buttons() {
    el.phpSave.disabled = busy() || !changed("php");
    el.portSave.disabled = busy() || !changed("ports");
  }

  function savePHP(e) {
    e.preventDefault();
    run("/api/php-settings", read("php"));
  }

  function savePorts(e) {
    e.preventDefault();
    const ports = read("ports");
    const send = () => run("/api/ports", ports);
    if (!state.any_running) { send(); return; }
    confirmBox("Change the ports?", [
      h("p", null, "Everything stops, and the projects that are running start again on the new ports. It can take a minute."),
      ports.https !== 443 && h("p", { class: "sub" }, `Addresses will end with the port, such as https://shop.test:${ports.https}`),
    ].filter(Boolean), "Change", send);
  }

  async function toggleLogin() {
    try { await api("/api/autostart", { enabled: !state.login_autostart }); } catch (e) { toast(e.message); }
    refresh();
  }

  /* ---------- this computer ---------- */

  // The checks in words for someone who does not know the parts.
  const WORDS = [
    [/^Local CA is trusted/, "Browsers trust the local certificates"],
    [/^Local CA is not trusted/, "Browsers do not trust the local certificates yet"],
    [/^Hosts file is writable/, "The .test addresses can be added"],
    [/^Hosts file is not writable/, "The .test addresses cannot be added yet"],
    [/^Runtime installed/, "PHP, MySQL and the web server are installed"],
    [/^Runtime not installed/, "PHP, MySQL and the web server are not installed"],
    [/^hosts entry missing for (.*)/, "The address $1 is not set up yet"],
  ];
  const fixable = (f) => /doctor --fix/.test(f.fix || "");
  function words(f) {
    const w = WORDS.find(([re]) => re.test(f.title));
    return w ? f.title.replace(w[0], w[1]) : f.title;
  }
  // Two good lines per project would bury the rest: they become one.
  const perProject = (f) => /^(hosts entry for|Certificate for) /.test(f.title);

  function drawChecks() {
    el.recheck.disabled = checking;
    if (!checks) { el.checks.replaceChildren(h("li", { class: "quiet" }, "Checking...")); return; }
    const bad = checks.filter((f) => !f.ok), good = checks.filter((f) => f.ok);
    const lines = good.filter((f) => !perProject(f)).map((f) => [f, words(f)]);
    const n = good.filter((f) => /^Certificate for/.test(f.title)).length;
    if (n) lines.push([{ ok: true }, `The addresses and certificates of ${n} project${n === 1 ? "" : "s"} are fine`]);
    el.checks.replaceChildren(...bad.map((f) => [f, words(f)]).concat(lines).map(([f, text]) => h("li", { class: f.ok ? null : "bad" },
      icon(f.ok ? "M4 12.5l5 5L20 6" : "M12 4v10M12 19v.5"),
      h("span", null, h("span", { class: "sr" }, f.ok ? "OK: " : "Problem: "), text,
        !f.ok && f.detail && h("span", { class: "sub" }, f.detail),
        !f.ok && f.fix && !fixable(f) && h("span", { class: "sub" }, "To fix it: " + f.fix.replace(/, or .*hyper config set.*$/, ", or change it under Ports."))))));
    el.fix.hidden = !bad.some(fixable);
    el.fix.disabled = busy();
  }

  async function check() {
    if (checking) return;
    checking = true;
    if (built) drawChecks();
    try { checks = await api("/api/doctor"); } catch (e) { toast(e.message); }
    checking = false;
    if (built) drawChecks();
    warn();
  }

  // On the home page only when something is wrong.
  function warn() {
    const n = (checks || []).filter((f) => !f.ok).length;
    $("warning").hidden = !n || !state || !state.installed;
    $("warning-text").textContent = n === 1 ? words(checks.find((f) => !f.ok)) : n + " things on this computer need attention";
  }

  /* ---------- the newest version ---------- */

  async function look(force) {
    if (looking) return;
    looking = true;
    if (built) drawUpdate();
    try { update = await api("/api/update" + (force ? "?force=1" : "")); } catch (e) { update = null; if (force) toast(e.message); }
    looking = false;
    $("update-mark").hidden = !(update && update.available);
    if (built) drawUpdate();
  }

  function updateClick() {
    if (!update || !update.available) { look(true); return; }
    confirmBox("Install Hyper Stack " + update.latest + "?", [
      h("p", null, "The window closes and opens again in a few seconds. Your sites keep running."),
    ], "Install", () => run("/api/update-install", {}));
  }

  function drawUpdate() {
    el.version.textContent = "Version " + (state.version || "");
    el.updateNote.textContent = looking ? "Checking..." : !update ? "Could not check for a newer version"
      : update.dev ? "Trial version. The newest release is " + update.latest : update.available ? update.latest + " is available" : "You have the newest one";
    el.update.textContent = update && update.available ? "Install" : "Check again";
    el.update.disabled = looking || busy();
  }

  /* ---------- keeping up ---------- */

  function draw() {
    if (!built || !state || $("settings").hidden) return;
    const off = busy() || !state.installed;
    el["s-login"].setAttribute("aria-checked", String(!!state.login_autostart));
    el["s-lan"].setAttribute("aria-checked", String(!!state.settings.lan_sites));
    el["s-lan"].disabled = off;
    if (document.activeElement !== el["s-theme"]) el["s-theme"].value = Theme.choice();
    el.www.textContent = state.www || "Not installed yet";
    el.xdebug.hidden = !state.xdebug_available;
    fill("php", state.settings.php);
    fill("ports", { http: state.settings.http_port, https: state.settings.https_port, mysql: state.settings.mysql_port });
    el.phpForm.hidden = el.portForm.hidden = !state.installed;
    el.fix.disabled = busy();
    buttons();
    drawUpdate();
  }

  return {
    draw, check, look,
    open() {
      if (!built) build();
      draw();
      drawChecks();
      check();
    },
  };
})();
