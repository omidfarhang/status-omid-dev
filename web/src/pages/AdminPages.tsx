import { useEffect, useState, type ReactNode } from "react";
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
import { api, type Overview } from "@/lib/api";

function stateColor(state: string): string {
  switch (state) {
    case "up":
      return "var(--ok)";
    case "down":
      return "var(--danger)";
    case "maintenance":
      return "var(--warn)";
    default:
      return "var(--fg-muted)";
  }
}

export function OverviewPage() {
  const [histWindow, setHistWindow] = useState("7d");
  const [data, setData] = useState<Overview | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    const load = () =>
      api
        .overview(histWindow)
        .then((d) => {
          if (!cancelled) setData(d);
        })
        .catch((e: Error) => {
          if (!cancelled) setError(e.message);
        });
    void load();
    const t = globalThis.setInterval(() => void load(), 10000);
    return () => {
      cancelled = true;
      globalThis.clearInterval(t);
    };
  }, [histWindow]);

  const totalChecks =
    (data?.checks_up ?? 0) +
    (data?.checks_down ?? 0) +
    (data?.checks_unknown ?? 0) +
    (data?.checks_maintenance ?? 0);

  return (
    <div className="space-y-6">
      <PageHeader title="Overview" subtitle="Calm summary of checks, agents, and incidents." />
      {error ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}
      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <Stat label="Checks up" value={data?.checks_up} />
        <Stat label="Checks down" value={data?.checks_down} />
        <Stat label="Agents online" value={data?.agents_online} />
        <Stat label="Agents offline" value={data?.agents_offline} />
      </div>

      {data && totalChecks === 0 ? (
        <EmptyHint>
          No checks yet.{" "}
          <Link to="/admin/checks/new" className="underline-offset-2 hover:underline">
            Create a check
          </Link>{" "}
          assigned to the local agent to start monitoring.
        </EmptyHint>
      ) : null}

      <section>
        <div className="flex flex-wrap items-end justify-between gap-3">
          <h2 className="text-lg font-semibold" style={{ fontFamily: "var(--font-display)" }}>
            History
          </h2>
          <div className="flex gap-2">
            {["24h", "7d", "30d"].map((w) => (
              <button
                key={w}
                type="button"
                className="rounded-md border px-2.5 py-1 text-xs"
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
          className="mt-3 h-64 rounded-2xl border p-3"
          style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
        >
          {(data?.history?.length ?? 0) === 0 ? (
            <p className="flex h-full items-center justify-center text-sm" style={{ color: "var(--fg-muted)" }}>
              No history yet.
            </p>
          ) : (
            <ResponsiveContainer width="100%" height="100%">
              <ComposedChart data={data?.history ?? []}>
                <CartesianGrid strokeDasharray="3 3" stroke="var(--border)" />
                <XAxis dataKey="bucket" tick={{ fontSize: 11 }} stroke="var(--fg-muted)" />
                <YAxis
                  yAxisId="left"
                  domain={[0, 100]}
                  tick={{ fontSize: 11 }}
                  stroke="var(--fg-muted)"
                  unit="%"
                />
                <YAxis
                  yAxisId="right"
                  orientation="right"
                  allowDecimals={false}
                  tick={{ fontSize: 11 }}
                  stroke="var(--fg-muted)"
                />
                <Tooltip />
                <Line
                  yAxisId="left"
                  type="monotone"
                  dataKey="uptime_pct"
                  name="Uptime %"
                  stroke="var(--ok)"
                  strokeWidth={2}
                  dot={false}
                />
                <Bar
                  yAxisId="right"
                  dataKey="incidents_opened"
                  name="Incidents"
                  fill="var(--danger)"
                  opacity={0.55}
                />
              </ComposedChart>
            </ResponsiveContainer>
          )}
        </div>
      </section>

      {data && (data.top_problems?.length ?? 0) > 0 ? (
        <section>
          <h2 className="text-lg font-semibold" style={{ fontFamily: "var(--font-display)" }}>
            Top problems
          </h2>
          <ul className="mt-3 space-y-2">
            {data.top_problems.map((c) => (
              <li key={c.id}>
                <Link
                  to={`/admin/checks/${c.id}`}
                  className="flex items-center justify-between rounded-xl border px-4 py-3 text-sm hover:opacity-90"
                  style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
                >
                  <span className="font-medium">{c.name}</span>
                  <span style={{ color: stateColor(c.state) }}>{c.state}</span>
                </Link>
              </li>
            ))}
          </ul>
        </section>
      ) : null}

      {data && (data.recent_incidents?.length ?? 0) > 0 ? (
        <section>
          <h2 className="text-lg font-semibold" style={{ fontFamily: "var(--font-display)" }}>
            Recent incidents
          </h2>
          <ul className="mt-3 space-y-2">
            {data.recent_incidents.map((inc) => (
              <li
                key={inc.id}
                className="rounded-xl border px-4 py-3 text-sm"
                style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
              >
                <Link to={`/admin/incidents/${inc.id}`} className="font-medium hover:underline">
                  {inc.check_name || `Check #${inc.check_id}`}
                </Link>
                <span className="mx-2" style={{ color: "var(--fg-muted)" }}>
                  · {inc.status}
                </span>
                <div style={{ color: "var(--fg-muted)" }}>
                  {new Date(inc.opened_at).toLocaleString()}
                  {inc.summary ? ` — ${inc.summary}` : ""}
                </div>
              </li>
            ))}
          </ul>
        </section>
      ) : null}
    </div>
  );
}

export function PlaceholderPage({ title, subtitle }: { title: string; subtitle: string }) {
  return (
    <div className="space-y-6">
      <PageHeader title={title} subtitle={subtitle} />
      <EmptyHint>This section lands in a later milestone.</EmptyHint>
    </div>
  );
}

export function SettingsPage() {
  const [settings, setSettings] = useState<Record<string, string> | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    api
      .settings()
      .then(setSettings)
      .catch((e: Error) => setError(e.message));
  }, []);

  return (
    <div className="space-y-6">
      <PageHeader title="Settings" subtitle="Public URL, retention, and theme preference." />
      {error ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}
      <div
        className="rounded-2xl border p-6"
        style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
      >
        {settings ? (
          <dl className="grid gap-4 sm:grid-cols-2">
            {Object.entries(settings).map(([k, v]) => (
              <div key={k}>
                <dt className="text-xs uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
                  {k}
                </dt>
                <dd className="mt-1 font-medium">{v || "—"}</dd>
              </div>
            ))}
          </dl>
        ) : (
          <p style={{ color: "var(--fg-muted)" }}>Loading…</p>
        )}
      </div>
      <p className="text-sm" style={{ color: "var(--fg-muted)" }}>
        Password change and editable forms arrive with later phases.{" "}
        <Link to="/" className="underline-offset-2 hover:underline">
          View public page
        </Link>
      </p>
    </div>
  );
}

function PageHeader({ title, subtitle }: { title: string; subtitle: string }) {
  return (
    <div>
      <h1 className="text-3xl font-semibold" style={{ fontFamily: "var(--font-display)" }}>
        {title}
      </h1>
      <p className="mt-1" style={{ color: "var(--fg-muted)" }}>
        {subtitle}
      </p>
    </div>
  );
}

function Stat({ label, value }: { label: string; value?: number }) {
  return (
    <div className="rounded-2xl border p-4" style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}>
      <div className="text-xs uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
        {label}
      </div>
      <div className="mt-2 text-3xl font-semibold">{value ?? "—"}</div>
    </div>
  );
}

function EmptyHint({ children }: { children: ReactNode }) {
  return (
    <div
      className="rounded-2xl border border-dashed p-6 text-sm"
      style={{ borderColor: "var(--border)", color: "var(--fg-muted)" }}
    >
      {children}
    </div>
  );
}
