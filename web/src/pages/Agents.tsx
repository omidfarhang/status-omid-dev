import { FormEvent, useEffect, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { Link, useNavigate, useOutletContext, useParams } from "react-router-dom";
import { AssignmentBulkModal } from "@/components/AssignmentBulkModal";
import { BrandAssetField } from "@/components/BrandAssetField";
import { ADMIN_PAGE_SIZE, Pagination } from "@/components/Pagination";
import { PageHeader } from "@/components/PageHeader";
import {
  api,
  STATUS_INTERVALS,
  STATUS_WINDOWS,
  type Agent,
  type AgentControlDirection,
  type AgentInput,
  type AgentStatusPageConfig,
  type Check,
} from "@/lib/api";

const field = "mt-1 w-full rounded-md border px-3 py-2";
const fieldStyle = { borderColor: "var(--border)", background: "var(--bg)" };

const AGENT_IMAGE = "ghcr.io/omidfarhang/status-omid-dev/agent";

/** GHCR tag for the expected agent build (mirrors internal/version.ImageTag). */
function agentImageTag(expectedVersion?: string | null): string {
  const v = (expectedVersion || "").trim();
  if (!v || v === "dev") return "latest";
  if (v === "beta" || v === "latest") return v;
  if (v.startsWith("v") || v.startsWith("V")) return `v${v.slice(1)}`;
  return `v${v}`;
}

function installSnippet(
  publicURL: string,
  token: string,
  direction: AgentControlDirection,
  /** Inside the container; Docker publish needs 0.0.0.0. Prefer host bind 127.0.0.1. */
  controlListen = "0.0.0.0:8091",
  /** When replacing an existing agent (e.g. after token rotate), stop/rm first. */
  replaceExisting = false,
  imageTag = "latest",
): string {
  const base = (publicURL || window.location.origin).replace(/\/$/, "");
  const image = `${AGENT_IMAGE}:${imageTag}`;
  const replacePrefix = replaceExisting
    ? `docker stop status-agent
docker rm status-agent
`
    : "";
  if (direction === "main_to_agent") {
    // Host publish defaults to loopback (tunnel / local TLS proxy). Inside Docker the
    // process must still listen on 0.0.0.0 for published ports to work (control +
    // optional status page). Publish 8090 now so enabling the page later just works.
    return `${replacePrefix}docker run -d --restart unless-stopped \\
  --name status-agent \\
  -e STATUS_CONTROL_LISTEN=${controlListen} \\
  -e STATUS_TOKEN=${token} \\
  -e DATA_DIR=/data \\
  -p 127.0.0.1:8091:8091 \\
  -p 127.0.0.1:8090:8090 \\
  -v status-agent-data:/data \\
  --cap-add=NET_RAW \\
  ${image}`;
  }
  return `${replacePrefix}docker run -d --restart unless-stopped \\
  --name status-agent \\
  -e STATUS_URL=${base} \\
  -e STATUS_TOKEN=${token} \\
  -e DATA_DIR=/data \\
  -p 127.0.0.1:8090:8090 \\
  -v status-agent-data:/data \\
  --cap-add=NET_RAW \\
  ${image}`;
}

/** Pull new image and recreate the named container, keeping STATUS_TOKEN from the old one. */
function updateSnippet(
  publicURL: string,
  direction: AgentControlDirection,
  expectedVersion?: string | null,
  controlListen = "0.0.0.0:8091",
): string {
  const base = (publicURL || window.location.origin).replace(/\/$/, "");
  const image = `${AGENT_IMAGE}:${agentImageTag(expectedVersion)}`;
  const tokenCapture = `TOKEN=$(docker inspect -f '{{range .Config.Env}}{{println .}}{{end}}' status-agent | sed -n 's/^STATUS_TOKEN=//p')`;
  if (direction === "main_to_agent") {
    return `docker pull ${image}
${tokenCapture}
docker stop status-agent
docker rm status-agent
docker run -d --restart unless-stopped \\
  --name status-agent \\
  -e STATUS_CONTROL_LISTEN=${controlListen} \\
  -e STATUS_TOKEN="$TOKEN" \\
  -e DATA_DIR=/data \\
  -p 127.0.0.1:8091:8091 \\
  -p 127.0.0.1:8090:8090 \\
  -v status-agent-data:/data \\
  --cap-add=NET_RAW \\
  ${image}`;
  }
  return `docker pull ${image}
${tokenCapture}
docker stop status-agent
docker rm status-agent
docker run -d --restart unless-stopped \\
  --name status-agent \\
  -e STATUS_URL=${base} \\
  -e STATUS_TOKEN="$TOKEN" \\
  -e DATA_DIR=/data \\
  -p 127.0.0.1:8090:8090 \\
  -v status-agent-data:/data \\
  --cap-add=NET_RAW \\
  ${image}`;
}

function TokenReveal({
  token,
  publicURL,
  title,
  direction = "main_to_agent",
  controlListen,
  replaceExisting = false,
}: {
  token: string;
  publicURL: string;
  title: string;
  direction?: AgentControlDirection;
  controlListen?: string;
  replaceExisting?: boolean;
}) {
  const snippet = installSnippet(publicURL, token, direction, controlListen, replaceExisting);
  const [copied, setCopied] = useState<"token" | "snippet" | null>(null);

  async function copy(kind: "token" | "snippet", text: string) {
    try {
      await navigator.clipboard.writeText(text);
      setCopied(kind);
      window.setTimeout(() => setCopied(null), 2000);
    } catch {
      /* ignore */
    }
  }

  return (
    <div
      className="space-y-4 rounded-2xl border p-6"
      style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
    >
      <div>
        <h2 className="text-lg font-semibold" style={{ fontFamily: "var(--font-display)" }}>
          {title}
        </h2>
        <p className="mt-1 text-sm" style={{ color: "var(--fg-muted)" }}>
          Copy it now — it will not be shown again.
        </p>
      </div>

      <div>
        <div className="flex items-center justify-between gap-2">
          <span className="text-xs uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
            STATUS_TOKEN
          </span>
          <button
            type="button"
            className="text-xs hover:underline"
            style={{ color: "var(--accent)" }}
            onClick={() => void copy("token", token)}
          >
            {copied === "token" ? "Copied" : "Copy"}
          </button>
        </div>
        <code
          className="mt-1 block break-all rounded-md border px-3 py-2 text-sm"
          style={{ borderColor: "var(--border)", background: "var(--bg)" }}
        >
          {token}
        </code>
      </div>

      <div>
        <div className="flex items-center justify-between gap-2">
          <span className="text-xs uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
            {replaceExisting ? "Replace snippet" : "Install snippet"}
          </span>
          <button
            type="button"
            className="text-xs hover:underline"
            style={{ color: "var(--accent)" }}
            onClick={() => void copy("snippet", snippet)}
          >
            {copied === "snippet" ? "Copied" : "Copy"}
          </button>
        </div>
        <pre
          className="mt-1 overflow-x-auto rounded-md border p-3 text-xs"
          style={{ borderColor: "var(--border)", background: "var(--bg)" }}
        >
          {snippet}
        </pre>
        <p className="mt-2 text-sm" style={{ color: "var(--fg-muted)" }}>
          {replaceExisting ? (
            <>
              Stops and removes the existing <code>status-agent</code> container, then starts a
              new one with the rotated token.{" "}
            </>
          ) : null}
          Or use optional{" "}
          <code>deploy/docker-compose.agent.yml</code> /{" "}
          <code>.env.agent</code>, or the agent binary with{" "}
          {direction === "main_to_agent" ? (
            <>
              <code>STATUS_CONTROL_LISTEN</code> (prefer{" "}
              <code>127.0.0.1:8091</code> behind a TLS proxy), <code>STATUS_TOKEN</code>
            </>
          ) : (
            <>
              <code>STATUS_URL</code>, <code>STATUS_TOKEN</code>
            </>
          )}
          , optional <code>DATA_DIR</code> (default <code>./agent-data</code>), optional{" "}
          <code>STATUS_RETENTION</code> (default/min <code>24h</code>), and optional{" "}
          <code>STATUS_LABELS</code> (JSON object).
          {direction === "main_to_agent" ? (
            <>
              {" "}
              The snippet publishes control (<code>8091</code>) and the optional status page
              (<code>8090</code>) on host loopback; for remote main use a TLS reverse proxy
              and set control address to <code>https://…</code>, or publish a reachable
              interface and firewall it. When enabling the agent status page, set listen to{" "}
              <code>0.0.0.0:8090</code> (not <code>127.0.0.1</code>) so Docker port publish
              can reach it.
            </>
          ) : (
            <>
              {" "}
              The snippet publishes optional status page port <code>8090</code> on host
              loopback; when enabling that page set listen to <code>0.0.0.0:8090</code>.
            </>
          )}{" "}
          ICMP checks may need <code>setcap cap_net_raw+ep</code> on the binary (or{" "}
          <code>--cap-add=NET_RAW</code> for Docker). See{" "}
          <a
            href="https://github.com/omidfarhang/status-omid-dev/blob/master/docs/deploy.md"
            target="_blank"
            rel="noreferrer"
            className="underline-offset-2 hover:underline"
            style={{ color: "var(--accent)" }}
          >
            install docs
          </a>
          .
        </p>
      </div>
    </div>
  );
}

function UpdateReveal({
  publicURL,
  direction = "main_to_agent",
  expectedVersion,
  currentVersion,
  controlListen,
  onClose,
}: {
  publicURL: string;
  direction?: AgentControlDirection;
  expectedVersion?: string | null;
  currentVersion?: string | null;
  controlListen?: string;
  onClose?: () => void;
}) {
  const snippet = updateSnippet(publicURL, direction, expectedVersion, controlListen);
  const image = `${AGENT_IMAGE}:${agentImageTag(expectedVersion)}`;
  const [copied, setCopied] = useState(false);

  async function copy() {
    try {
      await navigator.clipboard.writeText(snippet);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 2000);
    } catch {
      /* ignore */
    }
  }

  return (
    <div
      className="space-y-4 rounded-2xl border p-6"
      style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
    >
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div>
          <h2 className="text-lg font-semibold" style={{ fontFamily: "var(--font-display)" }}>
            Update agent
          </h2>
          <p className="mt-1 text-sm" style={{ color: "var(--fg-muted)" }}>
            Running <code>{currentVersion || "—"}</code>
            {expectedVersion ? (
              <>
                ; expected <code>{expectedVersion}</code>
              </>
            ) : null}
            . Pulls <code>{image}</code>, keeps the existing <code>STATUS_TOKEN</code> from the
            container, then recreates <code>status-agent</code>.
          </p>
        </div>
        {onClose ? (
          <button
            type="button"
            className="text-xs hover:underline"
            style={{ color: "var(--fg-muted)" }}
            onClick={onClose}
          >
            Dismiss
          </button>
        ) : null}
      </div>

      <div>
        <div className="flex items-center justify-between gap-2">
          <span className="text-xs uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
            Update snippet
          </span>
          <button
            type="button"
            className="text-xs hover:underline"
            style={{ color: "var(--accent)" }}
            onClick={() => void copy()}
          >
            {copied ? "Copied" : "Copy"}
          </button>
        </div>
        <pre
          className="mt-1 overflow-x-auto rounded-md border p-3 text-xs"
          style={{ borderColor: "var(--border)", background: "var(--bg)" }}
        >
          {snippet}
        </pre>
        <p className="mt-2 text-sm" style={{ color: "var(--fg-muted)" }}>
          Run on the agent host. Data volume <code>status-agent-data</code> is kept. Compose
          installs:{" "}
          <code>
            docker compose -f docker-compose.agent.yml pull && docker compose -f
            docker-compose.agent.yml up -d
          </code>
          .
        </p>
      </div>
    </div>
  );
}

