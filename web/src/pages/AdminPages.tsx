import { useEffect, useState, type ReactNode } from "react";
import { Link } from "react-router-dom";
import { api, type Overview } from "@/lib/api";

export function OverviewPage() {
  const [data, setData] = useState<Overview | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    api
      .overview()
      .then(setData)
      .catch((e: Error) => setError(e.message));
  }, []);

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
      <EmptyHint>
        No checks yet. Create monitors in a later phase — for now auth and settings are live.
      </EmptyHint>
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
