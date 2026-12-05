import { useTranslation } from "react-i18next";
import type { PublicDayCell } from "@/lib/api";

function stripCellColor(status: string): string {
  switch (status) {
    case "operational":
      return "var(--ok)";
    case "degraded":
      return "var(--warn)";
    case "incident":
      return "var(--danger)";
    default:
      return "color-mix(in oklab, var(--fg-muted) 35%, transparent)";
  }
}

function formatStripBucket(date: string): string {
  if (/^\d{4}-\d{2}-\d{2}$/.test(date)) {
    const d = new Date(date + "T12:00:00Z");
    return d.toLocaleDateString(undefined, { month: "short", day: "numeric" });
  }
  const d = new Date(date);
  if (Number.isNaN(d.getTime())) return date;
  return d.toLocaleString(undefined, {
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

export function MiniStatusStrip({ cells }: { cells: PublicDayCell[] }) {
  const { t } = useTranslation();
  if (!cells.length) {
    return (
      <div className="h-5 w-full min-w-[8rem] rounded-sm" style={{ background: "var(--border)" }} />
    );
  }
  return (
    <div
      className="flex h-5 w-full min-w-[8rem] gap-px"
      aria-label={t("checks.cols.status")}
    >
      {cells.map((cell) => (
        <div
          key={cell.date}
          className="min-w-0 flex-1 rounded-[1px]"
          style={{ background: stripCellColor(cell.status) }}
          title={`${formatStripBucket(cell.date)} — ${cell.status}${
            cell.uptime_pct != null ? ` (${cell.uptime_pct.toFixed(1)}%)` : ""
          }`}
        />
      ))}
    </div>
  );
}
