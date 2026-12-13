import { useTranslation } from "react-i18next";

export function checkStateColor(state: string): string {
  switch (state) {
    case "up": return "var(--ok)";
    case "down": return "var(--danger)";
    case "warn": return "var(--warn)";
    default: return "var(--fg-muted)";
  }
}

export function CheckStateLabel({ state }: { state: string }) {
  const { t } = useTranslation();
  const key = ["up", "down", "warn", "maintenance"].includes(state) ? state : "unknown";
  return (
    <span className="inline-flex items-center gap-1.5 whitespace-nowrap text-xs font-medium" style={{ color: checkStateColor(key) }}>
      <span className="size-1.5 shrink-0 rounded-full bg-current" aria-hidden />
      {t(`checks.states.${key}`)}
    </span>
  );
}
