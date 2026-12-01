import { IconMonitor, IconMoon, IconSun } from "@/components/icons";
import { themeLabel, type Theme } from "@/lib/theme";

type Props = {
  theme: Theme;
  onCycle: () => void;
};

export function ThemeCycleButton({ theme, onCycle }: Props) {
  const label = themeLabel(theme);
  return (
    <button
      type="button"
      className="inline-flex h-9 w-9 items-center justify-center rounded-md border transition hover:opacity-90"
      style={{ borderColor: "var(--border)", color: "var(--fg-muted)" }}
      onClick={onCycle}
      aria-label={`Theme: ${label}`}
      title={`Theme: ${label}`}
    >
      {theme === "light" ? <IconSun size={18} /> : null}
      {theme === "dark" ? <IconMoon size={18} /> : null}
      {theme === "system" ? <IconMonitor size={18} /> : null}
    </button>
  );
}
