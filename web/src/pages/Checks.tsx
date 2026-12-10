import { FormEvent, useEffect, useMemo, useState, type CSSProperties } from "react";
import { useTranslation } from "react-i18next";
import { Link, useNavigate, useOutletContext, useParams, useSearchParams } from "react-router-dom";
import {
  Bar,
  CartesianGrid,
  ComposedChart,
  Line,
  LineChart,
  ReferenceArea,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import { AssignmentBulkModal } from "@/components/AssignmentBulkModal";
import { LiveBadge } from "@/components/LiveBadge";
import { MiniStatusStrip } from "@/components/MiniStatusStrip";
import { ADMIN_PAGE_SIZE, Pagination } from "@/components/Pagination";
import { PageHeader } from "@/components/PageHeader";
import {
  CHECK_DETAIL_WINDOWS,
  CHECK_LIST_WINDOWS,
  api,
  type Agent,
  type Check,
  type CheckDetail,
  type CheckInput,
  displayedIncidentSeverity,
  type CheckLocationStats,
  type CheckRuntime,
  type HistoryBucket,
  type LatencyPoint,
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

function runtimeState(rt?: CheckRuntime | null): string {
  if (!rt || rt.last_ok == null) return "unknown";
  if (!rt.last_ok) return "down";
  const msg = (rt.last_message ?? "").trim().toLowerCase();
  if (msg.startsWith("ssl_warn")) return "warn";
  return "up";
}

function StatePill({ state }: { state: string }) {
  return (
    <span
      className="inline-flex items-center gap-1.5 rounded-md px-1.5 py-0.5 text-xs font-medium capitalize"
      style={{
        color: stateColor(state),
        background: `color-mix(in oklab, ${stateColor(state)} 14%, transparent)`,
      }}
    >
      <span className="h-1.5 w-1.5 rounded-full" style={{ background: stateColor(state) }} aria-hidden />
      {state}
    </span>
  );
}

const CHECK_TYPE_VALUES = [
  "",
  "http",
  "http_chain",
  "tcp",
  "icmp",
  "dns",
  "ssl",
  "agent_reachability",
] as const;

const CHECK_TYPE_LABELS: Record<string, string> = {
  http: "HTTP",
  http_chain: "HTTP chain",
  tcp: "TCP",
  icmp: "ICMP",
  dns: "DNS",
  ssl: "SSL",
  agent_reachability: "Reachability",
};

type ChainExtractForm = {
  name: string;
  from: "json_path" | "header";
  path: string;
};

type ChainStepForm = {
  name: string;
  method: string;
  url: string;
  headers_json: string;
  body: string;
  expected_status: number;
  body_contains: string;
  json_path: string;
  json_expected: string;
  extract: ChainExtractForm[];
  timeout_ms: number;
};

type ChainResultMessage = {
  summary?: string;
  steps?: Array<{
    name: string;
    ok: boolean;
    latency_ms?: number;
    status?: number;
    message?: string;
  }>;
};

function emptyChainStep(): ChainStepForm {
  return {
    name: "",
    method: "GET",
    url: "https://",
    headers_json: "",
    body: "",
    expected_status: 200,
    body_contains: "",
    json_path: "",
    json_expected: "",
    extract: [],
    timeout_ms: 0,
  };
}

function parseChainMessage(raw?: string | null): ChainResultMessage | null {
  if (!raw || !raw.trim().startsWith("{")) return null;
  try {
    const parsed = JSON.parse(raw) as ChainResultMessage;
    if (!Array.isArray(parsed.steps)) return null;
    return parsed;
  } catch {
    return null;
  }
}

function formatResultMessage(raw?: string | null): string {
  const chain = parseChainMessage(raw);
  if (chain?.summary) return chain.summary;
  return raw || "—";
}

function ChainStepsBreakdown({ message }: { message?: string | null }) {
  const chain = parseChainMessage(message);
  if (!chain?.steps?.length) return null;
  return (
    <div className="mt-2 space-y-1 text-xs" style={{ color: "var(--fg-muted)" }}>
      {chain.steps.map((s, i) => (
        <div key={`${s.name}-${i}`} className="flex flex-wrap gap-x-3 gap-y-0.5">
          <span style={{ color: s.ok ? "var(--ok)" : "var(--danger)" }}>
            {s.ok ? "ok" : "fail"}
          </span>
          <span className="font-medium" style={{ color: "var(--fg)" }}>
            {s.name || `step_${i + 1}`}
          </span>
          {s.status != null ? <span>HTTP {s.status}</span> : null}
          {s.latency_ms != null ? <span>{s.latency_ms} ms</span> : null}
          {s.message ? <span className="truncate max-w-sm">{s.message}</span> : null}
        </div>
      ))}
    </div>
  );
}

const CHECK_STATE_VALUES = ["", "up", "down", "warn", "unknown", "maintenance"] as const;

export function ChecksListPage() {
  const { t } = useTranslation();
  const { isAdmin } = useOutletContext<{ isAdmin: boolean }>();
  const [checks, setChecks] = useState<Check[] | null>(null);
  const [total, setTotal] = useState(0);
  const [offset, setOffset] = useState(0);
  const [agents, setAgents] = useState<Agent[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [stateFilter, setStateFilter] = useState("");
  const [typeFilter, setTypeFilter] = useState("");
  const [agentFilter, setAgentFilter] = useState("");
  const [stripWindow, setStripWindow] = useState<string>("60m");
  const [selected, setSelected] = useState<number[]>([]);
  const [bulkMode, setBulkMode] = useState<"assign" | "detach" | null>(null);
  const [bulkBusy, setBulkBusy] = useState(false);
  const [bulkError, setBulkError] = useState<string | null>(null);

  const hasFilters = Boolean(stateFilter || typeFilter || agentFilter);

  useEffect(() => {
    api
      .listAgents()
      .then((page) => setAgents(page.items))
      .catch(() => setAgents([]));
  }, []);

  useEffect(() => {
    setOffset(0);
  }, [stateFilter, typeFilter, agentFilter, stripWindow]);

  useEffect(() => {
    let cancelled = false;
    setChecks(null);
    const load = () =>
      api
        .listChecks({
          state: stateFilter || undefined,
          type: typeFilter || undefined,
          agent_id: agentFilter ? Number(agentFilter) : undefined,
          window: stripWindow,
          limit: ADMIN_PAGE_SIZE,
          offset,
        })
        .then((page) => {
          if (!cancelled) {
            setChecks(page.items);
            setTotal(page.total);
            setError(null);
            setSelected((prev) => prev.filter((id) => page.items.some((c) => c.id === id)));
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
  }, [stateFilter, typeFilter, agentFilter, stripWindow, offset]);

  const field = "rounded-md border px-2.5 py-1 text-sm";
  const fieldStyle = { borderColor: "var(--border)", background: "var(--bg)" };

  const agentName = (id: number) => agents.find((a) => a.id === id)?.name ?? `#${id}`;

  function toggleRow(id: number) {
    setSelected((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]));
  }

  function toggleAll() {
    if (!checks) return;
    const ids = checks.map((c) => c.id);
    setSelected((prev) => (ids.every((id) => prev.includes(id)) ? [] : ids));
  }

  async function runBulk(agentIds: number[]) {
    if (!bulkMode || selected.length === 0) return;
    setBulkBusy(true);
    setBulkError(null);
    try {
      await api.bulkAssignments({
        check_ids: selected,
        agent_ids: agentIds,
        op: bulkMode,
      });
      const page = await api.listChecks({
        state: stateFilter || undefined,
        type: typeFilter || undefined,
        agent_id: agentFilter ? Number(agentFilter) : undefined,
        window: stripWindow,
        limit: ADMIN_PAGE_SIZE,
        offset,
      });
      setChecks(page.items);
      setTotal(page.total);
      setSelected([]);
      setBulkMode(null);
    } catch (e) {
      setBulkError(e instanceof Error ? e.message : "bulk assignment failed");
    } finally {
      setBulkBusy(false);
    }
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <PageHeader
          title={t("checks.title")}
          subtitle={t("checks.subtitle")}
          action={
            isAdmin ? (
              <Link
                to="/admin/checks/new"
                className="rounded-md px-3 py-2 text-sm font-medium"
                style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
              >
                {t("checks.create")}
              </Link>
            ) : undefined
          }
        />
        <LiveBadge />
      </div>
      {error ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}

      <div className="flex flex-wrap items-end justify-between gap-2">
        <div className="flex flex-wrap items-end gap-2">
          <label className="text-sm">
            <span className="mb-0.5 block text-[11px]" style={{ color: "var(--fg-muted)" }}>
              {t("checks.filter.state")}
            </span>
            <select
              className={field}
              style={fieldStyle}
              value={stateFilter}
              onChange={(e) => setStateFilter(e.target.value)}
            >
              {CHECK_STATE_VALUES.map((value) => (
                <option key={value || "all"} value={value}>
                  {value ? t(`checks.states.${value}`) : t("checks.states.all")}
                </option>
              ))}
            </select>
          </label>
          <label className="text-sm">
            <span className="mb-0.5 block text-[11px]" style={{ color: "var(--fg-muted)" }}>
              {t("checks.filter.type")}
            </span>
            <select
              className={field}
              style={fieldStyle}
              value={typeFilter}
              onChange={(e) => setTypeFilter(e.target.value)}
            >
              {CHECK_TYPE_VALUES.map((value) => (
                <option key={value || "all"} value={value}>
                  {value ? CHECK_TYPE_LABELS[value] : t("checks.types.all")}
                </option>
              ))}
            </select>
          </label>
          <label className="text-sm">
            <span className="mb-0.5 block text-[11px]" style={{ color: "var(--fg-muted)" }}>
              {t("checks.filter.agent")}
            </span>
            <select
              className={field}
              style={fieldStyle}
              value={agentFilter}
              onChange={(e) => setAgentFilter(e.target.value)}
            >
              <option value="">{t("checks.filter.allAgents")}</option>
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
              {t("checks.filter.clear")}
            </button>
          ) : null}
        </div>
        <label className="text-sm">
          <span className="mb-0.5 block text-[11px]" style={{ color: "var(--fg-muted)" }}>
            {t("checks.filter.window")}
          </span>
          <select
            className={field}
            style={fieldStyle}
            value={stripWindow}
            onChange={(e) => setStripWindow(e.target.value)}
          >
            {CHECK_LIST_WINDOWS.map((w) => (
              <option key={w} value={w}>
                {t(`checks.windows.${w}`)}
              </option>
            ))}
          </select>
        </label>
      </div>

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
            Assign agents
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
            Detach agents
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

      {!checks ? (
        <p style={{ color: "var(--fg-muted)" }}>{t("checks.loading")}</p>
      ) : checks.length === 0 ? (
        <div
          className="rounded-xl border border-dashed p-6 text-center"
          style={{ borderColor: "var(--border)", color: "var(--fg-muted)" }}
        >
          <p>{hasFilters ? t("checks.emptyFiltered") : t("checks.empty")}</p>
          {!hasFilters && isAdmin ? (
            <Link
              to="/admin/checks/new"
              className="mt-3 inline-block rounded-md px-3 py-2 text-sm font-medium"
              style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
            >
              {t("checks.createFirst")}
            </Link>
          ) : null}
        </div>
      ) : (
        <div className="overflow-x-auto rounded-xl border" style={{ borderColor: "var(--border)" }}>
          <table className="w-full min-w-[760px] text-left text-sm">
            <thead style={{ background: "var(--bg-elevated)", color: "var(--fg-muted)" }}>
              <tr className="text-[11px] uppercase tracking-wide">
                {isAdmin ? (
                  <th className="px-3 py-2 font-medium">
                    <input
                      type="checkbox"
                      aria-label="Select all checks"
                      checked={checks.length > 0 && checks.every((c) => selected.includes(c.id))}
                      onChange={toggleAll}
                    />
                  </th>
                ) : null}
                <th className="px-3 py-2 font-medium">{t("checks.cols.name")}</th>
                <th className="px-3 py-2 font-medium">{t("checks.cols.type")}</th>
                <th className="px-3 py-2 font-medium">{t("checks.cols.state")}</th>
                <th className="min-w-[10rem] px-3 py-2 font-medium">{t("checks.cols.status")}</th>
                <th className="px-3 py-2 font-medium">{t("checks.cols.interval")}</th>
                <th className="px-3 py-2 font-medium">{t("checks.cols.agents")}</th>
              </tr>
            </thead>
            <tbody>
              {checks.map((c) => (
                <tr
                  key={c.id}
                  className="border-t transition-colors hover:bg-[color-mix(in_oklab,var(--bg-elevated)_70%,transparent)]"
                  style={{ borderColor: "var(--border)" }}
                >
                  {isAdmin ? (
                    <td className="px-3 py-1.5">
                      <input
                        type="checkbox"
                        aria-label={`Select ${c.name}`}
                        checked={selected.includes(c.id)}
                        onChange={() => toggleRow(c.id)}
                      />
                    </td>
                  ) : null}
                  <td className="px-3 py-1.5">
                    <Link to={`/admin/checks/${c.id}`} className="font-medium hover:underline">
                      {c.name}
                    </Link>
                  </td>
                  <td className="px-3 py-1.5 text-xs uppercase" style={{ color: "var(--fg-muted)" }}>
                    {c.type}
                  </td>
                  <td className="px-3 py-1.5">
                    <StatePill state={c.state} />
                  </td>
                  <td className="px-3 py-1.5 align-middle">
                    <MiniStatusStrip cells={c.status_strip ?? []} />
                  </td>
                  <td className="px-3 py-1.5 tabular-nums">{c.interval_sec}s</td>
                  <td className="px-3 py-1.5 text-xs" style={{ color: "var(--fg-muted)" }}>
                    {(c.agent_ids ?? []).length === 0
                      ? "—"
                      : (c.agent_ids ?? []).map(agentName).join(", ")}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      {checks && checks.length > 0 ? (
        <Pagination
          total={total}
          limit={ADMIN_PAGE_SIZE}
          offset={offset}
          onOffsetChange={setOffset}
        />
      ) : null}

      {bulkMode ? (
        <AssignmentBulkModal
          title={bulkMode === "assign" ? "Assign agents" : "Detach agents"}
          subtitle={`${selected.length} check${selected.length === 1 ? "" : "s"} selected`}
          items={agents.map((a) => ({
            id: a.id,
            label: a.name,
            hint: a.slug === "local" ? "built-in" : a.online ? "online" : "offline",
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

type CheckType =
  | "http"
  | "http_chain"
  | "tcp"
  | "icmp"
  | "dns"
  | "ssl"
  | "agent_reachability";

type FormState = {
  name: string;
  type: CheckType;
  interval_sec: number;
  timeout_ms: number;
  retries: number;
  fail_threshold: number;
  incident_logging_enabled: boolean;
  agent_ids: number[];
  // http
  url: string;
  method: string;
  expected_status: number;
  body_contains: string;
  json_path: string;
  json_expected: string;
  follow_redirects: boolean;
  // http_chain
  chain_steps: ChainStepForm[];
  // tcp / icmp / ssl
  host: string;
  port: number;
  // icmp
  count: number;
  // dns
  dns_name: string;
  record_type: string;
  expected: string[];
  unexpected: string[];
  dns_server: string;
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
  incident_logging_enabled: true,
  agent_ids: localAgentId ? [localAgentId] : [],
  url: "https://",
  method: "GET",
  expected_status: 200,
  body_contains: "",
  json_path: "",
  json_expected: "",
  follow_redirects: true,
  chain_steps: [emptyChainStep()],
  host: "",
  port: 443,
  count: 3,
  dns_name: "",
  record_type: "A",
  expected: [],
  unexpected: [],
  dns_server: "",
  warn_days: 30,
  crit_days: 7,
  target_agent_id: 0,
  reach_method: "icmp",
  http_path: "/",
});

/** Normalize config expected/unexpected (string or string[]) into a form string[]. */
function parseDNSValueList(raw: unknown): string[] {
  if (Array.isArray(raw)) {
    return raw.map((v) => String(v).trim()).filter(Boolean);
  }
  if (typeof raw === "string") {
    const trimmed = raw.trim();
    return trimmed ? [trimmed] : [];
  }
  return [];
}

function dnsRecordValueMeta(recordType: string): {
  nounPlural: string;
  placeholder: string;
} {
  switch (recordType.toUpperCase()) {
    case "AAAA":
      return {
        nounPlural: "IPv6 addresses",
        placeholder: "e.g. 2001:db8::1",
      };
    case "CNAME":
      return {
        nounPlural: "hostnames",
        placeholder: "e.g. target.example.com",
      };
    case "TXT":
      return {
        nounPlural: "TXT values",
        placeholder: "e.g. v=spf1 include:…",
      };
    case "MX":
      return {
        nounPlural: "mail hosts",
        placeholder: "e.g. mail.example.com",
      };
    case "A":
    default:
      return {
        nounPlural: "IPv4 addresses",
        placeholder: "e.g. 203.0.113.10",
      };
  }
}

function DNSValueListEditor({
  label,
  hint,
  values,
  onChange,
  placeholder,
  fieldClass,
  fieldStyle,
}: {
  label: string;
  hint: string;
  values: string[];
  onChange: (next: string[]) => void;
  placeholder: string;
  fieldClass: string;
  fieldStyle: CSSProperties;
}) {
  const [draft, setDraft] = useState("");

  function addValue() {
    const next = draft.trim();
    if (!next) return;
    const exists = values.some((v) => v.toLowerCase() === next.toLowerCase());
    if (!exists) onChange([...values, next]);
    setDraft("");
  }

  return (
    <div className="block text-sm sm:col-span-2">
      <span>{label}</span>
      <p className="mt-0.5 text-xs" style={{ color: "var(--fg-muted)" }}>
        {hint}
      </p>
      {values.length > 0 ? (
        <ul className="mt-2 space-y-2">
          {values.map((value, idx) => (
            <li key={`${value}-${idx}`} className="flex gap-2">
              <input
                className={`${fieldClass} mt-0`}
                style={fieldStyle}
                value={value}
                onChange={(e) => {
                  const next = [...values];
                  next[idx] = e.target.value;
                  onChange(next);
                }}
                aria-label={`${label} item ${idx + 1}`}
              />
              <button
                type="button"
                className="shrink-0 rounded-md border px-3 text-sm"
                style={{ borderColor: "var(--border)", color: "var(--fg-muted)" }}
                onClick={() => onChange(values.filter((_, i) => i !== idx))}
              >
                Remove
              </button>
            </li>
          ))}
        </ul>
      ) : null}
      <div className="mt-2 flex gap-2">
        <input
          className={`${fieldClass} mt-0`}
          style={fieldStyle}
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Enter") {
              e.preventDefault();
              addValue();
            }
          }}
          placeholder={placeholder}
        />
        <button
          type="button"
          className="shrink-0 rounded-md border px-3 text-sm"
          style={{ borderColor: "var(--border)", color: "var(--fg)" }}
          onClick={addValue}
        >
          Add
        </button>
      </div>
    </div>
  );
}

function parseHeadersJSON(raw: string): Record<string, string> | undefined {
  const trimmed = raw.trim();
  if (!trimmed) return undefined;
  const parsed = JSON.parse(trimmed) as unknown;
  if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) {
    throw new Error("headers must be a JSON object of string values");
  }
  const out: Record<string, string> = {};
  for (const [k, v] of Object.entries(parsed as Record<string, unknown>)) {
    if (typeof v !== "string") {
      throw new Error(`header ${k} must be a string`);
    }
    out[k] = v;
  }
  return out;
}

function chainStepsToConfig(steps: ChainStepForm[]): Record<string, unknown>[] {
  return steps.map((s) => {
    const headers = parseHeadersJSON(s.headers_json);
    const extract = s.extract
      .filter((e) => e.name.trim() && e.path.trim())
      .map((e) => ({
        name: e.name.trim(),
        from: e.from,
        path: e.path.trim(),
      }));
    return {
      name: s.name.trim() || undefined,
      method: s.method || "GET",
      url: s.url,
      headers,
      body: s.body || undefined,
      expected_status: s.expected_status || 200,
      body_contains: s.body_contains || undefined,
      json_path: s.json_path || undefined,
      json_expected: s.json_path && s.json_expected ? s.json_expected : undefined,
      extract: extract.length ? extract : undefined,
      timeout_ms: s.timeout_ms > 0 ? s.timeout_ms : undefined,
    };
  });
}

function parseChainStepsFromConfig(cfg: Record<string, unknown>): ChainStepForm[] {
  const raw = cfg.steps;
  if (!Array.isArray(raw) || raw.length === 0) return [emptyChainStep()];
  return raw.map((item) => {
    const s = (item && typeof item === "object" ? item : {}) as Record<string, unknown>;
    const extractRaw = Array.isArray(s.extract) ? s.extract : [];
    const headers =
      s.headers && typeof s.headers === "object" && !Array.isArray(s.headers)
        ? JSON.stringify(s.headers, null, 2)
        : "";
    return {
      name: String(s.name ?? ""),
      method: String(s.method ?? "GET"),
      url: String(s.url ?? "https://"),
      headers_json: headers,
      body: String(s.body ?? ""),
      expected_status: Number(s.expected_status ?? 200),
      body_contains: String(s.body_contains ?? ""),
      json_path: String(s.json_path ?? ""),
      json_expected: String(s.json_expected ?? ""),
      extract: extractRaw.map((ex) => {
        const e = (ex && typeof ex === "object" ? ex : {}) as Record<string, unknown>;
        const from = String(e.from ?? "json_path");
        return {
          name: String(e.name ?? ""),
          from: from === "header" ? "header" : "json_path",
          path: String(e.path ?? ""),
        };
      }),
      timeout_ms: Number(s.timeout_ms ?? 0),
    };
  });
}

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
    case "http_chain":
      config = {
        steps: chainStepsToConfig(form.chain_steps),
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
        expected: form.expected.length ? form.expected.map((v) => v.trim()).filter(Boolean) : undefined,
        unexpected: form.unexpected.length
          ? form.unexpected.map((v) => v.trim()).filter(Boolean)
          : undefined,
        server: form.dns_server.trim() || undefined,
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
    incident_logging_enabled: form.incident_logging_enabled,
    agent_ids: form.agent_ids,
  };
}

function parseCheckType(raw: string): CheckType {
  switch (raw) {
    case "http_chain":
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
  const { t } = useTranslation();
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
  const dnsValueMeta = dnsRecordValueMeta(form.record_type);

  return (
    <form
      onSubmit={(e) => void handleSubmit(e)}
      className={`space-y-6 rounded-2xl border p-6 ${form.type === "http_chain" ? "max-w-3xl" : "max-w-2xl"}`}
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
        Type
        <select
          className={field}
          style={fieldStyle}
          value={form.type}
          onChange={(e) => setForm({ ...form, type: e.target.value as CheckType })}
        >
          <option value="http">HTTP / HTTPS</option>
          <option value="http_chain">HTTP chain (multi-step)</option>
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

      {form.type === "http_chain" ? (
        <div className="space-y-4">
          <p className="text-xs" style={{ color: "var(--fg-muted)" }}>
            Ordered HTTP steps with assertions. Extract values via JSON path or response headers, then
            reuse them as {"{{name}}"} in later URLs, headers, or bodies. Max 10 steps; no arbitrary
            code. Overall timeout applies to the whole chain.
          </p>
          <label className="flex items-center gap-2 text-sm">
            <input
              type="checkbox"
              checked={form.follow_redirects}
              onChange={(e) => setForm({ ...form, follow_redirects: e.target.checked })}
            />
            Follow redirects
          </label>
          {form.chain_steps.map((step, idx) => (
            <div
              key={idx}
              className="space-y-3 rounded-xl border p-4"
              style={{ borderColor: "var(--border)", background: "var(--bg)" }}
            >
              <div className="flex flex-wrap items-center justify-between gap-2">
                <h3 className="text-sm font-medium">Step {idx + 1}</h3>
                <div className="flex gap-2">
                  <button
                    type="button"
                    className="text-xs underline-offset-2 hover:underline disabled:opacity-40"
                    style={{ color: "var(--fg-muted)" }}
                    disabled={idx === 0}
                    onClick={() =>
                      setForm((f) => {
                        const steps = [...f.chain_steps];
                        [steps[idx - 1], steps[idx]] = [steps[idx], steps[idx - 1]];
                        return { ...f, chain_steps: steps };
                      })
                    }
                  >
                    Up
                  </button>
                  <button
                    type="button"
                    className="text-xs underline-offset-2 hover:underline disabled:opacity-40"
                    style={{ color: "var(--fg-muted)" }}
                    disabled={idx >= form.chain_steps.length - 1}
                    onClick={() =>
                      setForm((f) => {
                        const steps = [...f.chain_steps];
                        [steps[idx], steps[idx + 1]] = [steps[idx + 1], steps[idx]];
                        return { ...f, chain_steps: steps };
                      })
                    }
                  >
                    Down
                  </button>
                  <button
                    type="button"
                    className="text-xs underline-offset-2 hover:underline disabled:opacity-40"
                    style={{ color: "var(--danger)" }}
                    disabled={form.chain_steps.length <= 1}
                    onClick={() =>
                      setForm((f) => ({
                        ...f,
                        chain_steps: f.chain_steps.filter((_, i) => i !== idx),
                      }))
                    }
                  >
                    Remove
                  </button>
                </div>
              </div>
              <div className="grid gap-3 sm:grid-cols-2">
                <label className="block text-sm">
                  Name (optional)
                  <input
                    className={field}
                    style={fieldStyle}
                    value={step.name}
                    onChange={(e) =>
                      setForm((f) => {
                        const steps = [...f.chain_steps];
                        steps[idx] = { ...steps[idx], name: e.target.value };
                        return { ...f, chain_steps: steps };
                      })
                    }
                    placeholder={`step_${idx + 1}`}
                  />
                </label>
                <label className="block text-sm">
                  Method
                  <select
                    className={field}
                    style={fieldStyle}
                    value={step.method}
                    onChange={(e) =>
                      setForm((f) => {
                        const steps = [...f.chain_steps];
                        steps[idx] = { ...steps[idx], method: e.target.value };
                        return { ...f, chain_steps: steps };
                      })
                    }
                  >
                    {["GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"].map((m) => (
                      <option key={m} value={m}>
                        {m}
                      </option>
                    ))}
                  </select>
                </label>
                <label className="block text-sm sm:col-span-2">
                  URL
                  <input
                    className={field}
                    style={fieldStyle}
                    value={step.url}
                    onChange={(e) =>
                      setForm((f) => {
                        const steps = [...f.chain_steps];
                        steps[idx] = { ...steps[idx], url: e.target.value };
                        return { ...f, chain_steps: steps };
                      })
                    }
                    required
                  />
                </label>
                <label className="block text-sm">
                  Expected status
                  <input
                    type="number"
                    className={field}
                    style={fieldStyle}
                    value={step.expected_status}
                    onChange={(e) =>
                      setForm((f) => {
                        const steps = [...f.chain_steps];
                        steps[idx] = { ...steps[idx], expected_status: Number(e.target.value) };
                        return { ...f, chain_steps: steps };
                      })
                    }
                  />
                </label>
                <label className="block text-sm">
                  Step timeout ms (optional)
                  <input
                    type="number"
                    className={field}
                    style={fieldStyle}
                    min={0}
                    value={step.timeout_ms || ""}
                    onChange={(e) =>
                      setForm((f) => {
                        const steps = [...f.chain_steps];
                        steps[idx] = {
                          ...steps[idx],
                          timeout_ms: e.target.value === "" ? 0 : Number(e.target.value),
                        };
                        return { ...f, chain_steps: steps };
                      })
                    }
                    placeholder="inherit"
                  />
                </label>
                <label className="block text-sm sm:col-span-2">
                  Headers JSON (optional)
                  <textarea
                    className={field}
                    style={{ ...fieldStyle, fontFamily: "var(--font-mono, ui-monospace, monospace)" }}
                    rows={2}
                    value={step.headers_json}
                    onChange={(e) =>
                      setForm((f) => {
                        const steps = [...f.chain_steps];
                        steps[idx] = { ...steps[idx], headers_json: e.target.value };
                        return { ...f, chain_steps: steps };
                      })
                    }
                    placeholder='{"Authorization":"Bearer {{token}}"}'
                  />
                </label>
                <label className="block text-sm sm:col-span-2">
                  Body (optional)
                  <textarea
                    className={field}
                    style={{ ...fieldStyle, fontFamily: "var(--font-mono, ui-monospace, monospace)" }}
                    rows={2}
                    value={step.body}
                    onChange={(e) =>
                      setForm((f) => {
                        const steps = [...f.chain_steps];
                        steps[idx] = { ...steps[idx], body: e.target.value };
                        return { ...f, chain_steps: steps };
                      })
                    }
                  />
                </label>
                <label className="block text-sm sm:col-span-2">
                  Body contains (optional)
                  <input
                    className={field}
                    style={fieldStyle}
                    value={step.body_contains}
                    onChange={(e) =>
                      setForm((f) => {
                        const steps = [...f.chain_steps];
                        steps[idx] = { ...steps[idx], body_contains: e.target.value };
                        return { ...f, chain_steps: steps };
                      })
                    }
                  />
                </label>
                <label className="block text-sm">
                  JSON path assert (optional)
                  <input
                    className={field}
                    style={fieldStyle}
                    value={step.json_path}
                    onChange={(e) =>
                      setForm((f) => {
                        const steps = [...f.chain_steps];
                        steps[idx] = { ...steps[idx], json_path: e.target.value };
                        return { ...f, chain_steps: steps };
                      })
                    }
                    placeholder="$.status"
                  />
                </label>
                <label className="block text-sm">
                  JSON expected (optional)
                  <input
                    className={field}
                    style={fieldStyle}
                    value={step.json_expected}
                    onChange={(e) =>
                      setForm((f) => {
                        const steps = [...f.chain_steps];
                        steps[idx] = { ...steps[idx], json_expected: e.target.value };
                        return { ...f, chain_steps: steps };
                      })
                    }
                    disabled={!step.json_path}
                  />
                </label>
              </div>
              <div className="space-y-2">
                <div className="flex items-center justify-between">
                  <span className="text-sm font-medium">Extract variables</span>
                  <button
                    type="button"
                    className="text-xs underline-offset-2 hover:underline"
                    style={{ color: "var(--fg-muted)" }}
                    onClick={() =>
                      setForm((f) => {
                        const steps = [...f.chain_steps];
                        steps[idx] = {
                          ...steps[idx],
                          extract: [
                            ...steps[idx].extract,
                            { name: "", from: "json_path", path: "" },
                          ],
                        };
                        return { ...f, chain_steps: steps };
                      })
                    }
                  >
                    Add extract
                  </button>
                </div>
                {step.extract.map((ex, exIdx) => (
                  <div key={exIdx} className="grid gap-2 sm:grid-cols-4">
                    <input
                      className={field}
                      style={fieldStyle}
                      placeholder="name"
                      value={ex.name}
                      onChange={(e) =>
                        setForm((f) => {
                          const steps = [...f.chain_steps];
                          const extract = [...steps[idx].extract];
                          extract[exIdx] = { ...extract[exIdx], name: e.target.value };
                          steps[idx] = { ...steps[idx], extract };
                          return { ...f, chain_steps: steps };
                        })
                      }
                    />
                    <select
                      className={field}
                      style={fieldStyle}
                      value={ex.from}
                      onChange={(e) =>
                        setForm((f) => {
                          const steps = [...f.chain_steps];
                          const extract = [...steps[idx].extract];
                          extract[exIdx] = {
                            ...extract[exIdx],
                            from: e.target.value as "json_path" | "header",
                          };
                          steps[idx] = { ...steps[idx], extract };
                          return { ...f, chain_steps: steps };
                        })
                      }
                    >
                      <option value="json_path">JSON path</option>
                      <option value="header">Header</option>
                    </select>
                    <input
                      className={field}
                      style={fieldStyle}
                      placeholder={ex.from === "header" ? "Header-Name" : "$.token"}
                      value={ex.path}
                      onChange={(e) =>
                        setForm((f) => {
                          const steps = [...f.chain_steps];
                          const extract = [...steps[idx].extract];
                          extract[exIdx] = { ...extract[exIdx], path: e.target.value };
                          steps[idx] = { ...steps[idx], extract };
                          return { ...f, chain_steps: steps };
                        })
                      }
                    />
                    <button
                      type="button"
                      className="text-xs underline-offset-2 hover:underline"
                      style={{ color: "var(--danger)" }}
                      onClick={() =>
                        setForm((f) => {
                          const steps = [...f.chain_steps];
                          steps[idx] = {
                            ...steps[idx],
                            extract: steps[idx].extract.filter((_, i) => i !== exIdx),
                          };
                          return { ...f, chain_steps: steps };
                        })
                      }
                    >
                      Remove
                    </button>
                  </div>
                ))}
              </div>
            </div>
          ))}
          <button
            type="button"
            className="rounded-md border px-3 py-1.5 text-sm disabled:opacity-40"
            style={{ borderColor: "var(--border)" }}
            disabled={form.chain_steps.length >= 10}
            onClick={() =>
              setForm((f) => ({
                ...f,
                chain_steps: [...f.chain_steps, emptyChainStep()],
              }))
            }
          >
            Add step
          </button>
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
            Hostname to resolve
            <input
              className={field}
              style={fieldStyle}
              value={form.dns_name}
              onChange={(e) => setForm({ ...form, dns_name: e.target.value })}
              placeholder="e.g. example.com"
              required
            />
          </label>
          <label className="block text-sm sm:col-span-2">
            Record type
            <select
              className={field}
              style={fieldStyle}
              value={form.record_type}
              onChange={(e) => setForm({ ...form, record_type: e.target.value })}
            >
              <option value="A">A (IPv4)</option>
              <option value="AAAA">AAAA (IPv6)</option>
              <option value="CNAME">CNAME</option>
              <option value="TXT">TXT</option>
              <option value="MX">MX</option>
            </select>
          </label>
          <DNSValueListEditor
            label={`Expected ${dnsValueMeta.nounPlural} (optional)`}
            hint={`Allowlist — pass if any answer matches any of these ${dnsValueMeta.nounPlural}.`}
            values={form.expected}
            onChange={(expected) => setForm({ ...form, expected })}
            placeholder={dnsValueMeta.placeholder}
            fieldClass={field}
            fieldStyle={fieldStyle}
          />
          <DNSValueListEditor
            label={`Unexpected ${dnsValueMeta.nounPlural} (optional)`}
            hint={`Denylist — fail if any answer matches any of these ${dnsValueMeta.nounPlural}.`}
            values={form.unexpected}
            onChange={(unexpected) => setForm({ ...form, unexpected })}
            placeholder={dnsValueMeta.placeholder}
            fieldClass={field}
            fieldStyle={fieldStyle}
          />
          <label className="block text-sm sm:col-span-2">
            Resolver (optional)
            <input
              className={field}
              style={fieldStyle}
              value={form.dns_server}
              onChange={(e) => setForm({ ...form, dns_server: e.target.value })}
              placeholder="e.g. 1.1.1.1 or 8.8.8.8:53 — blank uses the agent’s system resolver"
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

      <div>
        <label className="flex items-center gap-2 text-sm">
          <input
            type="checkbox"
            checked={form.incident_logging_enabled}
            aria-describedby="incident-logging-help"
            onChange={(event) => setForm({ ...form, incident_logging_enabled: event.target.checked })}
          />
          {t("checks.incidentLogging")}
        </label>
        <p id="incident-logging-help" className="mt-1 text-xs" style={{ color: "var(--fg-muted)" }}>
          {t("checks.incidentLoggingHelp")}
        </p>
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
  const { t } = useTranslation();
  const navigate = useNavigate();
  const [agents, setAgents] = useState<Agent[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    api
      .listAgents()
      .then((page) => setAgents(page.items))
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
        subtitle="HTTP, HTTP chain, TCP, ICMP, DNS, SSL, or agent-reachability — assigned to one or more agents."
        crumbs={[
          { label: t("nav.checks"), to: "/admin/checks" },
          { label: t("breadcrumb.newCheck") },
        ]}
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
  const { t } = useTranslation();
  const { id } = useParams();
  const navigate = useNavigate();
  const checkId = Number(id);
  const [agents, setAgents] = useState<Agent[] | null>(null);
  const [initial, setInitial] = useState<FormState | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [checkName, setCheckName] = useState<string | null>(null);

  useEffect(() => {
    Promise.all([api.getCheck(checkId), api.listAgents()])
      .then(([detail, agentPage]) => {
        setAgents(agentPage.items);
        const c = detail.check;
        setCheckName(c.name);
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
          incident_logging_enabled: c.incident_logging_enabled ?? true,
          agent_ids: c.agent_ids ?? [],
          url: String(cfg.url ?? "https://"),
          method: String(cfg.method ?? "GET"),
          expected_status: Number(cfg.expected_status ?? 200),
          body_contains: String(cfg.body_contains ?? ""),
          json_path: String(cfg.json_path ?? ""),
          json_expected: String(cfg.json_expected ?? ""),
          follow_redirects: cfg.follow_redirects !== false,
          chain_steps: parseChainStepsFromConfig(cfg),
          host: String(cfg.host ?? ""),
          port: Number(cfg.port ?? 443),
          count: Number(cfg.count ?? 3),
          dns_name: String(cfg.name ?? ""),
          record_type: String(cfg.record_type ?? "A"),
          expected: parseDNSValueList(cfg.expected),
          unexpected: parseDNSValueList(cfg.unexpected),
          dns_server: String(cfg.server ?? ""),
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
      <PageHeader
        title="Edit check"
        subtitle="Update probe settings and assignments."
        crumbs={[
          { label: t("nav.checks"), to: "/admin/checks" },
          {
            label: checkName ?? t("common.check", { id: checkId }),
            to: `/admin/checks/${checkId}`,
          },
          { label: t("breadcrumb.editCheck") },
        ]}
      />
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

function toLocalInputValue(d: Date): string {
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

function uptimeFromHistory(history: HistoryBucket[]): { pct: number; total: number } | null {
  let total = 0;
  let ok = 0;
  for (const b of history) {
    total += b.result_total;
    ok += b.result_ok;
  }
  if (total === 0) return null;
  return { pct: (ok / total) * 100, total };
}

type LatencyLevel = "ok" | "warn" | "danger";
type LatencyBand = { x1: number; x2: number; level: "warn" | "danger" };
type LatencyChartRow = { ts: number; ms: number | null };

function latencySampleLevel(p: LatencyPoint): LatencyLevel {
  if (!p.ok) return "danger";
  const msg = (p.message ?? "").trim().toLowerCase();
  if (msg.startsWith("ssl_warn")) return "warn";
  return "ok";
}

function bandsFromSamples(samples: LatencyPoint[]): LatencyBand[] {
  if (samples.length === 0) return [];
  const sorted = [...samples].sort(
    (a, b) => new Date(a.checked_at).getTime() - new Date(b.checked_at).getTime(),
  );
  const bands: LatencyBand[] = [];
  let i = 0;
  while (i < sorted.length) {
    const level = latencySampleLevel(sorted[i]);
    let j = i;
    while (j + 1 < sorted.length && latencySampleLevel(sorted[j + 1]) === level) j++;
    if (level !== "ok") {
      const x1 = new Date(sorted[i].checked_at).getTime();
      const x2 =
        j + 1 < sorted.length ? new Date(sorted[j + 1].checked_at).getTime() : x1 + 60_000;
      bands.push({ x1, x2: Math.max(x2, x1 + 1_000), level });
    }
    i = j + 1;
  }
  return bands;
}

/** Overall warn/danger from per-location series (partial down → warn, all down → danger, ssl_warn → warn). */
function overallBandsFromLocations(locations: CheckLocationStats[]): LatencyBand[] {
  type Ev = { ts: number; agentId: number; level: LatencyLevel };
  const events: Ev[] = [];
  for (const loc of locations) {
    for (const p of loc.latency ?? []) {
      events.push({
        ts: new Date(p.checked_at).getTime(),
        agentId: loc.agent_id,
        level: latencySampleLevel(p),
      });
    }
  }
  events.sort((a, b) => a.ts - b.ts || a.agentId - b.agentId);
  if (events.length === 0) return [];

  const latest = new Map<number, LatencyLevel>();
  const bands: LatencyBand[] = [];
  let i = 0;
  while (i < events.length) {
    const t = events[i].ts;
    while (i < events.length && events[i].ts === t) {
      latest.set(events[i].agentId, events[i].level);
      i++;
    }
    const levels = [...latest.values()];
    const hasDanger = levels.some((l) => l === "danger");
    const hasWarn = levels.some((l) => l === "warn");
    const hasOk = levels.some((l) => l === "ok");
    let overall: LatencyLevel = "ok";
    if (hasDanger && (hasOk || hasWarn)) overall = "warn";
    else if (hasDanger) overall = "danger";
    else if (hasWarn) overall = "warn";

    const tNext = i < events.length ? events[i].ts : t + 60_000;
    if (overall !== "ok" && tNext > t) {
      const last = bands[bands.length - 1];
      if (last && last.level === overall && last.x2 === t) {
        last.x2 = tNext;
      } else {
        bands.push({ x1: t, x2: tNext, level: overall });
      }
    }
  }
  return bands;
}

function latencyChartRows(samples: LatencyPoint[], gapDowns: boolean): LatencyChartRow[] {
  return [...samples]
    .sort((a, b) => new Date(a.checked_at).getTime() - new Date(b.checked_at).getTime())
    .map((p) => {
      const level = latencySampleLevel(p);
      const gap = gapDowns && level === "danger";
      return {
        ts: new Date(p.checked_at).getTime(),
        ms: gap ? null : p.latency_ms,
      };
    });
}

function CheckLatencyChart({
  data,
  bands,
  shortAxis,
  emptyLabel,
  rangeStart,
  rangeEnd,
}: {
  data: LatencyChartRow[];
  bands: LatencyBand[];
  shortAxis: boolean;
  emptyLabel: string;
  rangeStart?: number;
  rangeEnd?: number;
}) {
  const hasRange =
    rangeStart != null && rangeEnd != null && Number.isFinite(rangeStart) && Number.isFinite(rangeEnd) && rangeEnd > rangeStart;
  if (data.length === 0 && !hasRange) {
    return (
      <p className="flex h-full items-center justify-center text-sm" style={{ color: "var(--fg-muted)" }}>
        {emptyLabel}
      </p>
    );
  }
  const xDomain: [number, number] | ["dataMin", "dataMax"] = hasRange
    ? [rangeStart, rangeEnd]
    : ["dataMin", "dataMax"];
  return (
    <ResponsiveContainer width="100%" height="100%">
      <LineChart data={data}>
        <CartesianGrid strokeDasharray="3 3" stroke="var(--border)" />
        <XAxis
          dataKey="ts"
          type="number"
          domain={xDomain}
          allowDataOverflow
          tick={{ fontSize: 11 }}
          stroke="var(--fg-muted)"
          tickFormatter={(v: number) =>
            shortAxis ? new Date(v).toLocaleTimeString() : new Date(v).toLocaleString()
          }
        />
        <YAxis tick={{ fontSize: 11 }} stroke="var(--fg-muted)" unit="ms" width={48} />
        <Tooltip
          labelFormatter={(v) =>
            typeof v === "number" ? new Date(v).toLocaleString() : String(v)
          }
          formatter={(value) => {
            const n = typeof value === "number" ? value : Number(value);
            return [`${Number.isFinite(n) ? n : "—"} ms`, "Latency"];
          }}
        />
        {bands.map((b) => (
          <ReferenceArea
            key={`${b.level}-${b.x1}-${b.x2}`}
            x1={b.x1}
            x2={b.x2}
            fill={b.level === "danger" ? "var(--danger)" : "var(--warn)"}
            fillOpacity={0.22}
            strokeOpacity={0}
            ifOverflow="hidden"
          />
        ))}
        {data.length === 0 ? null : (
          <Line
            type="monotone"
            dataKey="ms"
            name="Latency"
            stroke="var(--accent)"
            dot={false}
            strokeWidth={2}
            connectNulls={false}
          />
        )}
      </LineChart>
    </ResponsiveContainer>
  );
}

export function CheckDetailPage() {
  const { t } = useTranslation();
  const { isAdmin } = useOutletContext<{ isAdmin: boolean }>();
  const { id } = useParams();
  const [searchParams] = useSearchParams();
  const highlightIncident = Number(searchParams.get("incident") || 0) || null;
  const navigate = useNavigate();
  const checkId = Number(id);
  const [histWindow, setHistWindow] = useState("7d");
  const [customActive, setCustomActive] = useState(false);
  const [customFromLocal, setCustomFromLocal] = useState(() =>
    toLocalInputValue(new Date(Date.now() - 6 * 3600_000)),
  );
  const [customToLocal, setCustomToLocal] = useState(() => toLocalInputValue(new Date()));
  const [appliedCustom, setAppliedCustom] = useState<{ from: string; to: string } | null>(null);
  const [detail, setDetail] = useState<CheckDetail | null>(null);
  const [agents, setAgents] = useState<Agent[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [muteUntilLocal, setMuteUntilLocal] = useState(() =>
    toLocalInputValue(new Date(Date.now() + 2 * 3600_000)),
  );
  const [muteBusy, setMuteBusy] = useState(false);
  const [assignBusy, setAssignBusy] = useState(false);
  const [assignDraft, setAssignDraft] = useState<number[] | null>(null);

  const rangeQuery = customActive && appliedCustom ? appliedCustom : undefined;
  const activeWindowLabel =
    customActive && appliedCustom
      ? t("checks.detail.custom")
      : histWindow;

  function selectPreset(w: string) {
    setCustomActive(false);
    setAppliedCustom(null);
    setHistWindow(w);
  }

  function applyCustomRange() {
    const from = new Date(customFromLocal);
    const to = new Date(customToLocal);
    if (Number.isNaN(from.getTime()) || Number.isNaN(to.getTime()) || to.getTime() <= from.getTime()) {
      setError("Custom range requires a valid from/to with to after from");
      return;
    }
    setError(null);
    setCustomActive(true);
    setAppliedCustom({ from: from.toISOString(), to: to.toISOString() });
  }

  async function reloadDetail() {
    return api.getCheck(checkId, histWindow, rangeQuery);
  }

  useEffect(() => {
    api
      .listAgents()
      .then((page) => setAgents(page.items))
      .catch(() => setAgents([]));
  }, []);

  useEffect(() => {
    let cancelled = false;
    const load = () =>
      api
        .getCheck(checkId, histWindow, rangeQuery)
        .then((d) => {
          if (!cancelled) setDetail(d);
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
  }, [checkId, histWindow, rangeQuery?.from, rangeQuery?.to, customActive]);

  async function onDelete() {
    if (!confirm("Delete this check?")) return;
    await api.deleteCheck(checkId);
    navigate("/admin/checks");
  }

  async function saveAssignments() {
    if (!assignDraft || assignDraft.length === 0) {
      setError("At least one agent assignment is required");
      return;
    }
    setAssignBusy(true);
    setError(null);
    try {
      await api.setCheckAssignments(checkId, assignDraft);
      setDetail(await reloadDetail());
      setAssignDraft(null);
    } catch (e) {
      setError(e instanceof Error ? e.message : "assignment update failed");
    } finally {
      setAssignBusy(false);
    }
  }

  async function onMute() {
    setMuteBusy(true);
    try {
      const until = new Date(muteUntilLocal);
      if (Number.isNaN(until.getTime()) || until.getTime() <= Date.now()) {
        throw new Error("Mute end must be a future date and time");
      }
      await api.muteCheck(checkId, until.toISOString());
      setDetail(await reloadDetail());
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
      setDetail(await reloadDetail());
    } catch (e) {
      setError(e instanceof Error ? e.message : "unmute failed");
    } finally {
      setMuteBusy(false);
    }
  }

  if (error && !detail) {
    return <p style={{ color: "var(--danger)" }}>{error}</p>;
  }
  if (!detail) {
    return <p style={{ color: "var(--fg-muted)" }}>{t("checks.loading")}</p>;
  }

  const { check, runtimes, results, incidents, stats } = detail;
  let cfgPreview = check.config_json;
  try {
    cfgPreview = JSON.stringify(JSON.parse(check.config_json), null, 2);
  } catch {
    /* keep raw */
  }

  const shortLatencyAxis =
    histWindow === "1h" ||
    histWindow === "6h" ||
    histWindow === "24h" ||
    (customActive &&
      appliedCustom != null &&
      new Date(appliedCustom.to).getTime() - new Date(appliedCustom.from).getTime() <= 48 * 3600_000);

  const overallLatencyData = latencyChartRows(stats?.latency ?? [], false);
  const overallLatencyBands = overallBandsFromLocations(stats?.locations ?? []);
  const latencyRangeStart = stats?.range_start ? new Date(stats.range_start).getTime() : undefined;
  const latencyRangeEnd = stats?.range_end ? new Date(stats.range_end).getTime() : undefined;

  const muted =
    check.mute_until != null && new Date(check.mute_until).getTime() > Date.now();

  const activeUptime = customActive
    ? (() => {
        const derived = uptimeFromHistory(stats?.history ?? []);
        return derived
          ? { window: "custom", uptime_pct: derived.pct, total: derived.total, ok: 0 }
          : null;
      })()
    : (stats?.uptime ?? []).find((u) => u.window === histWindow);

  const field = "rounded-md border px-2.5 py-1 text-sm";
  const fieldStyle = { borderColor: "var(--border)", background: "var(--bg)" };

  return (
    <div className="space-y-6">
      <PageHeader
        title={check.name}
        subtitle={`${check.type.toUpperCase()} · every ${check.interval_sec}s`}
        crumbs={[
          { label: t("nav.checks"), to: "/admin/checks" },
          { label: check.name },
        ]}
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

      {error ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}

      <div className="flex flex-wrap items-center gap-2">
        <div
          className="rounded-xl border px-3 py-2"
          style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
        >
          <div className="text-[10px] uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
            {t("checks.cols.state")}
          </div>
          <div className="mt-0.5 text-xl font-semibold" style={{ color: stateColor(check.state) }}>
            {check.state}
          </div>
        </div>
        <div
          className="rounded-xl border px-3 py-2"
          style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
        >
          <div className="text-[10px] uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
            Fail threshold
          </div>
          <div className="mt-0.5 text-xl font-semibold">{check.fail_threshold}</div>
        </div>
        {(stats?.uptime ?? []).map((u) => (
          <button
            key={u.window}
            type="button"
            className="rounded-xl border px-3 py-2 text-start"
            style={{
              borderColor: !customActive && histWindow === u.window ? "var(--accent)" : "var(--border)",
              background: "var(--bg-elevated)",
            }}
            onClick={() => selectPreset(u.window)}
          >
            <div className="text-[10px] uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
              {t("checks.detail.uptime", { window: u.window })}
            </div>
            <div className="mt-0.5 text-xl font-semibold tabular-nums">
              {u.total === 0 ? "—" : `${u.uptime_pct.toFixed(1)}%`}
            </div>
          </button>
        ))}
      </div>

      <section
        className="rounded-2xl border p-4"
        style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
      >
        <div className="flex flex-wrap items-start justify-between gap-2">
          <div>
            <h2 className="text-lg font-semibold" style={{ fontFamily: "var(--font-display)" }}>
              Assigned agents
            </h2>
            <p className="mt-1 text-sm" style={{ color: "var(--fg-muted)" }}>
              Agents that run this check. At least one is required.
            </p>
          </div>
          {isAdmin && assignDraft == null ? (
            <button
              type="button"
              className="rounded-md border px-3 py-1.5 text-sm"
              style={{ borderColor: "var(--border)" }}
              onClick={() => setAssignDraft([...(check.agent_ids ?? [])])}
            >
              Edit
            </button>
          ) : null}
        </div>
        {assignDraft == null ? (
          <ul className="mt-3 flex flex-wrap gap-2 text-sm">
            {(check.agent_ids ?? []).length === 0 ? (
              <li style={{ color: "var(--fg-muted)" }}>None</li>
            ) : (
              (check.agent_ids ?? []).map((aid) => {
                const a = agents.find((x) => x.id === aid);
                const rt = runtimes.find((r) => r.agent_id === aid);
                return (
                  <li key={aid}>
                    <Link
                      to={`/admin/agents/${aid}`}
                      className="group flex flex-col gap-1 rounded-xl border px-3 py-2"
                      style={{ borderColor: "var(--border)", background: "var(--bg)" }}
                    >
                      <span className="truncate font-medium group-hover:underline">
                        {a?.name ?? `#${aid}`}
                      </span>
                      <span className="flex flex-wrap items-center gap-2">
                        <StatePill state={runtimeState(rt)} />
                        {rt?.last_latency_ms != null ? (
                          <span className="tabular-nums" style={{ color: "var(--fg-muted)" }}>
                            {rt.last_latency_ms} ms
                          </span>
                        ) : null}
                      </span>
                    </Link>
                  </li>
                );
              })
            )}
          </ul>
        ) : (
          <div className="mt-3 space-y-3">
            <div className="space-y-2">
              {agents.map((a) => (
                <label key={a.id} className="flex items-center gap-2 text-sm">
                  <input
                    type="checkbox"
                    checked={assignDraft.includes(a.id)}
                    onChange={() =>
                      setAssignDraft((prev) => {
                        const cur = prev ?? [];
                        return cur.includes(a.id) ? cur.filter((x) => x !== a.id) : [...cur, a.id];
                      })
                    }
                  />
                  <span>
                    {a.name}
                    {a.slug === "local" ? (
                      <span className="ml-2 text-xs" style={{ color: "var(--fg-muted)" }}>
                        built-in
                      </span>
                    ) : null}
                  </span>
                </label>
              ))}
            </div>
            <div className="flex flex-wrap gap-2">
              <button
                type="button"
                disabled={assignBusy || assignDraft.length === 0}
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
                onClick={() => setAssignDraft(null)}
              >
                Cancel
              </button>
            </div>
          </div>
        )}
      </section>

      <section>
        <div className="flex flex-wrap items-end justify-between gap-3">
          <div>
            <h2 className="text-base font-semibold" style={{ fontFamily: "var(--font-display)" }}>
              {t("checks.detail.uptimeHistory")}
            </h2>
            <p className="mt-0.5 text-sm" style={{ color: "var(--fg-muted)" }}>
              {activeUptime && activeUptime.total > 0
                ? t("checks.detail.overWindow", {
                    pct: activeUptime.uptime_pct.toFixed(1),
                    window: activeWindowLabel,
                  })
                : t("checks.detail.noSamples", { window: activeWindowLabel })}
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-1">
            {CHECK_DETAIL_WINDOWS.map((w) => (
              <button
                key={w}
                type="button"
                className="rounded-md border px-2 py-0.5 text-[11px]"
                style={{
                  borderColor: "var(--border)",
                  background:
                    !customActive && histWindow === w ? "var(--accent)" : "var(--bg-elevated)",
                  color: !customActive && histWindow === w ? "var(--accent-fg)" : "inherit",
                }}
                onClick={() => selectPreset(w)}
              >
                {w}
              </button>
            ))}
            <button
              type="button"
              className="rounded-md border px-2 py-0.5 text-[11px]"
              style={{
                borderColor: "var(--border)",
                background: customActive ? "var(--accent)" : "var(--bg-elevated)",
                color: customActive ? "var(--accent-fg)" : "inherit",
              }}
              onClick={() => {
                setCustomActive(true);
                if (!appliedCustom) applyCustomRange();
              }}
            >
              {t("checks.detail.custom")}
            </button>
          </div>
        </div>
        {customActive ? (
          <div className="mt-2 flex flex-wrap items-end gap-2">
            <label className="text-sm">
              <span className="mb-0.5 block text-[11px]" style={{ color: "var(--fg-muted)" }}>
                {t("checks.detail.from")}
              </span>
              <input
                type="datetime-local"
                className={field}
                style={fieldStyle}
                value={customFromLocal}
                onChange={(e) => setCustomFromLocal(e.target.value)}
              />
            </label>
            <label className="text-sm">
              <span className="mb-0.5 block text-[11px]" style={{ color: "var(--fg-muted)" }}>
                {t("checks.detail.to")}
              </span>
              <input
                type="datetime-local"
                className={field}
                style={fieldStyle}
                value={customToLocal}
                onChange={(e) => setCustomToLocal(e.target.value)}
              />
            </label>
            <button
              type="button"
              className="rounded-md px-3 py-1.5 text-sm font-medium"
              style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
              onClick={() => applyCustomRange()}
            >
              {t("checks.detail.applyRange")}
            </button>
          </div>
        ) : null}
        <div
          className="mt-2 h-48 rounded-xl border p-2 sm:h-56"
          style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
        >
          {(stats?.history?.length ?? 0) === 0 ? (
            <p
              className="flex h-full items-center justify-center text-sm"
              style={{ color: "var(--fg-muted)" }}
            >
              {t("checks.detail.noHistory")}
            </p>
          ) : (
            <ResponsiveContainer width="100%" height="100%">
              <ComposedChart data={stats?.history ?? []}>
                <CartesianGrid strokeDasharray="3 3" stroke="var(--border)" yAxisId="left" />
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
        <h3 className="mt-4 text-sm font-medium">{t("checks.detail.latencyAvg", { window: activeWindowLabel })}</h3>
        <div
          className="mt-2 h-48 rounded-xl border p-2 sm:h-56"
          style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
        >
          <CheckLatencyChart
            data={overallLatencyData}
            bands={overallLatencyBands}
            shortAxis={shortLatencyAxis}
            emptyLabel={t("checks.detail.noLatency")}
            rangeStart={latencyRangeStart}
            rangeEnd={latencyRangeEnd}
          />
        </div>
      </section>

      {(stats?.locations?.length ?? 0) > 0 ? (
        <section>
          <h2 className="text-lg font-semibold" style={{ fontFamily: "var(--font-display)" }}>
            {t("checks.detail.locations")}
          </h2>
          <p className="mt-0.5 text-sm" style={{ color: "var(--fg-muted)" }}>
            {t("checks.detail.locationsHint")}
          </p>
          <div className="mt-3 space-y-4">
            {stats!.locations!.map((loc) => {
              const locLatency = loc.latency ?? [];
              const rt = runtimes.find((r) => r.agent_id === loc.agent_id);
              const locState = runtimeState(rt);
              return (
                <div
                  key={loc.agent_id}
                  className="rounded-2xl border p-4"
                  style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
                >
                  <div className="flex flex-wrap items-center justify-between gap-2 border-b pb-3"
                    style={{ borderColor: "var(--border)" }}
                  >
                    <div className="min-w-0">
                      <div className="text-[11px] font-medium uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
                        {t("checks.detail.location")}
                      </div>
                      <h3 className="truncate text-base font-semibold" style={{ fontFamily: "var(--font-display)" }}>
                        {loc.agent_name}
                      </h3>
                    </div>
                    <div className="flex flex-wrap items-center gap-2 text-sm">
                      <StatePill state={locState} />
                      {rt?.last_latency_ms != null ? (
                        <span style={{ color: "var(--fg-muted)" }}>{rt.last_latency_ms} ms</span>
                      ) : null}
                    </div>
                  </div>
                  <div className="mt-3">
                    <div className="mb-1.5 text-sm font-medium">{t("checks.detail.uptimeHistory")}</div>
                    <div
                      className="h-48 rounded-xl border p-2 sm:h-56"
                      style={{ borderColor: "var(--border)", background: "var(--bg)" }}
                    >
                      {loc.history.length === 0 ? (
                        <p
                          className="flex h-full items-center justify-center text-sm"
                          style={{ color: "var(--fg-muted)" }}
                        >
                          {t("checks.detail.noHistory")}
                        </p>
                      ) : (
                        <ResponsiveContainer width="100%" height="100%">
                          <ComposedChart data={loc.history}>
                            <CartesianGrid strokeDasharray="3 3" stroke="var(--border)" yAxisId="left" />
                            <XAxis dataKey="bucket" tick={{ fontSize: 11 }} stroke="var(--fg-muted)" />
                            <YAxis
                              yAxisId="left"
                              domain={[0, 100]}
                              tick={{ fontSize: 11 }}
                              stroke="var(--fg-muted)"
                              unit="%"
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
                          </ComposedChart>
                        </ResponsiveContainer>
                      )}
                    </div>
                  </div>
                  <div className="mt-4">
                    <div className="mb-1.5 text-sm font-medium">{t("checks.detail.latency")}</div>
                    <div
                      className="h-40 rounded-xl border p-2 sm:h-48"
                      style={{ borderColor: "var(--border)", background: "var(--bg)" }}
                    >
                      <CheckLatencyChart
                        data={latencyChartRows(locLatency, true)}
                        bands={bandsFromSamples(locLatency)}
                        shortAxis={shortLatencyAxis}
                        emptyLabel={t("checks.detail.noLatency")}
                        rangeStart={latencyRangeStart}
                        rangeEnd={latencyRangeEnd}
                      />
                    </div>
                  </div>
                </div>
              );
            })}
          </div>
        </section>
      ) : null}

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
          {t("checks.detail.perLocationOutcomes")}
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
                    <td className="px-4 py-2 max-w-lg">
                      <div className="truncate">{formatResultMessage(rt.last_message)}</div>
                      {check.type === "http_chain" ? (
                        <ChainStepsBreakdown message={rt.last_message} />
                      ) : null}
                    </td>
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
                    <td className="px-4 py-2 whitespace-nowrap align-top">
                      {new Date(r.checked_at).toLocaleString()}
                    </td>
                    <td className="px-4 py-2 align-top">{r.agent_name ?? r.agent_id}</td>
                    <td
                      className="px-4 py-2 align-top"
                      style={{ color: r.ok ? "var(--ok)" : "var(--danger)" }}
                    >
                      {r.ok ? "yes" : "no"}
                    </td>
                    <td className="px-4 py-2 align-top">
                      {r.latency_ms != null ? `${r.latency_ms} ms` : "—"}
                    </td>
                    <td className="px-4 py-2 max-w-lg align-top">
                      <div className="truncate">{formatResultMessage(r.message)}</div>
                      {check.type === "http_chain" ? (
                        <ChainStepsBreakdown message={r.message} />
                      ) : null}
                    </td>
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
                    · {t(`incidentSeverity.${displayedIncidentSeverity(inc)}`)} · {inc.status}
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
