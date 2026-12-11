import { useTranslation } from "react-i18next";
import { Line, LineChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import type { Agent, AgentHealthSample, AgentHealthUsage } from "@/lib/api";

const muted = { color: "var(--fg-muted)" };
const panel = { borderColor: "var(--border)", background: "var(--bg-elevated)" };
const hour = 60 * 60 * 1000;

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

function ResourceTrend({ title, current, note, history, scope, metric, format, end }: {
  title: string;
  current: string;
  note?: string;
  history: AgentHealthSample[];
  scope: AgentHealthSample["scope"];
  metric: (sample: AgentHealthSample) => number | undefined;
  format: (value: number) => string;
  end: number;
}) {
  const { t, i18n } = useTranslation();
  const points = trend(history, scope, metric);
  const count = points.filter((point) => point.value != null).length;
  const time = new Intl.DateTimeFormat(i18n.language, { hour: "numeric", minute: "2-digit" });
  return (
    <figure className="min-w-0 rounded-xl border p-3" style={panel}>
      <figcaption className="flex flex-wrap items-baseline justify-between gap-x-2 break-all">
        <span className="text-sm font-medium">{title}</span>
        <span className="text-sm font-semibold tabular-nums">{current}</span>
      </figcaption>
      {note && <p className="mt-1 text-xs" style={muted}>{note}</p>}
      <div className="mt-2 h-24" dir="ltr">
        {count ? (
          <ResponsiveContainer width="100%" height="100%">
            <LineChart data={points} margin={{ top: 5, right: 6, bottom: 2, left: 0 }}>
              <XAxis dataKey="ts" type="number" domain={[end - hour, end]} allowDataOverflow hide />
              <YAxis domain={[0, "auto"]} hide />
              <Tooltip
                labelFormatter={(value) => time.format(Number(value))}
                formatter={(value) => [format(Number(value)), title]}
                contentStyle={{ background: "var(--bg-elevated)", borderColor: "var(--border)", color: "var(--fg)", direction: i18n.dir() }}
                labelStyle={{ color: "var(--fg-muted)" }}
              />
              <Line type="linear" dataKey="value" name={title} stroke="var(--accent)" strokeWidth={2}
                dot={{ r: 1.2 }} connectNulls={false} isAnimationActive={false} />
            </LineChart>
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
  const probes = [
    { label: t("agents.health.dns"), target: sample?.dns_name, result: sample?.dns, resolvers: sample?.dns_resolvers },
    { label: t("agents.health.https"), target: sample?.https_host, result: sample?.https },
    { label: t("agents.health.gateway"), target: sample?.gateway_address, result: sample?.gateway },
  ];
  const chart = { history, scope: sample?.scope, end: Math.max(Date.now(), Date.parse(sample?.sampled_at ?? "") || 0) };
  return (
    <section className="space-y-3 rounded-2xl border p-4" style={panel}>
      <div>
        <h2 className="text-lg font-semibold" style={{ fontFamily: "var(--font-display)" }}>{t("agents.health.title")}</h2>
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
                <ResourceTrend {...chart} title={t("agents.health.cpu")}
                  current={sample.cpu_percent == null ? missing : formatPercent(sample.cpu_percent)}
                  note={[sample.scope === "container" ? t("agents.health.oneCore") : "", pressure(sample.cpu_pressure)]
                    .filter(Boolean).join(" · ")}
                  metric={(entry) => entry.cpu_percent} format={formatPercent} />
                <ResourceTrend {...chart} title={t("agents.health.ram")} current={usage(sample.ram)}
                  note={pressure(sample.memory_pressure)} metric={(entry) => entry.ram?.used_bytes} format={formatBytes} />
                <ResourceTrend {...chart} title={t("agents.health.swap")}
                  current={sample.swap?.total_bytes === 0 && sample.swap.used_bytes === 0 ? t("agents.health.noSwap") : usage(sample.swap)}
                  metric={(entry) => entry.swap?.used_bytes} format={formatBytes} />
                {sample.disks?.map((disk) => (
                  <ResourceTrend {...chart} key={disk.path}
                    title={t("agents.health.diskPath", { path: disk.path })}
                    current={usage(disk.usage)}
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