type FormState = {
  name: string;
  labels_json: string;
  probe_address: string;
  control_direction: AgentControlDirection;
  control_address: string;
};

function toInput(form: FormState): AgentInput {
  const labels = form.labels_json.trim() || "{}";
  const probe = form.probe_address.trim();
  const control = form.control_address.trim();
  return {
    name: form.name.trim(),
    labels_json: labels,
    probe_address: probe ? probe : null,
    control_direction: form.control_direction,
    control_address: control ? control : null,
  };
}

function AgentForm({
  initial,
  submitLabel,
  onSubmit,
}: {
  initial: FormState;
  submitLabel: string;
  onSubmit: (input: AgentInput) => Promise<void>;
}) {
  const [form, setForm] = useState(initial);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [controlTouched, setControlTouched] = useState(Boolean(initial.control_address));

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setSaving(true);
    setError(null);
    try {
      await onSubmit(toInput(form));
    } catch (err) {
      setError(err instanceof Error ? err.message : "save failed");
      setSaving(false);
      return;
    }
    setSaving(false);
  }

  function setDirection(direction: AgentControlDirection) {
    setForm((prev) => {
      const next = { ...prev, control_direction: direction };
      if (direction === "main_to_agent" && !controlTouched && !prev.control_address.trim() && prev.probe_address.trim()) {
        next.control_address = prev.probe_address.trim();
      }
      return next;
    });
  }

  return (
    <form
      onSubmit={(e) => void handleSubmit(e)}
      className="max-w-2xl space-y-6 rounded-2xl border p-6"
      style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
    >
      {error ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}

      <label className="block text-sm">
        Name
        <input
          className={field}
          style={fieldStyle}
          value={form.name}
          onChange={(e) => setForm({ ...form, name: e.target.value })}
          required
        />
      </label>

      <label className="block text-sm">
        Labels (JSON)
        <input
          className={field}
          style={fieldStyle}
          value={form.labels_json}
          onChange={(e) => setForm({ ...form, labels_json: e.target.value })}
          placeholder='{"region":"eu"}'
        />
      </label>

      <label className="block text-sm">
        Probe address (optional)
        <input
          className={field}
          style={fieldStyle}
          value={form.probe_address}
          onChange={(e) => {
            const probe_address = e.target.value;
            setForm((prev) => {
              const next = { ...prev, probe_address };
              // Mirror while untouched so each keystroke updates control, not only the first.
              if (prev.control_direction === "main_to_agent" && !controlTouched) {
                next.control_address = probe_address.trim();
              }
              return next;
            });
          }}
          placeholder="host:port or URL for agent-to-agent checks"
        />
      </label>

      <fieldset className="space-y-2">
        <legend className="text-sm">Control direction</legend>
        <p className="text-xs" style={{ color: "var(--fg-muted)" }}>
          Who initiates the control channel (WebSocket preferred, HTTP fallback).
        </p>
        <label className="flex items-start gap-2 text-sm">
          <input
            type="radio"
            className="mt-1"
            checked={form.control_direction === "main_to_agent"}
            onChange={() => setDirection("main_to_agent")}
          />
          <span>
            <span className="font-medium">Main → agent</span>
            <span className="block text-xs" style={{ color: "var(--fg-muted)" }}>
              Main dials the agent. Agent control port must be reachable from main (default).
            </span>
          </span>
        </label>
        <label className="flex items-start gap-2 text-sm">
          <input
            type="radio"
            className="mt-1"
            checked={form.control_direction === "agent_to_main"}
            onChange={() => setDirection("agent_to_main")}
          />
          <span>
            <span className="font-medium">Agent → main</span>
            <span className="block text-xs" style={{ color: "var(--fg-muted)" }}>
              Agent dials main outbound (NAT-friendly).
            </span>
          </span>
        </label>
      </fieldset>

      {form.control_direction === "main_to_agent" ? (
        <label className="block text-sm">
          Control address
          <input
            className={field}
            style={fieldStyle}
            value={form.control_address}
            onChange={(e) => {
              setControlTouched(true);
              setForm({ ...form, control_address: e.target.value });
            }}
            placeholder="https://agent.example:8091"
            required
          />
          <span className="mt-1 block text-xs" style={{ color: "var(--fg-muted)" }}>
            Address main uses to reach this agent&apos;s control listener. Prefer{" "}
            <code>https://</code> (TLS reverse proxy in front of loopback listen). Also
            accepts <code>host:8091</code> / <code>http://…</code>. Prefills from probe
            address when empty.
          </span>
        </label>
      ) : null}

      <button
        type="submit"
        disabled={saving}
        className="rounded-md px-4 py-2 text-sm font-medium disabled:opacity-60"
        style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
      >
        {saving ? "Saving…" : submitLabel}
      </button>
    </form>
  );
}

