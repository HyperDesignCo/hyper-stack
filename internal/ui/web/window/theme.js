"use strict";
// Runs before the page is drawn, so a dark window never flashes white.
const Theme = (() => {
  const system = matchMedia("(prefers-color-scheme: dark)");
  const saved = () => { try { return localStorage.getItem("theme"); } catch (_) { return null; } };
  const isDark = () => { const t = saved(); return t === "dark" || (t !== "light" && system.matches); };
  // The native window around this page colors its title bar to match.
  function tell(msg) {
    if (window.chrome && window.chrome.webview) window.chrome.webview.postMessage(msg);
    else if (window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.hyper) window.webkit.messageHandlers.hyper.postMessage(msg);
  }
  const listeners = [];
  function apply() {
    document.documentElement.dataset.theme = isDark() ? "dark" : "light";
    tell("theme:" + (isDark() ? "dark" : "light") + (saved() ? "" : ":system"));
    listeners.forEach((f) => f());
  }
  system.addEventListener("change", apply);
  apply();
  return {
    isDark, tell,
    onChange: (f) => listeners.push(f),
    // Choosing what the system already uses goes back to following it.
    flip() {
      const dark = !isDark();
      try {
        if (dark === system.matches) localStorage.removeItem("theme");
        else localStorage.setItem("theme", dark ? "dark" : "light");
      } catch (_) { /* the choice just does not last */ }
      apply();
    },
  };
})();
