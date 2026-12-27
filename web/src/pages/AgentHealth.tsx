import { useId, useState } from "react";
import { useDisplayTimeZone } from "@/lib/timezone";
import { useTranslation } from "react-i18next";
import { Area, AreaChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import type { Agent, AgentHealthSample, AgentHealthUsage } from "@/lib/api";
import { FilterSelect } from "@/components/FilterBar";
import { historySegmentColor } from "@/components/MiniStatusStrip";
import { HistoryStrip } from "@/components/HistoryStrip";

const muted = { color: "var(--fg-muted)" };
const panel = { borderColor: "var(--border)", background: "var(--bg-elevated)" };
const minute = 60_000;
const windows = [2, 5, 30, 60, 180, 360, 720, 1440];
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

function trend(history: AgentHealthSample[], metric: (sample: AgentHealthSample) => number | undefined) {
  const points: { ts: number; value: number | null }[] = [];
  let previous: number | undefined;
  for (const sample of history) {
    const ts = Date.parse(sample.sampled_at);
    if (previous != null && ts - previous > 45_000) {
      points.push({ ts: previous + 30_000, value: null });
    }
    points.push({ ts, value: metric(sample) ?? null });
    previous = ts;
  }
  return points;
}

function HealthTrend({ title, current, note, history, scope, metric, format, end, minutes, capacity, expandScale, state }: {
  title: string;
  current: string;
  note?: string;
  history: AgentHealthSample[];
  scope?: AgentHealthSample["scope"];
  metric: (sample: AgentHealthSample) => number | undefined;
  format: (value: number) => string;
  end: number;
  minutes: number;
  capacity?: number;
  expandScale?: boolean;
  state?: keyof typeof resourceColors;
}) {
  const { t, i18n } = useTranslation();
  const timeZone = useDisplayTimeZone();
  const gradientId = useId();
  const duration = minutes * minute;
  const start = end - duration;
  const points = trend(history, (entry) => entry.scope === scope ? metric(entry) : undefined).map(({ ts, value }) => ({
    ts,
    value,
    plotted: value == null || capacity == null || expandScale ? value : Math.min(value, capacity),
  }));
  const visible = points.filter((point) => point.ts >= start && point.ts <= end && point.value != null);
  const peak = expandScale ? visible.reduce((max, point) => Math.max(max, point.value ?? 0), 0) : 0;
  const max = capacity == null ? undefined : Math.max(1, capacity, Math.ceil(peak / 100) * 100);
  const color = state ? resourceColors[state] : "var(--fg-muted)";
  const time = new Intl.DateTimeFormat(i18n.language, {
    timeZone,
    hour: "numeric", minute: "2-digit", second: minutes <= 5 ? "2-digit" : undefined,
    ...(minutes >= 720 ? { month: "short", day: "numeric" } : {}),
  });
  return (
    <figure className="min-w-0 rounded-xl border p-3" style={panel}>
      <figcaption className="flex flex-wrap items-baseline justify-between gap-x-2 break-all">
        <span className="text-sm font-medium">{title}</span>
        <span className="text-sm font-semibold tabular-nums" style={{ color }}>{current}</span>
      </figcaption>
      {state && <p className="mt-1 text-xs" style={{ color }}>{t(`agents.health.resourceState.${state}`)}</p>}
      {note && <p className="mt-1 break-all text-xs" style={muted}>{note}</p>}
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
                verticalValues={[start, start + duration / 4, start + duration / 2, start + duration * 0.75, end]} />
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
                dot={visible.length <= 120 ? { r: 1.2, fill: color } : false} connectNulls={false} isAnimationActive={false} />
            </AreaChart>
          </ResponsiveContainer>
        ) : <p className="flex h-full items-center justify-center text-xs" style={muted}>{t("agents.health.noTrend")}</p>}
      </div>
    </figure>
  );
}

function HealthWindow({ value, onChange }: { value: number; onChange: (value: number) => void }) {
  const { t, i18n } = useTranslation();
  return (
    <FilterSelect label={t("agents.health.range")} value={value} onChange={(event) => onChange(Number(event.target.value))}>
      {windows.map((minutes) => (
        <option key={minutes} value={minutes}>
          {new Intl.NumberFormat(i18n.language, { style: "unit", unit: minutes < 60 ? "minute" : "hour" })
            .format(minutes < 60 ? minutes : minutes / 60)}
        </option>
      ))}
    </FilterSelect>
  );
}

