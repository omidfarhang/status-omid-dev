import { useEffect, useState } from "react";
import { EmptyState, Feedback } from "@/components/Feedback";
import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";
import {
  Bar,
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
  CHECK_LIST_WINDOWS,
  api,
  displayedIncidentSeverity,
  type Check,
  type Overview,
} from "@/lib/api";

export function OverviewPage() {
  const { t } = useTranslation();
  const [histWindow, setHistWindow] = useState("7d");
  const [stripWindow, setStripWindow] = useState<string>("60m");
  const [data, setData] = useState<Overview | null>(null);
  const [checks, setChecks] = useState<Check[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    const load = () =>
      Promise.all([
        api.overview(histWindow),
        api.listChecks({ limit: 25, window: stripWindow }),
      ])
        .then(([ov, page]) => {
          if (cancelled) return;
          setData(ov);
          setChecks(page.items);
          setError(null);
        })
        .catch((e: Error) => {
          if (!cancelled) setError(e.message);
        });
    void load();
    const timer = globalThis.setInterval(() => void load(), 5000);
    return () => {
      cancelled = true;
      globalThis.clearInterval(timer);
    };
  }, [histWindow, stripWindow]);

  const totalChecks =
    (data?.checks_up ?? 0) +
    (data?.checks_down ?? 0) +
    (data?.checks_warn ?? 0) +
    (data?.checks_unknown ?? 0) +
    (data?.checks_maintenance ?? 0);

  const health = overviewHealth(data, t);
  const recentIncidents = [...(data?.recent_incidents ?? [])].sort(
    (left, right) => Number(left.status === "resolved") - Number(right.status === "resolved"),
  );

  const metrics: { label: string; value?: number; accent?: string }[] = [
    { label: t("overview.stat.checksUp"), value: data?.checks_up, accent: "var(--ok)" },
    { label: t("overview.stat.checksDown"), value: data?.checks_down, accent: "var(--danger)" },
    { label: t("overview.stat.warn"), value: data?.checks_warn, accent: "var(--warn)" },
    { label: t("overview.stat.unknown"), value: data?.checks_unknown },
    { label: t("overview.stat.maintenance"), value: data?.checks_maintenance, accent: "var(--warn)" },
    { label: t("overview.stat.agentsOnline"), value: data?.agents_online, accent: "var(--ok)" },
    { label: t("overview.stat.agentsOffline"), value: data?.agents_offline, accent: "var(--danger)" },
  ];

  return (
    <div className="space-y-4">
      <PageHeader
        title={t("overview.title")}
        subtitle={t("overview.subtitle")}
        action={<LiveBadge />}
      />
      {error ? <Feedback kind="error">{error}</Feedback> : null}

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
        {data ? (
          <p className="ms-auto text-xs sm:text-sm" style={{ color: "var(--fg-muted)" }}>
            {t("overview.counts.up", { count: data.checks_up })} ·{" "}
            {t("overview.counts.down", { count: data.checks_down })} ·{" "}
            {t("overview.counts.warn", { count: data.checks_warn ?? 0 })} ·{" "}
            {t("overview.counts.unknown", { count: data.checks_unknown })} ·{" "}
            {t("overview.counts.maintenance", { count: data.checks_maintenance })}
          </p>
        ) : null}
      </div>

      <div className="grid gap-4 sm:grid-cols-2">
        <section>
          <h2 className="text-base font-semibold">
            {t("overview.recentIncidents")}
          </h2>
          {(data?.recent_incidents?.length ?? 0) === 0 ? (
            <p className="mt-2 text-sm" style={{ color: "var(--fg-muted)" }}>
              {t("public.noIncidents")}
            </p>
          ) : (
            <ul className="mt-2 divide-y rounded-xl border" style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}>
              {recentIncidents.map((inc) => (
                <li
                  key={inc.id}
                  className="px-3 py-2 text-sm"
                  style={{ borderColor: "var(--border)" }}
                >
                  <Link to={`/admin/incidents/${inc.id}`} className="font-medium hover:underline">
                    {inc.check_name || t("common.check", { id: inc.check_id })}
                  </Link>
                  <span className="mx-1.5" style={{ color: "var(--fg-muted)" }}>
                    · {t(`incidentSeverity.${displayedIncidentSeverity(inc)}`)} · {t(inc.status === "resolved" ? "public.incidentResolved" : "public.incidentOpen")}
                  </span>
                  <div className="text-xs" style={{ color: "var(--fg-muted)" }}>
                    {new Date(inc.opened_at).toLocaleString()}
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
          {(data?.top_problems?.length ?? 0) === 0 ? (
            <p className="mt-2 text-sm" style={{ color: "var(--fg-muted)" }}>
              {t("overview.noProblems")}
            </p>
          ) : (
            <ul className="mt-2 divide-y rounded-xl border" style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}>
              {data!.top_problems.map((c) => (
                <li key={c.id} style={{ borderColor: "var(--border)" }}>
                  <Link
                    to={`/admin/checks/${c.id}`}
                      className="flex items-center justify-between gap-2 px-3 py-2 text-sm hover:bg-[var(--row-hover)]"
                  >
                    <span className="truncate font-medium">{c.name}</span>
                    <CheckStateLabel state={c.state} />
                  </Link>
                </li>
              ))}
            </ul>
          )}
        </section>
      </div>

      <div
        className="grid grid-cols-2 gap-px overflow-hidden rounded-xl border sm:grid-cols-4 lg:grid-cols-7"
        style={{ borderColor: "var(--border)", background: "var(--border)" }}
      >
        {metrics.map((m) => (
          <div key={m.label} className="px-3 py-2.5" style={{ background: "var(--bg-elevated)" }}>
            <div className="text-[10px] uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
              {m.label}
            </div>
            <div className="mt-0.5 text-xl font-semibold tabular-nums" style={{ color: m.accent }}>
              {m.value ?? "—"}
            </div>
          </div>
        ))}
      </div>

      {data && totalChecks === 0 ? (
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
                {t("overview.retentionHint")}
              </p>
            </div>
            <div className="flex flex-wrap gap-1">
              {ADMIN_STATS_WINDOWS.map((w) => (
                <button
                  key={w}
                  type="button"
                  className="rounded-md border px-2 py-0.5 text-[11px]"
                  style={{
                    borderColor: "var(--border)",
                    background: histWindow === w ? "var(--accent)" : "var(--bg-elevated)",
                    color: histWindow === w ? "var(--accent-fg)" : "inherit",
                  }}
                  onClick={() => setHistWindow(w)}
                >
                  {w}
                </button>
              ))}
            </div>
          </div>
          <div
            className="mt-2 h-44 rounded-xl border p-2 sm:h-52"
            style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
          >
            {(data?.history?.length ?? 0) === 0 ? (
              <p className="flex h-full items-center justify-center text-sm" style={{ color: "var(--fg-muted)" }}>
                {t("overview.noHistory")}
              </p>
            ) : (
              <ResponsiveContainer width="100%" height="100%">
                <ComposedChart data={data?.history ?? []}>
                  <CartesianGrid strokeDasharray="3 3" stroke="var(--border)" yAxisId="left" />
                  <XAxis dataKey="bucket" tick={{ fontSize: 10 }} stroke="var(--fg-muted)" />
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
                  <Tooltip />
                  <Line
                    yAxisId="left"
                    type="monotone"
                    dataKey="uptime_pct"
                    name={t("overview.uptimePct")}
                    stroke="var(--ok)"
                    strokeWidth={2}
                    dot={false}
                  />
                  <Bar
                    yAxisId="right"
                    dataKey="incidents_opened"
                    name={t("overview.incidents")}
                    fill="var(--danger)"
                    opacity={0.55}
                  />
                </ComposedChart>
              </ResponsiveContainer>
            )}
          </div>
      </section>

      {checks && checks.length > 0 ? (
        <section>
          <div className="mb-2 flex flex-wrap items-end justify-between gap-2">
            <h2 className="text-base font-semibold">
              {t("overview.allChecks")}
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
  data: Overview | null,
  t: (key: string) => string,
): { label: string; color: string } {
  if (!data) {
    return { label: t("overview.health.loading"), color: "var(--fg-muted)" };
  }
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
