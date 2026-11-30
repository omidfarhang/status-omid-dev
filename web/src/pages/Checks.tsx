import { FormEvent, useEffect, useMemo, useState, type ReactNode } from "react";
import { Link, useNavigate, useOutletContext, useParams, useSearchParams } from "react-router-dom";
import {
  Bar,
  CartesianGrid,
  ComposedChart,
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import {
  api,
  type Agent,
  type Check,
  type CheckDetail,
  type CheckInput,
} from "@/lib/api";

function stateColor(state: string): string {
  switch (state) {
    case "up":
      return "var(--ok)";
    case "down":
      return "var(--danger)";
    case "warn":
    case "maintenance":
      return "var(--warn)";
    default:
      return "var(--fg-muted)";
  }
}

function PageHeader({
  title,
  subtitle,
  action,
}: {
  title: string;
  subtitle: string;
  action?: ReactNode;
}) {
  return (
    <div className="flex flex-wrap items-end justify-between gap-4">
      <div>
        <h1 className="text-3xl font-semibold" style={{ fontFamily: "var(--font-display)" }}>
          {title}
        </h1>
        <p className="mt-1" style={{ color: "var(--fg-muted)" }}>
          {subtitle}
        </p>
      </div>
      {action}
    </div>
  );
}

const CHECK_TYPES = [
  { value: "", label: "All types" },
  { value: "http", label: "HTTP" },
  { value: "tcp", label: "TCP" },
  { value: "icmp", label: "ICMP" },
  { value: "dns", label: "DNS" },
  { value: "ssl", label: "SSL" },
  { value: "agent_reachability", label: "Reachability" },
];

const CHECK_STATES = [
  { value: "", label: "All states" },
  { value: "up", label: "Up" },
  { value: "down", label: "Down" },
  { value: "warn", label: "Warn" },
  { value: "unknown", label: "Unknown" },
  { value: "maintenance", label: "Maintenance" },
];

export function ChecksListPage() {
  const { isAdmin } = useOutletContext<{ isAdmin: boolean }>();
  const [checks, setChecks] = useState<Check[] | null>(null);
  const [agents, setAgents] = useState<Agent[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [stateFilter, setStateFilter] = useState("");
  const [typeFilter, setTypeFilter] = useState("");
  const [agentFilter, setAgentFilter] = useState("");

  const hasFilters = Boolean(stateFilter || typeFilter || agentFilter);

  useEffect(() => {
    api
      .listAgents()
      .then(setAgents)
      .catch(() => setAgents([]));
  }, []);

  useEffect(() => {
    let cancelled = false;
    setChecks(null);
    api
      .listChecks({
        state: stateFilter || undefined,
        type: typeFilter || undefined,
        agent_id: agentFilter ? Number(agentFilter) : undefined,
      })
      .then((list) => {
        if (!cancelled) setChecks(list);
      })
      .catch((e: Error) => {
        if (!cancelled) setError(e.message);
      });
    return () => {
      cancelled = true;
    };
  }, [stateFilter, typeFilter, agentFilter]);

  const field = "rounded-md border px-3 py-1.5 text-sm";
  const fieldStyle = { borderColor: "var(--border)", background: "var(--bg)" };

  return (
    <div className="space-y-6">
      <PageHeader
        title="Checks"
        subtitle="Define monitors and assign them to agents."
        action={
          isAdmin ? (
          <Link
            to="/admin/checks/new"
            className="rounded-md px-3 py-2 text-sm font-medium"
            style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
          >
            Create check
          </Link>
          ) : undefined
        }
      />
      {error ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}

      <div className="flex flex-wrap items-end gap-3">
        <label className="text-sm">
          <span className="mb-1 block text-xs" style={{ color: "var(--fg-muted)" }}>
            State
          </span>
          <select
            className={field}
            style={fieldStyle}
            value={stateFilter}
            onChange={(e) => setStateFilter(e.target.value)}
          >
            {CHECK_STATES.map((o) => (
              <option key={o.value || "all"} value={o.value}>
                {o.label}
              </option>
            ))}
          </select>
        </label>
        <label className="text-sm">
          <span className="mb-1 block text-xs" style={{ color: "var(--fg-muted)" }}>
            Type
          </span>
          <select
            className={field}
            style={fieldStyle}
            value={typeFilter}
            onChange={(e) => setTypeFilter(e.target.value)}
          >
            {CHECK_TYPES.map((o) => (
              <option key={o.value || "all"} value={o.value}>
                {o.label}
              </option>
            ))}
          </select>
        </label>
        <label className="text-sm">
          <span className="mb-1 block text-xs" style={{ color: "var(--fg-muted)" }}>
            Agent
          </span>
          <select
            className={field}
            style={fieldStyle}
            value={agentFilter}
            onChange={(e) => setAgentFilter(e.target.value)}
          >
            <option value="">All agents</option>
            {agents.map((a) => (
              <option key={a.id} value={a.id}>
                {a.name}
              </option>
            ))}
          </select>
        </label>
        {hasFilters ? (
          <button
            type="button"
            className="text-sm underline-offset-2 hover:underline"
            style={{ color: "var(--fg-muted)" }}
            onClick={() => {
              setStateFilter("");
              setTypeFilter("");
              setAgentFilter("");
            }}
          >
            Clear filters
          </button>
        ) : null}
      </div>

      {!checks ? (
        <p style={{ color: "var(--fg-muted)" }}>Loading…</p>
      ) : checks.length === 0 ? (
        <div
          className="rounded-2xl border border-dashed p-8 text-center"
          style={{ borderColor: "var(--border)", color: "var(--fg-muted)" }}
        >
          <p>{hasFilters ? "No checks match these filters." : "No checks yet."}</p>
          {!hasFilters ? (
            <Link
              to="/admin/checks/new"
              className="mt-4 inline-block rounded-md px-3 py-2 text-sm font-medium"
              style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
            >
              Create your first check
            </Link>
          ) : null}
        </div>
      ) : (
        <div className="overflow-x-auto rounded-2xl border" style={{ borderColor: "var(--border)" }}>
          <table className="w-full min-w-[640px] text-left text-sm">
            <thead style={{ background: "var(--bg-elevated)", color: "var(--fg-muted)" }}>
              <tr>
                <th className="px-4 py-3 font-medium">Name</th>
                <th className="px-4 py-3 font-medium">Type</th>
                <th className="px-4 py-3 font-medium">State</th>
                <th className="px-4 py-3 font-medium">Interval</th>
                <th className="px-4 py-3 font-medium">Agents</th>
              </tr>
            </thead>
            <tbody>
              {checks.map((c) => (
                <tr key={c.id} className="border-t" style={{ borderColor: "var(--border)" }}>
                  <td className="px-4 py-3">
                    <Link to={`/admin/checks/${c.id}`} className="font-medium hover:underline">
                      {c.name}
                    </Link>
                  </td>
                  <td className="px-4 py-3 uppercase">{c.type}</td>
                  <td className="px-4 py-3">
                    <span style={{ color: stateColor(c.state) }}>{c.state}</span>
                  </td>
                  <td className="px-4 py-3">{c.interval_sec}s</td>
                  <td className="px-4 py-3">{c.agent_ids?.length ?? 0}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}

type CheckType = "http" | "tcp" | "icmp" | "dns" | "ssl" | "agent_reachability";

type FormState = {
  name: string;
  type: CheckType;
  interval_sec: number;
  timeout_ms: number;
  retries: number;
  fail_threshold: number;
  agent_ids: number[];
  // http
  url: string;
  method: string;
  expected_status: number;
  body_contains: string;
  json_path: string;
  json_expected: string;
  follow_redirects: boolean;
  // tcp / icmp / ssl
  host: string;
  port: number;
  // icmp
  count: number;
  // dns
  dns_name: string;
  record_type: string;
  expected: string;
  // ssl
  warn_days: number;
  crit_days: number;
  // agent_reachability
  target_agent_id: number;
  reach_method: "icmp" | "tcp" | "http";
  http_path: string;
};

const emptyForm = (localAgentId?: number): FormState => ({
  name: "",
  type: "http",
  interval_sec: 60,
  timeout_ms: 5000,
  retries: 0,
  fail_threshold: 3,
  agent_ids: localAgentId ? [localAgentId] : [],
  url: "https://",
  method: "GET",
  expected_status: 200,
  body_contains: "",
  json_path: "",
  json_expected: "",
  follow_redirects: true,
  host: "",
  port: 443,
  count: 3,
  dns_name: "",
  record_type: "A",
  expected: "",
  warn_days: 30,
  crit_days: 7,
  target_agent_id: 0,
  reach_method: "icmp",
  http_path: "/",
});

function toInput(form: FormState): CheckInput {
  let config: Record<string, unknown>;
  switch (form.type) {
    case "http":
      config = {
        url: form.url,
        method: form.method,
        expected_status: form.expected_status,
        body_contains: form.body_contains || undefined,
        json_path: form.json_path || undefined,
        json_expected: form.json_path && form.json_expected ? form.json_expected : undefined,
        follow_redirects: form.follow_redirects,
      };
      break;
    case "tcp":
      config = { host: form.host, port: form.port };
      break;
    case "icmp":
      config = { host: form.host, count: form.count };
      break;
    case "dns":
      config = {
        name: form.dns_name,
        record_type: form.record_type,
        expected: form.expected || undefined,
      };
      break;
    case "ssl":
      config = {
        host: form.host,
        port: form.port,
        warn_days: form.warn_days,
        crit_days: form.crit_days,
      };
      break;
    case "agent_reachability":
      config = {
        target_agent_id: form.target_agent_id,
        method: form.reach_method,
        port: form.reach_method === "tcp" || form.reach_method === "http" ? form.port : undefined,
        http_path: form.reach_method === "http" ? form.http_path : undefined,
        expected_status: form.reach_method === "http" ? form.expected_status : undefined,
        count: form.reach_method === "icmp" ? form.count : undefined,
      };
      break;
  }

  return {
    name: form.name,
    type: form.type,
    config,
    interval_sec: form.interval_sec,
    timeout_ms: form.timeout_ms,
    retries: form.retries,
    fail_threshold: form.fail_threshold,
    agent_ids: form.agent_ids,
  };
}

function parseCheckType(raw: string): CheckType {
  switch (raw) {
    case "tcp":
    case "icmp":
    case "dns":
    case "ssl":
    case "agent_reachability":
      return raw;
    default:
      return "http";
  }
}

function CheckForm({
  initial,
  agents,
  submitLabel,
  onSubmit,
}: {
  initial: FormState;
  agents: Agent[];
  submitLabel: string;
  onSubmit: (input: CheckInput) => Promise<void>;
}) {
  const [form, setForm] = useState(initial);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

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

  function toggleAgent(id: number) {
    setForm((f) => ({
      ...f,
      agent_ids: f.agent_ids.includes(id)
        ? f.agent_ids.filter((x) => x !== id)
        : [...f.agent_ids, id],
    }));
  }

  const field = "mt-1 w-full rounded-md border px-3 py-2";
  const fieldStyle = { borderColor: "var(--border)", background: "var(--bg)" };

  return (
    <form onSubmit={(e) => void handleSubmit(e)} className="space-y-6 max-w-2xl">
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
        Type
        <select
          className={field}
          style={fieldStyle}
          value={form.type}
          onChange={(e) => setForm({ ...form, type: e.target.value as CheckType })}
        >
          <option value="http">HTTP / HTTPS</option>
          <option value="tcp">TCP</option>
          <option value="icmp">ICMP ping</option>
          <option value="dns">DNS</option>
          <option value="ssl">SSL expiry</option>
          <option value="agent_reachability">Agent reachability</option>
        </select>
      </label>

      {form.type === "http" ? (
        <div className="grid gap-4 sm:grid-cols-2">
          <label className="block text-sm sm:col-span-2">
            URL
            <input
              className={field}
              style={fieldStyle}
              value={form.url}
              onChange={(e) => setForm({ ...form, url: e.target.value })}
              required
            />
          </label>
          <label className="block text-sm">
            Method
            <input
              className={field}
              style={fieldStyle}
              value={form.method}
              onChange={(e) => setForm({ ...form, method: e.target.value })}
            />
          </label>
          <label className="block text-sm">
            Expected status
            <input
              type="number"
              className={field}
              style={fieldStyle}
              value={form.expected_status}
              onChange={(e) => setForm({ ...form, expected_status: Number(e.target.value) })}
            />
          </label>
          <label className="block text-sm sm:col-span-2">
            Body contains (optional)
            <input
              className={field}
              style={fieldStyle}
              value={form.body_contains}
              onChange={(e) => setForm({ ...form, body_contains: e.target.value })}
            />
          </label>
          <label className="block text-sm">
            JSON path (optional)
            <input
              className={field}
              style={fieldStyle}
              placeholder='$.status or data.ok'
              value={form.json_path}
              onChange={(e) => setForm({ ...form, json_path: e.target.value })}
            />
          </label>
          <label className="block text-sm">
            JSON expected (optional)
            <input
              className={field}
              style={fieldStyle}
              placeholder="value at path"
              value={form.json_expected}
              onChange={(e) => setForm({ ...form, json_expected: e.target.value })}
              disabled={!form.json_path}
            />
          </label>
          <label className="flex items-center gap-2 text-sm sm:col-span-2">
            <input
              type="checkbox"
              checked={form.follow_redirects}
              onChange={(e) => setForm({ ...form, follow_redirects: e.target.checked })}
            />
            Follow redirects
          </label>
        </div>
      ) : null}

      {form.type === "tcp" ? (
        <div className="grid gap-4 sm:grid-cols-2">
          <label className="block text-sm">
            Host
            <input
              className={field}
              style={fieldStyle}
              value={form.host}
              onChange={(e) => setForm({ ...form, host: e.target.value })}
              required
            />
          </label>
          <label className="block text-sm">
            Port
            <input
              type="number"
              className={field}
              style={fieldStyle}
              value={form.port}
              onChange={(e) => setForm({ ...form, port: Number(e.target.value) })}
              required
            />
          </label>
        </div>
      ) : null}

      {form.type === "icmp" ? (
        <div className="grid gap-4 sm:grid-cols-2">
          <label className="block text-sm">
            Host
            <input
              className={field}
              style={fieldStyle}
              value={form.host}
              onChange={(e) => setForm({ ...form, host: e.target.value })}
              required
            />
          </label>
          <label className="block text-sm">
            Packet count
            <input
              type="number"
              className={field}
              style={fieldStyle}
              min={1}
              max={20}
              value={form.count}
              onChange={(e) => setForm({ ...form, count: Number(e.target.value) })}
            />
          </label>
          <p className="text-xs sm:col-span-2" style={{ color: "var(--fg-muted)" }}>
            ICMP may need CAP_NET_RAW / setcap on Linux. HTTP, TCP, and DNS stay usable without it.
          </p>
        </div>
      ) : null}

      {form.type === "dns" ? (
        <div className="grid gap-4 sm:grid-cols-2">
          <label className="block text-sm sm:col-span-2">
            Name
            <input
              className={field}
              style={fieldStyle}
              value={form.dns_name}
              onChange={(e) => setForm({ ...form, dns_name: e.target.value })}
              required
            />
          </label>
          <label className="block text-sm">
            Record type
            <select
              className={field}
              style={fieldStyle}
              value={form.record_type}
              onChange={(e) => setForm({ ...form, record_type: e.target.value })}
            >
              <option value="A">A</option>
              <option value="AAAA">AAAA</option>
              <option value="CNAME">CNAME</option>
              <option value="TXT">TXT</option>
              <option value="MX">MX</option>
            </select>
          </label>
          <label className="block text-sm">
            Expected value (optional)
            <input
              className={field}
              style={fieldStyle}
              value={form.expected}
              onChange={(e) => setForm({ ...form, expected: e.target.value })}
              placeholder="Exact match against one returned record"
            />
          </label>
        </div>
      ) : null}

      {form.type === "ssl" ? (
        <div className="grid gap-4 sm:grid-cols-2">
          <label className="block text-sm">
            Host
            <input
              className={field}
              style={fieldStyle}
              value={form.host}
              onChange={(e) => setForm({ ...form, host: e.target.value })}
              required
            />
          </label>
          <label className="block text-sm">
            Port
            <input
              type="number"
              className={field}
              style={fieldStyle}
              value={form.port}
              onChange={(e) => setForm({ ...form, port: Number(e.target.value) })}
            />
          </label>
          <label className="block text-sm">
            Warn days
            <input
              type="number"
              className={field}
              style={fieldStyle}
              min={1}
              value={form.warn_days}
              onChange={(e) => setForm({ ...form, warn_days: Number(e.target.value) })}
            />
          </label>
          <label className="block text-sm">
            Critical days
            <input
              type="number"
              className={field}
              style={fieldStyle}
              min={0}
              value={form.crit_days}
              onChange={(e) => setForm({ ...form, crit_days: Number(e.target.value) })}
            />
          </label>
        </div>
      ) : null}

      {form.type === "agent_reachability" ? (
        <div className="grid gap-4 sm:grid-cols-2">
          <label className="block text-sm sm:col-span-2">
            Target agent
            <select
              className={field}
              style={fieldStyle}
              value={form.target_agent_id || ""}
              onChange={(e) => setForm({ ...form, target_agent_id: Number(e.target.value) })}
              required
            >
              <option value="" disabled>
                Select target…
              </option>
              {agents.map((a) => (
                <option key={a.id} value={a.id}>
                  {a.name}
                  {a.probe_address ? ` · ${a.probe_address}` : " · no probe address"}
                </option>
              ))}
            </select>
          </label>
          <label className="block text-sm">
            Probe method
            <select
              className={field}
              style={fieldStyle}
              value={form.reach_method}
              onChange={(e) =>
                setForm({ ...form, reach_method: e.target.value as "icmp" | "tcp" | "http" })
              }
            >
              <option value="icmp">ICMP</option>
              <option value="tcp">TCP</option>
              <option value="http">HTTP</option>
            </select>
          </label>
          {form.reach_method === "icmp" ? (
            <label className="block text-sm">
              Packet count
              <input
                type="number"
                className={field}
                style={fieldStyle}
                min={1}
                max={20}
                value={form.count}
                onChange={(e) => setForm({ ...form, count: Number(e.target.value) })}
              />
            </label>
          ) : null}
          {form.reach_method === "tcp" || form.reach_method === "http" ? (
            <label className="block text-sm">
              Port override (optional)
              <input
                type="number"
                className={field}
                style={fieldStyle}
                value={form.port}
                onChange={(e) => setForm({ ...form, port: Number(e.target.value) })}
              />
            </label>
          ) : null}
          {form.reach_method === "http" ? (
            <>
              <label className="block text-sm">
                HTTP path
                <input
                  className={field}
                  style={fieldStyle}
                  value={form.http_path}
                  onChange={(e) => setForm({ ...form, http_path: e.target.value })}
                />
              </label>
              <label className="block text-sm">
                Expected status
                <input
                  type="number"
                  className={field}
                  style={fieldStyle}
                  value={form.expected_status}
                  onChange={(e) => setForm({ ...form, expected_status: Number(e.target.value) })}
                />
              </label>
            </>
          ) : null}
          <p className="text-xs sm:col-span-2" style={{ color: "var(--fg-muted)" }}>
            Source agents (below) probe the target&apos;s registered probe address. Assign one or more
            sources; the target only needs a probe address set on its agent settings.
          </p>
        </div>
      ) : null}

      <div className="grid gap-4 sm:grid-cols-2">
        <label className="block text-sm">
          Interval (sec)
          <input
            type="number"
            className={field}
            style={fieldStyle}
            min={5}
            value={form.interval_sec}
            onChange={(e) => setForm({ ...form, interval_sec: Number(e.target.value) })}
          />
        </label>
        <label className="block text-sm">
          Timeout (ms)
          <input
            type="number"
            className={field}
            style={fieldStyle}
            min={100}
            value={form.timeout_ms}
            onChange={(e) => setForm({ ...form, timeout_ms: Number(e.target.value) })}
          />
        </label>
        <label className="block text-sm">
          Retries
          <input
            type="number"
            className={field}
            style={fieldStyle}
            min={0}
            max={10}
            value={form.retries}
            onChange={(e) => setForm({ ...form, retries: Number(e.target.value) })}
          />
        </label>
        <label className="block text-sm">
          Fail threshold
          <input
            type="number"
            className={field}
            style={fieldStyle}
            min={1}
            value={form.fail_threshold}
            onChange={(e) => setForm({ ...form, fail_threshold: Number(e.target.value) })}
          />
        </label>
      </div>

      <fieldset>
        <legend className="text-sm font-medium">Assign agents</legend>
        <div className="mt-2 space-y-2">
          {agents.map((a) => (
            <label key={a.id} className="flex items-center gap-2 text-sm">
              <input
                type="checkbox"
                checked={form.agent_ids.includes(a.id)}
                onChange={() => toggleAgent(a.id)}
              />
              <span>
                {a.name}
                {a.slug === "local" ? " (built-in)" : ""}
                {!a.online ? " · offline" : ""}
              </span>
            </label>
          ))}
        </div>
      </fieldset>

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

export function CheckCreatePage() {
  const navigate = useNavigate();
  const [agents, setAgents] = useState<Agent[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    api
      .listAgents()
      .then(setAgents)
      .catch((e: Error) => setError(e.message));
  }, []);

  const localId = useMemo(
    () => agents?.find((a) => a.slug === "local")?.id,
    [agents],
  );

  return (
    <div className="space-y-6">
      <PageHeader
        title="New check"
        subtitle="HTTP, TCP, ICMP, DNS, SSL, or agent-reachability — assigned to one or more agents."
      />
      {error ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}
      {!agents ? (
        <p style={{ color: "var(--fg-muted)" }}>Loading…</p>
      ) : (
        <CheckForm
          key={localId ?? "none"}
          initial={emptyForm(localId)}
          agents={agents}
          submitLabel="Create check"
          onSubmit={async (input) => {
            const c = await api.createCheck(input);
            navigate(`/admin/checks/${c.id}`);
          }}
        />
      )}
    </div>
  );
}

export function CheckEditPage() {
  const { id } = useParams();
  const navigate = useNavigate();
  const checkId = Number(id);
  const [agents, setAgents] = useState<Agent[] | null>(null);
  const [initial, setInitial] = useState<FormState | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    Promise.all([api.getCheck(checkId), api.listAgents()])
      .then(([detail, agentList]) => {
        setAgents(agentList);
        const c = detail.check;
        let cfg: Record<string, unknown> = {};
        try {
          cfg = JSON.parse(c.config_json || "{}") as Record<string, unknown>;
        } catch {
          cfg = {};
        }
        const reachMethod = String(cfg.method ?? "icmp");
        setInitial({
          ...emptyForm(),
          name: c.name,
          type: parseCheckType(c.type),
          interval_sec: c.interval_sec,
          timeout_ms: c.timeout_ms,
          retries: c.retries,
          fail_threshold: c.fail_threshold,
          agent_ids: c.agent_ids ?? [],
          url: String(cfg.url ?? "https://"),
          method: String(cfg.method ?? "GET"),
          expected_status: Number(cfg.expected_status ?? 200),
          body_contains: String(cfg.body_contains ?? ""),
          json_path: String(cfg.json_path ?? ""),
          json_expected: String(cfg.json_expected ?? ""),
          follow_redirects: cfg.follow_redirects !== false,
          host: String(cfg.host ?? ""),
          port: Number(cfg.port ?? 443),
          count: Number(cfg.count ?? 3),
          dns_name: String(cfg.name ?? ""),
          record_type: String(cfg.record_type ?? "A"),
          expected: String(cfg.expected ?? ""),
          warn_days: Number(cfg.warn_days ?? 30),
          crit_days: Number(cfg.crit_days ?? 7),
          target_agent_id: Number(cfg.target_agent_id ?? 0),
          reach_method:
            reachMethod === "tcp" || reachMethod === "http" ? reachMethod : "icmp",
          http_path: String(cfg.http_path ?? "/"),
        });
      })
      .catch((e: Error) => setError(e.message));
  }, [checkId]);

  return (
    <div className="space-y-6">
      <PageHeader title="Edit check" subtitle="Update probe settings and assignments." />
      {error ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}
      {!agents || !initial ? (
        <p style={{ color: "var(--fg-muted)" }}>Loading…</p>
      ) : (
        <CheckForm
          initial={initial}
          agents={agents}
          submitLabel="Save changes"
          onSubmit={async (input) => {
            await api.updateCheck(checkId, input);
            navigate(`/admin/checks/${checkId}`);
          }}
        />
      )}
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

export function CheckDetailPage() {
  const { id } = useParams();
  const [searchParams] = useSearchParams();
  const highlightIncident = Number(searchParams.get("incident") || 0) || null;
  const navigate = useNavigate();
  const checkId = Number(id);
  const [histWindow, setHistWindow] = useState("7d");
  const [detail, setDetail] = useState<CheckDetail | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [muteUntilLocal, setMuteUntilLocal] = useState(() => {
    const d = new Date(Date.now() + 2 * 3600 * 1000);
    const pad = (n: number) => String(n).padStart(2, "0");
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
  });
  const [muteBusy, setMuteBusy] = useState(false);

  useEffect(() => {
    let cancelled = false;
    const load = () =>
      api
        .getCheck(checkId, histWindow)
        .then((d) => {
          if (!cancelled) setDetail(d);
        })
        .catch((e: Error) => {
          if (!cancelled) setError(e.message);
        });
    void load();
    const t = globalThis.setInterval(() => void load(), 5000);
    return () => {
      cancelled = true;
      globalThis.clearInterval(t);
    };
  }, [checkId, histWindow]);

  async function onDelete() {
    if (!confirm("Delete this check?")) return;
    await api.deleteCheck(checkId);
    navigate("/admin/checks");
  }

  async function onMute() {
    setMuteBusy(true);
    try {
      const until = new Date(muteUntilLocal);
      if (Number.isNaN(until.getTime()) || until.getTime() <= Date.now()) {
        throw new Error("Mute end must be a future date and time");
      }
      await api.muteCheck(checkId, until.toISOString());
      setDetail(await api.getCheck(checkId, histWindow));
    } catch (e) {
      setError(e instanceof Error ? e.message : "mute failed");
    } finally {
      setMuteBusy(false);
    }
  }

  async function onUnmute() {
    setMuteBusy(true);
    try {
      await api.unmuteCheck(checkId);
      setDetail(await api.getCheck(checkId, histWindow));
    } catch (e) {
      setError(e instanceof Error ? e.message : "unmute failed");
    } finally {
      setMuteBusy(false);
    }
  }

  if (error) {
    return <p style={{ color: "var(--danger)" }}>{error}</p>;
  }
  if (!detail) {
    return <p style={{ color: "var(--fg-muted)" }}>Loading…</p>;
  }

  const { check, runtimes, results, incidents, stats } = detail;
  let cfgPreview = check.config_json;
  try {
    cfgPreview = JSON.stringify(JSON.parse(check.config_json), null, 2);
  } catch {
    /* keep raw */
  }

  const latencyData = (stats?.latency ?? []).map((p) => ({
    t:
      histWindow === "24h"
        ? new Date(p.checked_at).toLocaleTimeString()
        : new Date(p.checked_at).toLocaleString(),
    ms: p.latency_ms,
    ok: p.ok,
  }));

  const muted =
    check.mute_until != null && new Date(check.mute_until).getTime() > Date.now();

  const activeUptime = (stats?.uptime ?? []).find((u) => u.window === histWindow);

  return (
    <div className="space-y-8">
      <PageHeader
        title={check.name}
        subtitle={`${check.type.toUpperCase()} · every ${check.interval_sec}s`}
        action={
          <div className="flex gap-2">
            <Link
              to={`/admin/checks/${check.id}/edit`}
              className="rounded-md border px-3 py-2 text-sm"
              style={{ borderColor: "var(--border)" }}
            >
              Edit
            </Link>
            <button
              type="button"
              className="rounded-md px-3 py-2 text-sm"
              style={{ color: "var(--danger)" }}
              onClick={() => void onDelete()}
            >
              Delete
            </button>
          </div>
        }
      />

      <div className="flex flex-wrap items-center gap-4">
        <div
          className="rounded-2xl border px-4 py-3"
          style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
        >
          <div className="text-xs uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
            State
          </div>
          <div className="mt-1 text-2xl font-semibold" style={{ color: stateColor(check.state) }}>
            {check.state}
          </div>
        </div>
        <div
          className="rounded-2xl border px-4 py-3"
          style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
        >
          <div className="text-xs uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
            Fail threshold
          </div>
          <div className="mt-1 text-2xl font-semibold">{check.fail_threshold}</div>
        </div>
        {(stats?.uptime ?? []).map((u) => (
          <div
            key={u.window}
            className="rounded-2xl border px-4 py-3"
            style={{
              borderColor: histWindow === u.window ? "var(--accent)" : "var(--border)",
              background: "var(--bg-elevated)",
            }}
          >
            <div className="text-xs uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
              Uptime {u.window}
            </div>
            <div className="mt-1 text-2xl font-semibold">
              {u.total === 0 ? "—" : `${u.uptime_pct.toFixed(1)}%`}
            </div>
          </div>
        ))}
      </div>

      <section>
        <div className="flex flex-wrap items-end justify-between gap-3">
          <div>
            <h2 className="text-lg font-semibold" style={{ fontFamily: "var(--font-display)" }}>
              Uptime history
            </h2>
            <p className="mt-1 text-sm" style={{ color: "var(--fg-muted)" }}>
              {activeUptime && activeUptime.total > 0
                ? `${activeUptime.uptime_pct.toFixed(1)}% over ${histWindow}`
                : `No samples in ${histWindow}`}
            </p>
          </div>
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
          className="mt-3 h-56 rounded-2xl border p-3"
          style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
        >
          {(stats?.history?.length ?? 0) === 0 ? (
            <p
              className="flex h-full items-center justify-center text-sm"
              style={{ color: "var(--fg-muted)" }}
            >
              No history yet.
            </p>
          ) : (
            <ResponsiveContainer width="100%" height="100%">
              <ComposedChart data={stats?.history ?? []}>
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

      <section
        className="rounded-2xl border p-4"
        style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
      >
        <h2 className="text-lg font-semibold" style={{ fontFamily: "var(--font-display)" }}>
          Mute / maintenance
        </h2>
        <p className="mt-1 text-sm" style={{ color: "var(--fg-muted)" }}>
          Ad-hoc mute for this check. For recurring or multi-check windows, use{" "}
          <Link to="/admin/maintenance" className="underline-offset-2 hover:underline">
            Maintenance
          </Link>
          .
        </p>
        {muted ? (
          <div className="mt-3 flex flex-wrap items-center gap-3 text-sm">
            <span>
              Muted until {new Date(check.mute_until!).toLocaleString()}
            </span>
            <button
              type="button"
              disabled={muteBusy}
              className="rounded-md border px-3 py-1.5"
              style={{ borderColor: "var(--border)" }}
              onClick={() => void onUnmute()}
            >
              Clear mute
            </button>
          </div>
        ) : (
          <div className="mt-3 flex flex-wrap items-end gap-3 text-sm">
            <label>
              Mute until
              <input
                type="datetime-local"
                className="mt-1 block rounded-md border px-2 py-1.5"
                style={{ borderColor: "var(--border)", background: "var(--bg)" }}
                value={muteUntilLocal}
                onChange={(e) => setMuteUntilLocal(e.target.value)}
              />
            </label>
            <div className="flex flex-wrap gap-2">
              {[
                { label: "+2h", hours: 2 },
                { label: "+8h", hours: 8 },
                { label: "+24h", hours: 24 },
              ].map((p) => (
                <button
                  key={p.label}
                  type="button"
                  className="rounded-md border px-2 py-1.5 text-xs"
                  style={{ borderColor: "var(--border)" }}
                  onClick={() => {
                    const d = new Date(Date.now() + p.hours * 3600 * 1000);
                    const pad = (n: number) => String(n).padStart(2, "0");
                    setMuteUntilLocal(
                      `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`,
                    );
                  }}
                >
                  {p.label}
                </button>
              ))}
            </div>
            <button
              type="button"
              disabled={muteBusy}
              className="rounded-md px-3 py-1.5 font-medium"
              style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
              onClick={() => void onMute()}
            >
              Mute
            </button>
          </div>
        )}
      </section>

      <section>
        <h2 className="text-lg font-semibold" style={{ fontFamily: "var(--font-display)" }}>
          Latency ({histWindow})
        </h2>
        <div
          className="mt-3 h-48 rounded-2xl border p-3"
          style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
        >
          {latencyData.length === 0 ? (
            <p className="flex h-full items-center justify-center text-sm" style={{ color: "var(--fg-muted)" }}>
              No latency samples yet.
            </p>
          ) : (
            <ResponsiveContainer width="100%" height="100%">
              <LineChart data={latencyData}>
                <CartesianGrid strokeDasharray="3 3" stroke="var(--border)" />
                <XAxis dataKey="t" hide />
                <YAxis tick={{ fontSize: 11 }} stroke="var(--fg-muted)" unit="ms" width={48} />
                <Tooltip />
                <Line type="monotone" dataKey="ms" name="Latency" stroke="var(--accent)" dot={false} strokeWidth={2} />
              </LineChart>
            </ResponsiveContainer>
          )}
        </div>
      </section>

      <section>
        <h2 className="text-lg font-semibold" style={{ fontFamily: "var(--font-display)" }}>
          Per-agent outcomes
        </h2>
        {runtimes.length === 0 ? (
          <p className="mt-2 text-sm" style={{ color: "var(--fg-muted)" }}>
            Waiting for the first result…
          </p>
        ) : (
          <div className="mt-3 overflow-x-auto rounded-2xl border" style={{ borderColor: "var(--border)" }}>
            <table className="w-full text-left text-sm">
              <thead style={{ color: "var(--fg-muted)" }}>
                <tr>
                  <th className="px-4 py-2">Agent</th>
                  <th className="px-4 py-2">Last</th>
                  <th className="px-4 py-2">Latency</th>
                  <th className="px-4 py-2">Failures</th>
                  <th className="px-4 py-2">Message</th>
                </tr>
              </thead>
              <tbody>
                {runtimes.map((rt) => (
                  <tr key={rt.agent_id} className="border-t" style={{ borderColor: "var(--border)" }}>
                    <td className="px-4 py-2">{rt.agent_name ?? rt.agent_id}</td>
                    <td className="px-4 py-2" style={{ color: rt.last_ok ? "var(--ok)" : "var(--danger)" }}>
                      {rt.last_ok == null ? "—" : rt.last_ok ? "ok" : "fail"}
                    </td>
                    <td className="px-4 py-2">
                      {rt.last_latency_ms != null ? `${rt.last_latency_ms} ms` : "—"}
                    </td>
                    <td className="px-4 py-2">{rt.consecutive_failures}</td>
                    <td className="px-4 py-2 max-w-md truncate">{rt.last_message ?? "—"}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>

      <section>
        <h2 className="text-lg font-semibold" style={{ fontFamily: "var(--font-display)" }}>
          Recent results
        </h2>
        {results.length === 0 ? (
          <p className="mt-2 text-sm" style={{ color: "var(--fg-muted)" }}>
            No results yet.
          </p>
        ) : (
          <div className="mt-3 overflow-x-auto rounded-2xl border" style={{ borderColor: "var(--border)" }}>
            <table className="w-full text-left text-sm">
              <thead style={{ color: "var(--fg-muted)" }}>
                <tr>
                  <th className="px-4 py-2">Time</th>
                  <th className="px-4 py-2">Agent</th>
                  <th className="px-4 py-2">OK</th>
                  <th className="px-4 py-2">Latency</th>
                  <th className="px-4 py-2">Message</th>
                </tr>
              </thead>
              <tbody>
                {results.slice(0, 30).map((r) => (
                  <tr key={r.id} className="border-t" style={{ borderColor: "var(--border)" }}>
                    <td className="px-4 py-2 whitespace-nowrap">
                      {new Date(r.checked_at).toLocaleString()}
                    </td>
                    <td className="px-4 py-2">{r.agent_name ?? r.agent_id}</td>
                    <td className="px-4 py-2" style={{ color: r.ok ? "var(--ok)" : "var(--danger)" }}>
                      {r.ok ? "yes" : "no"}
                    </td>
                    <td className="px-4 py-2">{r.latency_ms != null ? `${r.latency_ms} ms` : "—"}</td>
                    <td className="px-4 py-2 max-w-md truncate">{r.message || "—"}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>

      <section>
        <h2 className="text-lg font-semibold" style={{ fontFamily: "var(--font-display)" }}>
          Incidents
        </h2>
        {incidents.length === 0 ? (
          <p className="mt-2 text-sm" style={{ color: "var(--fg-muted)" }}>
            No incidents.
          </p>
        ) : (
          <ul className="mt-3 space-y-2">
            {incidents.map((inc) => {
              const highlighted = highlightIncident === inc.id;
              return (
                <li
                  key={inc.id}
                  className="rounded-xl border px-4 py-3 text-sm"
                  style={{
                    borderColor: highlighted ? "var(--accent)" : "var(--border)",
                    background: "var(--bg-elevated)",
                    boxShadow: highlighted ? "0 0 0 1px var(--accent)" : undefined,
                  }}
                >
                  <div className="font-medium">
                    <Link to={`/admin/incidents/${inc.id}`} className="hover:underline">
                      #{inc.id}
                    </Link>{" "}
                    · {inc.status}
                    {inc.duration_sec != null ? ` · ${formatDuration(inc.duration_sec)}` : ""}
                  </div>
                  <div style={{ color: "var(--fg-muted)" }}>
                    Opened {new Date(inc.opened_at).toLocaleString()}
                    {inc.resolved_at ? ` · Resolved ${new Date(inc.resolved_at).toLocaleString()}` : ""}
                  </div>
                  {inc.summary ? <div className="mt-1">{inc.summary}</div> : null}
                </li>
              );
            })}
          </ul>
        )}
      </section>

      <section>
        <h2 className="text-lg font-semibold" style={{ fontFamily: "var(--font-display)" }}>
          Config
        </h2>
        <pre
          className="mt-2 overflow-x-auto rounded-2xl border p-4 text-xs"
          style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
        >
          {cfgPreview}
        </pre>
      </section>
    </div>
  );
}
