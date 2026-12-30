(() => {
  const key = "petits-plats-theme";
  const media = window.matchMedia("(prefers-color-scheme: dark)");
  let preference = null;
  try {
    const saved = localStorage.getItem(key);
    if (saved === "light" || saved === "dark") preference = saved;
  } catch (error) {
    console.warn("Could not read the theme preference.", error);
  }

  function applyTheme() {
    const dark = preference ? preference === "dark" : media.matches;
    document.documentElement.dataset.theme = dark ? "dark" : "light";
    const button = document.querySelector("#theme-toggle");
    if (button) {
      const label = `Switch to ${dark ? "light" : "dark"} theme`;
      button.setAttribute("aria-label", label);
      button.setAttribute("title", label);
      button.querySelector("span").textContent = dark ? "☀" : "☾";
    }
    document.querySelector('meta[name="theme-color"]').setAttribute("content", dark ? "#1b241e" : "#f6f7f2");
  }

  applyTheme();
  media.addEventListener("change", () => {
    if (!preference) applyTheme();
  });
  document.addEventListener("DOMContentLoaded", () => {
    applyTheme();
    document.querySelector("#theme-toggle").addEventListener("click", () => {
      preference = document.documentElement.dataset.theme === "dark" ? "light" : "dark";
      applyTheme();
      try {
        localStorage.setItem(key, preference);
      } catch (error) {
        console.warn("Could not save the theme preference.", error);
      }
    });
  });
})();