const healthProbes = [
  { name: "dns", label: "dns", address: "dns_name", failure: "dns_failure" },
  { name: "https", label: "https", address: "https_host", failure: "https_failure" },
  { name: "gateway", label: "gateway", address: "gateway_address", failure: "gateway_failure" },
  { name: "gateway_ipv6", label: "gatewayIPv6", address: "gateway_ipv6_address", failure: "gateway_ipv6_failure" },
] as const;

type ProbeName = (typeof healthProbes)[number]["name"];
const probeStates = [
  ["operational", "passed"],
  ["incident", "failed"],
  ["no_data", "unavailable"],
] as const;
type ProbeState = (typeof probeStates)[number][0];

function probeState(result?: boolean): ProbeState {
  return result === true ? "operational" : result === false ? "incident" : "no_data";
}

function probeStatusKey(status: ProbeState) {
  return `agents.health.${probeStates.find(([key]) => key === status)?.[1] ?? "unavailable"}`;
}

function probeLatency(sample: AgentHealthSample, name: ProbeName) {
  return sample[name] === true ? sample[`${name}_latency_ms`] : undefined;
}

function latencyText(value: number, locale: string) {
  const format = new Intl.NumberFormat(locale, { style: "unit", unit: "millisecond", maximumFractionDigits: 1 });
  return value < 1 ? `<${format.format(1)}` : format.format(value);
}

function probeCells(history: AgentHealthSample[], name: ProbeName, start: number, end: number) {
  const sampleInterval = 30_000;
  const interval = Math.ceil((end - start) / (60 * sampleInterval)) * sampleInterval;
  const alignedStart = Math.floor(start / sampleInterval) * sampleInterval;
  const cells = Array.from({ length: Math.ceil((end - alignedStart) / interval) }, (_, index) => {
    const boundary = alignedStart + index * interval;
    return { date: String(boundary), start: Math.max(start, boundary), end: Math.min(end, boundary + interval),
      status: "no_data" as ProbeState, total: 0, failed: 0, timed: 0, latencyTotal: 0 };
  });
  for (const entry of history) {
    const time = Date.parse(entry.sampled_at);
    const result = entry[name];
    if (result == null || time < start || time > end) continue;
    const cell = cells[Math.floor((time - alignedStart) / interval)];
    if (!cell) continue;
    cell.total++;
    if (!result) cell.failed++;
    cell.status = cell.failed ? "incident" : "operational";
    const latency = probeLatency(entry, name);
    if (latency != null && latency >= 0) {
      cell.timed++;
      cell.latencyTotal += latency;
    }
  }
  return cells;
}

function ProbeHistory({ title, name, history, end, minutes, hintId }: {
  title: string; name: ProbeName;
  history: AgentHealthSample[]; end: number; minutes: number; hintId: string;
}) {
  const { t, i18n } = useTranslation();
  const timeZone = useDisplayTimeZone();
  const start = end - minutes * minute;
  const cells = probeCells(history, name, start, end);
  const time = new Intl.DateTimeFormat(i18n.language, {
    timeZone,
    hour: "numeric", minute: "2-digit", second: minutes <= 5 ? "2-digit" : undefined,
    ...(minutes >= 720 ? { month: "short", day: "numeric" } : {}),
  });
  const number = new Intl.NumberFormat(i18n.language);
  const describe = (cell: (typeof cells)[number]) => {
    const status = cell.total > 1 && cell.failed
      ? t("agents.health.failedSamples", { failed: number.format(cell.failed), total: number.format(cell.total) })
      : t(probeStatusKey(cell.status));
    const latency = cell.timed ? latencyText(cell.latencyTotal / cell.timed, i18n.language) : null;
    return [time.formatRange(cell.start, cell.end), status, latency && (cell.timed > 1
      ? t("agents.health.averageLatency", { latency }) : latency)].filter(Boolean).join(" · ");
  };
  return (
    <figure className="min-w-0 space-y-1 rounded-xl border p-3" style={panel}>
      <figcaption className="text-sm font-medium">{title}</figcaption>
      <HistoryStrip cells={cells} rangeLabel={{ start: time.format(start), end: time.format(end) }}
        name={title} hintId={hintId} describe={describe} />
    </figure>
  );
}

