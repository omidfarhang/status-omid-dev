import { FormEvent, useEffect, useMemo, useState, type ReactNode } from "react";
import { Link } from "react-router-dom";
import {
  api,
  defaultStatusPageSettings,
  STATUS_INTERVALS,
  STATUS_WINDOWS,
  type Check,
  type StatusPageConfig,
  type StatusPageGroup,
  type StatusPageSettings,
} from "@/lib/api";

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

function toggleInList(list: string[], value: string, on: boolean): string[] {
  if (on) {
    return list.includes(value) ? list : [...list, value];
  }
  return list.filter((x) => x !== value);
}

function newGroupId(name: string, existing: StatusPageGroup[]): string {
  const base =
    name
      .toLowerCase()
      .trim()
      .replace(/[^a-z0-9]+/g, "-")
      .replace(/^-|-$/g, "")
      .slice(0, 48) || "group";
  const used = new Set(existing.map((g) => g.id));
  if (!used.has(base)) return base;
  for (let i = 2; ; i++) {
    const id = `${base}-${i}`;
    if (!used.has(id)) return id;
  }
}

export function StatusPageAdmin() {
  const [cfg, setCfg] = useState<StatusPageConfig | null>(null);
  const [checks, setChecks] = useState<Check[] | null>(null);
  const [title, setTitle] = useState("");
  const [blurb, setBlurb] = useState("");
  const [selected, setSelected] = useState<number[]>([]);
  const [settings, setSettings] = useState<StatusPageSettings>(defaultStatusPageSettings());
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);
  const [newGroupName, setNewGroupName] = useState("");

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
        setSettings(page.settings ?? defaultStatusPageSettings());
      })
      .catch((e: Error) => {
        if (!cancelled) setError(e.message);
      });
    return () => {
      cancelled = true;
    };
  }, []);

  const selectedSet = useMemo(() => new Set(selected), [selected]);

  const touch = () => setSaved(false);

  const patchSettings = (patch: Partial<StatusPageSettings>) => {
    touch();
    setSettings((prev) => ({ ...prev, ...patch }));
  };

  const toggle = (id: number) => {
    touch();
    setSelected((prev) => {
      if (prev.includes(id)) {
        setSettings((s) => ({
          ...s,
          groups: s.groups.map((g) => ({
            ...g,
            check_ids: g.check_ids.filter((x) => x !== id),
          })),
        }));
        return prev.filter((x) => x !== id);
      }
      return [...prev, id];
    });
  };

  const move = (id: number, dir: -1 | 1) => {
    touch();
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

  const addGroup = () => {
    const name = newGroupName.trim();
    if (!name) return;
    touch();
    setSettings((prev) => ({
      ...prev,
      groups: [
        ...prev.groups,
        { id: newGroupId(name, prev.groups), name, check_ids: [], compare_agents: false },
      ],
    }));
    setNewGroupName("");
  };

  const updateGroup = (id: string, patch: Partial<StatusPageGroup>) => {
    touch();
    setSettings((prev) => ({
      ...prev,
      groups: prev.groups.map((g) => (g.id === id ? { ...g, ...patch } : g)),
    }));
  };

  const removeGroup = (id: string) => {
    touch();
    setSettings((prev) => ({
      ...prev,
      groups: prev.groups.filter((g) => g.id !== id),
    }));
  };

  const moveGroup = (id: string, dir: -1 | 1) => {
    touch();
    setSettings((prev) => {
      const i = prev.groups.findIndex((g) => g.id === id);
      if (i < 0) return prev;
      const j = i + dir;
      if (j < 0 || j >= prev.groups.length) return prev;
      const groups = [...prev.groups];
      [groups[i], groups[j]] = [groups[j], groups[i]];
      return { ...prev, groups };
    });
  };

  const onSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setSaving(true);
    setError(null);
    setSaved(false);
    try {
      const allowedIntervals = settings.allowed_intervals.includes(settings.default_interval)
        ? settings.allowed_intervals
        : [settings.default_interval, ...settings.allowed_intervals];
      const allowedWindows = settings.allowed_windows.includes(settings.default_window)
        ? settings.allowed_windows
        : [settings.default_window, ...settings.allowed_windows];
      const next = await api.putStatusPage({
        title,
        blurb,
        check_ids: selected,
        settings: {
          ...settings,
          allowed_intervals: allowedIntervals,
          allowed_windows: allowedWindows,
          groups: settings.groups.map((g) => ({
            ...g,
            check_ids: g.check_ids.filter((id) => selected.includes(id)),
          })),
        },
      });
      setCfg(next);
      setTitle(next.title);
      setBlurb(next.blurb);
      setSelected(next.check_ids ?? []);
      setSettings(next.settings ?? defaultStatusPageSettings());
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

  const groupedCheckIds = useMemo(() => {
    const set = new Set<number>();
    for (const g of settings.groups) {
      for (const id of g.check_ids) set.add(id);
    }
    return set;
  }, [settings.groups]);

  return (
    <div className="space-y-6">
      <PageHeader
        title="Status page"
        subtitle="Configure the public page at / — title, history exposure, groups, and which checks appear."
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
                  touch();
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
                  touch();
                  setBlurb(e.target.value);
                }}
                placeholder="Short description shown under the title"
              />
            </label>
          </div>

          <div
            className="space-y-4 rounded-2xl border p-6"
            style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
          >
            <h2 className="text-lg font-semibold" style={{ fontFamily: "var(--font-display)" }}>
              Refresh & history
            </h2>
            <p className="text-sm" style={{ color: "var(--fg-muted)" }}>
              Visitors can only choose intervals and windows you allow. Defaults apply on first load.
            </p>

            <label className="block text-sm max-w-xs">
              <span style={{ color: "var(--fg-muted)" }}>Refresh interval (seconds)</span>
              <input
                type="number"
                min={10}
                max={3600}
                className={field}
                style={fieldStyle}
                value={settings.refresh_interval_sec}
                onChange={(e) =>
                  patchSettings({ refresh_interval_sec: Number(e.target.value) || 30 })
                }
              />
            </label>

            <div className="grid gap-4 sm:grid-cols-2">
              <div>
                <div className="text-sm" style={{ color: "var(--fg-muted)" }}>
                  Allowed data intervals
                </div>
                <div className="mt-2 flex flex-wrap gap-3">
                  {STATUS_INTERVALS.map((iv) => (
                    <label key={iv} className="flex items-center gap-1.5 text-sm">
                      <input
                        type="checkbox"
                        checked={settings.allowed_intervals.includes(iv)}
                        onChange={(e) =>
                          patchSettings({
                            allowed_intervals: toggleInList(
                              settings.allowed_intervals,
                              iv,
                              e.target.checked,
                            ),
                          })
                        }
                      />
                      {iv}
                    </label>
                  ))}
                </div>
                <label className="mt-3 block text-sm">
                  <span style={{ color: "var(--fg-muted)" }}>Default interval</span>
                  <select
                    className={field}
                    style={fieldStyle}
                    value={settings.default_interval}
                    onChange={(e) => patchSettings({ default_interval: e.target.value })}
                  >
                    {(settings.allowed_intervals.length
                      ? settings.allowed_intervals
                      : [...STATUS_INTERVALS]
                    ).map((iv) => (
                      <option key={iv} value={iv}>
                        {iv}
                      </option>
                    ))}
                  </select>
                </label>
              </div>

              <div>
                <div className="text-sm" style={{ color: "var(--fg-muted)" }}>
                  Allowed windows
                </div>
                <div className="mt-2 flex flex-wrap gap-3">
                  {STATUS_WINDOWS.map((w) => (
                    <label key={w} className="flex items-center gap-1.5 text-sm">
                      <input
                        type="checkbox"
                        checked={settings.allowed_windows.includes(w)}
                        onChange={(e) =>
                          patchSettings({
                            allowed_windows: toggleInList(
                              settings.allowed_windows,
                              w,
                              e.target.checked,
                            ),
                          })
                        }
                      />
                      {w}
                    </label>
                  ))}
                </div>
                <label className="mt-3 block text-sm">
                  <span style={{ color: "var(--fg-muted)" }}>Default window</span>
                  <select
                    className={field}
                    style={fieldStyle}
                    value={settings.default_window}
                    onChange={(e) => patchSettings({ default_window: e.target.value })}
                  >
                    {(settings.allowed_windows.length
                      ? settings.allowed_windows
                      : [...STATUS_WINDOWS]
                    ).map((w) => (
                      <option key={w} value={w}>
                        {w}
                      </option>
                    ))}
                  </select>
                </label>
              </div>
            </div>
            <p className="text-xs" style={{ color: "var(--fg-muted)" }}>
              Tip: fine intervals (realtime / 1m) pair best with short windows (6h / 24h). The server
              clamps oversized combinations.
            </p>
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
                        <input type="checkbox" checked={on} onChange={() => toggle(c.id)} />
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

          <div
            className="space-y-4 rounded-2xl border p-6"
            style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
          >
            <h2 className="text-lg font-semibold" style={{ fontFamily: "var(--font-display)" }}>
              Groups
            </h2>
            <p className="text-sm" style={{ color: "var(--fg-muted)" }}>
              Optional sections for the public page. Enable “Compare agents” to show per-agent history
              for multi-assigned checks in that group.
            </p>

            <div className="flex flex-wrap gap-2">
              <input
                className="rounded-md border px-3 py-2 text-sm"
                style={fieldStyle}
                placeholder="New group name"
                value={newGroupName}
                onChange={(e) => setNewGroupName(e.target.value)}
              />
              <button
                type="button"
                className="rounded-md border px-3 py-2 text-sm"
                style={{ borderColor: "var(--border)" }}
                onClick={addGroup}
              >
                Add group
              </button>
            </div>

            {settings.groups.length === 0 ? (
              <p className="text-sm" style={{ color: "var(--fg-muted)" }}>
                No groups yet. Ungrouped published checks still appear on the public page.
              </p>
            ) : (
              <ul className="space-y-4">
                {settings.groups.map((g, gi) => (
                  <li
                    key={g.id}
                    className="rounded-xl border p-4"
                    style={{ borderColor: "var(--border)" }}
                  >
                    <div className="flex flex-wrap items-center gap-2">
                      <input
                        className="min-w-[10rem] flex-1 rounded-md border px-2 py-1 text-sm"
                        style={fieldStyle}
                        value={g.name}
                        onChange={(e) => updateGroup(g.id, { name: e.target.value })}
                      />
                      <button
                        type="button"
                        className="rounded border px-2 py-0.5 text-xs"
                        style={{ borderColor: "var(--border)" }}
                        disabled={gi <= 0}
                        onClick={() => moveGroup(g.id, -1)}
                      >
                        Up
                      </button>
                      <button
                        type="button"
                        className="rounded border px-2 py-0.5 text-xs"
                        style={{ borderColor: "var(--border)" }}
                        disabled={gi >= settings.groups.length - 1}
                        onClick={() => moveGroup(g.id, 1)}
                      >
                        Down
                      </button>
                      <button
                        type="button"
                        className="rounded border px-2 py-0.5 text-xs"
                        style={{ borderColor: "var(--border)", color: "var(--danger)" }}
                        onClick={() => removeGroup(g.id)}
                      >
                        Remove
                      </button>
                    </div>
                    <label className="mt-3 flex items-center gap-2 text-sm">
                      <input
                        type="checkbox"
                        checked={g.compare_agents}
                        onChange={(e) =>
                          updateGroup(g.id, { compare_agents: e.target.checked })
                        }
                      />
                      Compare agents (per-agent strips for multi-assigned checks)
                    </label>
                    <div className="mt-3 flex flex-wrap gap-2">
                      {orderedSelected.map((c) => {
                        const inGroup = g.check_ids.includes(c.id);
                        const elsewhere =
                          !inGroup &&
                          groupedCheckIds.has(c.id) &&
                          settings.groups.some(
                            (og) => og.id !== g.id && og.check_ids.includes(c.id),
                          );
                        return (
                          <label
                            key={c.id}
                            className="flex items-center gap-1.5 rounded-md border px-2 py-1 text-xs"
                            style={{
                              borderColor: "var(--border)",
                              opacity: elsewhere ? 0.5 : 1,
                            }}
                          >
                            <input
                              type="checkbox"
                              checked={inGroup}
                              disabled={elsewhere}
                              onChange={(e) => {
                                const nextIds = e.target.checked
                                  ? [...g.check_ids, c.id]
                                  : g.check_ids.filter((x) => x !== c.id);
                                updateGroup(g.id, { check_ids: nextIds });
                              }}
                            />
                            {c.name}
                          </label>
                        );
                      })}
                      {orderedSelected.length === 0 ? (
                        <span className="text-xs" style={{ color: "var(--fg-muted)" }}>
                          Publish checks above first.
                        </span>
                      ) : null}
                    </div>
                  </li>
                ))}
              </ul>
            )}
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
            <Link
              to="/"
              className="text-sm underline-offset-2 hover:underline"
              style={{ color: "var(--fg-muted)" }}
            >
              Open public page
            </Link>
          </div>
        </form>
      )}
    </div>
  );
}
