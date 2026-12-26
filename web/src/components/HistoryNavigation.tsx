import { useTranslation } from "react-i18next";

export function HistoryNavigation({ end, liveEnd, duration, retentionDays, onChange }: {
  end?: string | null;
  liveEnd?: string;
  duration: number;
  retentionDays: number;
  onChange: (end: string | null) => void;
}) {
  const { t } = useTranslation();
  const base = new Date(end || liveEnd || Date.now()).getTime();
  const canSeekBack = base - duration > Date.now() - retentionDays * 24 * 3600_000 + 60_000;

  function seek(direction: -1 | 0 | 1) {
    const next = base + direction * duration;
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