function RecentHealthFailures({ history }: { history: AgentHealthSample[] }) {
  const { t, i18n } = useTranslation();
  const timeZone = useDisplayTimeZone();
  const failures = [];
  for (let index = history.length - 1; index >= 0 && failures.length < 20; index--) {
    const entry = history[index];
    for (const probe of healthProbes) {
      if (entry[probe.name] === false && failures.length < 20) failures.push({ entry, probe });
    }
  }
  return (
    <section className="space-y-2" aria-labelledby="agent-health-failures">
      <h3 id="agent-health-failures" className="text-sm font-semibold">{t("agents.health.recentFailures")}</h3>
      {failures.length ? (
        <div className="ui-table-frame">
          <table className="ui-table">
            <thead><tr>
              <th scope="col">{t("agents.health.failureTime")}</th>
              <th scope="col">{t("agents.health.failureProbe")}</th>
              <th scope="col">{t("agents.health.failureReason")}</th>
            </tr></thead>
            <tbody>
              {failures.map(({ entry, probe }) => (
                <tr key={`${entry.sampled_at}-${probe.name}`}>
                  <td><time dateTime={entry.sampled_at}>{new Date(entry.sampled_at).toLocaleString(i18n.language, { timeZone })}</time></td>
                  <td>{t(`agents.health.${probe.label}`)}{entry[probe.address] && <> · <bdi>{entry[probe.address]}</bdi></>}</td>
                  <td>{t(`agents.health.failure.${entry[probe.failure] || "unknown"}`, { status: entry.https_status })}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : <p className="text-xs" style={muted}>{t("agents.health.noFailures")}</p>}
    </section>
  );
}

export function AgentHealthDetails({ agent }: { agent: Agent }) {
  const { t, i18n } = useTranslation();
  const timeZone = useDisplayTimeZone();
  const sample = agent.health;
  const history = agent.health_history ?? [];
  const [resourceWindow, setResourceWindow] = useState(60);
  const [probeWindow, setProbeWindow] = useState(60);
  const probeHintId = useId();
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
  const end = Math.max(Date.now(), Date.parse(sample?.sampled_at ?? "") || 0);
  const chartWindow = (minutes: number) => ({
    history: history.filter((entry) => Date.parse(entry.sampled_at) >= end - minutes * minute),
    end, minutes,
  });
  const chart = { ...chartWindow(resourceWindow), scope: sample?.scope };
  const connectivityChart = chartWindow(probeWindow);
  return (
    <section className="space-y-3 rounded-2xl border p-4" style={panel}>
      <div>
        <h2 className="text-base font-semibold">{t("agents.health.title")}</h2>
        {sample ? (
          <p className="mt-1 text-sm" style={muted}>
            {t("agents.health.lastSample", { time: new Date(sample.sampled_at).toLocaleString(locale, { timeZone }) })}
            {agent.health_stale ? ` · ${t("agents.health.stale")}` : null}
          </p>
        ) : <p className="mt-1 text-sm" style={muted}>{t("agents.health.noSample")}</p>}
      </div>
      {sample && (
        <>
          <dl className="grid gap-3 sm:grid-cols-3">
            {healthProbes.filter(({ name }) => name !== "gateway_ipv6" || sample.gateway_ipv6_address).map(({ name, label, address }) => {
              const status = probeState(sample[name]);
              const latency = probeLatency(sample, name);
              const color = agent.health_stale || status === "no_data" ? muted : { color: historySegmentColor(status) };
              return (
                <div className="min-w-0" key={name}>
                  <dt className="text-sm font-medium">{t(`agents.health.${label}`)}</dt>
                  <dd className="text-sm" style={color}>
                    {t(probeStatusKey(status))}
                    {latency != null && latency >= 0 && <> · <bdi>{latencyText(latency, locale)}</bdi></>}
                  </dd>
                  {sample[address] && <dd className="break-all text-xs" style={muted}><bdi>{sample[address]}</bdi></dd>}
                  {name === "dns" && sample.dns_resolvers?.length ? (
                    <dd className="break-all text-xs" style={muted}>
                      {t(sample.dns_resolvers.includes("127.0.0.11") ? "agents.health.dockerResolver" : "agents.health.resolvers")}:{" "}
                      <bdi>{sample.dns_resolvers.join(", ")}</bdi>
                    </dd>
                  ) : null}
                  {name === "dns" && sample.dns_upstreams?.length ? (
                    <dd className="break-all text-xs" style={muted}>
                      {t("agents.health.dnsUpstreams")}: <bdi>{sample.dns_upstreams.join(", ")}</bdi>
                    </dd>
                  ) : null}
                  {name === "dns" && sample.host_dns_resolvers?.length ? (
                    <dd className="break-all text-xs" style={muted}>
                      {t("agents.health.hostResolvers")}: <bdi>{sample.host_dns_resolvers.join(", ")}</bdi>
                    </dd>
                  ) : null}
                </div>
              );
            })}
          </dl>
          {sample.scope && (
            <section className="space-y-2" aria-labelledby="agent-health-resources">
              <div className="flex flex-wrap items-end justify-between gap-2">
                <h3 id="agent-health-resources" className="text-sm font-semibold">{t("agents.health.resources", { scope: t(`agents.health.${sample.scope}`) })}</h3>
                <HealthWindow value={resourceWindow} onChange={setResourceWindow} />
              </div>
              <div className="grid grid-cols-1 gap-3 lg:grid-cols-2">
                <HealthTrend {...chart} title={t("agents.health.cpu")} capacity={100} expandScale
                  current={sample.cpu_percent == null ? missing : formatPercent(sample.cpu_percent)}
                  state={state(sample.scope === "host" && sample.cpu_percent != null ? sample.cpu_percent / 100 : undefined,
                    sample.cpu_pressure == null ? undefined : sample.cpu_pressure >= 20, sample.cpu)}
                  note={[sample.scope === "container" ? t("agents.health.oneCore") : "", pressure(sample.cpu_pressure)]
                    .filter(Boolean).join(" · ")}
                  metric={(entry) => entry.cpu_percent} format={formatPercent} />
                <HealthTrend {...chart} title={t("agents.health.ram")} current={usage(sample.ram)} capacity={sample.ram?.total_bytes}
                  state={state(utilization(sample.ram), sample.memory_pressure == null ? undefined : sample.memory_pressure >= 10, sample.memory)}
                  note={pressure(sample.memory_pressure)} metric={(entry) => entry.ram?.used_bytes} format={formatBytes} />
                <HealthTrend {...chart} title={t("agents.health.swap")} capacity={sample.swap?.total_bytes}
                  state={state(utilization(sample.swap))}
                  current={sample.swap?.total_bytes === 0 && sample.swap.used_bytes === 0 ? t("agents.health.noSwap") : usage(sample.swap)}
                  metric={(entry) => entry.swap?.used_bytes} format={formatBytes} />
                {sample.disks?.map((disk) => (
                  <HealthTrend {...chart} key={disk.path}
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
            </section>
          )}
          <section className="space-y-2" aria-labelledby="agent-health-connectivity">
            <div className="flex flex-wrap items-end justify-between gap-2">
              <h3 id="agent-health-connectivity" className="text-sm font-semibold">{t("agents.health.connectivity")}</h3>
              <HealthWindow value={probeWindow} onChange={setProbeWindow} />
            </div>
            <ul className="flex flex-wrap gap-x-4 gap-y-1 text-xs" style={muted}>
              {probeStates.map(([status, label]) => (
                <li key={status} className="inline-flex items-center gap-1.5">
                  <span className="size-2 rounded-full" style={{ background: historySegmentColor(status) }} aria-hidden />
                  {t(`agents.health.${label}`)}
                </li>
              ))}
            </ul>
            <p id={probeHintId} className="text-xs" style={muted}>{t("public.historyHint")}</p>
            <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
              {healthProbes.filter(({ name, address }) => name !== "gateway_ipv6" ||
                sample[address] || connectivityChart.history.some((entry) => entry[address])).map(({ name, label }) => (
                <ProbeHistory key={name} name={name} title={t(`agents.health.${label}`)}
                  history={history} end={end} minutes={probeWindow} hintId={probeHintId} />
              ))}
            </div>
          </section>
          <RecentHealthFailures history={history} />
        </>
      )}
    </section>
  );
}
