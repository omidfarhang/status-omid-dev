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

export type PublicDayCell = {
  date: string;
  status: "operational" | "incident" | "no_data" | string;
  uptime_pct?: number;
  incident_count?: number;
};

export type PublicComponent = {
  id: number;
  name: string;
  status: string;
  state: string;
  day_strip: PublicDayCell[];
};

export type PublicIncident = {
  id: number;
  check_id: number;
  check_name: string;
  status: string;
  opened_at: string;
  resolved_at?: string | null;
  summary?: string;
  updates: IncidentUpdate[];
};

export type PublicStatus = {
  title: string;
  blurb: string;
  overall: string;
  overall_label: string;
  components: PublicComponent[];
  incidents: PublicIncident[];
  setup_needed?: boolean;
  message?: string;
};

export type StatusPageConfig = {
  title: string;
  blurb: string;
  check_ids: number[];
};

export type AgentStatusPageConfig = {
  enabled: boolean;
  listen_addr: string;
  title: string;
  blurb: string;
  check_ids: number[];
};

export type HistoryBucket = {
  bucket: string;
  uptime_pct: number;
  result_total: number;
  result_ok: number;
  incidents_opened: number;
};

export type Overview = {
  checks_up: number;
  checks_down: number;
  checks_warn?: number;
  checks_unknown: number;
  checks_maintenance: number;
  agents_online: number;
  agents_offline: number;
  top_problems: Check[];
  recent_incidents: Incident[];
  history?: HistoryBucket[];
  history_window?: string;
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
  duration_sec?: number;
  confirming_agents?: string[];
};

export type IncidentUpdate = {
  id: number;
  incident_id: number;
  status: string;
  message?: string;
  created_at: string;
};

export type IncidentDetail = Incident & {
  updates: IncidentUpdate[];
};

export type UptimeWindow = {
  window: string;
  uptime_pct: number;
  total: number;
  ok: number;
};

export type LatencyPoint = {
  checked_at: string;
  latency_ms: number;
  ok: boolean;
  agent_id?: number;
};

export type CheckStats = {
  uptime: UptimeWindow[];
  latency: LatencyPoint[];
  history?: HistoryBucket[];
  history_window?: string;
};

export type CheckDetail = {
  check: Check;
  runtimes: CheckRuntime[];
  results: Result[];
  incidents: Incident[];
  stats?: CheckStats;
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

export type AlertChannel = {
  id: number;
  type: string;
  name: string;
  config_json: string;
  created_at: string;
};

export type AlertRule = {
  id: number;
  name: string;
  triggers: string[];
  channel_ids: number[];
  cooldown_sec: number;
  enabled: boolean;
  created_at: string;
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
  changePassword: (currentPassword: string, newPassword: string) =>
    request<{ status: string }>("/api/me/password", {
      method: "POST",
      body: JSON.stringify({ current_password: currentPassword, new_password: newPassword }),
    }),
  publicStatus: () => request<PublicStatus>("/api/public/status"),
  getStatusPage: () => request<StatusPageConfig>("/api/status-page"),
  putStatusPage: (body: StatusPageConfig) =>
    request<StatusPageConfig>("/api/status-page", { method: "PUT", body: JSON.stringify(body) }),
  overview: (window = "7d") => request<Overview>(`/api/overview?window=${encodeURIComponent(window)}`),
  settings: () => request<Record<string, string>>("/api/settings"),
  patchSettings: (body: { public_url?: string; retention_days?: number; theme?: string }) =>
    request<Record<string, string>>("/api/settings", {
      method: "PATCH",
      body: JSON.stringify(body),
    }),
  listChecks: (params?: { state?: string; type?: string; agent_id?: number }) => {
    const q = new URLSearchParams();
    if (params?.state) q.set("state", params.state);
    if (params?.type) q.set("type", params.type);
    if (params?.agent_id) q.set("agent_id", String(params.agent_id));
    const qs = q.toString();
    return request<Check[]>(`/api/checks${qs ? `?${qs}` : ""}`);
  },
  createCheck: (body: CheckInput) =>
    request<Check>("/api/checks", { method: "POST", body: JSON.stringify(body) }),
  getCheck: (id: number, window = "7d") =>
    request<CheckDetail>(`/api/checks/${id}?window=${encodeURIComponent(window)}`),
  updateCheck: (id: number, body: CheckInput) =>
    request<Check>(`/api/checks/${id}`, { method: "PUT", body: JSON.stringify(body) }),
  deleteCheck: (id: number) =>
    request<{ status: string }>(`/api/checks/${id}`, { method: "DELETE" }),
  muteCheck: (id: number, muteUntil: string) =>
    request<CheckDetail>(`/api/checks/${id}/mute`, {
      method: "POST",
      body: JSON.stringify({ mute_until: muteUntil }),
    }),
  unmuteCheck: (id: number) =>
    request<CheckDetail>(`/api/checks/${id}/mute`, { method: "DELETE" }),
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
  getAgentStatusPage: (id: number) =>
    request<AgentStatusPageConfig>(`/api/agents/${id}/status-page`),
  putAgentStatusPage: (id: number, body: AgentStatusPageConfig) =>
    request<AgentStatusPageConfig>(`/api/agents/${id}/status-page`, {
      method: "PUT",
      body: JSON.stringify(body),
    }),
  listIncidents: (params?: { status?: string; check_id?: number; agent_id?: number }) => {
    const q = new URLSearchParams();
    if (params?.status) q.set("status", params.status);
    if (params?.check_id) q.set("check_id", String(params.check_id));
    if (params?.agent_id) q.set("agent_id", String(params.agent_id));
    const qs = q.toString();
    return request<Incident[]>(`/api/incidents${qs ? `?${qs}` : ""}`);
  },
  getIncident: (id: number) => request<IncidentDetail>(`/api/incidents/${id}`),
  postIncidentUpdate: (id: number, body: { status: string; message?: string }) =>
    request<IncidentUpdate>(`/api/incidents/${id}/updates`, {
      method: "POST",
      body: JSON.stringify(body),
    }),
  listAlertChannels: () => request<AlertChannel[]>("/api/alerts/channels"),
  createAlertChannel: (body: { type: string; name: string; config: Record<string, unknown> }) =>
    request<AlertChannel>("/api/alerts/channels", { method: "POST", body: JSON.stringify(body) }),
  updateAlertChannel: (
    id: number,
    body: { type: string; name: string; config: Record<string, unknown> },
  ) =>
    request<AlertChannel>(`/api/alerts/channels/${id}`, {
      method: "PUT",
      body: JSON.stringify(body),
    }),
  deleteAlertChannel: (id: number) =>
    request<{ status: string }>(`/api/alerts/channels/${id}`, { method: "DELETE" }),
  listAlertRules: () => request<AlertRule[]>("/api/alerts/rules"),
  createAlertRule: (body: {
    name: string;
    triggers: string[];
    channel_ids: number[];
    cooldown_sec: number;
    enabled: boolean;
  }) => request<AlertRule>("/api/alerts/rules", { method: "POST", body: JSON.stringify(body) }),
  updateAlertRule: (
    id: number,
    body: {
      name: string;
      triggers: string[];
      channel_ids: number[];
      cooldown_sec: number;
      enabled: boolean;
    },
  ) =>
    request<AlertRule>(`/api/alerts/rules/${id}`, { method: "PUT", body: JSON.stringify(body) }),
  deleteAlertRule: (id: number) =>
    request<{ status: string }>(`/api/alerts/rules/${id}`, { method: "DELETE" }),
};
