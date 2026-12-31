import { formatWallClock, useDisplayTimeZone, wallClockToIso } from "@/lib/timezone";
import { useTranslation } from "react-i18next";
import { ADMIN_STATS_WINDOWS } from "@/lib/api";

export function HistoryPresets({ selected, onSelect }: {
  selected: string;
  onSelect: (window: string) => void;
}) {
  return ADMIN_STATS_WINDOWS.map((window) => (
    <button
      key={window}
      type="button"
      aria-pressed={selected === window}
      className="rounded-md border px-2 py-0.5 text-[11px]"
      style={{
        borderColor: "var(--border)",
        background: selected === window ? "var(--accent)" : "var(--bg-elevated)",
        color: selected === window ? "var(--accent-fg)" : "inherit",
      }}
      onClick={() => onSelect(window)}
    >
      {window}
    </button>
  ));
}

export function HistoryNavigation({ end, liveEnd, duration, retentionDays, onChange }: {
  end?: string | null;
  liveEnd?: string;
  duration: number;
  retentionDays: number;
  onChange: (end: string | null) => void;
}) {
  const { t } = useTranslation();
  const timeZone = useDisplayTimeZone();
  const base = new Date(end || liveEnd || Date.now()).getTime();
  const canSeekBack = base - duration > Date.now() - retentionDays * 24 * 3600_000 + 60_000;

  function seek(direction: -1 | 0 | 1) {
    let next = base + direction * duration;
    if (duration > 86400_000 && duration % 86400_000 === 0) {
      const calendar = new Date(formatWallClock(new Date(base), timeZone) + "Z");
      calendar.setUTCDate(calendar.getUTCDate() + direction * duration / 86400_000);
      next = Date.parse(wallClockToIso(calendar.toISOString().slice(0, 16), timeZone));
    }
    onChange(direction === 0 || next >= Date.now() - 60_000 || (direction === 1 && next >= Date.parse(liveEnd ?? ""))
      ? null
      : new Date(next).toISOString());
  }

  return (
    <div className="ms-auto flex items-center gap-1">
      <button
        type="button"
        className="rounded-md border px-2 py-1 text-xs disabled:opacity-40"
        style={{ borderColor: "var(--border)" }}
        onClick={() => seek(-1)}
        disabled={!canSeekBack}
      >
        {t("public.earlier")}
      </button>
      <button
        type="button"
        className="rounded-md border px-2 py-1 text-xs disabled:opacity-40"
        style={{ borderColor: "var(--border)" }}
        onClick={() => seek(1)}
        disabled={!end}
      >
        {t("public.later")}
      </button>
      <button
        type="button"
        className="rounded-md border px-2 py-1 text-xs disabled:opacity-40"
        style={{ borderColor: "var(--border)" }}
        onClick={() => seek(0)}
        disabled={!end}
      >
        {t("public.live")}
      </button>
    </div>
  );
}