export function AgentsListPage() {
  const { t } = useTranslation();
  const { isAdmin } = useOutletContext<{ isAdmin: boolean }>();
  const [agents, setAgents] = useState<Agent[] | null>(null);
  const [total, setTotal] = useState(0);
  const [offset, setOffset] = useState(0);
  const [checks, setChecks] = useState<Check[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [selected, setSelected] = useState<number[]>([]);
  const [bulkMode, setBulkMode] = useState<"assign" | "detach" | null>(null);
  const [bulkBusy, setBulkBusy] = useState(false);
  const [bulkError, setBulkError] = useState<string | null>(null);

  useEffect(() => {
    api
      .listChecks()
      .then((page) => setChecks(page.items))
      .catch(() => setChecks([]));
  }, []);

  useEffect(() => {
    let cancelled = false;
    const load = () =>
      api
        .listAgents({ limit: ADMIN_PAGE_SIZE, offset })
        .then((page) => {
          if (!cancelled) {
            setAgents(page.items);
            setTotal(page.total);
            setError(null);
            setSelected((prev) => prev.filter((id) => page.items.some((a) => a.id === id)));
          }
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
  }, [offset]);

  function toggleRow(id: number) {
    setSelected((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]));
  }

  function toggleAll() {
    if (!agents) return;
    const ids = agents.map((a) => a.id);
    setSelected((prev) => (ids.every((id) => prev.includes(id)) ? [] : ids));
  }

  async function runBulk(checkIds: number[]) {
    if (!bulkMode || selected.length === 0) return;
    setBulkBusy(true);
    setBulkError(null);
    try {
      await api.bulkAssignments({
        check_ids: checkIds,
        agent_ids: selected,
        op: bulkMode,
      });
      const [agentPage, checkPage] = await Promise.all([
        api.listAgents({ limit: ADMIN_PAGE_SIZE, offset }),
        api.listChecks(),
      ]);
      setAgents(agentPage.items);
      setTotal(agentPage.total);
      setChecks(checkPage.items);
      setSelected([]);
      setBulkMode(null);
    } catch (e) {
      setBulkError(e instanceof Error ? e.message : "bulk assignment failed");
    } finally {
      setBulkBusy(false);
    }
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <PageHeader
          title="Agents"
          subtitle="Local and remote checkers that run assigned monitors."
          action={
            isAdmin ? (
              <Link
                to="/admin/agents/new"
                className="rounded-md px-3 py-2 text-sm font-medium"
                style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
              >
                Add agent
              </Link>
            ) : undefined
          }
        />
        <span className="text-[11px]" style={{ color: "var(--fg-muted)" }}>
          {t("agents.live")}
        </span>
      </div>
      {error ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}

      {isAdmin && selected.length > 0 ? (
        <div
          className="flex flex-wrap items-center gap-2 rounded-xl border px-3 py-2 text-sm"
          style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
        >
          <span style={{ color: "var(--fg-muted)" }}>{selected.length} selected</span>
          <button
            type="button"
            className="rounded-md px-2.5 py-1 font-medium"
            style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
            onClick={() => {
              setBulkError(null);
              setBulkMode("assign");
            }}
          >
            Assign checks
          </button>
          <button
            type="button"
            className="rounded-md border px-2.5 py-1"
            style={{ borderColor: "var(--border)" }}
            onClick={() => {
              setBulkError(null);
              setBulkMode("detach");
            }}
          >
            Detach checks
          </button>
          <button
            type="button"
            className="text-xs underline-offset-2 hover:underline"
            style={{ color: "var(--fg-muted)" }}
            onClick={() => setSelected([])}
          >
            Clear
          </button>
        </div>
      ) : null}

      {!agents ? (
        <p style={{ color: "var(--fg-muted)" }}>Loading…</p>
      ) : agents.length === 0 ? (
        <div
          className="rounded-2xl border border-dashed p-8 text-center"
          style={{ borderColor: "var(--border)", color: "var(--fg-muted)" }}
        >
          <p>No agents yet.</p>
          {isAdmin ? (
          <Link
            to="/admin/agents/new"
            className="mt-4 inline-block rounded-md px-3 py-2 text-sm font-medium"
            style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
          >
            Add your first agent
          </Link>
          ) : null}
        </div>
      ) : (
        <div className="overflow-x-auto rounded-2xl border" style={{ borderColor: "var(--border)" }}>
          <table className="w-full min-w-[560px] text-left text-sm">
            <thead style={{ background: "var(--bg-elevated)", color: "var(--fg-muted)" }}>
              <tr>
                {isAdmin ? (
                  <th className="px-4 py-3 font-medium">
                    <input
                      type="checkbox"
                      aria-label="Select all agents"
                      checked={agents.length > 0 && agents.every((a) => selected.includes(a.id))}
                      onChange={toggleAll}
                    />
                  </th>
                ) : null}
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
                  {isAdmin ? (
                    <td className="px-4 py-3">
                      <input
                        type="checkbox"
                        aria-label={`Select ${a.name}`}
                        checked={selected.includes(a.id)}
                        onChange={() => toggleRow(a.id)}
                      />
                    </td>
                  ) : null}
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
                  <td className="px-4 py-3">
                    <span>{a.version || "—"}</span>
                    {a.outdated ? (
                      <span
                        className="ml-2 text-xs font-medium"
                        style={{ color: "var(--warn)" }}
                      >
                        outdated
                      </span>
                    ) : null}
                  </td>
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

      {agents && agents.length > 0 ? (
        <Pagination
          total={total}
          limit={ADMIN_PAGE_SIZE}
          offset={offset}
          onOffsetChange={setOffset}
        />
      ) : null}

      {bulkMode ? (
        <AssignmentBulkModal
          title={bulkMode === "assign" ? "Assign checks" : "Detach checks"}
          subtitle={`${selected.length} agent${selected.length === 1 ? "" : "s"} selected`}
          items={checks.map((c) => ({
            id: c.id,
            label: c.name,
            hint: c.type,
          }))}
          confirmLabel={bulkMode === "assign" ? "Assign" : "Detach"}
          busy={bulkBusy}
          error={bulkError}
          onClose={() => {
            if (!bulkBusy) setBulkMode(null);
          }}
          onConfirm={runBulk}
        />
      ) : null}
    </div>
  );
}

export function AgentCreatePage() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const [created, setCreated] = useState<Agent | null>(null);
  const [publicURL, setPublicURL] = useState("");

  useEffect(() => {
    api
      .settings()
      .then((s) => setPublicURL(s.public_url || ""))
      .catch(() => setPublicURL(""));
  }, []);

  if (created?.token) {
    return (
      <div className="space-y-6">
        <PageHeader
          title={created.name}
          subtitle="Agent enrolled. Install a remote agent with the token below."
          crumbs={[
            { label: t("nav.agents"), to: "/admin/agents" },
            { label: created.name },
          ]}
        />
        <TokenReveal
          token={created.token}
          publicURL={publicURL}
          title="Enrollment token"
          direction={created.control_direction || "main_to_agent"}
          controlListen="0.0.0.0:8091"
        />
        <div className="flex flex-wrap gap-3">
          <Link
            to={`/admin/agents/${created.id}`}
            className="rounded-md px-3 py-2 text-sm font-medium"
            style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
          >
            View agent
          </Link>
        </div>
      </div>
    );
  }

  return (
    <div className="space-y-6">
      <PageHeader
        title="Add agent"
        subtitle="Create a remote agent and get a one-time enrollment token."
        crumbs={[
          { label: t("nav.agents"), to: "/admin/agents" },
          { label: t("breadcrumb.addAgent") },
        ]}
      />
      <AgentForm
        initial={{
          name: "",
          labels_json: "{}",
          probe_address: "",
          control_direction: "main_to_agent",
          control_address: "",
        }}
        submitLabel="Create agent"
        onSubmit={async (input) => {
          const a = await api.createAgent(input);
          setCreated(a);
          if (!a.token) {
            navigate(`/admin/agents/${a.id}`);
          }
        }}
      />
    </div>
  );
}

export function AgentEditPage() {
  const { t } = useTranslation();
  const { id: idParam } = useParams();
  const navigate = useNavigate();
  const id = Number(idParam);
  const [initial, setInitial] = useState<FormState | null>(null);
  const [agentName, setAgentName] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!id) return;
    api
      .getAgent(id)
      .then((a) => {
        setAgentName(a.name);
        setInitial({
          name: a.name,
          labels_json: a.labels_json || "{}",
          probe_address: a.probe_address ?? "",
          control_direction: a.control_direction || "main_to_agent",
          control_address: a.control_address ?? "",
        });
      })
      .catch((e: Error) => setError(e.message));
  }, [id]);

  return (
    <div className="space-y-6">
      <PageHeader
        title="Edit agent"
        subtitle="Update name, labels, probe address, and control direction."
        crumbs={[
          { label: t("nav.agents"), to: "/admin/agents" },
          {
            label: agentName ?? `#${id}`,
            to: `/admin/agents/${id}`,
          },
          { label: t("breadcrumb.editAgent") },
        ]}
      />
      {error ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}
      {!initial ? (
        <p style={{ color: "var(--fg-muted)" }}>Loading…</p>
      ) : (
        <AgentForm
          initial={initial}
          submitLabel="Save changes"
          onSubmit={async (input) => {
            await api.updateAgent(id, input);
            navigate(`/admin/agents/${id}`);
          }}
        />
      )}
    </div>
  );
}

