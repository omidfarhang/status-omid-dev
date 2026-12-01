export type Theme = "light" | "dark" | "system";

export function applyTheme(theme: Theme) {
  const root = document.documentElement;
  const prefersDark = window.matchMedia("(prefers-color-scheme: dark)").matches;
  const dark = theme === "dark" || (theme === "system" && prefersDark);
  root.classList.toggle("dark", dark);
}

export function cycleTheme(current: Theme): Theme {
  const next: Theme = current === "light" ? "dark" : current === "dark" ? "system" : "light";
  persistTheme(next);
  return next;
}

export function persistTheme(theme: Theme) {
  applyTheme(theme);
  localStorage.setItem("status_theme", theme);
}

export function loadStoredTheme(): Theme {
  const v = localStorage.getItem("status_theme");
  if (v === "light" || v === "dark" || v === "system") return v;
  return "system";
}

export function normalizeTheme(value: string | undefined | null): Theme | null {
  if (value === "light" || value === "dark" || value === "system") return value;
  return null;
}

export function themeLabel(theme: Theme): string {
  switch (theme) {
    case "light":
      return "Light";
    case "dark":
      return "Dark";
    case "system":
      return "System";
  }
}
