export type Theme = "light" | "dark" | "system";

export function applyTheme(theme: Theme) {
  const root = document.documentElement;
  const prefersDark = window.matchMedia("(prefers-color-scheme: dark)").matches;
  const dark = theme === "dark" || (theme === "system" && prefersDark);
  root.classList.toggle("dark", dark);
}

export function toggleThemeQuick(current: Theme): Theme {
  const next = current === "dark" ? "light" : "dark";
  applyTheme(next);
  localStorage.setItem("status_theme", next);
  return next;
}

export function loadStoredTheme(): Theme {
  const v = localStorage.getItem("status_theme");
  if (v === "light" || v === "dark" || v === "system") return v;
  return "system";
}