export function AgentDetailPage() {
  const { t } = useTranslation();
  const { isAdmin } = useOutletContext<{ isAdmin: boolean }>();
  const { id: idParam } = useParams();
  const navigate = useNavigate();
  const id = Number(idParam);
  const [agent, setAgent] = useState<Agent | null>(null);
  const [checks, setChecks] = useState<Check[]>([]);
  const [publicURL, setPublicURL] = useState("");
  const [revealedToken, setRevealedToken] = useState<string | null>(null);
  const [showUpdate, setShowUpdate] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [rotating, setRotating] = useState(false);
  const [assignBusy, setAssignBusy] = useState(false);
  const [assignDraft, setAssignDraft] = useState<number[] | null>(null);
  const [checkFilter, setCheckFilter] = useState("");

  useEffect(() => {
    if (!id) return;
    Promise.all([api.getAgent(id), api.listChecks(), api.settings()])
      .then(([a, checkPage, settings]) => {
        setAgent(a);
        setChecks(checkPage.items);
        setPublicURL(settings.public_url || "");
      })
      .catch((e: Error) => setError(e.message));
  }, [id]);

  async function onRotate() {
    if (!confirm("Rotate this agent’s token? The previous token stops working immediately.")) {
      return;
    }
    setRotating(true);
    setError(null);
    try {
      const a = await api.rotateAgentToken(id);
      setAgent(a);
      setRevealedToken(a.token ?? null);
    } catch (err) {
      setError(err instanceof Error ? err.message : "rotate failed");
    } finally {
      setRotating(false);
    }
  }

  async function onDelete() {
    if (!confirm("Delete this agent? Assigned checks will lose this assignee.")) return;
    await api.deleteAgent(id);
    navigate("/admin/agents");
  }

  async function saveAssignments() {
    if (!assignDraft) return;
    setAssignBusy(true);
    setError(null);
    try {
      const a = await api.setAgentAssignments(id, assignDraft);
      setAgent(a);
      setAssignDraft(null);
      setCheckFilter("");
    } catch (err) {
      setError(err instanceof Error ? err.message : "assignment update failed");
    } finally {
      setAssignBusy(false);
    }
  }

  if (error && !agent) return <p style={{ color: "var(--danger)" }}>{error}</p>;
  if (!agent) return <p style={{ color: "var(--fg-muted)" }}>Loading…</p>;

  const isLocal = agent.slug === "local";
  const assigned = (agent.assigned_check_ids ?? []).map((cid) => ({
    id: cid,
    name: checks.find((c) => c.id === cid)?.name,
  }));
  const filteredChecks = checks.filter((c) => {
    const q = checkFilter.trim().toLowerCase();
    if (!q) return true;
    return c.name.toLowerCase().includes(q) || c.type.toLowerCase().includes(q);
  });

  return (
    <div className="space-y-6">
      <PageHeader
        title={agent.name}
        subtitle={
          isLocal
            ? "Built-in checker running inside the main server."
            : "Remote agent enrolled with a bearer token."
        }
        crumbs={[
          { label: t("nav.agents"), to: "/admin/agents" },
          { label: agent.name },
        ]}
        action={
          <div className="flex flex-wrap gap-2">
            <Link
              to={`/admin/agents/${agent.id}/status-page`}
              className="rounded-md border px-3 py-2 text-sm"
              style={{ borderColor: "var(--border)" }}
            >
              Status page
            </Link>
            {!isLocal ? (
              <>
                <Link
                  to={`/admin/agents/${agent.id}/edit`}
                  className="rounded-md border px-3 py-2 text-sm"
                  style={{ borderColor: "var(--border)" }}
                >
                  Edit
                </Link>
                {agent.outdated ? (
                  <button
                    type="button"
                    className="rounded-md px-3 py-2 text-sm font-medium"
                    style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
                    onClick={() => {
                      setShowUpdate(true);
                      setRevealedToken(null);
                    }}
                  >
                    Update
                  </button>
                ) : null}
                <button
                  type="button"
                  disabled={rotating}
                  className="rounded-md border px-3 py-2 text-sm disabled:opacity-60"
                  style={{ borderColor: "var(--border)" }}
                  onClick={() => void onRotate()}
                >
                  {rotating ? "Rotating…" : "Rotate token"}
                </button>
                <button
                  type="button"
                  className="rounded-md px-3 py-2 text-sm"
                  style={{ color: "var(--danger)" }}
                  onClick={() => void onDelete()}
                >
                  Delete
                </button>
              </>
            ) : null}
          </div>
        }
      />

      {error ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}

      {revealedToken ? (
        <TokenReveal
          token={revealedToken}
          publicURL={publicURL}
          title="New enrollment token"
          direction={agent.control_direction || "main_to_agent"}
          controlListen="0.0.0.0:8091"
          replaceExisting
        />
      ) : null}

      {showUpdate && agent.outdated ? (
        <UpdateReveal
          publicURL={publicURL}
          direction={agent.control_direction || "main_to_agent"}
          expectedVersion={agent.expected_version}
          currentVersion={agent.version}
          controlListen="0.0.0.0:8091"
          onClose={() => setShowUpdate(false)}
        />
      ) : null}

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
          <dd className="mt-1 font-medium">
            {agent.version || "—"}
            {agent.outdated ? (
              <span
                className="ml-2 text-xs font-medium"
                style={{ color: "var(--warn)" }}
              >
                outdated
                {agent.expected_version ? ` (expected ${agent.expected_version})` : ""}
              </span>
            ) : null}
          </dd>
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
        <div>
          <dt className="text-xs uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
            Control direction
          </dt>
          <dd className="mt-1 font-medium">
            {agent.control_direction === "agent_to_main" ? "Agent → main" : "Main → agent"}
          </dd>
        </div>
        <div>
          <dt className="text-xs uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
            Control address
          </dt>
          <dd className="mt-1 font-medium">{agent.control_address || "—"}</dd>
        </div>
        <div>
          <dt className="text-xs uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
            Probe address
          </dt>
          <dd className="mt-1 font-medium">{agent.probe_address || "—"}</dd>
        </div>
        <div>
          <dt className="text-xs uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
            Labels
          </dt>
          <dd className="mt-1 font-medium font-mono text-sm">{agent.labels_json || "{}"}</dd>
        </div>
        <div className="sm:col-span-2">
          <div className="flex flex-wrap items-start justify-between gap-2">
            <dt className="text-xs uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
              Assigned checks
            </dt>
            {isAdmin && assignDraft == null ? (
              <button
                type="button"
                className="rounded-md border px-2.5 py-1 text-xs"
                style={{ borderColor: "var(--border)" }}
                onClick={() => setAssignDraft([...(agent.assigned_check_ids ?? [])])}
              >
                Edit
              </button>
            ) : null}
          </div>
          <dd className="mt-2 font-medium">
            {assignDraft == null ? (
              assigned.length === 0 ? (
                <span style={{ color: "var(--fg-muted)" }}>None</span>
              ) : (
                assigned.map((c) => (
                  <Link key={c.id} to={`/admin/checks/${c.id}`} className="mr-3 hover:underline">
                    {c.name ?? `#${c.id}`}
                  </Link>
                ))
              )
            ) : (
              <div className="space-y-3 font-normal">
                <p className="text-sm" style={{ color: "var(--fg-muted)" }}>
                  Detaching the last agent from a check is blocked. Save replaces this agent&apos;s
                  assignment list.
                </p>
                <input
                  type="search"
                  className="w-full max-w-md rounded-md border px-2.5 py-1.5 text-sm"
                  style={{ borderColor: "var(--border)", background: "var(--bg)" }}
                  placeholder="Filter checks…"
                  value={checkFilter}
                  onChange={(e) => setCheckFilter(e.target.value)}
                />
                <div className="max-h-64 space-y-1 overflow-y-auto rounded-md border p-2" style={{ borderColor: "var(--border)" }}>
                  {filteredChecks.length === 0 ? (
                    <p className="py-2 text-center text-sm" style={{ color: "var(--fg-muted)" }}>
                      No checks match.
                    </p>
                  ) : (
                    filteredChecks.map((c) => (
                      <label key={c.id} className="flex items-center gap-2 text-sm">
                        <input
                          type="checkbox"
                          checked={assignDraft.includes(c.id)}
                          onChange={() =>
                            setAssignDraft((prev) => {
                              const cur = prev ?? [];
                              return cur.includes(c.id)
                                ? cur.filter((x) => x !== c.id)
                                : [...cur, c.id];
                            })
                          }
                        />
                        <span>
                          {c.name}
                          <span className="ml-2 text-xs uppercase" style={{ color: "var(--fg-muted)" }}>
                            {c.type}
                          </span>
                        </span>
                      </label>
                    ))
                  )}
                </div>
                <div className="flex flex-wrap gap-2">
                  <button
                    type="button"
                    disabled={assignBusy}
                    className="rounded-md px-3 py-1.5 text-sm font-medium disabled:opacity-60"
                    style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
                    onClick={() => void saveAssignments()}
                  >
                    {assignBusy ? "Saving…" : "Save assignments"}
                  </button>
                  <button
                    type="button"
                    disabled={assignBusy}
                    className="rounded-md border px-3 py-1.5 text-sm"
                    style={{ borderColor: "var(--border)" }}
                    onClick={() => {
                      setAssignDraft(null);
                      setCheckFilter("");
                    }}
                  >
                    Cancel
                  </button>
                </div>
              </div>
            )}
          </dd>
        </div>
      </dl>
    </div>
  );
}

