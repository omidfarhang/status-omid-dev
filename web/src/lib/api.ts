export type User = {
  id: number;
  username: string;
  theme: string;
  created_at: string;
};

export type MeResponse = {
  user?: User;
  needs_setup: boolean;
  authenticated: boolean;
};

export type PublicStatus = {
  title: string;
  blurb: string;
  overall: string;
  setup_needed?: boolean;
  message?: string;
};

export type Overview = {
  checks_up: number;
  checks_down: number;
  checks_unknown: number;
  checks_maintenance: number;
  agents_online: number;
  agents_offline: number;
  top_problems: Check[];
  recent_incidents: Incident[];
};

export type Agent = {
  id: number;
  name: string;
  slug?: string | null;
  labels_json: string;
  version?: string | null;
  last_seen?: string | null;
  online: boolean;
  probe_address?: string | null;
  config_version: number;
  created_at: string;
  assigned_check_ids?: number[];
  /** Plaintext enrollment token; present only on create/rotate responses. */
  token?: string;
};

export type AgentInput = {
  name: string;
  labels_json: string;
  probe_address?: string | null;
};

export type Check = {
  id: number;
  name: string;
  type: string;
  config_json: string;
  interval_sec: number;
  timeout_ms: number;
  retries: number;
  fail_threshold: number;
  mute_until?: string | null;
  state: string;
  created_at: string;
  agent_ids?: number[];
};

export type CheckRuntime = {
  check_id: number;
  agent_id: number;
  agent_name?: string;
  consecutive_failures: number;
  consecutive_successes: number;
  last_ok?: boolean | null;
  last_latency_ms?: number | null;
  last_message?: string | null;
  last_checked_at?: string | null;
};

export type Result = {
  id: string;
  check_id: number;
  agent_id: number;
  agent_name?: string;
  ok: boolean;
  latency_ms?: number | null;
  message?: string;
  checked_at: string;
};

export type Incident = {
  id: number;
  check_id: number;
  check_name?: string;
  status: string;
  opened_at: string;
  resolved_at?: string | null;
  summary?: string;
};

export type CheckDetail = {
  check: Check;
  runtimes: CheckRuntime[];
  results: Result[];
  incidents: Incident[];
};

export type CheckInput = {
  name: string;
  type: string;
  config: Record<string, unknown>;
  interval_sec: number;
  timeout_ms: number;
  retries: number;
  fail_threshold: number;
  agent_ids: number[];
};

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    credentials: "include",
    headers: {
      "Content-Type": "application/json",
      ...(init?.headers ?? {}),
    },
    ...init,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    const msg = typeof data?.error === "string" ? data.error : res.statusText;
    throw new Error(msg || "request failed");
  }
  return data as T;
}

export const api = {
  me: () => request<MeResponse>("/api/me"),
  setupStatus: () => request<{ needs_setup: boolean }>("/api/setup"),
  setup: (username: string, password: string) =>
    request<MeResponse>("/api/setup", {
      method: "POST",
      body: JSON.stringify({ username, password }),
    }),
  login: (username: string, password: string) =>
    request<MeResponse>("/api/login", {
      method: "POST",
      body: JSON.stringify({ username, password }),
    }),
  logout: () => request<{ status: string }>("/api/logout", { method: "POST" }),
  publicStatus: () => request<PublicStatus>("/api/public/status"),
  overview: () => request<Overview>("/api/overview"),
  settings: () => request<Record<string, string>>("/api/settings"),
  listChecks: () => request<Check[]>("/api/checks"),
  createCheck: (body: CheckInput) =>
    request<Check>("/api/checks", { method: "POST", body: JSON.stringify(body) }),
  getCheck: (id: number) => request<CheckDetail>(`/api/checks/${id}`),
  updateCheck: (id: number, body: CheckInput) =>
    request<Check>(`/api/checks/${id}`, { method: "PUT", body: JSON.stringify(body) }),
  deleteCheck: (id: number) =>
    request<{ status: string }>(`/api/checks/${id}`, { method: "DELETE" }),
  listAgents: () => request<Agent[]>("/api/agents"),
  getAgent: (id: number) => request<Agent>(`/api/agents/${id}`),
  createAgent: (body: AgentInput) =>
    request<Agent>("/api/agents", { method: "POST", body: JSON.stringify(body) }),
  updateAgent: (id: number, body: AgentInput) =>
    request<Agent>(`/api/agents/${id}`, { method: "PATCH", body: JSON.stringify(body) }),
  rotateAgentToken: (id: number) =>
    request<Agent>(`/api/agents/${id}/rotate-token`, { method: "POST" }),
  deleteAgent: (id: number) =>
    request<{ status: string }>(`/api/agents/${id}`, { method: "DELETE" }),
};
