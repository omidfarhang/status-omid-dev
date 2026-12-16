import { useState } from "react";
import { useTranslation } from "react-i18next";
import { historySegmentColor } from "./MiniStatusStrip";

export function HistoryStrip<Cell extends { date: string; status: string }>({
  cells,
  rangeLabel,
  name,
  hintId,
  describe,
}: {
  cells: Cell[];
  rangeLabel: { start: string; end: string };
  name: string;
  hintId: string;
  describe: (cell: Cell) => string;
}) {
  const { t, i18n } = useTranslation();
  const [cursor, setCursor] = useState<string>();
  const [preview, setPreview] = useState<string>();
  const [hovered, setHovered] = useState<string>();
  const focusIndex = cells.findIndex((cell) => cell.date === cursor);
  const tabIndex = focusIndex >= 0 ? focusIndex : cells.length - 1;
  const selected = cells.find((cell) => cell.date === (hovered ?? preview));
  if (!cells.length) return <p className="text-xs text-[var(--fg-muted)]">{t("public.noData")}</p>;

  return (
    <div className="relative">
      <div
        className="flex w-full gap-px"
        onMouseLeave={() => setHovered(undefined)}
        role="group"
        aria-label={t("public.historyFor", { name })}
        aria-describedby={hintId}
      >
        {cells.map((cell, index) => (
          <button
            key={cell.date}
            type="button"
            className="ui-history-segment relative h-6 hover:opacity-80 focus-visible:z-10"
            style={{ background: historySegmentColor(cell.status) }}
            aria-label={describe(cell)}
            tabIndex={index === tabIndex ? 0 : -1}
            onMouseEnter={() => setHovered(cell.date)}
            onFocus={() => { setCursor(cell.date); setPreview(cell.date); setHovered(undefined); }}
            onClick={() => { setCursor(cell.date); setPreview(cell.date); }}
            onKeyDown={(event) => {
              if (event.key === "Escape") {
                setPreview(undefined);
                setHovered(undefined);
                return;
              }
              const direction = i18n.dir() === "rtl" ? -1 : 1;
              const next = event.key === "Home" ? 0 : event.key === "End" ? cells.length - 1
                : event.key === "ArrowLeft" ? index - direction : event.key === "ArrowRight" ? index + direction : null;
              if (next == null) return;
              event.preventDefault();
              const buttons = event.currentTarget.parentElement?.querySelectorAll("button");
              buttons?.[Math.max(0, Math.min(cells.length - 1, next))]?.focus();
            }}
          />
        ))}
      </div>
      <div className="mt-1 flex justify-between text-[10px]" style={{ color: "var(--fg-muted)" }}>
        <span>{rangeLabel.start}</span>
        <span>{rangeLabel.end}</span>
      </div>
      {selected ? <p className="mt-1 text-xs text-[var(--fg-muted)]">{describe(selected)}</p> : null}
    </div>
  );
}
