import { useDisplayTimeZone } from "@/lib/timezone";
import { useTranslation } from "react-i18next";
import type { PublicDayCell } from "@/lib/api";

export function historySegmentColor(status: string): string {
  switch (status) {
    case "operational":
      return "var(--ok)";
    case "degraded":
      return "var(--warn)";
    case "incident":
      return "var(--danger)";
    default:
      return "var(--history-empty)";
  }
}

function formatStripBucket(date: string, timeZone: string): string {
  if (/^\d{4}-\d{2}-\d{2}$/.test(date)) {
    const d = new Date(date + "T00:00:00");
    return d.toLocaleDateString(undefined, { month: "short", day: "numeric" });
  }
  const d = new Date(date);
  if (Number.isNaN(d.getTime())) return date;
  return d.toLocaleString(undefined, {
    timeZone,
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

export function MiniStatusStrip({ cells }: { cells: PublicDayCell[] }) {
  const { t } = useTranslation();
  const timeZone = useDisplayTimeZone();
  if (!cells.length) {
    return (
      <div className="h-4 w-full min-w-[8rem] rounded-[1px]" style={{ background: "var(--border)" }} />
    );
  }
  return (
    <div
      className="flex h-4 w-full min-w-[8rem] gap-px"
      aria-label={t("checks.cols.status")}
    >
      {cells.map((cell) => (
        <div
          key={cell.date}
          className="ui-history-segment"
          style={{ background: historySegmentColor(cell.status) }}
          title={`${formatStripBucket(cell.date, timeZone)} — ${cell.status}${
            cell.uptime_pct != null ? ` (${cell.uptime_pct.toFixed(1)}%)` : ""
          }`}
        />
      ))}
    </div>
  );
}
