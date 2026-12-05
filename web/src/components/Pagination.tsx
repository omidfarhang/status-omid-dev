import { useTranslation } from "react-i18next";

export const ADMIN_PAGE_SIZE = 50;

export function Pagination({
  total,
  limit,
  offset,
  onOffsetChange,
}: {
  total: number;
  limit: number;
  offset: number;
  onOffsetChange: (next: number) => void;
}) {
  const { t } = useTranslation();
  const pageSize = limit > 0 ? limit : Math.max(total, 1);
  if (total <= 0) return null;
  if (total <= pageSize && offset === 0) return null;

  const from = Math.min(offset + 1, total);
  const to = Math.min(offset + pageSize, total);
  const prevOffset = Math.max(0, offset - pageSize);
  const nextOffset = offset + pageSize;
  const canPrev = offset > 0;
  const canNext = nextOffset < total;

  return (
    <div className="flex flex-wrap items-center justify-between gap-3 pt-2 text-sm">
      <span style={{ color: "var(--fg-muted)" }}>
        {t("pagination.showing", { from, to, total })}
      </span>
      <div className="flex items-center gap-2">
        <button
          type="button"
          className="rounded-md border px-3 py-1.5 text-sm disabled:opacity-40"
          style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
          disabled={!canPrev}
          onClick={() => onOffsetChange(prevOffset)}
        >
          {t("pagination.prev")}
        </button>
        <button
          type="button"
          className="rounded-md border px-3 py-1.5 text-sm disabled:opacity-40"
          style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
          disabled={!canNext}
          onClick={() => onOffsetChange(nextOffset)}
        >
          {t("pagination.next")}
        </button>
      </div>
    </div>
  );
}
