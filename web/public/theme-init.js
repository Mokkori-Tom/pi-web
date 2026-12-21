// Resolve the theme before first paint so there is no flash. The theme
// store keeps data-theme in sync afterwards. A file rather than an inline
// script so the CSP can stay at script-src 'self'.
(function () {
  var saved = null;
  try {
    saved = localStorage.getItem("pi-web:theme");
  } catch (e) {}
  var dark =
    saved === "dark" ||
    (saved !== "light" && matchMedia("(prefers-color-scheme: dark)").matches);
  document.documentElement.setAttribute("data-theme", dark ? "dark" : "light");
})();
