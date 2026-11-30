import { useEffect, useState } from "react";
import { Link, useParams } from "react-router-dom";
import { api, type Agent } from "@/lib/api";

export function AgentsListPage() {
  const [agents, setAgents] = useState<Agent[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    api
      .listAgents()
      .then(setAgents)
      .catch((e: Error) => setError(e.message));
  }, []);

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-3xl font-semibold" style={{ fontFamily: "var(--font-display)" }}>
          Agents
        </h1>
        <p className="mt-1" style={{ color: "var(--fg-muted)" }}>
          Local and remote agent inventory. Remote enrollment arrives in a later phase.
        </p>
      </div>
      {error ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}
      {!agents ? (
        <p style={{ color: "var(--fg-muted)" }}>Loading…</p>
      ) : (
        <div className="overflow-x-auto rounded-2xl border" style={{ borderColor: "var(--border)" }}>
          <table className="w-full min-w-[560px] text-left text-sm">
            <thead style={{ background: "var(--bg-elevated)", color: "var(--fg-muted)" }}>
              <tr>
                <th className="px-4 py-3 font-medium">Name</th>
                <th className="px-4 py-3 font-medium">Status</th>
                <th className="px-4 py-3 font-medium">Version</th>
                <th className="px-4 py-3 font-medium">Last seen</th>
                <th className="px-4 py-3 font-medium">Kind</th>
              </tr>
            </thead>
            <tbody>
              {agents.map((a) => (
                <tr key={a.id} className="border-t" style={{ borderColor: "var(--border)" }}>
                  <td className="px-4 py-3">
                    <Link to={`/admin/agents/${a.id}`} className="font-medium hover:underline">
                      {a.name}
                    </Link>
                    {a.slug === "local" ? (
                      <span className="ml-2 text-xs" style={{ color: "var(--fg-muted)" }}>
                        built-in
                      </span>
                    ) : null}
                  </td>
                  <td className="px-4 py-3" style={{ color: a.online ? "var(--ok)" : "var(--fg-muted)" }}>
                    {a.online ? "online" : "offline"}
                  </td>
                  <td className="px-4 py-3">{a.version || "—"}</td>
                  <td className="px-4 py-3">
                    {a.last_seen ? new Date(a.last_seen).toLocaleString() : "—"}
                  </td>
                  <td className="px-4 py-3">{a.slug === "local" ? "local" : "remote"}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}

export function AgentDetailPage() {
  const { id: idParam } = useParams();
  const id = Number(idParam);
  const [agent, setAgent] = useState<Agent | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!id) return;
    api
      .getAgent(id)
      .then(setAgent)
      .catch((e: Error) => setError(e.message));
  }, [id]);

  if (error) return <p style={{ color: "var(--danger)" }}>{error}</p>;
  if (!agent) return <p style={{ color: "var(--fg-muted)" }}>Loading…</p>;

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-3xl font-semibold" style={{ fontFamily: "var(--font-display)" }}>
          {agent.name}
        </h1>
        <p className="mt-1" style={{ color: "var(--fg-muted)" }}>
          {agent.slug === "local"
            ? "Built-in checker running inside the main server."
            : "Remote agent (enrollment UI in a later phase)."}
        </p>
      </div>
      <dl
        className="grid gap-4 rounded-2xl border p-6 sm:grid-cols-2"
        style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
      >
        <div>
          <dt className="text-xs uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
            Status
          </dt>
          <dd className="mt-1 font-medium" style={{ color: agent.online ? "var(--ok)" : "var(--fg-muted)" }}>
            {agent.online ? "online" : "offline"}
          </dd>
        </div>
        <div>
          <dt className="text-xs uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
            Version
          </dt>
          <dd className="mt-1 font-medium">{agent.version || "—"}</dd>
        </div>
        <div>
          <dt className="text-xs uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
            Last seen
          </dt>
          <dd className="mt-1 font-medium">
            {agent.last_seen ? new Date(agent.last_seen).toLocaleString() : "—"}
          </dd>
        </div>
        <div>
          <dt className="text-xs uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
            Config version
          </dt>
          <dd className="mt-1 font-medium">{agent.config_version}</dd>
        </div>
        <div className="sm:col-span-2">
          <dt className="text-xs uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
            Assigned checks
          </dt>
          <dd className="mt-1 font-medium">
            {(agent.assigned_check_ids ?? []).length === 0
              ? "None"
              : (agent.assigned_check_ids ?? []).map((cid) => (
                  <Link key={cid} to={`/admin/checks/${cid}`} className="mr-3 hover:underline">
                    #{cid}
                  </Link>
                ))}
          </dd>
        </div>
      </dl>
      <Link to="/admin/agents" className="text-sm hover:underline" style={{ color: "var(--fg-muted)" }}>
        ← Back to agents
      </Link>
    </div>
  );
}
