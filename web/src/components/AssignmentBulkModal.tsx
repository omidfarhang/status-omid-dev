import { useMemo, useState } from "react";

export type AssignmentPickItem = {
  id: number;
  label: string;
  hint?: string;
};

type Props = {
  title: string;
  subtitle?: string;
  items: AssignmentPickItem[];
  confirmLabel: string;
  busy?: boolean;
  error?: string | null;
  onConfirm: (selectedIds: number[]) => void | Promise<void>;
  onClose: () => void;
};

/** Modal checklist for bulk assign/detach target selection. */
export function AssignmentBulkModal({
  title,
  subtitle,
  items,
  confirmLabel,
  busy,
  error,
  onConfirm,
  onClose,
}: Props) {
  const [selected, setSelected] = useState<number[]>([]);
  const [filter, setFilter] = useState("");

  const filtered = useMemo(() => {
    const q = filter.trim().toLowerCase();
    if (!q) return items;
    return items.filter(
      (it) =>
        it.label.toLowerCase().includes(q) ||
        (it.hint && it.hint.toLowerCase().includes(q)) ||
        String(it.id).includes(q),
    );
  }, [items, filter]);

  function toggle(id: number) {
    setSelected((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]));
  }

  function toggleAllVisible() {
    const ids = filtered.map((it) => it.id);
    const allOn = ids.every((id) => selected.includes(id));
    if (allOn) {
      setSelected((prev) => prev.filter((id) => !ids.includes(id)));
    } else {
      setSelected((prev) => [...new Set([...prev, ...ids])]);
    }
  }

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center p-4"
      style={{ background: "color-mix(in oklab, black 45%, transparent)" }}
      role="dialog"
      aria-modal="true"
      aria-labelledby="assignment-bulk-title"
      onClick={onClose}
    >
      <div
        className="flex max-h-[min(32rem,90vh)] w-full max-w-md flex-col rounded-2xl border shadow-lg"
        style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
        onClick={(e) => e.stopPropagation()}
      >
        <div className="border-b px-4 py-3" style={{ borderColor: "var(--border)" }}>
          <h2 id="assignment-bulk-title" className="text-base font-semibold" style={{ fontFamily: "var(--font-display)" }}>
            {title}
          </h2>
          {subtitle ? (
            <p className="mt-0.5 text-sm" style={{ color: "var(--fg-muted)" }}>
              {subtitle}
            </p>
          ) : null}
        </div>

        <div className="space-y-2 border-b px-4 py-2" style={{ borderColor: "var(--border)" }}>
          <input
            type="search"
            className="w-full rounded-md border px-2.5 py-1.5 text-sm"
            style={{ borderColor: "var(--border)", background: "var(--bg)" }}
            placeholder="Filter…"
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
            autoFocus
          />
          {filtered.length > 0 ? (
            <button
              type="button"
              className="text-xs underline-offset-2 hover:underline"
              style={{ color: "var(--fg-muted)" }}
              onClick={toggleAllVisible}
            >
              {filtered.every((it) => selected.includes(it.id)) ? "Clear visible" : "Select visible"}
            </button>
          ) : null}
        </div>

        <div className="min-h-0 flex-1 overflow-y-auto px-4 py-2">
          {filtered.length === 0 ? (
            <p className="py-4 text-center text-sm" style={{ color: "var(--fg-muted)" }}>
              No matches.
            </p>
          ) : (
            <ul className="space-y-1">
              {filtered.map((it) => (
                <li key={it.id}>
                  <label className="flex cursor-pointer items-start gap-2 rounded-md px-1 py-1.5 text-sm hover:bg-[color-mix(in_oklab,var(--bg)_80%,transparent)]">
                    <input
                      type="checkbox"
                      className="mt-0.5"
                      checked={selected.includes(it.id)}
                      onChange={() => toggle(it.id)}
                    />
                    <span>
                      <span className="font-medium">{it.label}</span>
                      {it.hint ? (
                        <span className="mt-0.5 block text-xs" style={{ color: "var(--fg-muted)" }}>
                          {it.hint}
                        </span>
                      ) : null}
                    </span>
                  </label>
                </li>
              ))}
            </ul>
          )}
        </div>

        {error ? (
          <p className="px-4 py-2 text-sm" style={{ color: "var(--danger)" }}>
            {error}
          </p>
        ) : null}

        <div
          className="flex flex-wrap items-center justify-end gap-2 border-t px-4 py-3"
          style={{ borderColor: "var(--border)" }}
        >
          <button
            type="button"
            className="rounded-md border px-3 py-1.5 text-sm"
            style={{ borderColor: "var(--border)" }}
            onClick={onClose}
            disabled={busy}
          >
            Cancel
          </button>
          <button
            type="button"
            className="rounded-md px-3 py-1.5 text-sm font-medium disabled:opacity-60"
            style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
            disabled={busy || selected.length === 0}
            onClick={() => void onConfirm(selected)}
          >
            {busy ? "Saving…" : confirmLabel}
          </button>
        </div>
      </div>
    </div>
  );
}
