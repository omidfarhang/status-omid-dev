import { FormEvent, useEffect, useMemo, useState, type ReactNode } from "react";
import { Link } from "react-router-dom";
import { api, type Check, type StatusPageConfig } from "@/lib/api";

function PageHeader({
  title,
  subtitle,
  action,
}: {
  title: string;
  subtitle: string;
  action?: ReactNode;
}) {
  return (
    <div className="flex flex-wrap items-end justify-between gap-4">
      <div>
        <h1 className="text-3xl font-semibold" style={{ fontFamily: "var(--font-display)" }}>
          {title}
        </h1>
        <p className="mt-1" style={{ color: "var(--fg-muted)" }}>
          {subtitle}
        </p>
      </div>
      {action}
    </div>
  );
}

const field = "mt-1 w-full rounded-md border px-3 py-2";
const fieldStyle = { borderColor: "var(--border)", background: "var(--bg)" };

export function StatusPageAdmin() {
  const [cfg, setCfg] = useState<StatusPageConfig | null>(null);
  const [checks, setChecks] = useState<Check[] | null>(null);
  const [title, setTitle] = useState("");
  const [blurb, setBlurb] = useState("");
  const [selected, setSelected] = useState<number[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);

  useEffect(() => {
    let cancelled = false;
    Promise.all([api.getStatusPage(), api.listChecks()])
      .then(([page, list]) => {
        if (cancelled) return;
        setCfg(page);
        setChecks(list);
        setTitle(page.title);
        setBlurb(page.blurb);
        setSelected(page.check_ids ?? []);
      })
      .catch((e: Error) => {
        if (!cancelled) setError(e.message);
      });
    return () => {
      cancelled = true;
    };
  }, []);

  const selectedSet = useMemo(() => new Set(selected), [selected]);

  const toggle = (id: number) => {
    setSaved(false);
    setSelected((prev) => {
      if (prev.includes(id)) return prev.filter((x) => x !== id);
      return [...prev, id];
    });
  };

  const move = (id: number, dir: -1 | 1) => {
    setSaved(false);
    setSelected((prev) => {
      const i = prev.indexOf(id);
      if (i < 0) return prev;
      const j = i + dir;
      if (j < 0 || j >= prev.length) return prev;
      const next = [...prev];
      [next[i], next[j]] = [next[j], next[i]];
      return next;
    });
  };

  const onSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setSaving(true);
    setError(null);
    setSaved(false);
    try {
      const next = await api.putStatusPage({ title, blurb, check_ids: selected });
      setCfg(next);
      setTitle(next.title);
      setBlurb(next.blurb);
      setSelected(next.check_ids ?? []);
      setSaved(true);
    } catch (err) {
      setError(err instanceof Error ? err.message : "save failed");
    } finally {
      setSaving(false);
    }
  };

  const orderedSelected = selected
    .map((id) => checks?.find((c) => c.id === id))
    .filter((c): c is Check => Boolean(c));

  return (
    <div className="space-y-6">
      <PageHeader
        title="Status page"
        subtitle="Configure the public page at / — title, blurb, and which checks appear."
        action={
          <a
            href="/"
            target="_blank"
            rel="noreferrer"
            className="rounded-md border px-3 py-2 text-sm"
            style={{ borderColor: "var(--border)" }}
          >
            Preview public page
          </a>
        }
      />

      {error ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}
      {!cfg || !checks ? (
        <p style={{ color: "var(--fg-muted)" }}>Loading…</p>
      ) : (
        <form onSubmit={(e) => void onSubmit(e)} className="space-y-6">
          <div
            className="space-y-4 rounded-2xl border p-6"
            style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
          >
            <label className="block text-sm">
              <span style={{ color: "var(--fg-muted)" }}>Title</span>
              <input
                className={field}
                style={fieldStyle}
                value={title}
                onChange={(e) => {
                  setSaved(false);
                  setTitle(e.target.value);
                }}
                required
              />
            </label>
            <label className="block text-sm">
              <span style={{ color: "var(--fg-muted)" }}>Blurb (optional)</span>
              <textarea
                className={field}
                style={fieldStyle}
                rows={3}
                value={blurb}
                onChange={(e) => {
                  setSaved(false);
                  setBlurb(e.target.value);
                }}
                placeholder="Short description shown under the title"
              />
            </label>
          </div>

          <div
            className="rounded-2xl border p-6"
            style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
          >
            <h2 className="text-lg font-semibold" style={{ fontFamily: "var(--font-display)" }}>
              Components
            </h2>
            <p className="mt-1 text-sm" style={{ color: "var(--fg-muted)" }}>
              Select checks to show on the public page. Order here is the public row order.
            </p>

            {checks.length === 0 ? (
              <p className="mt-4 text-sm" style={{ color: "var(--fg-muted)" }}>
                No checks yet.{" "}
                <Link to="/admin/checks/new" className="underline-offset-2 hover:underline">
                  Create a check
                </Link>{" "}
                first.
              </p>
            ) : (
              <ul className="mt-4 space-y-2">
                {checks.map((c) => {
                  const on = selectedSet.has(c.id);
                  const orderIdx = selected.indexOf(c.id);
                  return (
                    <li
                      key={c.id}
                      className="flex flex-wrap items-center gap-3 rounded-xl border px-3 py-2 text-sm"
                      style={{ borderColor: "var(--border)" }}
                    >
                      <label className="flex min-w-0 flex-1 items-center gap-2">
                        <input
                          type="checkbox"
                          checked={on}
                          onChange={() => toggle(c.id)}
                        />
                        <span className="truncate font-medium">{c.name}</span>
                        <span style={{ color: "var(--fg-muted)" }}>{c.type}</span>
                        <span style={{ color: "var(--fg-muted)" }}>· {c.state}</span>
                      </label>
                      {on ? (
                        <div className="flex gap-1">
                          <button
                            type="button"
                            className="rounded border px-2 py-0.5 text-xs"
                            style={{ borderColor: "var(--border)" }}
                            disabled={orderIdx <= 0}
                            onClick={() => move(c.id, -1)}
                          >
                            Up
                          </button>
                          <button
                            type="button"
                            className="rounded border px-2 py-0.5 text-xs"
                            style={{ borderColor: "var(--border)" }}
                            disabled={orderIdx < 0 || orderIdx >= selected.length - 1}
                            onClick={() => move(c.id, 1)}
                          >
                            Down
                          </button>
                        </div>
                      ) : null}
                    </li>
                  );
                })}
              </ul>
            )}

            {orderedSelected.length > 0 ? (
              <p className="mt-4 text-xs" style={{ color: "var(--fg-muted)" }}>
                Public order: {orderedSelected.map((c) => c.name).join(" → ")}
              </p>
            ) : null}
          </div>

          <div className="flex flex-wrap items-center gap-3">
            <button
              type="submit"
              disabled={saving}
              className="rounded-md px-4 py-2 text-sm font-medium disabled:opacity-60"
              style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
            >
              {saving ? "Saving…" : "Save"}
            </button>
            {saved ? (
              <span className="text-sm" style={{ color: "var(--ok)" }}>
                Saved.
              </span>
            ) : null}
            <Link to="/" className="text-sm underline-offset-2 hover:underline" style={{ color: "var(--fg-muted)" }}>
              Open public page
            </Link>
          </div>
        </form>
      )}
    </div>
  );
}
