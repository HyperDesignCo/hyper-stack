"use strict";
// The page that adds a project: from Git, a new Laravel, or a folder that is
// already on this computer.
const Add = (() => {
  const KINDS = [
    ["git", "From Git", "Download a repository"],
    ["laravel", "New Laravel", "Start an empty project"],
    ["folder", "A folder", "Already on this computer"],
  ];
  let kind = "git";
  let chosen = null;   // what the chosen folder holds
  let waiting = null;  // the project being added: { folder } or { root }
  let named = false;   // the person typed a name of their own
  let el = null;

  const line = (id, label, input, note) => h("div", { class: "ask" }, h("label", { for: id }, label), input, note || null);

  function build() {
    el = {};
    el.kinds = h("div", { class: "kinds", role: "radiogroup", "aria-label": "Where the project comes from" }, ...KINDS.map(([id, name, note]) =>
      h("label", null, h("input", { type: "radio", name: "kind", value: id, checked: id === kind, onchange: () => { kind = id; problem(""); paint(); } }),
        h("span", null, h("b", null, name), h("span", { class: "sub" }, note)))));
    const text = { type: "text", class: "field", autocomplete: "off", spellcheck: "false" };
    el.url = h("input", { id: "a-url", ...text, placeholder: "https://github.com/team/shop.git", oninput: () => { if (!named) el.name.value = nameOf(el.url.value); problem(""); paint(); } });
    el.name = h("input", { id: "a-name", ...text, "aria-describedby": "a-where", oninput: () => { named = !!el.name.value; problem(""); paint(); } });
    el.where = h("p", { class: "sub", id: "a-where" });
    el.pick = h("button", { type: "button", class: "btn", id: "a-pick", onclick: pick }, "Choose the folder");
    el.found = h("div", { class: "found" });
    el.tables = h("input", { type: "checkbox", checked: true });
    el.urlLine = line("a-url", "Repository address", el.url);
    el.nameLine = line("a-name", "Folder name", el.name, el.where);
    el.pickLine = h("div", { class: "ask" }, el.pick, el.found);
    el.tablesLine = h("label", { class: "check" }, el.tables, h("span", null, "Create its tables", h("span", { class: "sub" }, "For a Laravel project, and only if its database is empty. Turn it off if you will import a .sql file.")));
    el.note = h("p", { class: "quiet" });
    el.problem = h("p", { class: "problem", role: "alert" });
    el.go = h("button", { class: "btn main" }, "Add project");
    $("add").replaceChildren(h("header", null, h("h1", null, "Add a project")),
      h("form", { onsubmit: send }, el.kinds, el.urlLine, el.pickLine, el.nameLine, el.tablesLine, el.note, el.problem, h("div", { class: "acts" }, el.go)));
  }

  const nameOf = (address) => (address.trim().replace(/[/\\]+$/, "").split(/[/:\\]/).pop() || "").replace(/\.git$/i, "").replace(/[^A-Za-z0-9._-]+/g, "-");
  const slug = (name) => name.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "");
  function problem(text) { el.problem.textContent = text; el.problem.hidden = !text; }

  function paint() {
    if (!el) return;
    el.urlLine.hidden = kind !== "git";
    el.nameLine.hidden = kind === "folder";
    el.pickLine.hidden = kind !== "folder";
    el.tablesLine.hidden = kind === "laravel";
    const name = el.name.value.trim();
    el.where.textContent = slug(name) ? `Its address will be ${slug(name)}.test` : "Its address comes from this name";
    el.found.replaceChildren(...(!chosen ? [] : [h("b", null, chosen.name), h("span", { class: "sub" }, chosen.root),
      h("span", { class: "sub" }, `${chosen.domain}, PHP ${chosen.php}, database ${chosen.database}`)]));
    el.note.textContent = kind === "laravel" ? "Installs the newest Laravel with its tables. It takes a few minutes the first time."
      : kind === "git" ? "Also installs the project's packages and prepares its .env file. Packages can run code on this computer, so add only repositories you trust."
      : "The folder stays where it is. If its packages are missing they are installed, and packages can run code on this computer.";
    const ready = kind === "folder" ? !!chosen : !!name && (kind === "laravel" || !!el.url.value.trim());
    el.go.disabled = busy() || !state || !state.installed || !ready;
    el.pick.disabled = busy();
  }

  async function pick() {
    el.pick.disabled = true;
    try {
      const { path } = await api("/api/pick-folder", {});
      if (path) { problem(""); chosen = await api("/api/inspect", { path }); }
    } catch (e) { chosen = null; problem(e.message); }
    paint();
  }

  async function send(e) {
    e.preventDefault();
    problem("");
    const folder = el.name.value.trim();
    waiting = kind === "folder" ? { root: chosen.root } : { folder };
    try {
      await api("/api/add", { kind, url: el.url.value.trim(), folder, path: chosen ? chosen.root : "", tables: el.tables.checked });
      watch.expect = true;
      await watch();
    } catch (err) {
      waiting = null;
      problem(err.message);
    }
    paint();
  }

  return {
    open() {
      if (!el) build();
      problem("");
      paint();
      el.kinds.querySelector("input:checked").focus();
    },
    draw: () => { if (el && !$("add").hidden) paint(); },
    // The operation ended. The project's own page is the place to go on from,
    // also when something is left to do.
    ended() {
      const was = waiting;
      waiting = null;
      if (!was) return;
      const here = !$("add").hidden;
      const s = state.sites.find((x) => (was.root ? x.root === was.root : x.root.split(/[/\\]/).pop() === was.folder));
      if (!s) { if (here) problem(job.error || "The project was not added."); return; }
      el = chosen = null; // an empty form the next time
      named = false;
      if (here) go(s.root);
      // Its own setup commands are shown for a yes before they run.
      if (job.status === "done" && !s.online && !s.error) run("/api/up", { path: s.root }, s.name);
    },
  };
})();