function toggleAllowed(list: string[], value: string, on: boolean): string[] {
  if (on) return list.includes(value) ? list : [...list, value];
  return list.filter((x) => x !== value);
}

export function AgentStatusPageSettings() {
  const { t } = useTranslation();
  const { id: idParam } = useParams();
  const id = Number(idParam);
  const [agent, setAgent] = useState<Agent | null>(null);
  const [checks, setChecks] = useState<Check[] | null>(null);
  const [enabled, setEnabled] = useState(false);
  const [listenAddr, setListenAddr] = useState("0.0.0.0:8090");
  const [title, setTitle] = useState("Status");
  const [blurb, setBlurb] = useState("");
  const [brandName, setBrandName] = useState("");
  const [logoURL, setLogoURL] = useState("");
  const [faviconURL, setFaviconURL] = useState("");
  const [selected, setSelected] = useState<number[]>([]);
  const [refreshSec, setRefreshSec] = useState(30);
  const [defaultInterval, setDefaultInterval] = useState("1d");
  const [allowedIntervals, setAllowedIntervals] = useState<string[]>(["1d"]);
  const [defaultWindow, setDefaultWindow] = useState("90d");
  const [allowedWindows, setAllowedWindows] = useState<string[]>(["90d"]);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);
  const [loaded, setLoaded] = useState(false);

  useEffect(() => {
    if (!id) return;
    let cancelled = false;
    Promise.all([api.getAgent(id), api.getAgentStatusPage(id), api.listChecks()])
      .then(([a, cfg, page]) => {
        if (cancelled) return;
        setAgent(a);
        setChecks(page.items);
        setEnabled(cfg.enabled);
        setListenAddr(cfg.listen_addr || "0.0.0.0:8090");
        setTitle(cfg.title || "Status");
        setBlurb(cfg.blurb || "");
        setBrandName(cfg.brand_name ?? "");
        setLogoURL(cfg.logo_url ?? "");
        setFaviconURL(cfg.favicon_url ?? "");
        setSelected(cfg.check_ids ?? []);
        setRefreshSec(cfg.refresh_interval_sec || 30);
        setDefaultInterval(cfg.default_interval || "1d");
        setAllowedIntervals(cfg.allowed_intervals?.length ? cfg.allowed_intervals : ["1d"]);
        setDefaultWindow(cfg.default_window || "90d");
        setAllowedWindows(cfg.allowed_windows?.length ? cfg.allowed_windows : ["90d"]);
        setLoaded(true);
      })
      .catch((e: Error) => {
        if (!cancelled) setError(e.message);
      });
    return () => {
      cancelled = true;
    };
  }, [id]);

  const assigned = useMemo(() => {
    const ids = new Set(agent?.assigned_check_ids ?? []);
    return (checks ?? []).filter((c) => ids.has(c.id));
  }, [agent, checks]);

  const selectedSet = useMemo(() => new Set(selected), [selected]);

  function toggle(checkId: number) {
    setSaved(false);
    setSelected((prev) =>
      prev.includes(checkId) ? prev.filter((x) => x !== checkId) : [...prev, checkId],
    );
  }

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setSaving(true);
    setError(null);
    setSaved(false);
    try {
      const intervals = allowedIntervals.includes(defaultInterval)
        ? allowedIntervals
        : [defaultInterval, ...allowedIntervals];
      const windows = allowedWindows.includes(defaultWindow)
        ? allowedWindows
        : [defaultWindow, ...allowedWindows];
      const body: AgentStatusPageConfig = {
        enabled,
        listen_addr: listenAddr.trim(),
        title: title.trim() || "Status",
        blurb: blurb.trim(),
        brand_name: brandName.trim(),
        logo_url: logoURL.trim(),
        favicon_url: faviconURL.trim(),
        check_ids: selected,
        refresh_interval_sec: refreshSec,
        default_interval: defaultInterval,
        allowed_intervals: intervals,
        default_window: defaultWindow,
        allowed_windows: windows,
      };
      const next = await api.putAgentStatusPage(id, body);
      setEnabled(next.enabled);
      setListenAddr(next.listen_addr);
      setTitle(next.title);
      setBlurb(next.blurb);
      setBrandName(next.brand_name ?? "");
      setLogoURL(next.logo_url ?? "");
      setFaviconURL(next.favicon_url ?? "");
      setSelected(next.check_ids ?? []);
      setRefreshSec(next.refresh_interval_sec || 30);
      setDefaultInterval(next.default_interval || "1d");
      setAllowedIntervals(next.allowed_intervals?.length ? next.allowed_intervals : ["1d"]);
      setDefaultWindow(next.default_window || "90d");
      setAllowedWindows(next.allowed_windows?.length ? next.allowed_windows : ["90d"]);
      setSaved(true);
    } catch (err) {
      setError(err instanceof Error ? err.message : "save failed");
    } finally {
      setSaving(false);
    }
  }

  if (error && !loaded) return <p style={{ color: "var(--danger)" }}>{error}</p>;
  if (!loaded || !agent) return <p style={{ color: "var(--fg-muted)" }}>Loading…</p>;

  const isLocal = agent.slug === "local";

  return (
    <div className="space-y-6">
      <PageHeader
        title={`${agent.name} · status page`}
        subtitle="Optional read-only page served by this agent from its local database. Off by default."
        crumbs={[
          { label: t("nav.agents"), to: "/admin/agents" },
          { label: agent.name, to: `/admin/agents/${id}` },
          { label: t("breadcrumb.agentStatusPage") },
        ]}
      />

      {error ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}

      {isLocal ? (
        <p className="text-sm" style={{ color: "var(--fg-muted)" }}>
          The built-in local agent does not run a separate process. These settings are stored and
          included in config snapshots, but only remote agent binaries start a status-page listener.
        </p>
      ) : null}

      <form onSubmit={(e) => void onSubmit(e)} className="space-y-6 max-w-2xl">
        <div
          className="space-y-4 rounded-2xl border p-6"
          style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
        >
          <label className="flex items-center gap-2 text-sm">
            <input
              type="checkbox"
              checked={enabled}
              onChange={(e) => {
                setSaved(false);
                setEnabled(e.target.checked);
              }}
            />
            Enable agent-local status page
          </label>

          <label className="block text-sm">
            Listen address
            <input
              className={field}
              style={fieldStyle}
              value={listenAddr}
              onChange={(e) => {
                setSaved(false);
                setListenAddr(e.target.value);
              }}
              placeholder="0.0.0.0:8090"
              disabled={!enabled}
            />
            <span className="mt-1 block text-xs" style={{ color: "var(--fg-muted)" }}>
              Docker: use <code>0.0.0.0:8090</code> inside the container and host publish{" "}
              <code>-p 127.0.0.1:8090:8090</code> (included in the install snippet). Binding{" "}
              <code>127.0.0.1</code> inside Docker is unreachable via <code>-p</code>. Bare-metal
              binary: prefer <code>127.0.0.1:8090</code> behind a TLS proxy.
            </span>
          </label>

          <label className="block text-sm">
            Title
            <input
              className={field}
              style={fieldStyle}
              value={title}
              onChange={(e) => {
                setSaved(false);
                setTitle(e.target.value);
              }}
              disabled={!enabled}
            />
          </label>

          <label className="block text-sm">
            Blurb (optional)
            <textarea
              className={field}
              style={fieldStyle}
              rows={2}
              value={blurb}
              onChange={(e) => {
                setSaved(false);
                setBlurb(e.target.value);
              }}
              disabled={!enabled}
            />
          </label>

          <div className="space-y-3 rounded-xl border p-4" style={{ borderColor: "var(--border)" }}>
            <h3 className="text-sm font-semibold">Branding overrides</h3>
            <p className="text-xs" style={{ color: "var(--fg-muted)" }}>
              Leave blank to inherit brand name, logo, and favicon from instance Settings.
            </p>
            <label className="block text-sm">
              Brand name (optional)
              <input
                className={field}
                style={fieldStyle}
                value={brandName}
                onChange={(e) => {
                  setSaved(false);
                  setBrandName(e.target.value);
                }}
                disabled={!enabled}
                placeholder="Inherit from Settings"
              />
            </label>
            <BrandAssetField
              label="Logo (optional)"
              value={logoURL}
              onChange={(v) => {
                setSaved(false);
                setLogoURL(v);
              }}
              disabled={!enabled}
              preview="logo"
              hint="Blank inherits instance logo"
            />
            <BrandAssetField
              label="Favicon (optional)"
              value={faviconURL}
              onChange={(v) => {
                setSaved(false);
                setFaviconURL(v);
              }}
              disabled={!enabled}
              preview="favicon"
              hint="Blank inherits instance favicon"
            />
          </div>

          <label className="block text-sm max-w-xs">
            Refresh interval (seconds)
            <input
              type="number"
              min={10}
              max={3600}
              className={field}
              style={fieldStyle}
              value={refreshSec}
              onChange={(e) => {
                setSaved(false);
                setRefreshSec(Number(e.target.value) || 30);
              }}
              disabled={!enabled}
            />
          </label>

          <div className="grid gap-4 sm:grid-cols-2">
            <div>
              <div className="text-sm" style={{ color: "var(--fg-muted)" }}>
                Allowed data intervals
              </div>
              <div className="mt-2 flex flex-wrap gap-3">
                {STATUS_INTERVALS.map((iv) => (
                  <label key={iv} className="flex items-center gap-1.5 text-sm">
                    <input
                      type="checkbox"
                      checked={allowedIntervals.includes(iv)}
                      disabled={!enabled}
                      onChange={(e) => {
                        setSaved(false);
                        setAllowedIntervals(toggleAllowed(allowedIntervals, iv, e.target.checked));
                      }}
                    />
                    {iv}
                  </label>
                ))}
              </div>
              <label className="mt-3 block text-sm">
                Default interval
                <select
                  className={field}
                  style={fieldStyle}
                  value={defaultInterval}
                  disabled={!enabled}
                  onChange={(e) => {
                    setSaved(false);
                    setDefaultInterval(e.target.value);
                  }}
                >
                  {(allowedIntervals.length ? allowedIntervals : [...STATUS_INTERVALS]).map((iv) => (
                    <option key={iv} value={iv}>
                      {iv}
                    </option>
                  ))}
                </select>
              </label>
            </div>
            <div>
              <div className="text-sm" style={{ color: "var(--fg-muted)" }}>
                Allowed windows
              </div>
              <div className="mt-2 flex flex-wrap gap-3">
                {STATUS_WINDOWS.map((w) => (
                  <label key={w} className="flex items-center gap-1.5 text-sm">
                    <input
                      type="checkbox"
                      checked={allowedWindows.includes(w)}
                      disabled={!enabled}
                      onChange={(e) => {
                        setSaved(false);
                        setAllowedWindows(toggleAllowed(allowedWindows, w, e.target.checked));
                      }}
                    />
                    {w}
                  </label>
                ))}
              </div>
              <label className="mt-3 block text-sm">
                Default window
                <select
                  className={field}
                  style={fieldStyle}
                  value={defaultWindow}
                  disabled={!enabled}
                  onChange={(e) => {
                    setSaved(false);
                    setDefaultWindow(e.target.value);
                  }}
                >
                  {(allowedWindows.length ? allowedWindows : [...STATUS_WINDOWS]).map((w) => (
                    <option key={w} value={w}>
                      {w}
                    </option>
                  ))}
                </select>
              </label>
            </div>
          </div>
        </div>

        <div
          className="rounded-2xl border p-6"
          style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
        >
          <h2 className="text-lg font-semibold" style={{ fontFamily: "var(--font-display)" }}>
            Visible checks
          </h2>
          <p className="mt-1 text-sm" style={{ color: "var(--fg-muted)" }}>
            Only checks assigned to this agent can appear. Leave empty to show all assigned checks.
          </p>
          {assigned.length === 0 ? (
            <p className="mt-4 text-sm" style={{ color: "var(--fg-muted)" }}>
              No checks assigned yet.
            </p>
          ) : (
            <ul className="mt-4 space-y-2">
              {assigned.map((c) => (
                <li key={c.id}>
                  <label className="flex items-center gap-2 text-sm">
                    <input
                      type="checkbox"
                      checked={selectedSet.has(c.id)}
                      onChange={() => toggle(c.id)}
                      disabled={!enabled}
                    />
                    <span className="font-medium">{c.name}</span>
                    <span style={{ color: "var(--fg-muted)" }}>{c.type}</span>
                  </label>
                </li>
              ))}
            </ul>
          )}
        </div>

        <div className="flex flex-wrap items-center gap-3">
          <button
            type="submit"
            disabled={saving}
            className="rounded-md px-4 py-2 text-sm font-medium disabled:opacity-60"
            style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
          >
            {saving ? "Saving…" : "Save"}
          </button>
          {saved ? (
            <span className="text-sm" style={{ color: "var(--ok)" }}>
              Saved. Remote agents pick this up on the next config push.
            </span>
          ) : null}
        </div>
      </form>
    </div>
  );
}
