"use strict";
// Runs before the page is drawn, so a dark window never flashes white.
// choice.js, from the program, has set window.savedTheme.
const Theme = (() => {
  const system = matchMedia("(prefers-color-scheme: dark)");
  let choice = window.savedTheme || ""; // "light", "dark", or "" for the same as the system
  const isDark = () => choice === "dark" || (choice !== "light" && system.matches);
  // The native window around this page colors its title bar to match.
  function tell(msg) {
    if (window.chrome && window.chrome.webview) window.chrome.webview.postMessage(msg);
    else if (window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.hyper) window.webkit.messageHandlers.hyper.postMessage(msg);
  }
  const listeners = [];
  function apply() {
    document.documentElement.dataset.theme = isDark() ? "dark" : "light";
    tell("theme:" + (isDark() ? "dark" : "light") + (choice ? "" : ":system"));
    listeners.forEach((f) => f());
  }
  function set(t) {
    choice = t;
    apply();
    fetch("/api/appearance", { method: "POST", headers: { "Content-Type": "application/json", "X-Hyper": "1" }, body: JSON.stringify({ theme: t }) }).catch(() => { /* it just does not last */ });
  }
  system.addEventListener("change", apply);
  apply();
  return {
    isDark, tell, set,
    choice: () => choice,
    // Takes over what was chosen in another window since this one was drawn.
    async sync() {
      const m = /savedTheme\s*=\s*"(\w*)"/.exec(await fetch("choice.js").then((r) => r.text()).catch(() => ""));
      if (m && m[1] !== choice) { choice = m[1]; apply(); }
    },
    onChange: (f) => listeners.push(f),
    // Choosing what the system already uses goes back to following it.
    flip: () => set(isDark() === system.matches ? (isDark() ? "light" : "dark") : ""),
  };
})();
