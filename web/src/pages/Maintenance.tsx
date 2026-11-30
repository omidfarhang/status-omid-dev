import { FormEvent, useEffect, useMemo, useState, type ReactNode } from "react";
import { Link, useOutletContext } from "react-router-dom";
import {
  api,
  type Check,
  type MaintenanceWindow,
  type MaintenanceWindowInput,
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

function toLocalInput(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

function fromLocalInput(local: string): string {
  const d = new Date(local);
  return d.toISOString();
}

function startOfMonth(d: Date): Date {
  return new Date(d.getFullYear(), d.getMonth(), 1);
}

function addMonths(d: Date, n: number): Date {
  return new Date(d.getFullYear(), d.getMonth() + n, 1);
}

function sameDay(a: Date, b: Date): boolean {
  return a.getFullYear() === b.getFullYear() && a.getMonth() === b.getMonth() && a.getDate() === b.getDate();
}

function windowTouchesDay(w: MaintenanceWindow, day: Date): boolean {
  const start = new Date(w.starts_at);
  const end = new Date(w.ends_at);
  const dayStart = new Date(day.getFullYear(), day.getMonth(), day.getDate());
  const dayEnd = new Date(dayStart.getTime() + 24 * 60 * 60 * 1000);
  if (!w.recurrence) {
    return start < dayEnd && end > dayStart;
  }
  // Recurring: highlight weekday/day-of-month matches within the series.
  if (dayEnd <= start) return false;
  if (w.recurrence_until && dayStart >= new Date(w.recurrence_until)) return false;
  if (w.recurrence === "daily") return true;
  if (w.recurrence === "weekly") return day.getDay() === start.getDay();
  if (w.recurrence === "monthly") return day.getDate() === start.getDate();
  return false;
}

type FormState = {
  title: string;
  description: string;
  startsLocal: string;
  endsLocal: string;
  timezone: string;
  recurrence: string;
  recurrenceUntilLocal: string;
  enabled: boolean;
  checkIds: number[];
};

function emptyForm(): FormState {
  const start = new Date();
  start.setMinutes(0, 0, 0);
  start.setHours(start.getHours() + 1);
  const end = new Date(start.getTime() + 2 * 60 * 60 * 1000);
  return {
    title: "",
    description: "",
    startsLocal: toLocalInput(start.toISOString()),
    endsLocal: toLocalInput(end.toISOString()),
    timezone: Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC",
    recurrence: "",
    recurrenceUntilLocal: "",
    enabled: true,
    checkIds: [],
  };
}

function formFromWindow(w: MaintenanceWindow): FormState {
  return {
    title: w.title,
    description: w.description ?? "",
    startsLocal: toLocalInput(w.starts_at),
    endsLocal: toLocalInput(w.ends_at),
    timezone: w.timezone || "UTC",
    recurrence: w.recurrence || "",
    recurrenceUntilLocal: w.recurrence_until ? toLocalInput(w.recurrence_until) : "",
    enabled: w.enabled,
    checkIds: w.check_ids ?? [],
  };
}

function toInput(f: FormState): MaintenanceWindowInput {
  return {
    title: f.title.trim(),
    description: f.description,
    starts_at: fromLocalInput(f.startsLocal),
    ends_at: fromLocalInput(f.endsLocal),
    timezone: f.timezone.trim() || "UTC",
    recurrence: f.recurrence,
    recurrence_until: f.recurrence && f.recurrenceUntilLocal ? fromLocalInput(f.recurrenceUntilLocal) : null,
    enabled: f.enabled,
    check_ids: f.checkIds,
  };
}

export function MaintenancePage() {
  const { isAdmin } = useOutletContext<{ isAdmin: boolean }>();
  const [windows, setWindows] = useState<MaintenanceWindow[] | null>(null);
  const [checks, setChecks] = useState<Check[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [editing, setEditing] = useState<MaintenanceWindow | "new" | null>(null);
  const [form, setForm] = useState<FormState>(emptyForm);
  const [busy, setBusy] = useState(false);
  const [month, setMonth] = useState(() => startOfMonth(new Date()));
  const [selectedDay, setSelectedDay] = useState<Date | null>(null);

  const reload = () =>
    Promise.all([api.listMaintenanceWindows(), api.listChecks()])
      .then(([w, c]) => {
        setWindows(w);
        setChecks(c);
      })
      .catch((e: Error) => setError(e.message));

  useEffect(() => {
    void reload();
  }, []);

  useEffect(() => {
    if (editing === "new") setForm(emptyForm());
    else if (editing) setForm(formFromWindow(editing));
  }, [editing]);

  const calendarDays = useMemo(() => {
    const first = startOfMonth(month);
    const startPad = first.getDay(); // Sun=0
    const daysInMonth = new Date(month.getFullYear(), month.getMonth() + 1, 0).getDate();
    const cells: (Date | null)[] = [];
    for (let i = 0; i < startPad; i++) cells.push(null);
    for (let d = 1; d <= daysInMonth; d++) {
      cells.push(new Date(month.getFullYear(), month.getMonth(), d));
    }
    while (cells.length % 7 !== 0) cells.push(null);
    return cells;
  }, [month]);

  const dayWindows = useMemo(() => {
    if (!selectedDay || !windows) return [];
    return windows.filter((w) => windowTouchesDay(w, selectedDay));
  }, [selectedDay, windows]);

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const body = toInput(form);
      if (editing && editing !== "new") {
        await api.updateMaintenanceWindow(editing.id, body);
      } else {
        await api.createMaintenanceWindow(body);
      }
      setEditing(null);
      await reload();
    } catch (err) {
      setError(err instanceof Error ? err.message : "save failed");
    } finally {
      setBusy(false);
    }
  }

  async function onDelete(id: number) {
    if (!confirm("Delete this maintenance window?")) return;
    setBusy(true);
    try {
      await api.deleteMaintenanceWindow(id);
      if (editing && editing !== "new" && editing.id === id) setEditing(null);
      await reload();
    } catch (err) {
      setError(err instanceof Error ? err.message : "delete failed");
    } finally {
      setBusy(false);
    }
  }

  function toggleCheck(id: number) {
    setForm((f) => ({
      ...f,
      checkIds: f.checkIds.includes(id) ? f.checkIds.filter((x) => x !== id) : [...f.checkIds, id],
    }));
  }

  const monthLabel = month.toLocaleDateString(undefined, { month: "long", year: "numeric" });

  return (
    <div className="space-y-6">
      <PageHeader
        title="Maintenance"
        subtitle="Schedule one-shot or recurring windows. Alerts are suppressed for affected checks; ad-hoc mute on check detail still works."
        action={
          isAdmin ? (
            <button
              type="button"
              className="rounded-md px-3 py-2 text-sm font-medium"
              style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
              onClick={() => setEditing((v) => (v === "new" ? null : "new"))}
            >
              {editing === "new" ? "Cancel" : "Schedule window"}
            </button>
          ) : undefined
        }
      />

      {error ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}

      {isAdmin && editing ? (
        <form
          onSubmit={(e) => void onSubmit(e)}
          className="space-y-4 rounded-2xl border p-4"
          style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
        >
          <h2 className="text-lg font-semibold" style={{ fontFamily: "var(--font-display)" }}>
            {editing === "new" ? "New window" : "Edit window"}
          </h2>
          <div className="grid gap-4 sm:grid-cols-2">
            <label className="text-sm sm:col-span-2">
              Title
              <input
                required
                className={field}
                style={fieldStyle}
                value={form.title}
                onChange={(e) => setForm((f) => ({ ...f, title: e.target.value }))}
              />
            </label>
            <label className="text-sm sm:col-span-2">
              Description
              <textarea
                className={field}
                style={fieldStyle}
                rows={2}
                value={form.description}
                onChange={(e) => setForm((f) => ({ ...f, description: e.target.value }))}
              />
            </label>
            <label className="text-sm">
              Starts
              <input
                required
                type="datetime-local"
                className={field}
                style={fieldStyle}
                value={form.startsLocal}
                onChange={(e) => setForm((f) => ({ ...f, startsLocal: e.target.value }))}
              />
            </label>
            <label className="text-sm">
              Ends
              <input
                required
                type="datetime-local"
                className={field}
                style={fieldStyle}
                value={form.endsLocal}
                onChange={(e) => setForm((f) => ({ ...f, endsLocal: e.target.value }))}
              />
            </label>
            <label className="text-sm">
              Timezone (IANA)
              <input
                className={field}
                style={fieldStyle}
                value={form.timezone}
                onChange={(e) => setForm((f) => ({ ...f, timezone: e.target.value }))}
                placeholder="UTC"
              />
            </label>
            <label className="text-sm">
              Recurrence
              <select
                className={field}
                style={fieldStyle}
                value={form.recurrence}
                onChange={(e) => setForm((f) => ({ ...f, recurrence: e.target.value }))}
              >
                <option value="">One-shot</option>
                <option value="daily">Daily</option>
                <option value="weekly">Weekly</option>
                <option value="monthly">Monthly</option>
              </select>
            </label>
            {form.recurrence ? (
              <label className="text-sm">
                Recurrence until (optional)
                <input
                  type="datetime-local"
                  className={field}
                  style={fieldStyle}
                  value={form.recurrenceUntilLocal}
                  onChange={(e) => setForm((f) => ({ ...f, recurrenceUntilLocal: e.target.value }))}
                />
              </label>
            ) : null}
            <label className="flex items-center gap-2 text-sm sm:col-span-2">
              <input
                type="checkbox"
                checked={form.enabled}
                onChange={(e) => setForm((f) => ({ ...f, enabled: e.target.checked }))}
              />
              Enabled
            </label>
          </div>

          <div>
            <div className="text-sm font-medium">Checks</div>
            <p className="mt-1 text-xs" style={{ color: "var(--fg-muted)" }}>
              Leave none selected to apply to all checks.
            </p>
            <div className="mt-2 max-h-48 space-y-1 overflow-y-auto rounded-md border p-2" style={{ borderColor: "var(--border)" }}>
              {checks.length === 0 ? (
                <p className="text-sm" style={{ color: "var(--fg-muted)" }}>
                  No checks yet. <Link to="/admin/checks/new">Create one</Link>.
                </p>
              ) : (
                checks.map((c) => (
                  <label key={c.id} className="flex items-center gap-2 text-sm">
                    <input
                      type="checkbox"
                      checked={form.checkIds.includes(c.id)}
                      onChange={() => toggleCheck(c.id)}
                    />
                    {c.name}
                    <span style={{ color: "var(--fg-muted)" }}>({c.type})</span>
                  </label>
                ))
              )}
            </div>
          </div>

          <div className="flex flex-wrap gap-2">
            <button
              type="submit"
              disabled={busy}
              className="rounded-md px-3 py-2 text-sm font-medium"
              style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
            >
              {busy ? "Saving…" : "Save"}
            </button>
            <button
              type="button"
              className="rounded-md border px-3 py-2 text-sm"
              style={{ borderColor: "var(--border)" }}
              onClick={() => setEditing(null)}
            >
              Cancel
            </button>
          </div>
        </form>
      ) : null}

      <div className="grid gap-6 lg:grid-cols-[1.2fr_1fr]">
        <section
          className="rounded-2xl border p-4"
          style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
        >
          <div className="mb-4 flex items-center justify-between gap-2">
            <h2 className="text-lg font-semibold" style={{ fontFamily: "var(--font-display)" }}>
              {monthLabel}
            </h2>
            <div className="flex gap-1">
              <button
                type="button"
                className="rounded-md border px-2 py-1 text-sm"
                style={{ borderColor: "var(--border)" }}
                onClick={() => setMonth((m) => addMonths(m, -1))}
              >
                Prev
              </button>
              <button
                type="button"
                className="rounded-md border px-2 py-1 text-sm"
                style={{ borderColor: "var(--border)" }}
                onClick={() => setMonth(startOfMonth(new Date()))}
              >
                Today
              </button>
              <button
                type="button"
                className="rounded-md border px-2 py-1 text-sm"
                style={{ borderColor: "var(--border)" }}
                onClick={() => setMonth((m) => addMonths(m, 1))}
              >
                Next
              </button>
            </div>
          </div>
          <div className="grid grid-cols-7 gap-1 text-center text-xs" style={{ color: "var(--fg-muted)" }}>
            {["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"].map((d) => (
              <div key={d} className="py-1 font-medium">
                {d}
              </div>
            ))}
          </div>
          <div className="grid grid-cols-7 gap-1">
            {calendarDays.map((day, i) => {
              if (!day) {
                return <div key={`e-${i}`} className="min-h-16 rounded-md" />;
              }
              const hits = (windows ?? []).filter((w) => windowTouchesDay(w, day));
              const isSelected = selectedDay && sameDay(day, selectedDay);
              const isToday = sameDay(day, new Date());
              return (
                <button
                  key={day.toISOString()}
                  type="button"
                  className="min-h-16 rounded-md border p-1 text-left text-sm transition"
                  style={{
                    borderColor: isSelected ? "var(--accent)" : "var(--border)",
                    background: isSelected
                      ? "color-mix(in oklab, var(--accent) 12%, transparent)"
                      : "var(--bg)",
                  }}
                  onClick={() => setSelectedDay(day)}
                >
                  <div
                    className="text-xs font-medium"
                    style={{ color: isToday ? "var(--accent)" : "var(--fg)" }}
                  >
                    {day.getDate()}
                  </div>
                  <div className="mt-1 space-y-0.5">
                    {hits.slice(0, 3).map((w) => (
                      <div
                        key={w.id}
                        className="truncate rounded px-0.5 text-[10px]"
                        style={{
                          background: w.active
                            ? "color-mix(in oklab, var(--warn) 35%, transparent)"
                            : "color-mix(in oklab, var(--fg-muted) 18%, transparent)",
                        }}
                        title={w.title}
                      >
                        {w.title}
                      </div>
                    ))}
                    {hits.length > 3 ? (
                      <div className="text-[10px]" style={{ color: "var(--fg-muted)" }}>
                        +{hits.length - 3}
                      </div>
                    ) : null}
                  </div>
                </button>
              );
            })}
          </div>
          {selectedDay ? (
            <div className="mt-4 border-t pt-3" style={{ borderColor: "var(--border)" }}>
              <div className="text-sm font-medium">
                {selectedDay.toLocaleDateString(undefined, {
                  weekday: "long",
                  month: "short",
                  day: "numeric",
                })}
              </div>
              {dayWindows.length === 0 ? (
                <p className="mt-2 text-sm" style={{ color: "var(--fg-muted)" }}>
                  No windows on this day.
                </p>
              ) : (
                <ul className="mt-2 space-y-2">
                  {dayWindows.map((w) => (
                    <li key={w.id} className="flex flex-wrap items-center justify-between gap-2 text-sm">
                      <span>
                        {w.title}
                        {w.active ? (
                          <span className="ml-2 text-xs" style={{ color: "var(--warn)" }}>
                            active
                          </span>
                        ) : null}
                        {w.recurrence ? (
                          <span className="ml-2 text-xs" style={{ color: "var(--fg-muted)" }}>
                            {w.recurrence}
                          </span>
                        ) : null}
                      </span>
                      {isAdmin ? (
                        <button
                          type="button"
                          className="text-xs underline-offset-2 hover:underline"
                          style={{ color: "var(--fg-muted)" }}
                          onClick={() => setEditing(w)}
                        >
                          Edit
                        </button>
                      ) : null}
                    </li>
                  ))}
                </ul>
              )}
            </div>
          ) : null}
        </section>

        <section
          className="rounded-2xl border p-4"
          style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
        >
          <h2 className="text-lg font-semibold" style={{ fontFamily: "var(--font-display)" }}>
            All windows
          </h2>
          {windows == null ? (
            <p className="mt-3 text-sm" style={{ color: "var(--fg-muted)" }}>
              Loading…
            </p>
          ) : windows.length === 0 ? (
            <p className="mt-3 text-sm" style={{ color: "var(--fg-muted)" }}>
              No scheduled windows yet. Use Schedule window, or mute a single check from its detail page.
            </p>
          ) : (
            <ul className="mt-3 space-y-3">
              {windows.map((w) => (
                <li
                  key={w.id}
                  className="rounded-md border p-3"
                  style={{ borderColor: "var(--border)" }}
                >
                  <div className="flex flex-wrap items-start justify-between gap-2">
                    <div>
                      <div className="font-medium">
                        {w.title}
                        {!w.enabled ? (
                          <span className="ml-2 text-xs" style={{ color: "var(--fg-muted)" }}>
                            disabled
                          </span>
                        ) : w.active ? (
                          <span className="ml-2 text-xs" style={{ color: "var(--warn)" }}>
                            active
                          </span>
                        ) : null}
                      </div>
                      <div className="mt-1 text-xs" style={{ color: "var(--fg-muted)" }}>
                        {new Date(w.starts_at).toLocaleString()} → {new Date(w.ends_at).toLocaleString()}
                        {w.recurrence ? ` · ${w.recurrence}` : ""}
                        {` · ${w.timezone}`}
                      </div>
                      <div className="mt-1 text-xs" style={{ color: "var(--fg-muted)" }}>
                        {(w.check_ids?.length ?? 0) === 0
                          ? "All checks"
                          : `${w.check_ids.length} check${w.check_ids.length === 1 ? "" : "s"}`}
                      </div>
                    </div>
                    {isAdmin ? (
                      <div className="flex gap-2 text-xs">
                        <button
                          type="button"
                          className="underline-offset-2 hover:underline"
                          onClick={() => setEditing(w)}
                        >
                          Edit
                        </button>
                        <button
                          type="button"
                          className="underline-offset-2 hover:underline"
                          style={{ color: "var(--danger)" }}
                          disabled={busy}
                          onClick={() => void onDelete(w.id)}
                        >
                          Delete
                        </button>
                      </div>
                    ) : null}
                  </div>
                </li>
              ))}
            </ul>
          )}
        </section>
      </div>
    </div>
  );
}
