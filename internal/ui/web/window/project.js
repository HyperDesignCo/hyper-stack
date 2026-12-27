"use strict";
// The page of one project. window.js owns the state, the running operation and
// the helpers used here (h, api, run, toast, confirmBox).
const Project = (() => {
  const TOOLS = [
    ["editor", "Editor", "M8 7l-5 5 5 5M16 7l5 5-5 5M13.5 5l-3 14"],
    ["terminal", "Terminal", "M3 5h18v14H3zM7 9.5l3 2.5-3 2.5M12.5 15H17"],
    ["folder", "Folder", "M3 6h6l2 2.5h10V19H3z"],
    ["database", "Database", "M4 6c0-4 16-4 16 0s-16 4-16 0v12c0 4 16 4 16 0V6M4 12c0 4 16 4 16 0"],
    ["mail", "Mail", "M3 6h18v13H3zM3 7l9 7 9-7"],
    ["share", "Share", "M12 15V3M7.5 7L12 3l4.5 4M5 12v8h14v-8"],
  ];
  const TABS = [["overview", "Overview"], ["database", "Database"], ["logs", "Logs"]];
  const NEVER = "Start the project once first";

  let root = "";       // the project's folder: a name can belong to two folders
  let tab = "overview";
  let snaps = null;    // null while they load
  let sources = null, source = "", lines = null;
  let drawn = "";
  let pairing = "";    // the project whose devices to help once it is shared
  const opened = new Set(); // log lines whose details are open

  const site = () => state && state.sites.find((s) => s.root === root);

  /* ---------- small pieces ---------- */

  const btn = (key, text, onclick, more) => h("button", { class: "btn", "data-key": key, onclick, ...more }, text);
  const row = (name, note, control) => h("div", { class: "row" }, h("span", null, name, note && h("span", { class: "sub" }, note)), control);
  const flip = (key, name, on, disabled, onclick) => h("button", { class: "switch", role: "switch", "data-key": key, "aria-checked": String(on), "aria-label": name, disabled, onclick }, h("span"));

  const pad = (n) => String(n).padStart(2, "0");
  function day(d) {
    const days = Math.round((new Date().setHours(0, 0, 0, 0) - new Date(d).setHours(0, 0, 0, 0)) / 864e5);
    if (days === 0) return "Today";
    if (days === 1) return "Yesterday";
    return d.toLocaleDateString("en-GB", { day: "numeric", month: "long", year: d.getFullYear() === new Date().getFullYear() ? undefined : "numeric" });
  }
  const when = (d) => `${day(d)}, ${pad(d.getHours())}:${pad(d.getMinutes())}`;
  const size = (n) => n >= 1 << 30 ? (n / (1 << 30)).toFixed(1) + " GB" : n >= 1 << 20 ? (n / (1 << 20)).toFixed(1) + " MB" : Math.max(1, Math.round(n / 1024)) + " KB";
  const label = (s) => s.label === "before-restore" ? "Saved before a restore" : s.label ? s.label[0].toUpperCase() + s.label.slice(1).replace(/-/g, " ") : "Snapshot";

  function listOpen(select) {
    try { return select.matches(":open"); } catch (_) { return false; } // an older WebKit, where the list is a menu of its own
  }

  /* ---------- actions ---------- */

  const send = (path, body) => api(path, body).catch((e) => toast(e.message));

  function copy(text) {
    navigator.clipboard.writeText(text).then(() => toast("Copied " + text), () => toast(text));
  }

  function use(tool, s) {
    if (tool === "database") return run("/api/db-open", { name: s.name }, "");
    if (tool === "mail") return run("/api/mail", {}, "");
    if (tool === "share") return share(s);
    return send("/api/project-tool", { root: s.root, tool });
  }

  function share(s) {
    const about = {
      network: [
        h("p", null, "Everyone works on the same site and the same database. It stays open until you stop sharing it, whenever the project runs."),
        h("p", { class: "sub" }, "Anyone on this network can open it, so use it only on a network you trust. Your other projects and phpMyAdmin stay on this computer."),
      ],
      internet: [
        h("p", null, "Anyone who has the address can open the site until you stop sharing it or stop the project."),
        h("p", { class: "sub" }, "No account is needed. The first time downloads about 40 MB."),
      ],
    };
    const text = h("div", { "aria-live": "polite" });
    let where = s.network && !s.share_url ? "internet" : "network";
    const option = (id, name, note) => h("label", { class: "check choice" },
      h("input", { type: "radio", name: "where", checked: id === where, onchange: () => { where = id; text.replaceChildren(...about[id]); } }),
      h("span", null, name, h("span", { class: "sub" }, note)));
    text.replaceChildren(...about[where]);
    confirmBox("Share " + s.name, [
      option("network", "On this network", "Phones and computers here open it at " + s.network_url),
      option("internet", "On the internet", "Cloudflare gives it a temporary public address, for someone elsewhere"),
      text,
    ], "Share", () => {
      if (where === "internet") return run("/api/share", { name: s.name }, "");
      return run("/api/share", { name: s.name, network: true }, "").then(() => { pairing = s.name; draw(); });
    });
    $("ask-body").querySelector(":checked").focus();
  }

  const stopSharing = (s, network) => run("/api/share", { name: s.name, network, stop: true }, "");

  // The code and the steps for a phone or another computer.
  async function device(s) {
    let code;
    try { code = await api("/api/share-code?name=" + encodeURIComponent(s.name)); } catch (e) { return toast(e.message); }
    const picture = icon(code.path);
    picture.setAttribute("viewBox", `0 0 ${code.size} ${code.size}`);
    picture.setAttribute("role", "img");
    picture.setAttribute("aria-label", "QR code for " + code.url);
    picture.removeAttribute("aria-hidden");
    const step = (name, note) => h("li", null, h("span", null, name, h("span", { class: "sub" }, note)));
    $("device-body").replaceChildren(h("div", { class: "code-box" }, picture), h("ol", null,
      step("Join the same network", "The device must be on this network, not a guest one"),
      step("Scan the code", "Or type " + code.url + " in the browser"),
      step("Install the certificate, once per device", "The page that opens shows how. Without it the browser warns first, and you can still continue")));
    $("device-copy").onclick = () => copy(code.url);
    if (!$("ask").open && !$("device").open) $("device").showModal();
    $("device-done").focus();
  }

  // One line per way it is shared.
  function shared(s) {
    const line = (id, text, url, network) => h("div", { class: "shared" }, h("span", null, text + " ", h("b", null, url)),
      h("div", { class: "acts" }, btn("copy " + id, "Copy", () => copy(url), { class: "btn small" }),
        network && btn("device", "Connect a device", () => device(s), { class: "btn small" }),
        btn("stop " + id, "Stop sharing", () => stopSharing(s, network), { class: "btn small", disabled: busy() })));
    return [
      s.network && line("network", s.online ? "Anyone on this network can open it at" : "When it runs, anyone on this network can open it at", s.network_url, true),
      s.share_url && line("share", "Anyone on the internet can open it at", s.share_url, false),
    ].filter(Boolean);
  }

  function snapshot(s) {
    const input = h("input", { type: "text", class: "field", id: "snap-label", maxlength: "40", placeholder: "Before the payment update", autocomplete: "off" });
    confirmBox("Take a snapshot of " + s.database, [
      h("p", null, "It saves a copy of the database that you can go back to."),
      h("label", { for: "snap-label" }, "Name (optional, English letters and numbers)"), input,
    ], "Take snapshot", () => run("/api/snapshot", { name: s.name, label: input.value.trim() }, ""));
  }

  function restore(s, snap) {
    confirmBox("Restore " + s.database + "?", [
      h("p", null, `The database goes back to "${label(snap)}" from ${when(new Date(snap.created))}.`),
      h("p", { class: "sub" }, "What is in it now is saved as a snapshot first, so you can undo this."),
    ], "Restore", () => run("/api/snapshot", { name: s.name, restore: snap.name }, ""));
  }

  function drop(s, snap) {
    confirmBox("Delete this snapshot?", [
      h("p", null, `"${label(snap)}" from ${when(new Date(snap.created))} is deleted for good. The database itself does not change.`),
    ], "Delete", async () => { await send("/api/snapshot", { name: s.name, delete: snap.name }); load(); });
  }

  async function importFile(s) {
    let path = "";
    try { path = (await api("/api/pick-file", {})).path; } catch (e) { toast(e.message); }
    if (!path) return;
    const fresh = h("input", { type: "checkbox" });
    confirmBox("Import into " + s.database + "?", [
      h("p", { class: "path" }, path),
      h("label", { class: "check" }, fresh, h("span", null, "Delete the current tables first", h("span", { class: "sub" }, "Choose this if an earlier import stopped half way. A backup is saved before."))),
    ], "Import", () => run("/api/import", { name: s.name, path, fresh: fresh.checked }, ""));
  }

  async function autostart(s) {
    await send("/api/project-autostart", { path: s.root, enabled: !s.autostart });
    refresh();
  }

  function remove(s) {
    const bin = /mac/i.test(navigator.platform) ? "Trash" : "Recycle Bin";
    const choice = (text, note) => {
      const input = h("input", { type: "checkbox" });
      return [input, h("label", { class: "check" }, input, h("span", null, text, h("span", { class: "sub" }, note)))];
    };
    const [folder, folderRow] = choice("Move its folder to the " + bin, s.root);
    const [db, dbRow] = choice("Delete its database", s.database + ". A snapshot of it is saved first.");
    confirmBox("Remove " + s.name + "?", [
      h("p", null, "It stops and leaves the list. Its files and database stay on this computer unless you choose to delete them."),
      s.root_exists && folderRow, !s.discovered && dbRow,
      h("p", { class: "sub" }, "If its folder stays, you can bring it back with Add project, From this computer."),
    ].filter(Boolean), "Remove", () => run("/api/remove", { root: s.root, folder: folder.checked, database: db.checked }, ""));
  }

  /* ---------- drawing ---------- */

  function header(s) {
    const [, word] = status(s);
    const moving = busy() && working === s.name;
    return h("header", null,
      h("div", { class: "head" }, h("h1", null, s.name),
        h("div", { class: "address" }, h("span", { class: "state" }, dot(status(s)[0]), word), h("span", null, host(s)),
          h("button", { class: "link", "data-key": "copy", disabled: !s.domain, onclick: () => copy(s.url) }, "Copy address"))),
      h("div", { class: "acts" },
        moving ? btn("flip", word, null, { disabled: true })
        : s.online ? [
          btn("flip", "Stop", () => run("/api/stop", { name: s.name }, s.name), { disabled: busy() }),
          btn("open", "Open site", () => open({ name: s.name }), { class: "btn main" }),
        ] : btn("flip", "Start", () => run("/api/up", { path: s.root }, s.name), { class: "btn main", disabled: busy() || !s.root_exists || !!s.error })));
  }

  // Why a tool cannot be used now, or "".
  function blocked(tool, s) {
    if (tool === "editor") return !s.root_exists ? "The folder is missing" : state.editor ? "" : "No code editor was found on this computer";
    if (tool === "terminal" || tool === "folder") return s.root_exists ? "" : "The folder is missing";
    if (busy()) return "Wait for the current operation";
    if (tool === "database" && s.discovered) return NEVER;
    if (tool === "share" && !s.online) return "Start the project to share it";
    return "";
  }
  const does = (tool) => ({
    editor: "Open in " + state.editor, terminal: "Open a terminal with the project's PHP", folder: "Open the project folder",
    database: "Open the database in phpMyAdmin", mail: "Open the mail the projects sent", share: "Let other people or devices open the project",
  })[tool];

  function overview(s) {
    const uses = ["MySQL", ...s.services.map((x) => ({ redis: "Redis", mailpit: "Mailpit" })[x] || x)].join(", ");
    const php = h("select", { class: "field", "data-key": "php", "aria-label": "PHP version", disabled: busy() || !!s.error || !s.root_exists,
      onchange: (e) => run("/api/php", { path: s.root, version: e.target.value }, "") },
    ...state.php_versions.map((v) => h("option", { value: v, selected: v === s.php }, v)));
    const last = snaps && snaps[0];
    return h("div", { class: "cols" },
      h("div", null,
        row("PHP version", "", php),
        row("Start when I sign in", state.login_autostart ? "" : "Also needs Hyper Stack to start when you sign in",
          flip("auto", "Start when I sign in", s.autostart, !!s.error || !s.root_exists, () => autostart(s))),
        row("Uses", "", h("span", { class: "value" }, uses)),
        row("Database", "", h("span", { class: "value code" }, s.database))),
      h("div", null,
        ...s.background.map((b) => row(b.title,
          b.missing ? b.missing : s.discovered ? NEVER : b.on && s.online && !b.running ? "Stopped by itself. See Logs"
            : { queue: "Runs queued jobs in the background", schedule: "Runs scheduled tasks every minute" }[b.key],
          flip("bg " + b.key, b.title, b.on, busy() || s.discovered || !!b.missing && !b.on, () => run("/api/background", { name: s.name, task: b.key, enabled: !b.on }, "")))),
        ...s.workers.filter((w) => w.own).map((w) => row(h("span", { class: "code" }, w.command), "From hyper.json", h("span", { class: "value" }, w.running ? "Running" : "Stopped"))),
        row("Last snapshot", s.discovered ? NEVER : !snaps ? "Loading..." : last ? when(new Date(last.created)) : "None yet",
          btn("snap", "Take snapshot", () => snapshot(s), { class: "btn small", disabled: busy() || s.discovered })),
        row("Remove from Hyper Stack", "You choose what happens to its files",
          btn("remove", "Remove project", () => remove(s), { class: "btn small", disabled: busy() }))));
  }

  function database(s) {
    const off = busy() || s.discovered;
    return h("div", null,
      h("div", { class: "acts wrap" },
        btn("pma", "Open phpMyAdmin", () => use("database", s), { disabled: off }),
        btn("import", "Import a .sql file", () => importFile(s), { disabled: off }),
        btn("snap", "Take snapshot", () => snapshot(s), { disabled: off })),
      h("h2", null, "Snapshots"),
      s.discovered ? h("p", { class: "quiet" }, NEVER + ".")
      : !snaps ? h("p", { class: "quiet" }, "Loading...")
      : !snaps.length ? h("p", { class: "quiet" }, "No snapshots yet. Take one before a migration or an import, to go back to it in one click.")
      : h("div", null, ...snaps.map((x) => row(label(x), `${when(new Date(x.created))}, ${size(x.size)}`, h("div", { class: "acts" },
        btn("del " + x.name, "Delete", () => drop(s, x), { class: "btn small bare", disabled: busy() }),
        btn("res " + x.name, "Restore", () => restore(s, x), { class: "btn small", disabled: busy() }))))));
  }

  function logs() {
    if (!sources) return h("p", { class: "quiet" }, "Loading...");
    if (!sources.length) return h("p", { class: "quiet" }, "Nothing here yet. Requests and errors appear after you open the site.");
    const today = new Date();
    const date = `${today.getFullYear()}-${pad(today.getMonth() + 1)}-${pad(today.getDate())}`;
    return h("div", null,
      h("div", { class: "bar" },
        h("select", { class: "field", "data-key": "source", "aria-label": "Log", onchange: (e) => { source = e.target.value; lines = null; opened.clear(); redraw(); load(); } },
          ...sources.map((x) => h("option", { value: x.id, selected: x.id === source }, x.name))),
        h("span", { class: "sub" }, "Newest first")),
      !lines ? h("p", { class: "quiet" }, "Loading...")
      : !lines.length ? h("p", { class: "quiet" }, "Nothing here yet.")
      : h("div", { class: "log" }, ...lines.map((l) => {
        const at = (l.at || "").startsWith(date) ? l.at.slice(11) : l.at ? new Date(l.at.replace(" ", "T")).toLocaleDateString("en-GB", { day: "numeric", month: "short" }) + " " + l.at.slice(11, 16) : "";
        const text = [l.at && h("time", { datetime: l.at, title: l.at }, at), h("span", { class: l.bad ? "bad" : null }, l.text)];
        if (!l.more) return h("div", null, ...text);
        const id = l.at + l.text;
        return h("details", { open: opened.has(id), ontoggle: (e) => { if (e.target.open) opened.add(id); else opened.delete(id); } },
          h("summary", { "data-key": "line " + id }, ...text), h("pre", { tabindex: "0" }, l.more));
      })));
  }

  function draw() {
    const s = site();
    if (!s) return;
    if (pairing === s.name && !busy()) {
      pairing = "";
      if (s.network) device(s);
    }
    const key = JSON.stringify([s, busy(), working, tab, snaps, sources, source, lines, state.editor, state.php_versions, state.login_autostart]);
    if (key === drawn) return;
    // Redrawing would close an open list or lose the text being selected.
    const active = document.activeElement;
    if (drawn && active && active.tagName === "SELECT" && $("project").contains(active) && listOpen(active)) return;
    const picked = getSelection();
    if (drawn && tab === "logs" && !picked.isCollapsed && $("project").contains(picked.anchorNode)) return;
    drawn = key;
    keepFocus(() => $("project").replaceChildren(
      header(s),
      s.error || !s.root_exists ? h("p", { class: "problem", role: "status" }, s.error || "The folder " + s.root + " is missing.") : "",
      s.needs_packages && !s.error ? h("div", { class: "missing" }, h("span", null, "Its packages are not installed", h("span", { class: "sub" }, " (composer install)")),
        btn("packages", "Install them", () => run("/api/add", { kind: "folder", path: s.root }, s.name), { class: "btn small", disabled: busy() })) : "",
      ...shared(s),
      h("div", { class: "tools" }, ...TOOLS.map(([id, name, d]) => {
        const why = blocked(id, s);
        return h("button", { "data-key": "tool " + id, title: why || does(id), disabled: !!why, onclick: () => use(id, s) }, icon(d), name);
      })),
      h("div", { class: "tabs", role: "tablist" }, ...TABS.map(([id, name]) => h("button", { role: "tab", id: "tab-" + id, "data-key": "tab " + id,
        "aria-selected": String(id === tab), "aria-controls": "panel", tabindex: id === tab ? "0" : "-1", onclick: () => show(id), onkeydown: arrows }, name))),
      h("div", { id: "panel", role: "tabpanel", "aria-labelledby": "tab-" + tab }, { overview, database, logs }[tab](s))));
  }
  function redraw() { drawn = ""; draw(); }

  function arrows(e) {
    const step = { ArrowRight: 1, ArrowLeft: -1 }[e.key];
    if (!step) return;
    e.preventDefault();
    const i = TABS.findIndex(([id]) => id === tab);
    show(TABS[(i + step + TABS.length) % TABS.length][0]);
    $("tab-" + tab).focus();
  }

  /* ---------- loading what the state does not carry ---------- */

  async function load() {
    const s = site();
    if (!s) return;
    const asked = root, wanted = tab;
    const same = () => root === asked && tab === wanted;
    try {
      if (tab !== "logs") {
        const list = s.discovered ? [] : await api("/api/snapshots?name=" + encodeURIComponent(s.name));
        if (same()) snaps = list;
      } else {
        const q = "?root=" + encodeURIComponent(asked);
        const list = await api("/api/project-logs" + q);
        if (!same()) return;
        sources = list;
        if (!list.some((x) => x.id === source)) { source = list.length ? list[0].id : ""; lines = null; }
        const id = source;
        const got = id ? await api("/api/project-log" + q + "&id=" + encodeURIComponent(id)) : [];
        if (same() && source === id) lines = got;
      }
    } catch (e) {
      if (same()) toast(e.message);
    }
    draw();
  }

  function show(id) {
    tab = id;
    redraw();
    load();
  }

  return {
    draw, load,
    get root() { return root; },
    get tab() { return tab; },
    open(folder) {
      root = folder;
      tab = "overview";
      snaps = sources = lines = null;
      source = drawn = "";
      opened.clear();
      if (!folder) { $("project").replaceChildren(); return; }
      draw();
      load();
    },
  };
})();
