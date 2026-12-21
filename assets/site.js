/* Progressive enhancement only: without this file every panel is visible,
   the navigation is a plain list, and commands can be selected by hand. */
(function () {
  "use strict";

  /* Tabs: arrow keys, Home and End move between them. */
  document.querySelectorAll("[data-tabs]").forEach(function (group) {
    var tabs = Array.prototype.slice.call(group.querySelectorAll('[role="tab"]'));
    function select(tab, focus) {
      tabs.forEach(function (t) {
        var on = t === tab;
        t.setAttribute("aria-selected", String(on));
        t.tabIndex = on ? 0 : -1;
        document.getElementById(t.getAttribute("aria-controls")).hidden = !on;
      });
      if (focus) tab.focus();
    }
    tabs.forEach(function (tab, i) {
      tab.addEventListener("click", function () { select(tab); });
      tab.addEventListener("keydown", function (e) {
        var to = { ArrowRight: i + 1, ArrowLeft: i - 1, Home: 0, End: tabs.length - 1 }[e.key];
        if (to === undefined) return;
        e.preventDefault();
        select(tabs[(to + tabs.length) % tabs.length], true);
      });
    });
    var win = /Windows/.test(navigator.userAgent) && group.querySelector('[data-os="win"]');
    select(win || tabs[0]);
  });

  /* Small-screen menu. */
  var toggle = document.querySelector(".nav-toggle");
  var nav = document.getElementById("site-nav");
  function menu(open) {
    toggle.setAttribute("aria-expanded", String(open));
    nav.classList.toggle("open", open);
  }
  toggle.addEventListener("click", function () { menu(toggle.getAttribute("aria-expanded") !== "true"); });
  nav.addEventListener("click", function (e) { if (e.target.closest("a")) menu(false); });
  document.addEventListener("keydown", function (e) {
    if (e.key === "Escape" && nav.classList.contains("open")) { menu(false); toggle.focus(); }
  });
  document.addEventListener("click", function (e) {
    if (!e.target.closest(".site-header")) menu(false);
  });

  /* Expand or collapse every capability group. */
  var all = document.querySelector(".expand-all");
  var groups = Array.prototype.slice.call(document.querySelectorAll("details.feat-group"));
  function label() {
    var open = groups.every(function (d) { return d.open; });
    all.textContent = open ? "Collapse all" : "Expand all";
    all.setAttribute("aria-expanded", String(open));
  }
  all.addEventListener("click", function () {
    var open = !groups.every(function (d) { return d.open; });
    groups.forEach(function (d) { d.open = open; });
    label();
  });
  groups.forEach(function (d) { d.addEventListener("toggle", label); });

  /* A link into a collapsed section opens it first. */
  function reveal() {
    var el = location.hash.length > 1 && document.getElementById(decodeURIComponent(location.hash.slice(1)));
    var box = el && el.closest("details:not([open])");
    if (box) { box.open = true; el.scrollIntoView(); }
  }
  window.addEventListener("hashchange", reveal);
  reveal();

  /* Copy buttons, with a selection fallback. A failure never claims success. */
  document.querySelectorAll(".copy").forEach(function (btn) {
    if (!btn.hasAttribute("aria-label")) btn.setAttribute("aria-label", "Copy command: " + btn.dataset.copy);
    btn.addEventListener("click", async function () {
      var text = btn.dataset.copy;
      var copied = false;
      try {
        if (navigator.clipboard && window.isSecureContext) {
          await navigator.clipboard.writeText(text);
          copied = true;
        }
      } catch (error) { /* Try the local selection fallback below. */ }
      if (!copied) {
        var ta = document.createElement("textarea");
        ta.value = text;
        ta.setAttribute("readonly", "");
        ta.style.position = "fixed";
        ta.style.left = "-9999px";
        document.body.appendChild(ta);
        ta.select();
        try { copied = document.execCommand("copy"); } catch (error) { copied = false; }
        ta.remove();
        btn.focus({ preventScroll: true });
      }
      btn.textContent = copied ? "copied" : "select text";
      btn.classList.toggle("done", copied);
      document.getElementById("copy-status").textContent = copied ? "Command copied." : "Copy unavailable. Select and copy the command text.";
      setTimeout(function () { btn.textContent = "copy"; btn.classList.remove("done"); }, 2000);
    });
  });
})();
