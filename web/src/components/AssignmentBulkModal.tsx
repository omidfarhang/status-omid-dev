import * as Dialog from "@radix-ui/react-dialog";
import { useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";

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
  const { t } = useTranslation();
  const [selected, setSelected] = useState<number[]>([]);
  const [filter, setFilter] = useState("");
  const filterRef = useRef<HTMLInputElement>(null);
  const opener = useRef(document.activeElement instanceof HTMLElement ? document.activeElement : null);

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
    <Dialog.Root open onOpenChange={(open) => { if (!open && !busy) onClose(); }}>
      <Dialog.Portal>
        <Dialog.Overlay className="ui-dialog-overlay" />
        <Dialog.Content
          className="ui-dialog flex flex-col"
          {...(subtitle ? {} : { "aria-describedby": undefined })}
          aria-busy={busy}
          onOpenAutoFocus={(event) => {
            event.preventDefault();
            filterRef.current?.focus();
          }}
          onCloseAutoFocus={(event) => {
            event.preventDefault();
            const target = opener.current;
            if (target?.isConnected && target !== document.body) target.focus();
            else document.querySelector<HTMLElement>("main h1[tabindex='-1']")?.focus();
          }}
          onEscapeKeyDown={(event) => { if (busy) event.preventDefault(); }}
          onInteractOutside={(event) => { if (busy) event.preventDefault(); }}
        >
        <div className="border-b px-4 py-3" style={{ borderColor: "var(--border)" }}>
          <Dialog.Title className="text-base font-semibold">
            {title}
          </Dialog.Title>
          {subtitle ? (
            <Dialog.Description className="mt-0.5 text-sm" style={{ color: "var(--fg-muted)" }}>
              {subtitle}
            </Dialog.Description>
          ) : null}
        </div>

        <div className="space-y-2 border-b px-4 py-2" style={{ borderColor: "var(--border)" }}>
          <input
            ref={filterRef}
            type="search"
            className="ui-field w-full"
            aria-label={t("assignment.filter")}
            placeholder={t("assignment.filter")}
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
          />
          {filtered.length > 0 ? (
            <button
              type="button"
              className="text-xs underline-offset-2 hover:underline"
              style={{ color: "var(--fg-muted)" }}
              onClick={toggleAllVisible}
            >
              {t(filtered.every((it) => selected.includes(it.id)) ? "assignment.clearVisible" : "assignment.selectVisible")}
            </button>
          ) : null}
        </div>

        <div className="min-h-0 flex-1 overflow-y-auto px-4 py-2">
          {filtered.length === 0 ? (
            <p className="py-4 text-center text-sm" style={{ color: "var(--fg-muted)" }}>
              {t("assignment.noMatches")}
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
          <p role="alert" className="px-4 py-2 text-sm" style={{ color: "var(--danger)" }}>
            {error}
          </p>
        ) : null}

        <div
          className="flex flex-wrap items-center justify-end gap-2 border-t px-4 py-3"
          style={{ borderColor: "var(--border)" }}
        >
          <Dialog.Close asChild>
            <button type="button" className="ui-button" disabled={busy}>{t("assignment.cancel")}</button>
          </Dialog.Close>
          <button
            type="button"
            className="ui-button ui-button-primary"
            disabled={busy || selected.length === 0}
            onClick={() => void onConfirm(selected)}
          >
            {busy ? t("assignment.saving") : confirmLabel}
          </button>
        </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
