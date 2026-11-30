import { useEffect, useMemo, useState } from "react";
import { Link } from "react-router-dom";
import {
  api,
  type PublicComponent,
  type PublicDayCell,
  type PublicIncident,
  type PublicStatus as PublicStatusData,
} from "@/lib/api";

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

function componentLabel(status: string): string {
  switch (status) {
    case "operational":
      return "Operational";
    case "degraded":
      return "Degraded";
    case "partial_outage":
      return "Partial outage";
    case "major_outage":
      return "Major outage";
    case "maintenance":
      return "Maintenance";
    case "unknown":
      return "Unknown";
    default:
      return status;
  }
}

function dayColor(status: string): string {
  switch (status) {
    case "operational":
      return "var(--ok)";
    case "incident":
      return "var(--danger)";
    default:
      return "color-mix(in oklab, var(--fg-muted) 35%, transparent)";
  }
}

function formatDay(date: string): string {
  const d = new Date(date + "T12:00:00Z");
  return d.toLocaleDateString(undefined, { month: "short", day: "numeric", year: "numeric" });
}

function groupIncidentsByDay(incidents: PublicIncident[]): { day: string; items: PublicIncident[] }[] {
  const map = new Map<string, PublicIncident[]>();
  for (const inc of incidents) {
    const day = inc.opened_at.slice(0, 10);
    const list = map.get(day) ?? [];
    list.push(inc);
    map.set(day, list);
  }
  return [...map.entries()].map(([day, items]) => ({ day, items }));
}

function DayStrip({ cells }: { cells: PublicDayCell[] }) {
  const [hover, setHover] = useState<PublicDayCell | null>(null);

  return (
    <div className="relative">
      <div className="flex gap-px overflow-x-auto" aria-label="90-day history">
        {cells.map((cell) => (
          <button
            key={cell.date}
            type="button"
            className="h-8 w-[5px] shrink-0 rounded-[1px] transition-opacity hover:opacity-80 focus:outline-none focus-visible:ring-1"
            style={{ background: dayColor(cell.status) }}
            title={`${formatDay(cell.date)} — ${cell.status}${
              cell.uptime_pct != null ? ` (${cell.uptime_pct.toFixed(1)}%)` : ""
            }`}
            onMouseEnter={() => setHover(cell)}
            onMouseLeave={() => setHover(null)}
            onFocus={() => setHover(cell)}
            onBlur={() => setHover(null)}
          />
        ))}
      </div>
      {hover ? (
        <div
          className="pointer-events-none absolute left-0 top-full z-10 mt-1 rounded-md border px-2 py-1 text-xs shadow-sm"
          style={{ borderColor: "var(--border)", background: "var(--bg-elevated)", color: "var(--fg)" }}
        >
          <div className="font-medium">{formatDay(hover.date)}</div>
          <div style={{ color: "var(--fg-muted)" }}>
            {hover.status === "no_data"
              ? "No data"
              : hover.status === "incident"
                ? `Incident${hover.incident_count ? ` ×${hover.incident_count}` : ""}`
                : "Operational"}
            {hover.uptime_pct != null ? ` · ${hover.uptime_pct.toFixed(1)}% uptime` : ""}
          </div>
        </div>
      ) : null}
    </div>
  );
}

function ComponentRow({ component }: { component: PublicComponent }) {
  return (
    <div
      className="border-b px-4 py-4 last:border-b-0 sm:px-5"
      style={{ borderColor: "var(--border)" }}
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="font-medium">{component.name}</div>
        <div className="text-sm font-medium" style={{ color: overallColor(component.status) }}>
          {componentLabel(component.status)}
        </div>
      </div>
      <div className="mt-3">
        <DayStrip cells={component.day_strip ?? []} />
        <div className="mt-1 flex justify-between text-[10px]" style={{ color: "var(--fg-muted)" }}>
          <span>90 days ago</span>
          <span>Today</span>
        </div>
      </div>
    </div>
  );
}

function IncidentBlock({ incident }: { incident: PublicIncident }) {
  return (
    <article className="border-b py-4 last:border-b-0" style={{ borderColor: "var(--border)" }}>
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <h3 className="font-medium">
          {incident.check_name || `Check #${incident.check_id}`}
          {incident.summary ? ` — ${incident.summary}` : ""}
        </h3>
        <span
          className="text-xs uppercase tracking-wide"
          style={{ color: incident.status === "open" ? "var(--danger)" : "var(--fg-muted)" }}
        >
          {incident.status}
        </span>
      </div>
      <p className="mt-1 text-sm" style={{ color: "var(--fg-muted)" }}>
        Opened {new Date(incident.opened_at).toLocaleString()}
        {incident.resolved_at ? ` · Resolved ${new Date(incident.resolved_at).toLocaleString()}` : ""}
      </p>
      {(incident.updates?.length ?? 0) > 0 ? (
        <ul className="mt-3 space-y-2 border-l-2 pl-3" style={{ borderColor: "var(--border)" }}>
          {incident.updates.map((u) => (
            <li key={u.id} className="text-sm">
              <span className="font-medium capitalize">{u.status}</span>
              <span className="mx-1.5" style={{ color: "var(--fg-muted)" }}>
                · {new Date(u.created_at).toLocaleString()}
              </span>
              {u.message ? <div style={{ color: "var(--fg-muted)" }}>{u.message}</div> : null}
            </li>
          ))}
        </ul>
      ) : null}
    </article>
  );
}

