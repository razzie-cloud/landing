// Match Gateway's anchor cue while retaining native navigation and history.
(() => {
  let highlighted, timeout;
  function hashTarget() {
    try {
      const target = document.getElementById(decodeURIComponent(location.hash.slice(1)));
      return target?.matches("[data-navigation-target]") ? target : null;
    } catch { return null; }
  }
  function highlight(target) {
    clearTimeout(timeout);
    highlighted?.classList.remove("navigation-highlight");
    highlighted = null;
    if (!target) return;
    // Restart the cue even when the same anchor is already selected.
    void target.offsetWidth;
    target.classList.add("navigation-highlight");
    highlighted = target;
    timeout = setTimeout(() => {
      target.classList.remove("navigation-highlight");
      highlighted = null;
    }, 1500);
  }
  document.addEventListener("DOMContentLoaded", () => highlight(hashTarget()));
  window.addEventListener("hashchange", () => highlight(hashTarget()));
  document.addEventListener("click", event => {
    const link = event.target.closest("a[href]");
    if (!link || event.defaultPrevented || event.button !== 0 || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey || (link.target && link.target !== "_self")) return;
    if (link.origin === location.origin && link.pathname === location.pathname && link.search === location.search && link.hash && link.hash === location.hash) highlight(hashTarget());
  });
})();
