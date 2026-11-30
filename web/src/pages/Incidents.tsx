import { useEffect, useState, type ReactNode } from "react";
import { Link, useParams } from "react-router-dom";
import { api, type Incident, type IncidentDetail } from "@/lib/api";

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

function formatDuration(sec?: number): string {
  if (sec == null || sec < 0) return "—";
  if (sec < 60) return `${sec}s`;
  if (sec < 3600) return `${Math.floor(sec / 60)}m ${sec % 60}s`;
  const h = Math.floor(sec / 3600);
  const m = Math.floor((sec % 3600) / 60);
  return `${h}h ${m}m`;
}

export function IncidentsListPage() {
  const [status, setStatus] = useState("");
  const [incidents, setIncidents] = useState<Incident[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    api
      .listIncidents(status ? { status } : undefined)
      .then((list) => {
        if (!cancelled) setIncidents(list);
      })
      .catch((e: Error) => {
        if (!cancelled) setError(e.message);
      });
    return () => {
      cancelled = true;
    };
  }, [status]);

  return (
    <div className="space-y-6">
      <PageHeader title="Incidents" subtitle="Open and historical outages across all checks." />
      {error ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}

      <div className="flex flex-wrap gap-2">
        {[
          { value: "", label: "All" },
          { value: "open", label: "Open" },
          { value: "resolved", label: "Resolved" },
        ].map((opt) => (
          <button
            key={opt.value || "all"}
            type="button"
            className="rounded-md border px-3 py-1.5 text-sm"
            style={{
              borderColor: "var(--border)",
              background: status === opt.value ? "var(--accent)" : "var(--bg-elevated)",
              color: status === opt.value ? "var(--accent-fg)" : "inherit",
            }}
            onClick={() => setStatus(opt.value)}
          >
            {opt.label}
          </button>
        ))}
      </div>

      {!incidents ? (
        <p style={{ color: "var(--fg-muted)" }}>Loading…</p>
      ) : incidents.length === 0 ? (
        <Empty>No incidents yet.</Empty>
      ) : (
        <div className="overflow-x-auto rounded-2xl border" style={{ borderColor: "var(--border)" }}>
          <table className="w-full min-w-[720px] text-left text-sm">
            <thead style={{ background: "var(--bg-elevated)", color: "var(--fg-muted)" }}>
              <tr>
                <th className="px-4 py-3 font-medium">Check</th>
                <th className="px-4 py-3 font-medium">Status</th>
                <th className="px-4 py-3 font-medium">Opened</th>
                <th className="px-4 py-3 font-medium">Duration</th>
                <th className="px-4 py-3 font-medium">Agents</th>
              </tr>
            </thead>
            <tbody>
              {incidents.map((inc) => (
                <tr key={inc.id} className="border-t" style={{ borderColor: "var(--border)" }}>
                  <td className="px-4 py-3">
                    <Link to={`/admin/incidents/${inc.id}`} className="font-medium hover:underline">
                      {inc.check_name || `Check #${inc.check_id}`}
                    </Link>
                  </td>
                  <td className="px-4 py-3">{inc.status}</td>
                  <td className="px-4 py-3 whitespace-nowrap">
                    {new Date(inc.opened_at).toLocaleString()}
                  </td>
                  <td className="px-4 py-3">{formatDuration(inc.duration_sec)}</td>
                  <td className="px-4 py-3">
                    {(inc.confirming_agents ?? []).join(", ") || "—"}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}

export function IncidentDetailPage() {
  const { id } = useParams();
  const incidentId = Number(id);
  const [detail, setDetail] = useState<IncidentDetail | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    api
      .getIncident(incidentId)
      .then(setDetail)
      .catch((e: Error) => setError(e.message));
  }, [incidentId]);

  if (error) return <p style={{ color: "var(--danger)" }}>{error}</p>;
  if (!detail) return <p style={{ color: "var(--fg-muted)" }}>Loading…</p>;

  return (
    <div className="space-y-6">
      <PageHeader
        title={`Incident #${detail.id}`}
        subtitle={`${detail.check_name || `Check #${detail.check_id}`} · ${detail.status}`}
      />

      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <Stat label="Opened" value={new Date(detail.opened_at).toLocaleString()} />
        <Stat
          label="Resolved"
          value={detail.resolved_at ? new Date(detail.resolved_at).toLocaleString() : "—"}
        />
        <Stat label="Duration" value={formatDuration(detail.duration_sec)} />
        <Stat
          label="Confirming agents"
          value={(detail.confirming_agents ?? []).join(", ") || "—"}
        />
      </div>

      {detail.summary ? (
        <p className="rounded-2xl border px-4 py-3 text-sm" style={{ borderColor: "var(--border)" }}>
          {detail.summary}
        </p>
      ) : null}

      <div className="flex gap-3 text-sm">
        <Link to={`/admin/checks/${detail.check_id}?incident=${detail.id}`} className="hover:underline">
          View on check detail
        </Link>
        <Link to="/admin/incidents" className="hover:underline" style={{ color: "var(--fg-muted)" }}>
          Back to incidents
        </Link>
      </div>

      <section>
        <h2 className="text-lg font-semibold" style={{ fontFamily: "var(--font-display)" }}>
          Timeline
        </h2>
        {(detail.updates ?? []).length === 0 ? (
          <p className="mt-2 text-sm" style={{ color: "var(--fg-muted)" }}>
            No updates.
          </p>
        ) : (
          <ol className="mt-3 space-y-3">
            {detail.updates.map((u) => (
              <li
                key={u.id}
                className="rounded-xl border px-4 py-3 text-sm"
                style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
              >
                <div className="font-medium">{u.status}</div>
                <div style={{ color: "var(--fg-muted)" }}>
                  {new Date(u.created_at).toLocaleString()}
                </div>
                {u.message ? <div className="mt-1">{u.message}</div> : null}
              </li>
            ))}
          </ol>
        )}
      </section>
    </div>
  );
}

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <div className="rounded-2xl border p-4" style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}>
      <div className="text-xs uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
        {label}
      </div>
      <div className="mt-2 text-sm font-medium">{value}</div>
    </div>
  );
}

function Empty({ children }: { children: ReactNode }) {
  return (
    <div
      className="rounded-2xl border border-dashed p-6 text-sm"
      style={{ borderColor: "var(--border)", color: "var(--fg-muted)" }}
    >
      {children}
    </div>
  );
}
