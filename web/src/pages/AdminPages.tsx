import { useEffect, useState } from "react";
import { EmptyState, Feedback } from "@/components/Feedback";
import { useDisplayTimeZone } from "@/lib/timezone";
import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";
import {
  Bar,
  type BarShapeProps,
  CartesianGrid,
  ComposedChart,
  Line,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import { LiveBadge } from "@/components/LiveBadge";
import { CheckStateLabel } from "@/components/CheckStateLabel";
import { MiniStatusStrip } from "@/components/MiniStatusStrip";
import { PageHeader } from "@/components/PageHeader";
import {
  ADMIN_STATS_WINDOWS,
  DEFAULT_OVERVIEW_WINDOW,
  CHECK_LIST_WINDOWS,
  api,
  displayedIncidentSeverity,
  type Check,
  type Overview,
  type Page,
} from "@/lib/api";
import { incidentTitle } from "@/lib/incidentTitle";
import { relativeTime } from "@/lib/relativeTime";

function duration(seconds: number, locale: string) {
  const unit = seconds >= 3600 ? "hour" : seconds >= 60 ? "minute" : "second";
  const divisor = unit === "hour" ? 3600 : unit === "minute" ? 60 : 1;
  return new Intl.NumberFormat(locale, { style: "unit", unit, unitDisplay: "short" }).format(Math.floor(seconds / divisor));
}

export function OverviewPage() {
  const { t, i18n } = useTranslation();
  const timeZone = useDisplayTimeZone();
  const [histWindow, setHistWindow] = useState<string>(DEFAULT_OVERVIEW_WINDOW);
  const [stripWindow, setStripWindow] = useState<string>("60m");
  const [snapshot, setSnapshot] = useState<{
    overview: Overview;
    checks: Page<Check>;
    updatedAt: Date;
  } | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    let timer: ReturnType<typeof setTimeout>;
    const load = async () => {
      try {
        const [overview, page] = await Promise.all([
          api.overview(histWindow),
          api.listChecks({ limit: 25, window: stripWindow }),
        ]);
        if (cancelled) return;
        setSnapshot({ overview, checks: page, updatedAt: new Date() });
        setError(null);
      } catch (cause) {
        if (cancelled) return;
        setError(cause instanceof Error ? cause.message : String(cause));
      }
      timer = setTimeout(load, 5000);
    };
    void load();
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [histWindow, stripWindow]);

  const header = (
    <PageHeader
      title={t("overview.title")}
      subtitle={t("overview.subtitle")}
      action={snapshot && (
        <div className="flex flex-wrap items-center gap-2 text-xs text-[var(--fg-muted)]">
          {error !== null ? <span className="font-medium text-[var(--warn)]">{t("overview.stale")}</span> : <LiveBadge />}
          {t("overview.lastUpdated", { time: snapshot.updatedAt.toLocaleString(i18n.language, { timeZone }) })}
        </div>
      )}
    />
  );
  if (!snapshot) {
    return (
      <div className="space-y-4">
        {header}
        {error !== null ? <Feedback kind="error">{error}</Feedback> : <Feedback kind="loading">{t("loading")}</Feedback>}
      </div>
    );
  }

  const data = snapshot.overview;
  const checks = snapshot.checks.items;
  const totalChecks = snapshot.checks.total;
  const health = overviewHealth(data, t);
  const history = data.history?.map((bucket) => ({
    ...bucket,
    uptime_pct: bucket.result_total > 0 ? bucket.uptime_pct : null,
  })) ?? [];

  const interval = histWindow === "24h" ? "hour" : histWindow.endsWith("h") ? "minute" : "day";
  const metrics = [
    { label: t("overview.stat.checksUp"), value: data.checks_up, accent: "var(--ok)", to: "checks?state=up" },
    { label: t("overview.stat.checksDown"), value: data.checks_down, accent: "var(--danger)", to: "checks?state=down" },
    { label: t("overview.stat.warn"), value: data.checks_warn ?? 0, accent: "var(--warn)", to: "checks?state=warn" },
    { label: t("overview.stat.unknown"), value: data.checks_unknown, to: "checks?state=unknown" },
    { label: t("overview.stat.maintenance"), value: data.checks_maintenance, to: "checks?state=maintenance" },
    { label: t("overview.stat.agentsOnline"), value: data.agents_online, accent: "var(--ok)", to: "agents?status=online" },
    { label: t("overview.stat.agentsOffline"), value: data.agents_offline, accent: "var(--danger)", to: "agents?status=offline" },
  ];

  return (
    <div className="space-y-4">
      {header}
      {error !== null ? <Feedback kind="error">{error}</Feedback> : null}

      <div
        className="flex flex-wrap items-center gap-3 rounded-xl border px-4 py-3"
        style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
      >
        <div className="h-2.5 w-2.5 rounded-full" style={{ background: health.color }} aria-hidden />
        <div className="min-w-0">
          <div className="text-[11px] uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
            {t("overview.overallHealth")}
          </div>
          <div className="text-lg font-semibold leading-tight" style={{ color: health.color }}>
            {health.label}
          </div>
        </div>
      </div>

      {data.offline_agents?.length > 0 && (
        <section>
          <h2 className="text-base font-semibold">{t("overview.offlineAgents")}</h2>
          <ul className="mt-2 divide-y rounded-xl border border-[var(--border)] bg-[var(--bg-elevated)]">
            {data.offline_agents.map((agent) => {
              const seen = relativeTime(agent.last_seen, i18n.language, timeZone);
              return (
                <li key={agent.id} className="border-[var(--border)]">
                  <Link to={`/admin/agents/${agent.id}`} className="flex flex-wrap items-center gap-2 px-3 py-2 text-sm hover:bg-[var(--row-hover)]">
                    <span className="font-medium">{agent.name}</span>
                    <span title={seen?.absolute} className="text-[var(--fg-muted)]">
                      {seen ? t("overview.lastSeen", { time: seen.label }) : t("overview.neverSeen")}
                    </span>
                    <span className="ms-auto" style={{ color: agent.uncovered ? "var(--warn)" : "var(--fg-muted)" }}>
                      {t("overview.uncovered", { count: agent.uncovered })}
                    </span>
                  </Link>
                </li>
              );
            })}
          </ul>
        </section>
      )}

      <div className="grid gap-4 sm:grid-cols-2">
        <section>
          <h2 className="text-base font-semibold">
            {t("overview.recentIncidents")}
          </h2>
          {data.recent_incidents.length === 0 ? (
            <p className="mt-2 text-sm" style={{ color: "var(--fg-muted)" }}>
              {t("overview.noIncidents")}
            </p>
          ) : (
            <ul className="mt-2 divide-y rounded-xl border" style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}>
              {data.recent_incidents.map((inc) => (
                <li
                  key={inc.id}
                  className="px-3 py-2 text-sm"
                  style={{ borderColor: "var(--border)" }}
                >
                  <Link to={`/admin/incidents/${inc.id}`} className="font-medium hover:underline">
                    {incidentTitle(inc, t, i18n.language)}
                  </Link>
                  <span className="mx-1.5" style={{ color: "var(--fg-muted)" }}>
                    · <span style={{ color: displayedIncidentSeverity(inc) === "minor" ? "var(--warn)" : "var(--danger)" }}>
                      {t(`incidentSeverity.${displayedIncidentSeverity(inc)}`)}
                    </span> · {t(inc.status === "resolved" ? "overview.resolvedAfter" : "overview.openFor", {
                      duration: duration(inc.duration_sec ?? 0, i18n.language),
                    })}
                  </span>
                  <div className="text-xs" style={{ color: "var(--fg-muted)" }}>
                    {new Date(inc.opened_at).toLocaleString(i18n.language, { timeZone })}
                    {inc.summary ? ` — ${inc.summary}` : ""}
                    {inc.status !== "resolved" && inc.confirming_agents?.length ? ` · ${inc.confirming_agents.join(", ")}` : ""}
                  </div>
                </li>
              ))}
            </ul>
          )}
        </section>
        <section>
          <h2 className="text-base font-semibold">
            {t("overview.topProblems")}
          </h2>
          {data.top_problems.length === 0 ? (
            <p className="mt-2 text-sm" style={{ color: "var(--fg-muted)" }}>
              {t("overview.noProblems")}
            </p>
          ) : (
            <ul className="mt-2 divide-y rounded-xl border" style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}>
              {data.top_problems.map((check) => {
                const problem = data.problems?.[check.id];
                const checked = relativeTime(problem?.checked_at, i18n.language, timeZone);
                return (
                <li key={check.id} style={{ borderColor: "var(--border)" }}>
                  <Link
                    to={`/admin/checks/${check.id}`}
                    className="block px-3 py-2 text-sm hover:bg-[var(--row-hover)]"
                  >
                    <div className="flex items-center justify-between gap-2">
                      <span className="truncate font-medium">{check.name}</span>
                      <CheckStateLabel state={check.state} />
                    </div>
                    {problem && (
                      <div className="mt-1 text-xs text-[var(--fg-muted)]">
                        {problem.failing > 0 && t("overview.failing", { failing: problem.failing, total: problem.locations })}
                        {checked && <span title={checked.absolute}>{problem.failing > 0 && " · "}{t("overview.checked", { time: checked.label })}</span>}
                        {problem.agent && <div className="break-words">{problem.agent}{problem.message && `: ${problem.message}`}</div>}
                      </div>
                    )}
                  </Link>
                </li>
                );
              })}
            </ul>
          )}
        </section>
      </div>

      <div
        className="grid grid-cols-2 gap-px overflow-hidden rounded-xl border sm:grid-cols-4 lg:grid-cols-7"
        style={{ borderColor: "var(--border)", background: "var(--border)" }}
      >
        {metrics.map((m) => (
          <Link
            key={m.label}
            to={`/admin/${m.to}`}
            className="bg-[var(--bg-elevated)] px-3 py-2.5 hover:bg-[var(--selected)] focus-visible:bg-[var(--selected)] focus-visible:outline-offset-[-2px]"
          >
            <div className="text-[10px] uppercase tracking-wide text-[var(--fg-muted)]">
              {m.label}
            </div>
            <div className="mt-0.5 text-xl font-semibold tabular-nums" style={{ color: m.accent }}>
              {m.value ?? "—"}
            </div>
          </Link>
        ))}
      </div>

      {totalChecks === 0 ? (
        <EmptyState>
          {t("overview.empty")}{" "}
          <Link to="/admin/checks/new" className="underline-offset-2 hover:underline">
            {t("overview.createCheck")}
          </Link>{" "}
          {t("overview.emptyHint")}
        </EmptyState>
      ) : null}

      <section>
          <div className="flex flex-wrap items-end justify-between gap-2">
            <div>
              <h2 className="text-base font-semibold">
                {t("overview.history")}
              </h2>
              <p className="mt-0.5 text-[11px]" style={{ color: "var(--fg-muted)" }}>
                {t("public.historyTimezone", { zone: timeZone })} · {t("overview.retentionHint")} · {t("overview.barHint")}
              </p>
            </div>
            <div className="flex flex-wrap gap-1">
              {ADMIN_STATS_WINDOWS.map((window) => (
                <button
                  key={window}
                  type="button"
                  aria-pressed={histWindow === window}
                  className="rounded-md border px-2 py-0.5 text-[11px]"
                  style={{
                    borderColor: "var(--border)",
                    background: histWindow === window ? "var(--accent)" : "var(--bg-elevated)",
                    color: histWindow === window ? "var(--accent-fg)" : "inherit",
                  }}
                  onClick={() => setHistWindow(window)}
                >
                  {window}
                </button>
              ))}
            </div>
          </div>
          <div
            className="mt-2 h-44 rounded-xl border p-2 sm:h-52"
            style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
          >
            {data.history_window !== histWindow ? (
              <Feedback kind={error ? "error" : "loading"}>{error ?? t("loading")}</Feedback>
            ) : !history.some((bucket) => bucket.result_total > 0 || bucket.incidents_opened > 0) ? (
              <p className="flex h-full items-center justify-center text-sm" style={{ color: "var(--fg-muted)" }}>
                {t("overview.noHistory")}
              </p>
            ) : (
              <ResponsiveContainer width="100%" height="100%">
                <ComposedChart data={history}>
                  <CartesianGrid strokeDasharray="3 3" stroke="var(--border)" yAxisId="left" />
                  <XAxis dataKey="bucket" tick={{ fontSize: 10 }} minTickGap={16} stroke="var(--fg-muted)" />
                  <YAxis
                    yAxisId="left"
                    domain={[0, 100]}
                    tick={{ fontSize: 10 }}
                    stroke="var(--fg-muted)"
                    unit="%"
                    width={36}
                  />
                  <YAxis
                    yAxisId="right"
                    orientation="right"
                    allowDecimals={false}
                    tick={{ fontSize: 10 }}
                    stroke="var(--fg-muted)"
                    width={28}
                  />
                  <Tooltip filterNull={false} formatter={(value, name) => [value ?? t("public.noData"), name]} />
                  <Line
                    yAxisId="left"
                    type="monotone"
                    dataKey="uptime_pct"
                    name={t("overview.uptimePct")}
                    stroke="var(--ok)"
                    strokeWidth={2}
                    connectNulls={false}
                    dot={{ r: 2 }}
                  />
                  <Bar
                    yAxisId="right"
                    dataKey="incidents_opened"
                    name={t("overview.incidents")}
                    fill="var(--danger)"
                    opacity={0.55}
                    isAnimationActive={false}
                    shape={({ x, y, width, height, payload }: BarShapeProps) => {
                      if (!payload.start || !payload.incidents_opened) return null;
                      const query = new URLSearchParams({ opened_at: payload.start, interval });
                      return (
                        <a href={`/admin/incidents?${query}`} aria-label={t("overview.barLabel", { time: payload.bucket, count: payload.incidents_opened })}>
                          <rect x={x} y={y} width={width} height={height} fill="var(--danger)" className="cursor-pointer opacity-60 hover:opacity-100" />
                        </a>
                      );
                    }}
                  />
                </ComposedChart>
              </ResponsiveContainer>
            )}
          </div>
      </section>

      {checks.length > 0 ? (
        <section>
          <div className="mb-2 flex flex-wrap items-end justify-between gap-2">
            <h2 className="text-base font-semibold">
              {t("overview.allChecks")}
              {totalChecks > checks.length && (
                <span className="ms-2 text-sm font-normal text-[var(--fg-muted)]">
                  {t("overview.checksPreview", { count: checks.length, total: totalChecks })}
                </span>
              )}
            </h2>
            <div className="flex flex-wrap items-center gap-3">
              <label className="flex items-center gap-1.5 text-xs" style={{ color: "var(--fg-muted)" }}>
                <span>{t("checks.filter.window")}</span>
                <select
                  className="rounded-md border px-2 py-0.5 text-xs"
                  style={{
                    borderColor: "var(--border)",
                    background: "var(--bg-elevated)",
                    color: "var(--fg)",
                  }}
                  value={stripWindow}
                  onChange={(e) => setStripWindow(e.target.value)}
                >
                  {CHECK_LIST_WINDOWS.map((w) => (
                    <option key={w} value={w}>
                      {t(`checks.windows.${w}`)}
                    </option>
                  ))}
                </select>
              </label>
              <Link
                to="/admin/checks"
                className="text-xs underline-offset-2 hover:underline"
                style={{ color: "var(--fg-muted)" }}
              >
                {t("overview.viewAll")}
              </Link>
            </div>
          </div>
          <div className="ui-table-frame">
            <table className="ui-table min-w-[640px]">
              <thead>
                <tr className="text-xs">
                  <th className="px-3 py-2 font-medium">{t("overview.checkCol")}</th>
                  <th className="px-3 py-2 font-medium">{t("overview.typeCol")}</th>
                  <th className="px-3 py-2 font-medium">{t("overview.stateCol")}</th>
                  <th className="min-w-[10rem] px-3 py-2 font-medium">{t("checks.cols.status")}</th>
                  <th className="ui-reading px-3 py-2 font-medium">{t("overview.intervalCol")}</th>
                </tr>
              </thead>
              <tbody>
                {checks.map((c) => (
                  <tr key={c.id} className="border-t" style={{ borderColor: "var(--border)" }}>
                    <td className="px-3 py-1.5">
                      <Link to={`/admin/checks/${c.id}`} className="font-medium hover:underline">
                        {c.name}
                      </Link>
                    </td>
                    <td className="px-3 py-1.5 text-xs uppercase" style={{ color: "var(--fg-muted)" }}>
                      {c.type}
                    </td>
                    <td className="px-3 py-1.5">
                      <CheckStateLabel state={c.state} />
                    </td>
                    <td className="px-3 py-1.5 align-middle">
                      <MiniStatusStrip cells={c.status_strip ?? []} />
                    </td>
                    <td className="ui-reading px-3 py-1.5" style={{ color: "var(--fg-muted)" }}>
                      {c.interval_sec}s
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
      ) : null}
    </div>
  );
}

function overviewHealth(
  data: Overview,
  t: (key: string) => string,
): { label: string; color: string } {
  const warn = data.checks_warn ?? 0;
  const total =
    data.checks_up + data.checks_down + warn + data.checks_unknown + data.checks_maintenance;
  if (total === 0) {
    return { label: t("overview.health.none"), color: "var(--fg-muted)" };
  }
  if (data.checks_down === total) {
    return { label: t("overview.health.major"), color: "var(--danger)" };
  }
  if (data.checks_down > 0) {
    return { label: t("overview.health.partial"), color: "var(--danger)" };
  }
  if (warn > 0 || data.checks_unknown > 0) {
    return { label: t("overview.health.degraded"), color: "var(--warn)" };
  }
  if (data.checks_maintenance === total) {
    return { label: t("overview.health.maintenance"), color: "var(--warn)" };
  }
  return { label: t("overview.health.ok"), color: "var(--ok)" };
}
