"use strict";
// The first install: the only page there is until Hyper Stack is installed.
const Setup = (() => {
  const JOB = "Install Hyper Stack";
  const mac = /mac/i.test(navigator.platform);
  // What the program says while it works on each part, in the order it does them.
  const STEPS = [
    ["Web server", /^(nginx|caddy)-/],
    ["MySQL", /^mysql-/],
    ["Composer and Node", /^(cacert|composer|node-)/],
    ["phpMyAdmin", /^phpmyadmin-/],
    ["PHP", /^php-/],
    ["Permission", /to trust the local certificate/],
    ["Database", /^(Preparing MySQL|Initializing MySQL)/],
  ];
  const PORTS = [["http", "HTTP"], ["https", "HTTPS"], ["mysql", "MySQL"]];
  let el = null;
  let on = false;
  let folder = "";   // chosen by the person; empty for the proposed one
  let failed = "";   // what went wrong before the operation began
  let started = false;

  const ours = () => !!job && job.title === JOB;
  const working = () => started || (ours() && busy());
  const where = () => (state.configured ? state.data_dir : folder || state.default_dir);

  function build() {
    el = { ports: {} };
    el.title = h("h1");
    el.text = h("p", { class: "quiet" });
    el.path = h("b");
    el.change = h("button", { type: "button", class: "btn", "data-key": "s-change", onclick: pick }, "Change");
    el.www = h("p", { class: "sub" });
    el.takenText = h("span");
    el.taken = h("div", { class: "note", role: "status" }, icon("M12 3a9 9 0 1 0 0 18 9 9 0 1 0 0-18M12 11v5M12 8h.01"), el.takenText);
    el.hints = {};
    for (const [id] of PORTS) {
      el.ports[id] = h("input", { id: "s-" + id, class: "field num", type: "number", min: 1, max: 65535, required: true, value: state.settings[id + "_port"] });
      el.hints[id] = h("span", { class: "hint" });
    }
    el.portsBox = h("div", { class: "ports" }, h("span", { class: "sub" }, "Ports"),
      ...PORTS.map(([id, name]) => h("div", { class: "row" }, h("label", { for: "s-" + id }, name, el.hints[id]), el.ports[id])));
    el.problem = h("p", { class: "problem", role: "alert" });
    el.go = h("button", { class: "btn main", "data-key": "s-go" });
    el.form = h("form", { onsubmit: send, novalidate: true },
      h("div", { class: "place" }, h("div", null, h("span", { class: "sub" }, "Folder"), el.path), el.change),
      el.www, el.taken, el.portsBox,
      h("p", { class: "quiet" }, (state.configured ? "" : "It downloads about 350 MB and needs 2 GB of free space. ") +
        (mac ? "macOS asks for your password once." : "Windows asks for permission once: choose Yes.")),
      el.problem, h("div", { class: "acts" }, el.go));
    el.steps = h("ol", { class: "steps" });
    el.log = h("pre", { tabindex: "0" });
    el.details = h("details", { class: "more" }, h("summary", null, "Details"), el.log);
    $("setup").replaceChildren(h("div", null, el.title, el.text, el.form, el.steps, el.details));
    propose();
  }

  // Another program may already use the usual ports.
  async function propose() {
    try {
      const p = await api("/api/install-ports");
      for (const [id] of PORTS) {
        el.ports[id].value = p[id];
        const was = state.settings[id + "_port"];
        const moved = String(p[id]) !== String(was);
        el.hints[id].textContent = moved ? was + " in use" : "";
        el.hints[id].hidden = !moved;
      }
      el.takenText.textContent = p.taken ? p.taken.join(". ") + ". Hyper Stack will use other ports, so both can run." : "";
      el.taken.hidden = !p.taken;
    } catch (_) { /* the usual ones stay, and the program checks them again */ }
  }

  function progress(text) {
    let at = 0, note = "";
    for (const line of text.split("\n")) {
      const m = /^\s*(Downloading|Unpacking) (.+)$/.exec(line);
      const pct = /^\s+(\S.*): (\d+)%$/.exec(line);
      const what = m ? m[2] : pct ? pct[1] : line.trim();
      const i = STEPS.findIndex(([, re]) => re.test(what));
      if (i < at) continue;
      at = i;
      note = m ? m[1] : pct ? `Downloading, ${pct[2]}%` : i === 5 ? (mac ? "Type your password in the window that opens" : "Choose Yes in the window that opens") : "Preparing";
    }
    return [at, note];
  }

  function paint() {
    const run = working();
    const error = failed || (ours() && job.status === "failed" ? job.error || "The install failed." : "");
    el.title.textContent = run ? "Installing Hyper Stack" : state.configured ? "The install did not finish" : "Set up Hyper Stack";
    el.text.textContent = run ? "This takes a few minutes. You can close this window and it goes on."
      : state.configured ? "Try again to go on. What is already downloaded is kept."
      : "PHP, MySQL and the other tools go into one folder, with a place in it for your projects.";
    el.form.hidden = run;
    el.steps.hidden = !run;
    const log = ours() && !(started && !busy()) ? job.log : "";
    el.details.hidden = !log || !(run || error);
    if (el.log.textContent !== log) {
      const end = el.log.scrollTop + el.log.clientHeight >= el.log.scrollHeight - 24;
      el.log.textContent = log;
      if (end) el.log.scrollTop = el.log.scrollHeight;
    }
    el.path.textContent = where();
    el.www.textContent = "Your projects go in " + where() + (mac ? "/" : "\\") + "www";
    el.change.hidden = state.configured;
    el.problem.textContent = error;
    el.problem.hidden = !error;
    el.go.textContent = state.configured ? "Try again" : "Install";
    el.go.disabled = busy();
    if (!run) return;
    const [at, note] = progress(log);
    if (el.steps.dataset.at === at + note) return;
    el.steps.dataset.at = at + note;
    el.steps.replaceChildren(...STEPS.map(([name], i) => h("li", { class: i < at ? "done" : i === at ? "now" : null, "aria-current": i === at ? "step" : null },
      i < at ? icon("M5 12.5l4.5 4.5L19 7.5") : h("span", { class: "dot" }), h("span", null, name, i < at && h("span", { class: "sr" }, ", done")),
      i === at && h("span", { class: "sub" }, note || "Starting"))));
  }

  async function pick() {
    failed = "";
    el.change.disabled = true;
    try {
      const { path } = await api("/api/install-folder", {});
      if (path) folder = path;
    } catch (e) { failed = e.message; }
    el.change.disabled = false;
    paint();
  }

  async function send(e) {
    e.preventDefault();
    const bad = PORTS.find(([id]) => !el.ports[id].checkValidity());
    if (bad) {
      failed = `The ${bad[1]} port must be a number between 1 and 65535.`;
      paint();
      el.ports[bad[0]].focus();
      return;
    }
    failed = "";
    if (started) return;
    started = true;
    paint();
    try {
      await api("/api/install", { dir: where(), ...Object.fromEntries(PORTS.map(([id]) => [id, +el.ports[id].value])) });
      watch.expect = true;
      await watch();
    } catch (err) {
      failed = err.message;
    }
    started = false;
    draw();
  }

  return {
    // Draws the page and tells whether it is the one to show.
    draw() {
      const was = on;
      on = !state.installed || working();
      document.body.classList.toggle("fresh", on);
      $("setup").hidden = !on;
      if (on) {
        if (!el) build();
        paint();
      } else if (was) {
        el = null;
        go("");
      }
      return on;
    },
    title: () => el.title.textContent,
  };
})();
