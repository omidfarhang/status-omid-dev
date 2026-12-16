import { useId } from "react";
import { useTranslation } from "react-i18next";
import { Area, AreaChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import type { Agent, AgentHealthSample, AgentHealthUsage } from "@/lib/api";

const muted = { color: "var(--fg-muted)" };
const panel = { borderColor: "var(--border)", background: "var(--bg-elevated)" };
const hour = 60 * 60 * 1000;
const resourceColors = {
  normal: "var(--ok)",
  warning: "var(--warn)",
  critical: "var(--danger)",
};

function utilization(usage?: AgentHealthUsage) {
  return usage?.total_bytes ? usage.used_bytes / usage.total_bytes : undefined;
}

function resourceState(ratio?: number, elevated?: boolean, sustained?: boolean) {
  if (sustained || (ratio != null && ratio >= 0.95)) return "critical";
  if (elevated || (ratio != null && ratio >= 0.8)) return "warning";
  if (ratio != null || elevated != null || sustained != null) return "normal";
}

function percent(value: number, locale: string) {
  return new Intl.NumberFormat(locale, { style: "percent", maximumFractionDigits: 1 }).format(value / 100);
}

function bytes(value: number, locale: string) {
  const units = ["byte", "kilobyte", "megabyte", "gigabyte", "terabyte"] as const;
  const unit = Math.min(units.length - 1, Math.floor(Math.log10(Math.max(value, 1)) / 3));
  return new Intl.NumberFormat(locale, { style: "unit", unit: units[unit], maximumFractionDigits: 1 })
    .format(value / 1000 ** unit);
}

export function AgentHealthSummary({ agent }: { agent: Agent }) {
  const { t, i18n } = useTranslation();
  const sample = agent.health;
  if (!sample) return <span style={muted}>{t("agents.health.unreported")}</span>;
  if (agent.health_stale) return <span style={muted}>{t("agents.health.stale")}</span>;
  const issues = [
    sample.dns === false && t("agents.health.dns"),
    sample.https === false && t("agents.health.https"),
    sample.cpu === true && t("agents.health.cpu"),
    sample.memory === true && t("agents.health.ram"),
    sample.disks?.some((disk) => disk.low) && t("agents.health.disk"),
  ].filter(Boolean);
  const cpu = sample.cpu_percent != null && `${t("agents.health.cpu")} ${percent(sample.cpu_percent, i18n.language)}`;
  const ram = sample.ram && `${t("agents.health.ram")} ${bytes(sample.ram.used_bytes, i18n.language)}`;
  return (
    <div className="space-y-0.5 text-xs">
      <div style={{ color: issues.length ? "var(--warn)" : "var(--ok)" }}>
        {issues.length ? t("agents.health.issues", { items: issues.join(" · ") }) : t("agents.health.reporting")}
      </div>
      {cpu || ram ? <div className="tabular-nums" style={muted}>{[cpu, ram].filter(Boolean).join(" · ")}</div> : null}
    </div>
  );
}

function trend(history: AgentHealthSample[], scope: AgentHealthSample["scope"], metric: (sample: AgentHealthSample) => number | undefined) {
  const points: { ts: number; value: number | null }[] = [];
  let previous: number | undefined;
  for (const sample of history) {
    const ts = Date.parse(sample.sampled_at);
    if (previous != null && ts - previous > 45_000) {
      points.push({ ts: previous + 30_000, value: null });
    }
    points.push({ ts, value: sample.scope === scope ? metric(sample) ?? null : null });
    previous = ts;
  }
  return points;
}

function ResourceTrend({ title, current, note, history, scope, metric, format, end, capacity, expandScale, state }: {
  title: string;
  current: string;
  note?: string;
  history: AgentHealthSample[];
  scope: AgentHealthSample["scope"];
  metric: (sample: AgentHealthSample) => number | undefined;
  format: (value: number) => string;
  end: number;
  capacity?: number;
  expandScale?: boolean;
  state?: keyof typeof resourceColors;
}) {
  const { t, i18n } = useTranslation();
  const gradientId = useId();
  const start = end - hour;
  const points = trend(history, scope, metric).map(({ ts, value }) => ({
    ts,
    value,
    plotted: value == null || capacity == null || expandScale ? value : Math.min(value, capacity),
  }));
  const visible = points.filter((point) => point.ts >= start && point.ts <= end && point.value != null);
  const peak = expandScale ? visible.reduce((max, point) => Math.max(max, point.value ?? 0), 0) : 0;
  const max = capacity == null ? undefined : Math.max(1, capacity, Math.ceil(peak / 100) * 100);
  const color = state ? resourceColors[state] : "var(--fg-muted)";
  const time = new Intl.DateTimeFormat(i18n.language, { hour: "numeric", minute: "2-digit" });
  return (
    <figure className="min-w-0 rounded-xl border p-3" style={panel}>
      <figcaption className="flex flex-wrap items-baseline justify-between gap-x-2 break-all">
        <span className="text-sm font-medium">{title}</span>
        <span className="text-sm font-semibold tabular-nums" style={{ color }}>{current}</span>
      </figcaption>
      {state && <p className="mt-1 text-xs" style={{ color }}>{t(`agents.health.resourceState.${state}`)}</p>}
      {note && <p className="mt-1 text-xs" style={muted}>{note}</p>}
      <div className="mt-2 h-24" dir="ltr">
        {visible.length ? (
          <ResponsiveContainer width="100%" height="100%">
            <AreaChart data={points} margin={{ top: 8, right: 6, bottom: 8, left: 0 }}>
              <defs>
                <linearGradient id={gradientId} x1="0%" y1="0%" x2="0%" y2="100%">
                  <stop offset="0%" stopColor={color} stopOpacity={0.3} />
                  <stop offset="100%" stopColor={color} stopOpacity={0} />
                </linearGradient>
              </defs>
              <CartesianGrid stroke="var(--border)" fill="var(--bg)"
                horizontalValues={max == null ? undefined : [0, max / 4, max / 2, max * 0.75, max]}
                verticalValues={[start, start + hour / 4, start + hour / 2, start + hour * 0.75, end]} />
              <XAxis dataKey="ts" type="number" domain={[start, end]} allowDataOverflow hide />
              <YAxis domain={[0, max ?? "auto"]} allowDataOverflow={max != null} width="auto"
                ticks={max == null ? undefined : capacity === 0 ? [0] : [0, max]} tickCount={3}
                tickFormatter={format} tick={{ fill: "var(--fg-muted)", fontSize: 10 }}
                axisLine={false} tickLine={false} interval="preserveStartEnd" />
              <Tooltip
                labelFormatter={(value) => time.format(Number(value))}
                formatter={(value, _, item) => [format(item.payload?.value ?? Number(value)), title]}
                contentStyle={{ background: "var(--bg-elevated)", borderColor: "var(--border)", color: "var(--fg)", direction: i18n.dir() }}
                labelStyle={{ color: "var(--fg-muted)" }}
              />
              <Area type="linear" dataKey="plotted" name={title} stroke={color} strokeWidth={2}
                fill={`url(#${gradientId})`} fillOpacity={1} baseValue={0}
                dot={{ r: 1.2, fill: color }} connectNulls={false} isAnimationActive={false} />
            </AreaChart>
          </ResponsiveContainer>
        ) : <p className="flex h-full items-center justify-center text-xs" style={muted}>{t("agents.health.noTrend")}</p>}
      </div>
    </figure>
  );
}

export function AgentHealthDetails({ agent }: { agent: Agent }) {
  const { t, i18n } = useTranslation();
  const sample = agent.health;
  const history = agent.health_history ?? [];
  const locale = i18n.language;
  const missing = t("agents.health.unavailable");
  const formatBytes = (value: number) => bytes(value, locale);
  const formatPercent = (value: number) => percent(value, locale);
  const usage = (value?: AgentHealthUsage) => {
    if (!value) return missing;
    const used = formatBytes(value.used_bytes);
    return value.total_bytes == null ? used : t("agents.health.usedOfTotal", { used, total: formatBytes(value.total_bytes) });
  };
  const pressure = (value?: number) => value == null ? "" : t("agents.health.pressure", { value: formatPercent(value) });
  const state = (ratio?: number, elevated?: boolean, sustained?: boolean) =>
    agent.health_stale ? undefined : resourceState(ratio, elevated, sustained);
  const probes = [
    { label: t("agents.health.dns"), target: sample?.dns_name, result: sample?.dns, resolvers: sample?.dns_resolvers },
    { label: t("agents.health.https"), target: sample?.https_host, result: sample?.https },
    { label: t("agents.health.gateway"), target: sample?.gateway_address, result: sample?.gateway },
    ...(sample?.gateway_ipv6_address ? [
      { label: t("agents.health.gatewayIPv6"), target: sample.gateway_ipv6_address, result: sample.gateway_ipv6 },
    ] : []),
  ];
  const chart = { history, scope: sample?.scope, end: Math.max(Date.now(), Date.parse(sample?.sampled_at ?? "") || 0) };
  return (
    <section className="space-y-3 rounded-2xl border p-4" style={panel}>
      <div>
        <h2 className="text-base font-semibold">{t("agents.health.title")}</h2>
        {sample ? (
          <p className="mt-1 text-sm" style={muted}>
            {t("agents.health.lastSample", { time: new Date(sample.sampled_at).toLocaleString(locale) })}
            {agent.health_stale ? ` · ${t("agents.health.stale")}` : null}
          </p>
        ) : <p className="mt-1 text-sm" style={muted}>{t("agents.health.noSample")}</p>}
      </div>
      {sample && (
        <>
          <dl className="grid gap-3 sm:grid-cols-3">
            {probes.map(({ label, target, result, resolvers }) => (
              <div key={label} className="min-w-0">
                <dt className="text-sm font-medium">{label}</dt>
                <dd className="text-sm" style={{ color: result == null || agent.health_stale ? "var(--fg-muted)" : result ? "var(--ok)" : "var(--danger)" }}>
                  {result == null ? missing : t(result ? "agents.health.passed" : "agents.health.failed")}
                </dd>
                {target && <dd className="break-all text-xs" style={muted}><bdi>{target}</bdi></dd>}
                {resolvers?.length ? <dd className="break-all text-xs" style={muted}>{t("agents.health.resolvers")}: <bdi>{resolvers.join(", ")}</bdi></dd> : null}
              </div>
            ))}
          </dl>
          {sample.scope && (
            <>
              <h3 className="text-sm font-semibold">{t("agents.health.resources", { scope: t(`agents.health.${sample.scope}`) })}</h3>
              <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
                <ResourceTrend {...chart} title={t("agents.health.cpu")} capacity={100} expandScale
                  current={sample.cpu_percent == null ? missing : formatPercent(sample.cpu_percent)}
                  state={state(sample.scope === "host" && sample.cpu_percent != null ? sample.cpu_percent / 100 : undefined,
                    sample.cpu_pressure == null ? undefined : sample.cpu_pressure >= 20, sample.cpu)}
                  note={[sample.scope === "container" ? t("agents.health.oneCore") : "", pressure(sample.cpu_pressure)]
                    .filter(Boolean).join(" · ")}
                  metric={(entry) => entry.cpu_percent} format={formatPercent} />
                <ResourceTrend {...chart} title={t("agents.health.ram")} current={usage(sample.ram)} capacity={sample.ram?.total_bytes}
                  state={state(utilization(sample.ram), sample.memory_pressure == null ? undefined : sample.memory_pressure >= 10, sample.memory)}
                  note={pressure(sample.memory_pressure)} metric={(entry) => entry.ram?.used_bytes} format={formatBytes} />
                <ResourceTrend {...chart} title={t("agents.health.swap")} capacity={sample.swap?.total_bytes}
                  state={state(utilization(sample.swap))}
                  current={sample.swap?.total_bytes === 0 && sample.swap.used_bytes === 0 ? t("agents.health.noSwap") : usage(sample.swap)}
                  metric={(entry) => entry.swap?.used_bytes} format={formatBytes} />
                {sample.disks?.map((disk) => (
                  <ResourceTrend {...chart} key={disk.path}
                    title={t("agents.health.diskPath", { path: disk.path })}
                    current={usage(disk.usage)}
                    capacity={disk.usage?.total_bytes}
                    state={state(disk.usage?.total_bytes && disk.available_bytes != null
                      ? 1 - disk.available_bytes / disk.usage.total_bytes : utilization(disk.usage), disk.low)}
                    note={[
                      disk.available_bytes == null ? "" : t("agents.health.availableBytes", { value: formatBytes(disk.available_bytes) }),
                      disk.low ? t("agents.health.lowDisk") : "",
                    ].filter(Boolean).join(" · ")}
                    metric={(entry) => entry.disks?.find(({ path }) => disk.path === path)?.usage?.used_bytes}
                    format={formatBytes} />
                ))}
              </div>
              {!sample.disks?.length && <p className="text-xs" style={muted}>{t("agents.health.noDisk")}</p>}
            </>
          )}
        </>
      )}
    </section>
  );
}
