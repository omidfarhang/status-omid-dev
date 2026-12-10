import { useEffect, useMemo, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { Link, useParams, useSearchParams } from "react-router-dom";
import { LocaleSwitcher } from "@/components/LocaleSwitcher";
import { ThemeCycleButton } from "@/components/ThemeCycleButton";
import {
  api,
  sortStatusWindows,
  statusWindowMs,
  type PublicComponent,
  type PublicDayCell,
  type PublicIncident,
  displayedIncidentSeverity,
  type PublicLocation,
  type PublicLocationCheck,
  type PublicMaintenanceWindow,
  type PublicStatus as PublicStatusData,
  type StatusPageGroup,
} from "@/lib/api";
import { useBranding, useDocumentTitle, useFavicon } from "@/lib/branding";
import { cycleTheme, loadStoredTheme, type Theme } from "@/lib/theme";

function overallColor(overall: string): string {
  switch (overall) {
    case "operational":
      return "var(--ok)";
    case "degraded":
    case "maintenance":
      return "var(--warn)";
    case "partial_outage":
    case "major_outage":
      return "var(--danger)";
    default:
      return "var(--fg-muted)";
  }
}

function componentLabelKey(status: string): string {
  switch (status) {
    case "operational":
      return "public.operational";
    case "degraded":
      return "public.degraded";
    case "partial_outage":
      return "public.partialOutage";
    case "major_outage":
      return "public.majorOutage";
    case "maintenance":
      return "public.maintenance";
    case "unknown":
      return "public.unknown";
    default:
      return "";
  }
}

function dayColor(status: string): string {
  switch (status) {
    case "operational":
      return "var(--ok)";
    case "degraded":
      return "var(--warn)";
    case "incident":
      return "var(--danger)";
    default:
      return "color-mix(in oklab, var(--fg-muted) 35%, transparent)";
  }
}

function formatBucket(date: string): string {
  if (/^\d{4}-\d{2}-\d{2}$/.test(date)) {
    const d = new Date(date + "T12:00:00Z");
    return d.toLocaleDateString(undefined, { month: "short", day: "numeric", year: "numeric" });
  }
  const d = new Date(date);
  if (Number.isNaN(d.getTime())) return date;
  return d.toLocaleString(undefined, {
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

function parseWindowMs(window: string): number {
  return statusWindowMs(window);
}

function groupIncidentsByDay(incidents: PublicIncident[], locale: string): { day: string; items: PublicIncident[] }[] {
  const map = new Map<string, PublicIncident[]>();
  for (const inc of incidents) {
    const day = new Date(inc.resolved_at ?? inc.opened_at).toLocaleDateString(locale, { dateStyle: "long" });
    const list = map.get(day) ?? [];
    list.push(inc);
    map.set(day, list);
  }
  return [...map.entries()].map(([day, items]) => ({ day, items }));
}

function HistoryStrip({
  cells,
  rangeLabel,
}: {
  cells: PublicDayCell[];
  rangeLabel: { start: string; end: string };
}) {
  const { t } = useTranslation();
  const [tip, setTip] = useState<{ cell: PublicDayCell; x: number; y: number } | null>(null);

  const showTip = (cell: PublicDayCell, el: HTMLElement) => {
    const r = el.getBoundingClientRect();
    const pad = 8;
    const x = Math.min(Math.max(r.left + r.width / 2, pad), window.innerWidth - pad);
    setTip({ cell, x, y: r.top });
  };

  const hideTip = () => setTip(null);

  useEffect(() => {
    if (!tip) return;
    const clear = () => setTip(null);
    window.addEventListener("scroll", clear, true);
    window.addEventListener("resize", clear);
    return () => {
      window.removeEventListener("scroll", clear, true);
      window.removeEventListener("resize", clear);
    };
  }, [tip]);

  return (
    <div className="relative">
      <div
        className="flex w-full gap-px"
        aria-label={t("public.uptimeHistory")}
        onMouseLeave={hideTip}
      >
        {cells.map((cell) => (
          <button
            key={cell.date}
            type="button"
            className="h-8 min-w-0 flex-1 rounded-[1px] transition-opacity hover:opacity-80 focus:outline-none focus-visible:ring-1"
            style={{ background: dayColor(cell.status) }}
            aria-label={`${formatBucket(cell.date)} — ${cell.status}${
              cell.uptime_pct != null ? ` (${cell.uptime_pct.toFixed(1)}%)` : ""
            }`}
            onMouseEnter={(e) => showTip(cell, e.currentTarget)}
            onFocus={(e) => showTip(cell, e.currentTarget)}
            onBlur={hideTip}
          />
        ))}
      </div>
      <div className="mt-1 flex justify-between text-[10px]" style={{ color: "var(--fg-muted)" }}>
        <span>{rangeLabel.start}</span>
        <span>{rangeLabel.end}</span>
      </div>
      {tip
        ? createPortal(
            <div
              className="pointer-events-none fixed z-50 max-w-xs rounded-md border px-2 py-1 text-xs shadow-md"
              style={{
                left: tip.x,
                top: tip.y - 8,
                transform: "translate(-50%, -100%)",
                borderColor: "var(--border)",
                background: "var(--bg-elevated)",
                color: "var(--fg)",
              }}
              role="tooltip"
            >
              <div className="font-medium whitespace-nowrap">{formatBucket(tip.cell.date)}</div>
              <div style={{ color: "var(--fg-muted)" }}>
                {tip.cell.status === "no_data"
                  ? t("public.unknown")
                  : tip.cell.status === "incident"
                    ? `${t("overview.incidents")}${tip.cell.incident_count ? ` ×${tip.cell.incident_count}` : ""}`
                    : tip.cell.status === "degraded"
                      ? t("public.degraded")
                      : t("public.operational")}
                {tip.cell.uptime_pct != null
                  ? ` · ${t("public.uptimePct", { pct: tip.cell.uptime_pct.toFixed(1) })}`
                  : ""}
              </div>
            </div>,
            document.body,
          )
        : null}
    </div>
  );
}

function ComponentRow({
  component,
  rangeLabel,
}: {
  component: PublicComponent;
  rangeLabel: { start: string; end: string };
}) {
  const { t } = useTranslation();
  const labelKey = componentLabelKey(component.status);
  return (
    <div
      className="border-b px-4 py-4 last:border-b-0 sm:px-5"
      style={{ borderColor: "var(--border)" }}
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="font-medium">{component.name}</div>
        <div className="text-sm font-medium" style={{ color: overallColor(component.status) }}>
          {labelKey ? t(labelKey) : component.status}
        </div>
      </div>
      <div className="mt-3">
        <HistoryStrip cells={component.day_strip ?? []} rangeLabel={rangeLabel} />
      </div>
    </div>
  );
}

function LocationCheckRow({
  check,
  rangeLabel,
}: {
  check: PublicLocationCheck;
  rangeLabel: { start: string; end: string };
}) {
  const { t } = useTranslation();
  const labelKey = componentLabelKey(check.status);
  return (
    <div
      className="border-b px-4 py-4 last:border-b-0 sm:px-5"
      style={{ borderColor: "var(--border)" }}
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="font-medium">{check.name}</div>
        <div className="text-sm font-medium" style={{ color: overallColor(check.status) }}>
          {labelKey ? t(labelKey) : check.status}
        </div>
      </div>
      <div className="mt-3">
        <HistoryStrip cells={check.day_strip ?? []} rangeLabel={rangeLabel} />
      </div>
    </div>
  );
}

function LocationSection({
  location,
  rangeLabel,
}: {
  location: PublicLocation;
  rangeLabel: { start: string; end: string };
}) {
  const { t } = useTranslation();
  const labelKey = componentLabelKey(location.status);
  return (
    <section
      className="mb-10 overflow-hidden rounded-2xl border"
      style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
    >
      <div
        className="flex flex-wrap items-center justify-between gap-2 border-b px-5 py-3"
        style={{ borderColor: "var(--border)" }}
      >
        <div className="text-sm font-medium">{location.name}</div>
        <div className="text-sm font-medium" style={{ color: overallColor(location.status) }}>
          {labelKey ? t(labelKey) : location.status}
        </div>
      </div>
      {location.checks.length === 0 ? (
        <p className="px-5 py-8 text-sm" style={{ color: "var(--fg-muted)" }}>
          {t("public.noChecksInLocation")}
        </p>
      ) : (
        location.checks.map((c) => (
          <LocationCheckRow key={c.id} check={c} rangeLabel={rangeLabel} />
        ))
      )}
    </section>
  );
}

function IncidentBlock({ incident }: { incident: PublicIncident }) {
  const { t, i18n } = useTranslation();
  const formatTime = (value: string) => new Date(value).toLocaleString(i18n.language, { dateStyle: "medium", timeStyle: "short" });
  const severity = displayedIncidentSeverity(incident);
  return (
    <article className="border-b py-4 last:border-b-0" style={{ borderColor: "var(--border)" }}>
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <h3 className="font-medium">
          {incident.check_name || t("common.check", { id: incident.check_id })}
        </h3>
        <span
          className="text-xs uppercase tracking-wide"
          style={{ color: incident.status === "open" ? (severity === "minor" ? "var(--warn)" : "var(--danger)") : "var(--fg-muted)" }}
        >
          {t(`incidentSeverity.${severity}`)} · {t(incident.status === "open" ? "public.incidentOpen" : "public.incidentResolved")}
        </span>
      </div>
      <p className="mt-1 text-sm" style={{ color: "var(--fg-muted)" }}>
        {t("public.incidentOpenedAt", { time: formatTime(incident.opened_at) })}
        {incident.resolved_at ? ` · ${t("public.incidentResolvedAt", { time: formatTime(incident.resolved_at) })}` : ""}
      </p>
      {incident.summary && incident.updates?.[0]?.message !== incident.summary ? (
        <p className="mt-2 text-sm" style={{ color: "var(--fg-muted)" }}>{incident.summary}</p>
      ) : null}
      {(incident.updates?.length ?? 0) > 0 ? (
        <ul className="mt-3 space-y-2 border-s-2 ps-3" style={{ borderColor: "var(--border)" }}>
          {incident.updates.map((u) => (
            <li key={u.id} className="text-sm">
              <span className="font-medium capitalize">{t(`public.incidentUpdate.${u.status}`, { defaultValue: u.status })}{u.severity ? ` · ${t(`incidentSeverity.${u.severity}`)}` : ""}</span>
              <span className="mx-1.5" style={{ color: "var(--fg-muted)" }}>
                · {formatTime(u.created_at)}
              </span>
              {u.message ? <div style={{ color: "var(--fg-muted)" }}>{u.message}</div> : null}
            </li>
          ))}
        </ul>
      ) : null}
    </article>
  );
}

const selectClass = "rounded-md border px-2 py-1 text-sm";
const selectStyle = { borderColor: "var(--border)", background: "var(--bg)" };

export function PublicStatusPage() {
  const { t, i18n } = useTranslation();
  const { brandLabel } = useBranding();
  const { slug: slugParam } = useParams();
  const [searchParams, setSearchParams] = useSearchParams();
  const [data, setData] = useState<PublicStatusData | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [theme, setTheme] = useState<Theme>(() => loadStoredTheme());

  const window = searchParams.get("window") ?? undefined;
  const end = searchParams.get("end") ?? undefined;
  const groupFilter = searchParams.get("group") ?? "";
  const slug = slugParam?.trim() || undefined;

  useFavicon(data?.favicon_url);
  useDocumentTitle(data?.title ?? null);

  useEffect(() => {
    let cancelled = false;
    let timer: number | undefined;

    const load = () =>
      api
        .publicStatus({ window, end, slug, group: groupFilter })
        .then((d) => {
          if (cancelled) return;
          setData(d);
          setError(null);
          const ms = Math.max(10, d.settings?.refresh_interval_sec ?? 30) * 1000;
          if (timer) globalThis.clearInterval(timer);
          timer = globalThis.setInterval(() => void load(), ms);
        })
        .catch((e: Error) => {
          if (!cancelled) setError(e.message);
        });

    void load();
    return () => {
      cancelled = true;
      if (timer) globalThis.clearInterval(timer);
    };
  }, [window, end, slug, groupFilter]);

  const groups: StatusPageGroup[] = data?.settings?.groups ?? [];
  const activeWindow = data?.window ?? window ?? data?.settings?.default_window ?? "90d";
  const windowChoices = useMemo(() => {
    const allowed = data?.settings?.allowed_windows ?? [];
    return sortStatusWindows(allowed.length ? allowed : [activeWindow]);
  }, [data?.settings?.allowed_windows, activeWindow]);
  const showGroupFilter = groups.length > 1;
  const showWindow = windowChoices.length > 1;
  const retentionDays = data?.settings?.retention_days ?? 30;
  const canSeekBack = useMemo(() => {
    const endAt = end ? new Date(end) : data?.end ? new Date(data.end) : new Date();
    const winMs = parseWindowMs(activeWindow);
    const nextEnd = endAt.getTime() - winMs;
    const retentionStart = Date.now() - retentionDays * 24 * 3600_000;
    return nextEnd + winMs > retentionStart + 60_000;
  }, [end, data?.end, activeWindow, retentionDays]);
  const activeCheckIds = useMemo(() => {
    if (!groupFilter) return null;
    const g = groups.find((x) => x.id === groupFilter);
    return g ? new Set(g.check_ids) : null;
  }, [groupFilter, groups]);

  const visibleComponents = useMemo(() => {
    const comps = data?.components ?? [];
    if (!activeCheckIds) return comps;
    return comps.filter((c) => activeCheckIds.has(c.id));
  }, [data?.components, activeCheckIds]);

  const visibleLocations = useMemo(() => {
    const locs = data?.locations ?? [];
    if (!activeCheckIds) return locs;
    return locs
      .map((loc) => ({
        ...loc,
        checks: loc.checks.filter((c) => activeCheckIds.has(c.id)),
      }))
      .filter((loc) => loc.checks.length > 0);
  }, [data?.locations, activeCheckIds]);

  const filteredIncidents = useMemo(() => {
    const incs = data?.incidents ?? [];
    if (!activeCheckIds) return incs;
    return incs.filter((i) => activeCheckIds.has(i.check_id));
  }, [data?.incidents, activeCheckIds]);

  const activeIncidents = filteredIncidents.filter((incident) => incident.status === "open");
  const grouped = groupIncidentsByDay(filteredIncidents.filter((incident) => incident.status === "resolved"), i18n.language);
  const formatEventTime = (value: string) => new Date(value).toLocaleString(i18n.language, {
    dateStyle: "medium", timeStyle: "short",
  });
  const renderMaintenance = (items: PublicMaintenanceWindow[], completed = false) => (
    <ul className="mt-3 divide-y" style={{ borderColor: "var(--border)" }}>
      {items.map((item) => (
        <li key={`${item.id}:${item.starts_at}`} className="py-2 text-sm" style={{ borderColor: "var(--border)" }}>
          <div className="flex flex-wrap items-baseline justify-between gap-x-2">
            <span className="font-medium">{item.title}</span>
            <span className="text-xs" style={{ color: "var(--fg-muted)" }}>
              {t(completed ? "public.maintenanceCompleted" : item.active ? "public.maintenanceInProgress" : "public.maintenanceUpcoming")}
            </span>
          </div>
          {item.description ? <p className="mt-1" style={{ color: "var(--fg-muted)" }}>{item.description}</p> : null}
          <p className="mt-1 text-xs" style={{ color: "var(--fg-muted)" }}>
            {t("public.eventTimeRange", { start: formatEventTime(item.starts_at), end: formatEventTime(item.ends_at) })}
          </p>
          {item.check_names?.length ? (
            <p className="mt-1 text-xs" style={{ color: "var(--fg-muted)" }}>
              {t("public.affectedComponents", { names: new Intl.ListFormat(i18n.language).format(item.check_names) })}
            </p>
          ) : null}
        </li>
      ))}
    </ul>
  );

  const rangeLabel = useMemo(() => {
    const endAt = data?.end ? new Date(data.end) : new Date();
    const win = data?.window ?? "90d";
    const startAt = new Date(endAt.getTime() - parseWindowMs(win));
    const daily = (data?.interval ?? "1d") === "1d";
    if (daily) {
      return {
        start: startAt.toLocaleDateString(undefined, { month: "short", day: "numeric" }),
        end: new Date(endAt.getTime() - 1).toLocaleDateString(i18n.language, { month: "short", day: "numeric" }),
      };
    }
    return {
      start: startAt.toLocaleString(undefined, { month: "short", day: "numeric", hour: "2-digit" }),
      end: end ? endAt.toLocaleString(undefined, { month: "short", day: "numeric", hour: "2-digit" }) : "Now",
    };
  }, [data?.end, data?.window, data?.interval, end, i18n.language]);

  const patchParams = (patch: Record<string, string | null>) => {
    const next = new URLSearchParams(searchParams);
    for (const [k, v] of Object.entries(patch)) {
      if (v == null || v === "") next.delete(k);
      else next.set(k, v);
    }
    next.delete("interval");
    if (next.get("window") === data?.settings?.default_window) next.delete("window");
    setSearchParams(next, { replace: true });
  };

  const seek = (dir: -1 | 0 | 1) => {
    if (dir === 0) {
      patchParams({ end: null });
      return;
    }
    const base = end ? new Date(end) : data?.end ? new Date(data.end) : new Date();
    const ms = parseWindowMs(activeWindow);
    const next = new Date(base.getTime() + dir * ms);
    if (next.getTime() >= Date.now() - 60_000) {
      patchParams({ end: null });
      return;
    }
    if (dir < 0) {
      const retentionStart = Date.now() - retentionDays * 24 * 3600_000;
      if (next.getTime() < retentionStart) {
        patchParams({ end: new Date(Math.max(retentionStart + ms, next.getTime())).toISOString() });
        return;
      }
    }
    patchParams({ end: next.toISOString() });
  };

  return (
    <div className="mx-auto flex min-h-screen max-w-3xl flex-col px-4 py-12 sm:py-16">
      <header className="mb-8">
        <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
          <p className="text-xs uppercase tracking-[0.2em]" style={{ color: "var(--fg-muted)" }}>
            {brandLabel}
          </p>
          <div className="flex items-center gap-2">
            <LocaleSwitcher compact />
            <ThemeCycleButton theme={theme} onCycle={() => setTheme(cycleTheme(theme))} />
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-4">
          {data?.logo_url ? (
            <img
              src={data.logo_url}
              alt=""
              className="h-10 w-auto max-w-[12rem] object-contain"
            />
          ) : null}
          <h1 className="text-4xl font-semibold tracking-tight" style={{ fontFamily: "var(--font-display)" }}>
            {data?.title ?? brandLabel}
          </h1>
        </div>
        {data?.blurb ? (
          <p className="mt-3 max-w-xl text-base" style={{ color: "var(--fg-muted)" }}>
            {data.blurb}
          </p>
        ) : null}
      </header>

      {error ? (
        <p style={{ color: "var(--danger)" }}>{error}</p>
      ) : !data ? (
        <p style={{ color: "var(--fg-muted)" }}>{t("loading")}</p>
      ) : (
        <>
          <div
            className="mb-6 flex flex-wrap items-center gap-2 rounded-xl border px-3 py-2 text-sm"
            style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
          >
            {showGroupFilter ? (
              <select
                className={selectClass}
                style={selectStyle}
                value={groupFilter}
                aria-label={t("public.group")}
                onChange={(e) => patchParams({ group: e.target.value || null })}
              >
                <option value="">{t("public.allGroups")}</option>
                {groups.map((g) => (
                  <option key={g.id} value={g.id}>
                    {g.name}
                  </option>
                ))}
              </select>
            ) : null}
            {showWindow ? (
              <select
                className={selectClass}
                style={selectStyle}
                value={window && windowChoices.includes(window) ? window : activeWindow}
                aria-label={t("public.window")}
                onChange={(e) => patchParams({ window: e.target.value })}
              >
                {windowChoices.map((w) => (
                  <option key={w} value={w}>
                    {w}
                  </option>
                ))}
              </select>
            ) : null}
            <div className="ms-auto flex items-center gap-1">
              <button
                type="button"
                className="rounded border px-2 py-1 text-xs disabled:opacity-40"
                style={{ borderColor: "var(--border)" }}
                onClick={() => seek(-1)}
                disabled={!canSeekBack}
              >
                {t("public.earlier")}
              </button>
              <button
                type="button"
                className="rounded border px-2 py-1 text-xs disabled:opacity-40"
                style={{ borderColor: "var(--border)" }}
                onClick={() => seek(1)}
                disabled={!end}
              >
                {t("public.later")}
              </button>
              <button
                type="button"
                className="rounded border px-2 py-1 text-xs disabled:opacity-40"
                style={{ borderColor: "var(--border)" }}
                onClick={() => seek(0)}
                disabled={!end}
              >
                {t("public.live")}
              </button>
            </div>
          </div>

          <section
            className="mb-8 rounded-2xl border px-5 py-6"
            style={{
              borderColor: "var(--border)",
              background: "var(--bg-elevated)",
              borderInlineStartWidth: 4,
              borderInlineStartColor: overallColor(data.overall),
            }}
          >
            <div className="text-xs uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
              {t("overview.overallHealth")}
            </div>
            <div className="mt-1 text-2xl font-semibold" style={{ color: overallColor(data.overall) }}>
              {data.overall_label || data.overall}
            </div>
            {data.message ? (
              <p className="mt-2 text-sm" style={{ color: "var(--fg-muted)" }}>
                {data.message}
              </p>
            ) : null}
            {data.generated_at ? (
              <p className="mt-2 text-xs" style={{ color: "var(--fg-muted)" }}>
                {t("public.asOf", { time: new Date(data.generated_at).toLocaleString() })}
              </p>
            ) : null}
          </section>

          {activeIncidents.length > 0 ? (
            <section className="mb-8 rounded-2xl border px-5 py-4" style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}>
              <h2 className="text-sm font-medium">{t("public.activeIncidents")}</h2>
              {activeIncidents.map((incident) => <IncidentBlock key={incident.id} incident={incident} />)}
            </section>
          ) : null}

          {data.scheduled_maintenance?.length ? (
            <section className="mb-8 rounded-2xl border px-5 py-4" style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}>
              <h2 className="text-sm font-medium">{t("public.scheduledMaintenance")}</h2>
              {renderMaintenance(data.scheduled_maintenance)}
            </section>
          ) : null}

          <section
            className="mb-10 overflow-hidden rounded-2xl border"
            style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
          >
            <div
              className="border-b px-5 py-3 text-sm font-medium"
              style={{ borderColor: "var(--border)" }}
            >
              {t("public.components")}
            </div>
            {visibleComponents.length === 0 ? (
              <p className="px-5 py-8 text-sm" style={{ color: "var(--fg-muted)" }}>
                {t("public.noComponents")}
              </p>
            ) : (
              visibleComponents.map((c) => (
                <ComponentRow key={c.id} component={c} rangeLabel={rangeLabel} />
              ))
            )}
          </section>

          {visibleLocations.length === 0 ? (
            <section
              className="mb-10 overflow-hidden rounded-2xl border"
              style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
            >
              <div
                className="border-b px-5 py-3 text-sm font-medium"
                style={{ borderColor: "var(--border)" }}
              >
                {t("public.locations")}
              </div>
              <p className="px-5 py-8 text-sm" style={{ color: "var(--fg-muted)" }}>
                {t("public.noLocations")}
              </p>
            </section>
          ) : (
            <>
              <h2
                className="mb-3 text-sm font-medium uppercase tracking-wide"
                style={{ color: "var(--fg-muted)" }}
              >
                {t("public.locations")}
              </h2>
              {visibleLocations.map((loc) => (
                <LocationSection key={loc.id} location={loc} rangeLabel={rangeLabel} />
              ))}
            </>
          )}

          <section>
            <h2 className="mb-3 text-xl font-semibold" style={{ fontFamily: "var(--font-display)" }}>
              {t("public.pastIncidents")}
            </h2>
            {grouped.length === 0 ? (
              <p
                className="rounded-2xl border border-dashed px-5 py-8 text-sm"
                style={{ borderColor: "var(--border)", color: "var(--fg-muted)" }}
              >
                {t("public.noIncidents")}
              </p>
            ) : (
              <div
                className="rounded-2xl border px-5"
                style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
              >
                {grouped.map(({ day, items }) => (
                  <div key={day} className="border-b last:border-b-0" style={{ borderColor: "var(--border)" }}>
                    <div
                      className="pt-4 text-xs font-medium uppercase tracking-wide"
                      style={{ color: "var(--fg-muted)" }}
                    >
                      {day}
                    </div>
                    {items.map((inc) => (
                      <IncidentBlock key={inc.id} incident={inc} />
                    ))}
                  </div>
                ))}
              </div>
            )}
          </section>
          {data.past_maintenance?.length ? (
            <section className="mt-8">
              <h2 className="mb-3 text-xl font-semibold" style={{ fontFamily: "var(--font-display)" }}>
                {t("public.pastMaintenance")}
              </h2>
              <div className="rounded-2xl border px-5 pb-2" style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}>
                {renderMaintenance(data.past_maintenance, true)}
              </div>
            </section>
          ) : null}
        </>
      )}

      <p className="mt-auto pt-12 text-sm" style={{ color: "var(--fg-muted)" }}>
        <Link to="/admin" className="underline-offset-2 hover:underline">
          {t("public.admin")}
        </Link>
      </p>
    </div>
  );
}