export function PublicStatusPage() {
  const [data, setData] = useState<PublicStatusData | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    const load = () =>
      api
        .publicStatus()
        .then((d) => {
          if (!cancelled) setData(d);
        })
        .catch((e: Error) => {
          if (!cancelled) setError(e.message);
        });
    void load();
    const t = globalThis.setInterval(() => void load(), 30000);
    return () => {
      cancelled = true;
      globalThis.clearInterval(t);
    };
  }, []);

  const grouped = useMemo(
    () => groupIncidentsByDay(data?.incidents ?? []),
    [data?.incidents],
  );

  return (
    <div className="mx-auto flex min-h-screen max-w-3xl flex-col px-4 py-12 sm:py-16">
      <header className="mb-8">
        <p className="mb-2 text-xs uppercase tracking-[0.2em]" style={{ color: "var(--fg-muted)" }}>
          System status
        </p>
        <h1 className="text-4xl font-semibold tracking-tight" style={{ fontFamily: "var(--font-display)" }}>
          {data?.title ?? "Status"}
        </h1>
        {data?.blurb ? (
          <p className="mt-3 max-w-xl text-base" style={{ color: "var(--fg-muted)" }}>
            {data.blurb}
          </p>
        ) : null}
      </header>

      {error ? (
        <p style={{ color: "var(--danger)" }}>{error}</p>
      ) : !data ? (
        <p style={{ color: "var(--fg-muted)" }}>Loading…</p>
      ) : (
        <>
          <section
            className="mb-8 rounded-2xl border px-5 py-6"
            style={{
              borderColor: "var(--border)",
              background: "var(--bg-elevated)",
              borderLeftWidth: 4,
              borderLeftColor: overallColor(data.overall),
            }}
          >
            <div className="text-xs uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
              Current status
            </div>
            <div className="mt-1 text-2xl font-semibold" style={{ color: overallColor(data.overall) }}>
              {data.overall_label || data.overall}
            </div>
            {data.message ? (
              <p className="mt-2 text-sm" style={{ color: "var(--fg-muted)" }}>
                {data.message}
              </p>
            ) : null}
          </section>

          {(data.scheduled_maintenance?.length ?? 0) > 0 ? (
            <section
              className="mb-8 rounded-2xl border px-5 py-4"
              style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
            >
              <h2 className="text-sm font-medium">Scheduled maintenance</h2>
              <ul className="mt-3 space-y-3">
                {data.scheduled_maintenance!.map((m) => (
                  <li key={m.id} className="text-sm">
                    <div className="font-medium">
                      {m.title}
                      {m.active ? (
                        <span className="ml-2 text-xs" style={{ color: "var(--warn)" }}>
                          in progress
                        </span>
                      ) : null}
                    </div>
                    {m.description ? (
                      <p className="mt-0.5" style={{ color: "var(--fg-muted)" }}>
                        {m.description}
                      </p>
                    ) : null}
                    <p className="mt-0.5 text-xs" style={{ color: "var(--fg-muted)" }}>
                      {new Date(m.starts_at).toLocaleString()} → {new Date(m.ends_at).toLocaleString()}
                      {m.check_names?.length
                        ? ` · ${m.check_names.join(", ")}`
                        : ""}
                    </p>
                  </li>
                ))}
              </ul>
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
              Components
            </div>
            {(data.components?.length ?? 0) === 0 ? (
              <p className="px-5 py-8 text-sm" style={{ color: "var(--fg-muted)" }}>
                No components are published on this status page yet.
              </p>
            ) : (
              data.components.map((c) => <ComponentRow key={c.id} component={c} />)
            )}
          </section>

          <section>
            <h2 className="mb-3 text-xl font-semibold" style={{ fontFamily: "var(--font-display)" }}>
              Past incidents
            </h2>
            {grouped.length === 0 ? (
              <p
                className="rounded-2xl border border-dashed px-5 py-8 text-sm"
                style={{ borderColor: "var(--border)", color: "var(--fg-muted)" }}
              >
                No incidents reported for the selected components.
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
                      {formatDay(day)}
                    </div>
                    {items.map((inc) => (
                      <IncidentBlock key={inc.id} incident={inc} />
                    ))}
                  </div>
                ))}
              </div>
            )}
          </section>
        </>
      )}

      <p className="mt-auto pt-12 text-sm" style={{ color: "var(--fg-muted)" }}>
        <Link to="/admin" className="underline-offset-2 hover:underline">
          Admin
        </Link>
      </p>
    </div>
  );
}
