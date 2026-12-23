/* Day / night / automatic (follows the device). */
(function () {
  var root = document.documentElement, mq = matchMedia("(prefers-color-scheme: light)");
  var ORDER = ["auto", "light", "dark"], mode;
  try { mode = localStorage.getItem("theme"); } catch (e) {}
  if (ORDER.indexOf(mode) < 0) mode = "auto";
  function apply() {
    root.setAttribute("data-theme", mode === "auto" ? (mq.matches ? "light" : "dark") : mode);
    document.querySelectorAll(".theme-btn").forEach(function (b) {
      var name = b.getAttribute("data-" + mode);
      b.innerHTML = ICONS[mode] + "<span></span>";
      b.lastChild.textContent = name;
      b.title = name;
      b.setAttribute("aria-label", name);
    });
  }
  var S = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true">';
  var ICONS = {
    auto: S + '<circle cx="12" cy="12" r="9"/><path d="M12 3a9 9 0 0 1 0 18z" fill="currentColor"/></svg>',
    light: S + '<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M2 12h2M20 12h2M5 5l1.4 1.4M17.6 17.6L19 19M5 19l1.4-1.4M17.6 6.4L19 5"/></svg>',
    dark: S + '<path d="M20 14.5A8.5 8.5 0 0 1 9.5 4 8.5 8.5 0 1 0 20 14.5z"/></svg>'
  };
  apply(); // before the first paint
  document.addEventListener("DOMContentLoaded", function () {
    apply();
    var settings = document.getElementById("settings-nav"), dash = document.getElementById("engine");
    var tabs = document.querySelectorAll(".tabbar a"); // dashboard, settings
    if (tabs.length && (dash || settings)) tabs[settings ? 1 : 0].setAttribute("aria-current", "page");
  });
  mq.addEventListener("change", apply);
  document.addEventListener("click", function (e) {
    if (!e.target.closest(".theme-btn")) return;
    mode = ORDER[(ORDER.indexOf(mode) + 1) % 3];
    try { localStorage.setItem("theme", mode); } catch (e) {}
    apply();
  });
})();
