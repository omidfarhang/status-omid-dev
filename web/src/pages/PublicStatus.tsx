import { useEffect, useId, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { Link, useParams, useSearchParams } from "react-router-dom";
import { historySegmentColor } from "@/components/MiniStatusStrip";
import { Feedback } from "@/components/Feedback";
import {
  api,
  sortStatusWindows,
  statusWindowMs,
  type PublicComponent,
  type PublicDayCell,
  type PublicLocation,
  type PublicLocationCheck,
  type PublicStatus as PublicStatusData,
  type StatusPageGroup,
} from "@/lib/api";
import { useDocumentTitle, useFavicon } from "@/lib/branding";
import { startPublicPolling } from "@/lib/publicPolling";
import {
  ActiveIncident, MaintenanceBlock, HistoryDays, PublicStatusHeader, publicHistoryPath, usePublicHistory,
} from "./PublicHistory";

function overallColor(overall: string): string {
  switch (overall) {
    case "operational":
      return "var(--ok)";
    case "degraded":
      return "var(--warn)";
    case "partial_outage":
      return "var(--warn)";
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

function formatBucket(date: string, locale: string): string {
  if (/^\d{4}-\d{2}-\d{2}$/.test(date)) {
    return new Date(date).toLocaleDateString(locale, { month: "short", day: "numeric", year: "numeric", timeZone: "UTC" });
  }
  const d = new Date(date);
  if (Number.isNaN(d.getTime())) return date;
  return d.toLocaleString(locale, {
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

function parseWindowMs(window: string): number {
  return statusWindowMs(window);
}

const historyLegend = [
  ["operational", "public.operational"],
  ["degraded", "public.degraded"],
  ["incident", "public.incident"],
  ["no_data", "public.noData"],
] as const;

function HistoryLegend({ id }: { id: string }) {
  const { t } = useTranslation();
  return (
    <>
      <ul className="mb-2 flex flex-wrap gap-x-4 gap-y-1 text-xs text-[var(--fg-muted)]" aria-label={t("public.uptimeHistory")}>
        {historyLegend.map(([status, label]) => (
          <li key={status} className="inline-flex items-center gap-1.5">
            <span className="size-2 rounded-full" style={{ background: historySegmentColor(status) }} aria-hidden />
            {t(label)}
          </li>
        ))}
      </ul>
      <p id={id} className="mb-3 text-xs text-[var(--fg-muted)]">{t("public.historyHint")}</p>
    </>
  );
}

function HistoryStrip({
  cells,
  rangeLabel,
  name,
  hintId,
}: {
  cells: PublicDayCell[];
  rangeLabel: { start: string; end: string };
  name: string;
  hintId: string;
}) {
  const { t, i18n } = useTranslation();
  const [cursor, setCursor] = useState<string>();
  const [preview, setPreview] = useState<string>();
  const [hovered, setHovered] = useState<string>();
  const focusIndex = cells.findIndex((cell) => cell.date === cursor);
  const tabIndex = focusIndex >= 0 ? focusIndex : cells.length - 1;
  const selected = cells.find((cell) => cell.date === (hovered ?? preview));
  const number = new Intl.NumberFormat(i18n.language, { maximumFractionDigits: 1 });
  const describe = (cell: PublicDayCell) => {
    const label = t(historyLegend.find(([status]) => status === cell.status)?.[1] ?? "public.noData");
    const status = cell.incident_count && cell.status === "incident" ? `${label} ×${number.format(cell.incident_count)}` : label;
    return [
      formatBucket(cell.date, i18n.language),
      status,
      cell.uptime_pct != null ? t("public.uptimePct", { pct: number.format(cell.uptime_pct) }) : null,
    ].filter(Boolean).join(" · ");
  };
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

function ComponentRow({
  component,
  rangeLabel,
  hintId,
}: {
  component: PublicComponent;
  rangeLabel: { start: string; end: string };
  hintId: string;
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
        <HistoryStrip cells={component.day_strip ?? []} rangeLabel={rangeLabel} name={component.name} hintId={hintId} />
      </div>
    </div>
  );
}

function LocationCheckRow({
  check,
  rangeLabel,
  hintId,
}: {
  check: PublicLocationCheck;
  rangeLabel: { start: string; end: string };
  hintId: string;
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
        <HistoryStrip cells={check.day_strip ?? []} rangeLabel={rangeLabel} name={check.name} hintId={hintId} />
      </div>
    </div>
  );
}

function LocationSection({
  location,
  rangeLabel,
  hintId,
}: {
  location: PublicLocation;
  rangeLabel: { start: string; end: string };
  hintId: string;
}) {
  const { t } = useTranslation();
  const labelKey = componentLabelKey(location.status);
  const [open, setOpen] = useState(false);
  return (
    <details
      className="mb-3 overflow-hidden rounded-2xl border"
      style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
      onToggle={(event) => setOpen(event.currentTarget.open)}
    >
      <summary className="cursor-pointer px-5 py-3 text-sm focus-visible:-outline-offset-2">
        <span className="ms-2 font-medium">{location.name}</span>
        {" · "}
        <span className="font-medium" style={{ color: overallColor(location.status) }}>
          {labelKey ? t(labelKey) : location.status}
        </span>
      </summary>
      {open && (location.checks.length === 0 ? (
        <p className="px-5 py-8 text-sm" style={{ color: "var(--fg-muted)" }}>
          {t("public.noChecksInLocation")}
        </p>
      ) : (
        location.checks.map((c) => (
          <LocationCheckRow key={c.id} check={c} rangeLabel={rangeLabel} hintId={hintId} />
        ))
      ))}
    </details>
  );
}


const selectClass = "rounded-md border px-2 py-1 text-sm";
const selectStyle = { borderColor: "var(--border)", background: "var(--bg)" };

export function PublicStatusPage() {
  const { t, i18n } = useTranslation();
  const { slug: slugParam } = useParams();
  const [searchParams, setSearchParams] = useSearchParams();
  const [snapshot, setSnapshot] = useState<{ slug?: string; request: string; data: PublicStatusData }>();
  const [failedRequest, setFailedRequest] = useState<string>();
  const hintId = useId();

  const window = searchParams.get("window") ?? undefined;
  const end = searchParams.get("end") ?? undefined;
  const groupFilter = searchParams.get("group") ?? "";
  const slug = slugParam?.trim() || undefined;
  const request = JSON.stringify([slug, window, end, groupFilter]);
  const data = snapshot?.slug === slug ? snapshot?.data : undefined;
  const error = failedRequest === request;
  const history = usePublicHistory(slug, undefined, undefined, true);
  const activeIncidents = history?.data?.active_incidents ?? [];
  const scheduledMaintenance = history?.data?.scheduled_maintenance ?? [];

  useFavicon(data?.favicon_url);
  useDocumentTitle(data?.title ?? null);

  useEffect(() => startPublicPolling(async (isCurrent) => {
    try {
      const next = await api.publicStatus({ window, end, slug, group: groupFilter, includeEvents: false });
      if (isCurrent()) {
        setSnapshot({ slug, request, data: next });
        setFailedRequest(undefined);
      }
      return next.settings?.refresh_interval_sec;
    } catch {
      if (isCurrent()) setFailedRequest(request);
      return undefined;
    }
  }), [window, end, slug, groupFilter, request]);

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


  const rangeLabel = useMemo(() => {
    const endAt = data?.end ? new Date(data.end) : new Date();
    const win = data?.window ?? "90d";
    const startAt = new Date(endAt.getTime() - parseWindowMs(win));
    const daily = (data?.interval ?? "1d") === "1d";
    if (daily) {
      return {
        start: startAt.toLocaleDateString(i18n.language, { month: "short", day: "numeric", timeZone: "UTC" }),
        end: new Date(endAt.getTime() - 1).toLocaleDateString(i18n.language, { month: "short", day: "numeric", timeZone: "UTC" }),
      };
    }
    return {
      start: startAt.toLocaleString(i18n.language, { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" }),
      end: end ? endAt.toLocaleString(i18n.language, { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" }) : t("public.now"),
    };
  }, [data?.end, data?.window, data?.interval, end, i18n.language, t]);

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
    <main className="mx-auto flex min-h-screen max-w-3xl flex-col px-4 py-8 sm:px-6 sm:py-12">
      <PublicStatusHeader page={data} />

      {!data ? (
        <Feedback kind={error ? "error" : "loading"}>{t(error ? "public.statusUnavailable" : "loading")}</Feedback>
      ) : (
          <section className="mb-6 border-y py-4" style={{ borderColor: "var(--border)" }}>
            <div className="text-xs font-medium" style={{ color: "var(--fg-muted)" }}>
              {t("overview.overallHealth")}
            </div>
            <h2 className="mt-1 flex items-center gap-2 text-lg font-semibold" style={{ color: overallColor(data.overall) }}>
              <span className="size-2 shrink-0 rounded-full bg-current" aria-hidden />
              {t(!data.components?.length ? "public.noComponents" :
                data.overall === "operational" ? "public.allOperational" : componentLabelKey(data.overall) || "public.unknown")}
            </h2>
            {data.setup_needed && !data.components?.length ? (
              <p className="mt-2 text-sm" style={{ color: "var(--fg-muted)" }}>
                {t("public.monitoringSetup")}
              </p>
            ) : null}
            {data.generated_at ? (
              <p className="mt-2 text-xs" style={{ color: "var(--fg-muted)" }}>
                {t("public.asOf", { time: new Date(data.generated_at).toLocaleString(i18n.language) })}
              </p>
            ) : null}
            {error ? <p role="status" className="mt-2 text-sm text-[var(--warn)]">{t("public.statusDelayed")}</p> : null}
          </section>
      )}
      {history?.error ? <p role="status" className="mb-3 text-sm text-[var(--warn)]">{t(
        history.data ? "public.eventsDelayed" : "public.eventsUnavailable",
      )}</p> : null}

          {activeIncidents.length > 0 ? (
            <section className="mb-6 rounded-xl border px-4 py-3" style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}>
              <h2 className="text-base font-semibold">{t("public.activeIncidents")}</h2>
              {activeIncidents.map((incident) => <ActiveIncident key={incident.id} incident={incident} slug={slug} />)}
            </section>
          ) : null}

          {scheduledMaintenance.length > 0 ? (
            <section className="mb-6 rounded-xl border px-4 py-3" style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}>
              <h2 className="text-base font-semibold">{t("public.scheduledMaintenance")}</h2>
              {scheduledMaintenance.map((item) => <MaintenanceBlock key={item.id} item={item} />)}
            </section>
          ) : null}

      {data ? (
        <>
          <div
            className="mb-3 flex flex-wrap items-center gap-2 text-sm"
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
                className="rounded-md border px-2 py-1 text-xs disabled:opacity-40"
                style={{ borderColor: "var(--border)" }}
                onClick={() => seek(-1)}
                disabled={!canSeekBack}
              >
                {t("public.earlier")}
              </button>
              <button
                type="button"
                className="rounded-md border px-2 py-1 text-xs disabled:opacity-40"
                style={{ borderColor: "var(--border)" }}
                onClick={() => seek(1)}
                disabled={!end}
              >
                {t("public.later")}
              </button>
              <button
                type="button"
                className="rounded-md border px-2 py-1 text-xs disabled:opacity-40"
                style={{ borderColor: "var(--border)" }}
                onClick={() => seek(0)}
                disabled={!end}
              >
                {t("public.live")}
              </button>
            </div>
          </div>
          {snapshot?.request !== request ? <Feedback className="mb-3" kind={error ? "error" : "loading"}>
            {t(error ? "public.previousHistory" : "loading")}
          </Feedback> : null}
          <HistoryLegend id={hintId} />

          <section
            className="mb-10 overflow-hidden rounded-2xl border"
            style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
          >
            <h2
              className="border-b px-5 py-3 text-base font-semibold"
              style={{ borderColor: "var(--border)" }}
            >
              {t("public.components")}
            </h2>
            {visibleComponents.length === 0 ? (
              <p className="px-5 py-8 text-sm" style={{ color: "var(--fg-muted)" }}>
                {t("public.noComponents")}
              </p>
            ) : (
              visibleComponents.map((c) => (
                <ComponentRow key={c.id} component={c} rangeLabel={rangeLabel} hintId={hintId} />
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
              <div className="mb-7">
                {visibleLocations.map((loc) => (
                  <LocationSection key={loc.id} location={loc} rangeLabel={rangeLabel} hintId={hintId} />
                ))}
              </div>
            </>
          )}

        </>
      ) : null}

      <section>
        <div className="mb-3 flex flex-wrap items-baseline justify-between gap-2">
          <h2 className="text-base font-semibold">{t("public.statusHistory")}</h2>
          <Link to={publicHistoryPath(slug)} className="text-sm underline underline-offset-2" style={{ color: "var(--accent)" }}>
            {t("public.viewFullHistory")}
          </Link>
        </div>
        <p className="mb-3 text-sm" style={{ color: "var(--fg-muted)" }}>{t("public.recentHistoryDays")} · {t("public.historyTimezone")}</p>
        {history?.error && !history.data ? (
          <Feedback kind="error">{t("public.historyUnavailable")}</Feedback>
        ) : history?.data ? (
          <HistoryDays days={history.data.days} slug={slug} />
        ) : <p style={{ color: "var(--fg-muted)" }}>{t("loading")}</p>}
      </section>
    </main>
  );
}
