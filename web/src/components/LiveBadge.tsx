import { useTranslation } from "react-i18next";

/** Pulsing “Live” badge; tooltip explains the refresh cadence. */
export function LiveBadge() {
  const { t } = useTranslation();
  return (
    <span
      className="inline-flex items-center gap-1.5 rounded-md border px-2 py-1 text-[11px] uppercase tracking-wide"
      style={{ borderColor: "var(--border)", color: "var(--fg-muted)" }}
      title={t("liveHint")}
    >
      <span className="relative flex h-2 w-2" aria-hidden>
        <span
          className="absolute inline-flex h-full w-full animate-ping rounded-full opacity-60"
          style={{ background: "var(--ok)" }}
        />
        <span className="relative inline-flex h-2 w-2 rounded-full" style={{ background: "var(--ok)" }} />
      </span>
      {t("live")}
    </span>
  );
}
