import { FormEvent, MouseEvent, useEffect, useId, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { Link, useOutletContext } from "react-router-dom";
import { PageHeader } from "@/components/PageHeader";
import {
  api,
  type Check,
  type MaintenanceWindow,
  type MaintenanceWindowInput,
  type Team,
} from "@/lib/api";
import {
  formatWallClock,
  isValidTimeZone,
  maintenanceTouchesLocalDay,
  occurrenceOnLocalDay,
  resolveTimeZone,
  timezoneSuggestions,
  wallClockToIso,
} from "@/lib/timezone";

const field = "mt-1 w-full rounded-md border px-3 py-2";
const fieldStyle = { borderColor: "var(--border)", background: "var(--bg)" };

function startOfMonth(d: Date): Date {
  return new Date(d.getFullYear(), d.getMonth(), 1);
}

function addMonths(d: Date, n: number): Date {
  return new Date(d.getFullYear(), d.getMonth() + n, 1);
}

function sameDay(a: Date, b: Date): boolean {
  return a.getFullYear() === b.getFullYear() && a.getMonth() === b.getMonth() && a.getDate() === b.getDate();
}

function startOfLocalDay(d: Date): Date {
  return new Date(d.getFullYear(), d.getMonth(), d.getDate());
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

function browserTimeZone(): string {
  return Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC";
}

function emptyForm(seedDay?: Date | null): FormState {
  const tz = browserTimeZone();
  const base = seedDay ? startOfLocalDay(seedDay) : new Date();
  if (!seedDay) {
    base.setMinutes(0, 0, 0);
    base.setHours(base.getHours() + 1);
  } else {
    base.setHours(9, 0, 0, 0);
  }
  const end = new Date(base.getTime() + 2 * 60 * 60 * 1000);
  return {
    title: "",
    description: "",
    startsLocal: formatWallClock(base, tz),
    endsLocal: formatWallClock(end, tz),
    timezone: tz,
    recurrence: "",
    recurrenceUntilLocal: "",
    enabled: true,
    checkIds: [],
  };
}

function formFromWindow(w: MaintenanceWindow): FormState {
  const tz = resolveTimeZone(w.timezone);
  return {
    title: w.title,
    description: w.description ?? "",
    startsLocal: formatWallClock(w.starts_at, tz),
    endsLocal: formatWallClock(w.ends_at, tz),
    timezone: w.timezone || "UTC",
    recurrence: w.recurrence || "",
    recurrenceUntilLocal: w.recurrence_until ? formatWallClock(w.recurrence_until, tz) : "",
    enabled: w.enabled,
    checkIds: w.check_ids ?? [],
  };
}

function toInput(f: FormState): MaintenanceWindowInput {
  const tz = f.timezone.trim() || "UTC";
  return {
    title: f.title.trim(),
    description: f.description,
    starts_at: wallClockToIso(f.startsLocal, tz),
    ends_at: wallClockToIso(f.endsLocal, tz),
    timezone: tz,
    recurrence: f.recurrence,
    recurrence_until:
      f.recurrence && f.recurrenceUntilLocal ? wallClockToIso(f.recurrenceUntilLocal, tz) : null,
    enabled: f.enabled,
    check_ids: f.checkIds,
  };
}

function windowToInput(
  w: MaintenanceWindow,
  patch?: Partial<Pick<MaintenanceWindowInput, "enabled">>,
): MaintenanceWindowInput {
  return {
    title: w.title,
    description: w.description ?? "",
    starts_at: w.starts_at,
    ends_at: w.ends_at,
    timezone: w.timezone || "UTC",
    recurrence: w.recurrence || "",
    recurrence_until: w.recurrence_until ?? null,
    enabled: patch?.enabled ?? w.enabled,
    check_ids: w.check_ids ?? [],
  };
}

type ValidateKey =
  | "maintenance.errors.timezone"
  | "maintenance.errors.datetime"
  | "maintenance.errors.endsAfterStarts"
  | "maintenance.errors.recurrenceUntil"
  | "maintenance.errors.recurrenceUntilInvalid";

function validateForm(f: FormState): ValidateKey | null {
  const tz = f.timezone.trim();
  if (!tz || !isValidTimeZone(tz)) return "maintenance.errors.timezone";
  let starts: Date;
  let ends: Date;
  try {
    starts = new Date(wallClockToIso(f.startsLocal, tz));
    ends = new Date(wallClockToIso(f.endsLocal, tz));
  } catch {
    return "maintenance.errors.datetime";
  }
  if (!(ends > starts)) return "maintenance.errors.endsAfterStarts";
  if (f.recurrence && f.recurrenceUntilLocal) {
    try {
      const until = new Date(wallClockToIso(f.recurrenceUntilLocal, tz));
      if (!(until > starts)) return "maintenance.errors.recurrenceUntil";
    } catch {
      return "maintenance.errors.recurrenceUntilInvalid";
    }
  }
  return null;
}

function formatOccRange(start: Date, end: Date, timeZone: string): string {
  const opts: Intl.DateTimeFormatOptions = {
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
    timeZone: resolveTimeZone(timeZone),
  };
  return `${start.toLocaleString(undefined, opts)} → ${end.toLocaleString(undefined, opts)}`;
}

function isPastWindow(w: MaintenanceWindow, now: Date): boolean {
  if (!w.enabled) return true;
  const until = w.recurrence_until ? new Date(w.recurrence_until) : null;
  if (w.recurrence) {
    return !!(until && until <= now);
  }
  return new Date(w.ends_at) <= now;
}

type WindowBucket = "active" | "upcoming" | "past";

function bucketWindow(w: MaintenanceWindow, now: Date): WindowBucket {
  if (w.enabled && w.active) return "active";
  if (isPastWindow(w, now)) return "past";
  return "upcoming";
}

function sortWindows(list: MaintenanceWindow[], now: Date): MaintenanceWindow[] {
  const rank: Record<WindowBucket, number> = { active: 0, upcoming: 1, past: 2 };
  return [...list].sort((a, b) => {
    const ra = rank[bucketWindow(a, now)];
    const rb = rank[bucketWindow(b, now)];
    if (ra !== rb) return ra - rb;
    return new Date(a.starts_at).getTime() - new Date(b.starts_at).getTime();
  });
}

type CheckGroup = { key: string; label: string; checks: Check[] };

function groupChecksByTeam(checks: Check[], teams: Team[], noTeamLabel: string): CheckGroup[] {
  const teamName = new Map(teams.map((t) => [t.id, t.name]));
  const buckets = new Map<string, CheckGroup>();
  for (const c of checks) {
    const tid = c.team_id ?? null;
    const key = tid == null ? "none" : String(tid);
    const label = tid == null ? noTeamLabel : (teamName.get(tid) ?? noTeamLabel);
    let g = buckets.get(key);
    if (!g) {
      g = { key, label, checks: [] };
      buckets.set(key, g);
    }
    g.checks.push(c);
  }
  const groups = [...buckets.values()];
  groups.sort((a, b) => {
    if (a.key === "none") return 1;
    if (b.key === "none") return -1;
    return a.label.localeCompare(b.label);
  });
  for (const g of groups) {
    g.checks.sort((a, b) => a.name.localeCompare(b.name));
  }
  return groups;
}

export function MaintenancePage() {
  const { t, i18n } = useTranslation();
  const { isAdmin } = useOutletContext<{ isAdmin: boolean }>();
  const tzListId = useId();
  const [windows, setWindows] = useState<MaintenanceWindow[] | null>(null);
  const [checks, setChecks] = useState<Check[]>([]);
  const [teams, setTeams] = useState<Team[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [editing, setEditing] = useState<MaintenanceWindow | "new" | null>(null);
  const [form, setForm] = useState<FormState>(emptyForm);
  const [busy, setBusy] = useState(false);
  const [month, setMonth] = useState(() => startOfMonth(new Date()));
  const [selectedDay, setSelectedDay] = useState<Date | null>(null);
  const [showPast, setShowPast] = useState(false);
  const [checkQuery, setCheckQuery] = useState("");

  const reload = () =>
    Promise.all([api.listMaintenanceWindows(), api.listChecks(), api.listTeams().catch(() => ({ items: [] as Team[] }))])
      .then(([w, c, tm]) => {
        setWindows(w.items);
        setChecks(c.items);
        setTeams(tm.items);
      })
      .catch((e: Error) => setError(e.message));

  useEffect(() => {
    void reload();
  }, []);

  function openNew(seedDay?: Date | null) {
    setForm(emptyForm(seedDay));
    setCheckQuery("");
    setEditing("new");
  }

  function openEdit(w: MaintenanceWindow) {
    setForm(formFromWindow(w));
    setCheckQuery("");
    setEditing(w);
  }

  function closeForm() {
    setEditing(null);
    setCheckQuery("");
  }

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

  const weekdayLabels = useMemo(() => {
    const base = new Date(2024, 0, 7); // Sunday
    return Array.from({ length: 7 }, (_, i) => {
      const d = new Date(base);
      d.setDate(base.getDate() + i);
      return d.toLocaleDateString(i18n.language, { weekday: "short" });
    });
  }, [i18n.language]);

  const now = useMemo(() => new Date(), [windows]);

  const dayWindows = useMemo(() => {
    if (!selectedDay || !windows) return [];
    return windows.filter((w) => maintenanceTouchesLocalDay(w, selectedDay));
  }, [selectedDay, windows]);

  const { currentWindows, pastWindows } = useMemo(() => {
    if (!windows) return { currentWindows: [] as MaintenanceWindow[], pastWindows: [] as MaintenanceWindow[] };
    const sorted = sortWindows(windows, now);
    return {
      currentWindows: sorted.filter((w) => bucketWindow(w, now) !== "past"),
      pastWindows: sorted.filter((w) => bucketWindow(w, now) === "past"),
    };
  }, [windows, now]);

  const filteredChecks = useMemo(() => {
    const q = checkQuery.trim().toLowerCase();
    if (!q) return checks;
    return checks.filter(
      (c) => c.name.toLowerCase().includes(q) || c.type.toLowerCase().includes(q),
    );
  }, [checks, checkQuery]);

  const checkGroups = useMemo(() => {
    const showGroups = teams.length > 0 || checks.some((c) => c.team_id != null);
    if (!showGroups) {
      return [{ key: "all", label: "", checks: filteredChecks }] satisfies CheckGroup[];
    }
    return groupChecksByTeam(filteredChecks, teams, t("maintenance.noTeam"));
  }, [filteredChecks, teams, checks, t]);

  const tzOptions = useMemo(() => {
    const base = timezoneSuggestions(browserTimeZone());
    const current = form.timezone.trim();
    if (current && !base.includes(current) && isValidTimeZone(current)) {
      return [current, ...base];
    }
    return base;
  }, [form.timezone]);

  function checksLabel(w: MaintenanceWindow): string {
    const n = w.check_ids?.length ?? 0;
    if (n === 0) return t("maintenance.allChecks");
    return t("maintenance.checkCount", { count: n });
  }

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    const validation = validateForm(form);
    if (validation) {
      setError(t(validation));
      return;
    }
    setBusy(true);
    setError(null);
    try {
      const body = toInput(form);
      if (editing && editing !== "new") {
        await api.updateMaintenanceWindow(editing.id, body);
      } else {
        await api.createMaintenanceWindow(body);
      }
      closeForm();
      await reload();
    } catch (err) {
      setError(err instanceof Error ? err.message : t("maintenance.saveFailed"));
    } finally {
      setBusy(false);
    }
  }

  async function onDelete(id: number) {
    if (!confirm(t("maintenance.deleteConfirm"))) return;
    setBusy(true);
    try {
      await api.deleteMaintenanceWindow(id);
      if (editing && editing !== "new" && editing.id === id) closeForm();
      await reload();
    } catch (err) {
      setError(err instanceof Error ? err.message : t("maintenance.deleteFailed"));
    } finally {
      setBusy(false);
    }
  }

  async function onToggleEnabled(w: MaintenanceWindow) {
    setBusy(true);
    setError(null);
    try {
      await api.updateMaintenanceWindow(w.id, windowToInput(w, { enabled: !w.enabled }));
      await reload();
    } catch (err) {
      setError(err instanceof Error ? err.message : t("maintenance.updateFailed"));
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

  function selectAllFiltered() {
    setForm((f) => {
      const ids = new Set(f.checkIds);
      for (const c of filteredChecks) ids.add(c.id);
      return { ...f, checkIds: [...ids] };
    });
  }

  function clearCheckSelection() {
    setForm((f) => ({ ...f, checkIds: [] }));
  }

  function goToToday() {
    const today = startOfLocalDay(new Date());
    setMonth(startOfMonth(today));
    setSelectedDay(today);
  }

  function scheduleOnDay(day?: Date | null) {
    openNew(day ?? selectedDay);
  }

  function onChipClick(e: MouseEvent, w: MaintenanceWindow) {
    e.stopPropagation();
    if (isAdmin) openEdit(w);
  }

  const monthLabel = month.toLocaleDateString(i18n.language, { month: "long", year: "numeric" });
  const recurrenceLabel = (r: string) => {
    if (r === "daily") return t("maintenance.daily");
    if (r === "weekly") return t("maintenance.weekly");
    if (r === "monthly") return t("maintenance.monthly");
    return r;
  };

  function renderWindowRow(w: MaintenanceWindow) {
    return (
      <li key={w.id} className="rounded-md border p-3" style={{ borderColor: "var(--border)" }}>
        <div className="flex flex-wrap items-start justify-between gap-2">
          <div>
            <div className="font-medium">
              {w.title}
              {!w.enabled ? (
                <span className="ml-2 text-xs" style={{ color: "var(--fg-muted)" }}>
                  {t("maintenance.disabled")}
                </span>
              ) : w.active ? (
                <span className="ml-2 text-xs" style={{ color: "var(--warn)" }}>
                  {t("maintenance.active")}
                </span>
              ) : null}
            </div>
            <div className="mt-1 text-xs" style={{ color: "var(--fg-muted)" }}>
              {formatOccRange(new Date(w.starts_at), new Date(w.ends_at), w.timezone)}
              {w.recurrence ? ` · ${recurrenceLabel(w.recurrence)}` : ""}
              {` · ${w.timezone}`}
            </div>
            <div className="mt-1 text-xs" style={{ color: "var(--fg-muted)" }}>
              {checksLabel(w)}
            </div>
          </div>
          {isAdmin ? (
            <div className="flex gap-2 text-xs">
              <button
                type="button"
                className="underline-offset-2 hover:underline"
                disabled={busy}
                onClick={() => void onToggleEnabled(w)}
              >
                {w.enabled ? t("common.disable") : t("common.enable")}
              </button>
              <button type="button" className="underline-offset-2 hover:underline" onClick={() => openEdit(w)}>
                {t("common.edit")}
              </button>
              <button
                type="button"
                className="underline-offset-2 hover:underline"
                style={{ color: "var(--danger)" }}
                disabled={busy}
                onClick={() => void onDelete(w.id)}
              >
                {t("common.delete")}
              </button>
            </div>
          ) : null}
        </div>
      </li>
    );
  }

  return (
    <div className="space-y-6">
      <PageHeader
        title={t("maintenance.title")}
        subtitle={t("maintenance.subtitle")}
        action={
          isAdmin ? (
            <button
              type="button"
              className="rounded-md px-3 py-2 text-sm font-medium"
              style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
              onClick={() => {
                if (editing === "new") closeForm();
                else openNew(null);
              }}
            >
              {editing === "new" ? t("common.cancel") : t("maintenance.scheduleWindow")}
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
            {editing === "new" ? t("maintenance.newWindow") : t("maintenance.editWindow")}
          </h2>
          <p className="text-xs" style={{ color: "var(--fg-muted)" }}>
            {t("maintenance.wallClockHint")}
          </p>
          <div className="grid gap-4 sm:grid-cols-2">
            <label className="text-sm sm:col-span-2">
              {t("maintenance.titleLabel")}
              <input
                required
                className={field}
                style={fieldStyle}
                value={form.title}
                onChange={(e) => setForm((f) => ({ ...f, title: e.target.value }))}
              />
            </label>
            <label className="text-sm sm:col-span-2">
              {t("maintenance.descriptionLabel")}
              <textarea
                className={field}
                style={fieldStyle}
                rows={2}
                value={form.description}
                onChange={(e) => setForm((f) => ({ ...f, description: e.target.value }))}
              />
            </label>
            <label className="text-sm">
              {t("maintenance.starts")}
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
              {t("maintenance.ends")}
              <input
                required
                type="datetime-local"
                className={field}
                style={fieldStyle}
                value={form.endsLocal}
                onChange={(e) => setForm((f) => ({ ...f, endsLocal: e.target.value }))}
              />
            </label>
            <div className="text-sm sm:col-span-2">
              <label className="block">
                {t("maintenance.timezone")}
                <input
                  className={field}
                  list={tzListId}
                  style={{
                    ...fieldStyle,
                    borderColor:
                      form.timezone.trim() && !isValidTimeZone(form.timezone)
                        ? "var(--danger)"
                        : "var(--border)",
                  }}
                  value={form.timezone}
                  onChange={(e) => setForm((f) => ({ ...f, timezone: e.target.value }))}
                  placeholder="UTC"
                  autoComplete="off"
                />
                <datalist id={tzListId}>
                  {tzOptions.map((z) => (
                    <option key={z} value={z} />
                  ))}
                </datalist>
              </label>
              <div className="mt-2 flex flex-wrap gap-2">
                <button
                  type="button"
                  className="rounded-md border px-2 py-1 text-xs"
                  style={{ borderColor: "var(--border)" }}
                  onClick={() => setForm((f) => ({ ...f, timezone: "UTC" }))}
                >
                  {t("maintenance.timezoneUtc")}
                </button>
                <button
                  type="button"
                  className="rounded-md border px-2 py-1 text-xs"
                  style={{ borderColor: "var(--border)" }}
                  onClick={() => setForm((f) => ({ ...f, timezone: browserTimeZone() }))}
                >
                  {t("maintenance.timezoneBrowser")}
                </button>
              </div>
            </div>
            <label className="text-sm">
              {t("maintenance.recurrence")}
              <select
                className={field}
                style={fieldStyle}
                value={form.recurrence}
                onChange={(e) => setForm((f) => ({ ...f, recurrence: e.target.value }))}
              >
                <option value="">{t("maintenance.oneShot")}</option>
                <option value="daily">{t("maintenance.daily")}</option>
                <option value="weekly">{t("maintenance.weekly")}</option>
                <option value="monthly">{t("maintenance.monthly")}</option>
              </select>
            </label>
            {form.recurrence ? (
              <label className="text-sm">
                {t("maintenance.recurrenceUntil")}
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
              {t("maintenance.enabled")}
            </label>
          </div>

          <div>
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="text-sm font-medium">{t("maintenance.checks")}</div>
              {checks.length > 0 ? (
                <div className="flex gap-2 text-xs">
                  <button
                    type="button"
                    className="underline-offset-2 hover:underline"
                    style={{ color: "var(--fg-muted)" }}
                    onClick={selectAllFiltered}
                  >
                    {t("maintenance.selectAll")}
                  </button>
                  <button
                    type="button"
                    className="underline-offset-2 hover:underline"
                    style={{ color: "var(--fg-muted)" }}
                    onClick={clearCheckSelection}
                  >
                    {t("maintenance.clearSelection")}
                  </button>
                </div>
              ) : null}
            </div>
            <p className="mt-1 text-xs" style={{ color: "var(--fg-muted)" }}>
              {t("maintenance.checksHint")}
            </p>
            {checks.length > 0 ? (
              <input
                type="search"
                className={`${field} text-sm`}
                style={fieldStyle}
                value={checkQuery}
                onChange={(e) => setCheckQuery(e.target.value)}
                placeholder={t("maintenance.checksSearch")}
              />
            ) : null}
            <div
              className="mt-2 max-h-48 space-y-2 overflow-y-auto rounded-md border p-2"
              style={{ borderColor: "var(--border)" }}
            >
              {checks.length === 0 ? (
                <p className="text-sm" style={{ color: "var(--fg-muted)" }}>
                  {t("maintenance.noChecks")}{" "}
                  <Link to="/admin/checks/new">{t("maintenance.createCheck")}</Link>.
                </p>
              ) : filteredChecks.length === 0 ? (
                <p className="text-sm" style={{ color: "var(--fg-muted)" }}>
                  {t("maintenance.noMatchingChecks")}
                </p>
              ) : (
                checkGroups.map((g) => (
                  <div key={g.key}>
                    {g.label ? (
                      <div
                        className="mb-1 text-[11px] font-semibold uppercase tracking-wide"
                        style={{ color: "var(--fg-muted)" }}
                      >
                        {g.label}
                      </div>
                    ) : null}
                    <div className="space-y-1">
                      {g.checks.map((c) => (
                        <label key={c.id} className="flex items-center gap-2 text-sm">
                          <input
                            type="checkbox"
                            checked={form.checkIds.includes(c.id)}
                            onChange={() => toggleCheck(c.id)}
                          />
                          {c.name}
                          <span style={{ color: "var(--fg-muted)" }}>({c.type})</span>
                        </label>
                      ))}
                    </div>
                  </div>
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
              {busy ? t("common.saving") : t("common.save")}
            </button>
            <button
              type="button"
              className="rounded-md border px-3 py-2 text-sm"
              style={{ borderColor: "var(--border)" }}
              onClick={closeForm}
            >
              {t("common.cancel")}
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
                {t("common.prev")}
              </button>
              <button
                type="button"
                className="rounded-md border px-2 py-1 text-sm"
                style={{ borderColor: "var(--border)" }}
                onClick={goToToday}
              >
                {t("common.today")}
              </button>
              <button
                type="button"
                className="rounded-md border px-2 py-1 text-sm"
                style={{ borderColor: "var(--border)" }}
                onClick={() => setMonth((m) => addMonths(m, 1))}
              >
                {t("common.next")}
              </button>
            </div>
          </div>
          <div className="grid grid-cols-7 gap-1 text-center text-xs" style={{ color: "var(--fg-muted)" }}>
            {weekdayLabels.map((d, i) => (
              <div key={i} className="py-1 font-medium">
                {d}
              </div>
            ))}
          </div>
          <div className="grid grid-cols-7 gap-1">
            {calendarDays.map((day, i) => {
              if (!day) {
                return <div key={`e-${i}`} className="min-h-16 rounded-md" />;
              }
              const hits = (windows ?? []).filter((w) => maintenanceTouchesLocalDay(w, day));
              const isSelected = selectedDay && sameDay(day, selectedDay);
              const isToday = sameDay(day, new Date());
              return (
                <div
                  key={`${day.getFullYear()}-${day.getMonth()}-${day.getDate()}`}
                  role="button"
                  tabIndex={0}
                  className="min-h-16 rounded-md border p-1 text-left text-sm transition"
                  style={{
                    borderColor: isSelected ? "var(--accent)" : "var(--border)",
                    background: isSelected
                      ? "color-mix(in oklab, var(--accent) 12%, transparent)"
                      : "var(--bg)",
                    cursor: "pointer",
                  }}
                  onClick={() => setSelectedDay(day)}
                  onKeyDown={(e) => {
                    if (e.key === "Enter" || e.key === " ") {
                      e.preventDefault();
                      setSelectedDay(day);
                    }
                  }}
                >
                  <div
                    className="inline-flex h-6 min-w-6 items-center justify-center rounded-full px-1 text-xs font-semibold"
                    style={
                      isToday
                        ? { background: "var(--accent)", color: "var(--accent-fg)" }
                        : { color: "var(--fg)" }
                    }
                  >
                    {day.getDate()}
                  </div>
                  <div className="mt-1 space-y-0.5">
                    {hits.slice(0, 3).map((w) =>
                      isAdmin ? (
                        <button
                          key={w.id}
                          type="button"
                          className="block w-full truncate rounded px-0.5 text-left text-[10px]"
                          style={{
                            background: !w.enabled
                              ? "color-mix(in oklab, var(--fg-muted) 10%, transparent)"
                              : w.active
                                ? "color-mix(in oklab, var(--warn) 35%, transparent)"
                                : "color-mix(in oklab, var(--fg-muted) 18%, transparent)",
                            color: !w.enabled ? "var(--fg-muted)" : undefined,
                            opacity: !w.enabled ? 0.55 : 1,
                            textDecoration: !w.enabled ? "line-through" : undefined,
                          }}
                          title={
                            w.enabled
                              ? w.title
                              : `${w.title} (${t("maintenance.disabled")})`
                          }
                          onClick={(e) => onChipClick(e, w)}
                        >
                          {w.title}
                        </button>
                      ) : (
                        <div
                          key={w.id}
                          className="truncate rounded px-0.5 text-[10px]"
                          style={{
                            background: !w.enabled
                              ? "color-mix(in oklab, var(--fg-muted) 10%, transparent)"
                              : w.active
                                ? "color-mix(in oklab, var(--warn) 35%, transparent)"
                                : "color-mix(in oklab, var(--fg-muted) 18%, transparent)",
                            color: !w.enabled ? "var(--fg-muted)" : undefined,
                            opacity: !w.enabled ? 0.55 : 1,
                            textDecoration: !w.enabled ? "line-through" : undefined,
                          }}
                          title={
                            w.enabled
                              ? w.title
                              : `${w.title} (${t("maintenance.disabled")})`
                          }
                        >
                          {w.title}
                        </div>
                      ),
                    )}
                    {hits.length > 3 ? (
                      <div className="text-[10px]" style={{ color: "var(--fg-muted)" }}>
                        +{hits.length - 3}
                      </div>
                    ) : null}
                  </div>
                </div>
              );
            })}
          </div>
          {selectedDay ? (
            <div className="mt-4 border-t pt-3" style={{ borderColor: "var(--border)" }}>
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="text-sm font-medium">
                  {selectedDay.toLocaleDateString(i18n.language, {
                    weekday: "long",
                    month: "short",
                    day: "numeric",
                  })}
                </div>
                {isAdmin ? (
                  <button
                    type="button"
                    className="text-xs underline-offset-2 hover:underline"
                    style={{ color: "var(--accent)" }}
                    onClick={() => scheduleOnDay(selectedDay)}
                  >
                    {t("maintenance.scheduleOnDay")}
                  </button>
                ) : null}
              </div>
              {dayWindows.length === 0 ? (
                <div className="mt-2">
                  <p className="text-sm" style={{ color: "var(--fg-muted)" }}>
                    {t("maintenance.noWindowsOnDay")}
                  </p>
                  {isAdmin ? (
                    <button
                      type="button"
                      className="mt-2 text-xs underline-offset-2 hover:underline"
                      style={{ color: "var(--accent)" }}
                      onClick={() => scheduleOnDay(selectedDay)}
                    >
                      {t("maintenance.scheduleAWindow")}
                    </button>
                  ) : null}
                </div>
              ) : (
                <ul className="mt-2 space-y-2">
                  {dayWindows.map((w) => {
                    const occ = occurrenceOnLocalDay(w, selectedDay);
                    return (
                      <li
                        key={w.id}
                        className="flex flex-wrap items-start justify-between gap-2 text-sm"
                      >
                        <div>
                          <div>
                            {w.title}
                            {!w.enabled ? (
                              <span className="ml-2 text-xs" style={{ color: "var(--fg-muted)" }}>
                                {t("maintenance.disabled")}
                              </span>
                            ) : w.active ? (
                              <span className="ml-2 text-xs" style={{ color: "var(--warn)" }}>
                                {t("maintenance.active")}
                              </span>
                            ) : null}
                            {w.recurrence ? (
                              <span className="ml-2 text-xs" style={{ color: "var(--fg-muted)" }}>
                                {recurrenceLabel(w.recurrence)}
                              </span>
                            ) : null}
                          </div>
                          {occ ? (
                            <div className="mt-0.5 text-xs" style={{ color: "var(--fg-muted)" }}>
                              {formatOccRange(occ.start, occ.end, w.timezone)} · {checksLabel(w)}
                            </div>
                          ) : (
                            <div className="mt-0.5 text-xs" style={{ color: "var(--fg-muted)" }}>
                              {checksLabel(w)}
                            </div>
                          )}
                        </div>
                        {isAdmin ? (
                          <button
                            type="button"
                            className="text-xs underline-offset-2 hover:underline"
                            style={{ color: "var(--fg-muted)" }}
                            onClick={() => openEdit(w)}
                          >
                            {t("common.edit")}
                          </button>
                        ) : null}
                      </li>
                    );
                  })}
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
            {t("maintenance.allWindows")}
          </h2>
          {windows == null ? (
            <p className="mt-3 text-sm" style={{ color: "var(--fg-muted)" }}>
              {t("common.loading")}
            </p>
          ) : windows.length === 0 ? (
            <p className="mt-3 text-sm" style={{ color: "var(--fg-muted)" }}>
              {t("maintenance.empty")}
            </p>
          ) : (
            <div className="mt-3 space-y-4">
              {currentWindows.length > 0 ? (
                <ul className="space-y-3">{currentWindows.map(renderWindowRow)}</ul>
              ) : (
                <p className="text-sm" style={{ color: "var(--fg-muted)" }}>
                  {t("maintenance.noCurrent")}
                </p>
              )}
              {pastWindows.length > 0 ? (
                <div>
                  <button
                    type="button"
                    className="text-xs font-medium underline-offset-2 hover:underline"
                    style={{ color: "var(--fg-muted)" }}
                    onClick={() => setShowPast((v) => !v)}
                  >
                    {showPast
                      ? t("maintenance.hidePast", { count: pastWindows.length })
                      : t("maintenance.showPast", { count: pastWindows.length })}
                  </button>
                  {showPast ? <ul className="mt-3 space-y-3">{pastWindows.map(renderWindowRow)}</ul> : null}
                </div>
              ) : null}
            </div>
          )}
        </section>
      </div>
    </div>
  );
}
