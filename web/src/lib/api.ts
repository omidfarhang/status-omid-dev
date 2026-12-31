import { browserTimeZone } from "./timezone";

export type Page<T> = {
  items: T[];
  total: number;
  limit: number;
  offset: number;
};

export type User = {
  id: number;
  username: string;
  theme: string;
  timezone?: string;
  role: "admin" | "viewer" | string;
  email: string;
  display_name: string;
  auth_provider: string;
  external_subject?: string;
  disabled: boolean;
  has_password: boolean;
  totp_enabled?: boolean;
  passkey_count?: number;
  team_ids?: number[];
  created_at: string;
};

export type MeResponse = {
  user?: User;
  needs_setup: boolean;
  authenticated: boolean;
  mfa_required?: boolean;
  mfa_token?: string;
  mfa_methods?: string[];
};

export type MFAStatus = {
  eligible: boolean;
  totp_enabled: boolean;
  webauthn_credentials: { id: number; name: string; created_at: string }[];
  recovery_codes_left: number;
  required: boolean;
};

export type TOTPBeginResult = {
  secret: string;
  otpauth_url: string;
  qr_data_url: string;
};

export type WebAuthnBeginResult = {
  session_id: string;
  publicKey: Record<string, unknown>;
};

export type Team = {
  id: number;
  name: string;
  description: string;
  member_ids?: number[];
  created_at: string;
};

export type SSOPublicStatus = {
  local_login_enabled: boolean;
  oidc_enabled: boolean;
  saml_enabled: boolean;
  default_role?: string;
};

export type SSOConfig = {
  local_login_enabled: boolean;
  default_role: string;
  oidc: {
    enabled: boolean;
    issuer: string;
    client_id: string;
    client_secret: string;
    scopes: string[];
  };
  saml: {
    enabled: boolean;
    idp_metadata_url: string;
    idp_metadata_xml: string;
    sp_entity_id: string;
    sp_certificate_pem?: string;
    sp_private_key_pem?: string;
  };
};

export type PublicDayCell = {
  date: string;
  status: "operational" | "degraded" | "incident" | "no_data" | string;
  uptime_pct?: number;
  incident_count?: number;
};

export type PublicAgentView = {
  id: number;
  name: string;
  status: string;
  state: string;
  day_strip: PublicDayCell[];
};

export type PublicLocationCheck = {
  id: number;
  name: string;
  status: string;
  state: string;
  day_strip: PublicDayCell[];
};

export type PublicLocation = {
  id: number;
  name: string;
  status: string;
  state: string;
  checks: PublicLocationCheck[];
};

export type PublicComponent = {
  id: number;
  name: string;
  status: string;
  state: string;
  group_id?: string;
  day_strip: PublicDayCell[];
  agents?: PublicAgentView[];
};

export type IncidentSeverity = "minor" | "major";

export type CheckFailureScope = {
  locations: string[];
  assigned_count: number;
};

export function displayedIncidentSeverity(incident: { status: string; severity: IncidentSeverity; peak_severity: IncidentSeverity }): IncidentSeverity {
  return (incident.status === "resolved" ? incident.peak_severity : incident.severity) ?? "major";
}

export type PublicIncident = {
  id: number;
  check_id: number;
  check_name: string;
  status: string;
  severity: IncidentSeverity;
  peak_severity: IncidentSeverity;
  opened_at: string;
  resolved_at?: string | null;
  summary?: string;
  description?: string;
  failure_scope?: CheckFailureScope;
  updates: IncidentUpdate[];
};

export type PublicMaintenanceWindow = {
  id: number;
  title: string;
  description?: string;
  starts_at: string;
  ends_at: string;
  timezone: string;
  recurrence?: string;
  active: boolean;
  check_ids: number[];
  check_names?: string[];
};

export type PublicHistory = {
  title: string;
  logo_url: string;
  favicon_url: string;
  refresh_interval_sec: number;
  total_days: number;
  offset: number;
  days: {
    date: string;
    total: number;
    events: ({ incident: PublicIncident } | { maintenance: PublicMaintenanceWindow })[];
  }[];
  active_incidents?: PublicIncident[];
  scheduled_maintenance?: PublicMaintenanceWindow[];
};

export type StatusPageGroup = {
  id: string;
  name: string;
  check_ids: number[];
  compare_agents: boolean;
};

export type StatusPageSettings = {
  refresh_interval_sec: number;
  default_interval: string;
  allowed_intervals: string[];
  default_window: string;
  allowed_windows: string[];
  groups: StatusPageGroup[];
};

export type PublicStatusViewSettings = {
  refresh_interval_sec: number;
  default_interval: string;
  allowed_intervals: string[];
  default_window: string;
  allowed_windows: string[];
  groups: StatusPageGroup[];
  retention_days?: number;
};

export type PublicStatus = {
  id?: number;
  slug?: string;
  title: string;
  blurb: string;
  brand_name?: string;
  logo_url?: string;
  favicon_url?: string;
  overall: string;
  overall_label: string;
  components: PublicComponent[];
  locations?: PublicLocation[];
  incidents: PublicIncident[];
  scheduled_maintenance?: PublicMaintenanceWindow[];
  past_maintenance?: PublicMaintenanceWindow[];
  setup_needed?: boolean;
  message?: string;
  settings: PublicStatusViewSettings;
  interval: string;
  window: string;
  end: string;
  generated_at: string;
};

export type MaintenanceWindow = {
  id: number;
  title: string;
  description: string;
  starts_at: string;
  ends_at: string;
  timezone: string;
  recurrence: string;
  recurrence_until?: string | null;
  enabled: boolean;
  created_at: string;
  check_ids: number[];
  active?: boolean;
};

export type MaintenanceWindowInput = {
  title: string;
  description: string;
  starts_at: string;
  ends_at: string;
  timezone: string;
  recurrence: string;
  recurrence_until?: string | null;
  enabled: boolean;
  check_ids: number[];
};

export type StatusPageConfig = {
  id: number;
  slug: string;
  title: string;
  blurb: string;
  is_default: boolean;
  custom_host?: string;
  logo_url?: string;
  favicon_url?: string;
  check_ids: number[];
  settings: StatusPageSettings;
};

export type StatusPageInput = {
  slug: string;
  title: string;
  blurb: string;
  is_default: boolean;
  custom_host?: string;
  logo_url?: string;
  favicon_url?: string;
  check_ids: number[];
  settings: StatusPageSettings;
};

export type AgentStatusPageConfig = {
  enabled: boolean;
  listen_addr: string;
  title: string;
  blurb: string;
  brand_name?: string;
  logo_url?: string;
  favicon_url?: string;
  check_ids: number[];
  refresh_interval_sec: number;
  default_interval: string;
  allowed_intervals: string[];
  default_window: string;
  allowed_windows: string[];
};

export type InstanceBranding = {
  brand_name: string;
  logo_url: string;
  favicon_url: string;
};

export const STATUS_INTERVALS = ["realtime", "1m", "5m", "15m", "1h", "1d"] as const;
export const STATUS_WINDOWS = ["1h", "3h", "6h", "12h", "24h", "7d", "30d", "90d"] as const;

/** Max lookback per history interval (mirrors server maxWindowForInterval). */
export const STATUS_INTERVAL_MAX_WINDOW_MS: Record<string, number> = {
  realtime: 24 * 3600_000,
  "1m": 24 * 3600_000,
  "5m": 7 * 24 * 3600_000,
  "15m": 30 * 24 * 3600_000,
  "1h": 30 * 24 * 3600_000,
  "1d": 90 * 24 * 3600_000,
};

export const STATUS_WINDOW_MS: Record<(typeof STATUS_WINDOWS)[number], number> = {
  "1h": 3600_000,
  "3h": 3 * 3600_000,
  "6h": 6 * 3600_000,
  "12h": 12 * 3600_000,
  "24h": 24 * 3600_000,
  "7d": 7 * 24 * 3600_000,
  "30d": 30 * 24 * 3600_000,
  "90d": 90 * 24 * 3600_000,
};

export function statusWindowMs(window: string): number {
  if (window === "1y") return 365 * 24 * 3600_000;
  return STATUS_WINDOW_MS[window as keyof typeof STATUS_WINDOW_MS] ?? 24 * 3600_000;
}

function orderIndex(order: readonly string[], value: string): number {
  const i = order.indexOf(value);
  return i >= 0 ? i : order.length;
}

/** Sort intervals finest → coarsest (canonical catalog order). */
export function sortStatusIntervals(values: string[]): string[] {
  return [...values].sort((a, b) => orderIndex(STATUS_INTERVALS, a) - orderIndex(STATUS_INTERVALS, b));
}

/** Sort windows shortest → longest (canonical catalog order). */
export function sortStatusWindows(values: string[]): string[] {
  return [...values].sort((a, b) => orderIndex(STATUS_WINDOWS, a) - orderIndex(STATUS_WINDOWS, b));
}

/** Windows from an allowlist that fit under the interval's max span. */
export function windowsForInterval(allowedWindows: string[], interval: string): string[] {
  const maxMs = STATUS_INTERVAL_MAX_WINDOW_MS[interval] ?? 90 * 24 * 3600_000;
  return sortStatusWindows(allowedWindows.filter((w) => statusWindowMs(w) <= maxMs));
}

/** Nearest allowed window at or below maxMs (prefer closest duration). */
export function nearestWindowUnderMax(allowedWindows: string[], maxMs: number, preferred?: string): string {
  const fit = allowedWindows
    .map((w) => ({ w, ms: statusWindowMs(w) }))
    .filter((x) => x.ms <= maxMs)
    .sort((a, b) => a.ms - b.ms);
  if (fit.length === 0) {
    return preferred || allowedWindows[0] || "24h";
  }
  if (preferred) {
    const prefMs = statusWindowMs(preferred);
    if (prefMs <= maxMs && allowedWindows.includes(preferred)) return preferred;
  }
  // Closest to max without exceeding.
  return fit.reduce((best, cur) => (cur.ms > best.ms ? cur : best)).w;
}

export const ADMIN_STATS_WINDOWS = ["1h", "3h", "6h", "24h", "7d", "30d", "90d", "1y"] as const;
export const DEFAULT_OVERVIEW_WINDOW = "30d";

export function defaultStatusPageSettings(): StatusPageSettings {
  return {
    refresh_interval_sec: 30,
    default_interval: "1d",
    allowed_intervals: ["1d"],
    default_window: "90d",
    allowed_windows: ["90d"],
    groups: [],
  };
}

export type HistoryBucket = {
  start?: string;
  bucket: string;
  uptime_pct: number;
  result_total: number;
  result_ok: number;
  incidents_opened: number;
};

export type Overview = {
  problems: Record<number, { locations: number; failing: number; agent?: string; message?: string; checked_at?: string }>;
  offline_agents: { id: number; name: string; last_seen?: string; uncovered: number }[];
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

export type AgentControlDirection = "main_to_agent" | "agent_to_main";

export type AgentHealthUsage = { used_bytes: number; total_bytes?: number };
export type AgentHealthSettings = {
  dns_name: string;
  dns_resolver?: string;
  dns_fail_threshold?: number;
  https_fail_threshold?: number;
  https_url: string;
  gateway: string;
  scope: "" | "host" | "container";
  filesystems: string[];
};
export type AgentHealthSample = {
  sampled_at: string;
  dns?: boolean;
  dns_name?: string;
  dns_resolvers?: string[];
  dns_upstreams?: string[];
  host_dns_resolvers?: string[];
  https?: boolean;
  https_host?: string;
  gateway?: boolean;
  gateway_address?: string;
  gateway_ipv6?: boolean;
  gateway_ipv6_address?: string;
  dns_latency_ms?: number;
  https_latency_ms?: number;
  gateway_latency_ms?: number;
  gateway_ipv6_latency_ms?: number;
  dns_failure?: string;
  https_failure?: string;
  https_status?: number;
  gateway_failure?: string;
  gateway_ipv6_failure?: string;
  scope?: "host" | "container";
  cpu?: boolean;
  cpu_percent?: number;
  cpu_pressure?: number;
  memory?: boolean;
  memory_pressure?: number;
  ram?: AgentHealthUsage;
  swap?: AgentHealthUsage;
  disks?: { path: string; low: boolean; usage?: AgentHealthUsage; available_bytes?: number }[];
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
  control_direction: AgentControlDirection;
  control_address?: string | null;
  config_version: number;
  team_id?: number | null;
  created_at: string;
  assigned_check_ids?: number[];
  health?: AgentHealthSample;
  health_stale?: boolean;
  health_history?: AgentHealthSample[];
  /** Plaintext enrollment token; present only on create/rotate responses. */
  token?: string;
  /** Main build version used for outdated detection. */
  expected_version?: string;
  /** True when a remote agent's reported version is behind expected_version. */
  outdated?: boolean;
};

export type AgentInput = {
  name: string;
  labels_json: string;
  probe_address?: string | null;
  control_direction?: AgentControlDirection;
  control_address?: string | null;
  team_id?: number | null;
  clear_team?: boolean;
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
  incident_logging_enabled: boolean;
  mute_until?: string | null;
  state: string;
  team_id?: number | null;
  created_at: string;
  agent_ids?: number[];
  status_strip?: PublicDayCell[];
};

/** Mini status-strip windows on the admin checks list (default 60m). */
export const CHECK_LIST_WINDOWS = ["60m", "6h", "24h", "7d", "30d"] as const;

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
  severity: IncidentSeverity;
  peak_severity: IncidentSeverity;
  opened_at: string;
  resolved_at?: string | null;
  summary?: string;
  failure_scope?: CheckFailureScope;
  duration_sec?: number;
  confirming_agents?: string[];
  latest_update?: IncidentUpdate;
};

export type IncidentUpdate = {
  id: number;
  incident_id: number;
  status: string;
  severity?: IncidentSeverity;
  message?: string;
  created_at: string;
  automatic?: boolean;
};

type IncidentUpdateInput = { status: string; message?: string };

export type IncidentDetail = Incident & {
  description?: string;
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
  message?: string;
};

export type CheckLocationStats = {
  agent_id: number;
  agent_name: string;
  history: HistoryBucket[];
  latency?: LatencyPoint[];
};

export type MonitoringRange = { window: string; end: string; from: string; to: string };

export type MonitoringPageData = Page<MonitoringRow> & {
  range_start: string;
  range_end: string;
  retention_days: number;
};

export type MonitoringRow = {
  failed_probes: number;
  check_peak_ms: number;
  last_probe_at: string | null;
  check_id: number;
  check_name: string;
  agent_id: number;
  agent_name: string;
  state: string;
  uptime_pct: number | null;
  latest_ms: number | null;
  average_ms: number | null;
};

export type CheckStats = {
  uptime: UptimeWindow[];
  latency: LatencyPoint[];
  history?: HistoryBucket[];
  history_window?: string;
  range_start?: string;
  range_end?: string;
  locations?: CheckLocationStats[];
};

export type CheckDetail = {
  retention_days?: number;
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
  incident_logging_enabled: boolean;
  agent_ids: number[];
  team_id?: number | null;
  clear_team?: boolean;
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
  agent_id?: number;
  name: string;
  triggers: string[];
  channel_ids: number[];
  cooldown_sec: number;
  enabled: boolean;
  created_at: string;
};

export type AlertEvent = {
  id: number;
  status: string;
  detail?: string;
  created_at: string;
  rule_id?: number;
  channel_id?: number;
  rule_name?: string;
  channel_name?: string;
  trigger?: string;
  check_id?: number;
};

const CSRF_COOKIE = "status_csrf";

function readCookie(name: string): string | null {
  if (typeof document === "undefined") return null;
  const prefix = `${name}=`;
  for (const part of document.cookie.split(";")) {
    const trimmed = part.trim();
    if (trimmed.startsWith(prefix)) {
      return decodeURIComponent(trimmed.slice(prefix.length));
    }
  }
  return null;
}

function isMutatingMethod(method: string): boolean {
  switch (method.toUpperCase()) {
    case "POST":
    case "PUT":
    case "PATCH":
    case "DELETE":
      return true;
    default:
      return false;
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const headers = new Headers(init?.headers);
  if (!headers.has("Content-Type") && !(init?.body instanceof FormData)) {
    headers.set("Content-Type", "application/json");
  }
  const method = init?.method ?? "GET";
  if (isMutatingMethod(method) && !headers.has("X-CSRF-Token")) {
    const csrf = readCookie(CSRF_COOKIE);
    if (csrf) {
      headers.set("X-CSRF-Token", csrf);
    }
  }
  const res = await fetch(path, {
    credentials: "include",
    ...init,
    headers,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    const msg = typeof data?.error === "string" ? data.error : res.statusText;
    throw new Error(msg || "request failed");
  }
  return data as T;
}

export const api = {
  monitoring: (params: URLSearchParams, signal: AbortSignal) =>
    request<MonitoringPageData>(`/api/monitoring?${params}`, { signal }),
  monitoringHistory: (checkId: number, agentId: number, range: MonitoringRange, timezone: string, signal: AbortSignal) =>
    request<CheckStats>(`/api/monitoring?${new URLSearchParams({
      check_id: String(checkId), agent_id: String(agentId), ...range, history: "1", timezone,
    })}`, { signal }),
  me: () => request<MeResponse>("/api/me"),
  setupStatus: () =>
    request<{ needs_setup: boolean; setup_token_required: boolean }>("/api/setup"),
  setup: (username: string, password: string, setupToken?: string) =>
    request<MeResponse>("/api/setup", {
      method: "POST",
      body: JSON.stringify({
        username,
        password,
        ...(setupToken ? { setup_token: setupToken } : {}),
      }),
    }),
  login: (username: string, password: string) =>
    request<MeResponse>("/api/login", {
      method: "POST",
      body: JSON.stringify({ username, password }),
    }),
  loginMfaTotp: (mfaToken: string, code: string) =>
    request<MeResponse>("/api/login/mfa/totp", {
      method: "POST",
      body: JSON.stringify({ mfa_token: mfaToken, code }),
    }),
  loginMfaWebAuthnBegin: (mfaToken: string) =>
    request<WebAuthnBeginResult>("/api/login/mfa/webauthn/begin", {
      method: "POST",
      body: JSON.stringify({ mfa_token: mfaToken }),
    }),
  loginMfaWebAuthnFinish: (mfaToken: string, sessionId: string, credential: unknown) =>
    request<MeResponse>("/api/login/mfa/webauthn/finish", {
      method: "POST",
      body: JSON.stringify({ mfa_token: mfaToken, session_id: sessionId, credential }),
    }),
  logout: () => request<{ status: string }>("/api/logout", { method: "POST" }),
  ssoStatus: () => request<SSOPublicStatus>("/api/auth/sso"),
  getSSOConfig: () => request<SSOConfig>("/api/settings/sso"),
  putSSOConfig: (body: SSOConfig) =>
    request<SSOConfig>("/api/settings/sso", { method: "PUT", body: JSON.stringify(body) }),
  listUsers: (params?: { limit?: number; offset?: number }) => {
    const q = new URLSearchParams();
    if (params?.limit != null) q.set("limit", String(params.limit));
    if (params?.offset != null) q.set("offset", String(params.offset));
    const qs = q.toString();
    return request<Page<User>>(`/api/users${qs ? `?${qs}` : ""}`);
  },
  getUser: (id: number) => request<User>(`/api/users/${id}`),
  createUser: (body: {
    username: string;
    password: string;
    role: string;
    email?: string;
    display_name?: string;
  }) => request<User>("/api/users", { method: "POST", body: JSON.stringify(body) }),
  updateUser: (
    id: number,
    body: {
      username?: string;
      role?: string;
      email?: string;
      display_name?: string;
      disabled?: boolean;
      password?: string;
    },
  ) => request<User>(`/api/users/${id}`, { method: "PATCH", body: JSON.stringify(body) }),
  deleteUser: (id: number) =>
    request<{ status: string }>(`/api/users/${id}`, { method: "DELETE" }),
  listTeams: (params?: { limit?: number; offset?: number }) => {
    const q = new URLSearchParams();
    if (params?.limit != null) q.set("limit", String(params.limit));
    if (params?.offset != null) q.set("offset", String(params.offset));
    const qs = q.toString();
    return request<Page<Team>>(`/api/teams${qs ? `?${qs}` : ""}`);
  },
  createTeam: (body: { name: string; description?: string; member_ids?: number[] }) =>
    request<Team>("/api/teams", { method: "POST", body: JSON.stringify(body) }),
  updateTeam: (
    id: number,
    body: { name: string; description?: string; member_ids?: number[] },
  ) => request<Team>(`/api/teams/${id}`, { method: "PATCH", body: JSON.stringify(body) }),
  deleteTeam: (id: number) =>
    request<{ status: string }>(`/api/teams/${id}`, { method: "DELETE" }),
  updateMe: (body: { display_name?: string; email?: string }) =>
    request<User>("/api/me", { method: "PATCH", body: JSON.stringify(body) }),
  changePassword: (currentPassword: string, newPassword: string) =>
    request<{ status: string }>("/api/me/password", {
      method: "POST",
      body: JSON.stringify({ current_password: currentPassword, new_password: newPassword }),
    }),
  getMfaStatus: () => request<MFAStatus>("/api/me/2fa"),
  totpBegin: () => request<TOTPBeginResult>("/api/me/2fa/totp/begin", { method: "POST" }),
  totpConfirm: (code: string) =>
    request<{ status: string; recovery_codes: string[] }>("/api/me/2fa/totp/confirm", {
      method: "POST",
      body: JSON.stringify({ code }),
    }),
  totpDisable: (password: string) =>
    request<{ status: string }>("/api/me/2fa/totp/disable", {
      method: "POST",
      body: JSON.stringify({ password }),
    }),
  regenerateRecoveryCodes: (password: string) =>
    request<{ status: string; recovery_codes: string[] }>("/api/me/2fa/recovery-codes", {
      method: "POST",
      body: JSON.stringify({ password }),
    }),
  webauthnRegisterBegin: () =>
    request<WebAuthnBeginResult>("/api/me/2fa/webauthn/register/begin", { method: "POST" }),
  webauthnRegisterFinish: (sessionId: string, name: string, credential: unknown) =>
    request<{ status: string; id: number; recovery_codes?: string[] }>(
      "/api/me/2fa/webauthn/register/finish",
      {
        method: "POST",
        body: JSON.stringify({ session_id: sessionId, name, credential }),
      },
    ),
  webauthnDelete: (id: number, password: string) =>
    request<{ status: string }>(`/api/me/2fa/webauthn/${id}/delete`, {
      method: "POST",
      body: JSON.stringify({ password }),
    }),
  publicStatus: (params?: { interval?: string; window?: string; end?: string; slug?: string; group?: string; includeEvents?: boolean }) => {
    const q = new URLSearchParams({ timezone: browserTimeZone });
    if (params?.interval) q.set("interval", params.interval);
    if (params?.window) q.set("window", params.window);
    if (params?.end) q.set("end", params.end);
    if (params?.group) q.set("group", params.group);
    if (params?.includeEvents === false) q.set("include_events", "false");
    const qs = q.toString();
    const slug = params?.slug?.trim();
    const path = slug
      ? `/api/public/status/${encodeURIComponent(slug)}`
      : "/api/public/status";
    return request<PublicStatus>(`${path}${qs ? `?${qs}` : ""}`, { signal: AbortSignal.timeout(15_000) });
  },
  publicHistory: (params: { slug?: string; date?: string; offset?: string; preview?: boolean }) => {
    const query = new URLSearchParams({ timezone: browserTimeZone });
    if (params.date) query.set("date", params.date);
    if (params.offset) query.set("offset", params.offset);
    if (params.preview) query.set("preview", "true");
    const path = params.slug ? `/api/public/history/${encodeURIComponent(params.slug)}` : "/api/public/history";
    return request<PublicHistory>(query.size ? `${path}?${query}` : path, { signal: AbortSignal.timeout(15_000) });
  },
  publicIncident: (id: string, slug?: string) => {
    const query = slug ? `?slug=${encodeURIComponent(slug)}` : "";
    return request<{ title: string; logo_url: string; favicon_url: string; incident: PublicIncident }>(
      `/api/public/incident/${encodeURIComponent(id)}${query}`,
      { signal: AbortSignal.timeout(15_000) },
    );
  },
  getStatusPage: () => request<StatusPageConfig>("/api/status-page"),
  putStatusPage: (body: StatusPageInput) =>
    request<StatusPageConfig>("/api/status-page", { method: "PUT", body: JSON.stringify(body) }),
  listStatusPages: (params?: { limit?: number; offset?: number }) => {
    const q = new URLSearchParams();
    if (params?.limit != null) q.set("limit", String(params.limit));
    if (params?.offset != null) q.set("offset", String(params.offset));
    const qs = q.toString();
    return request<Page<StatusPageConfig>>(`/api/status-pages${qs ? `?${qs}` : ""}`);
  },
  getStatusPageById: (id: number) => request<StatusPageConfig>(`/api/status-pages/${id}`),
  createStatusPage: (body: StatusPageInput) =>
    request<StatusPageConfig>("/api/status-pages", { method: "POST", body: JSON.stringify(body) }),
  updateStatusPage: (id: number, body: StatusPageInput) =>
    request<StatusPageConfig>(`/api/status-pages/${id}`, {
      method: "PUT",
      body: JSON.stringify(body),
    }),
  deleteStatusPage: (id: number) =>
    request<{ status: string }>(`/api/status-pages/${id}`, { method: "DELETE" }),
  overview: (window = DEFAULT_OVERVIEW_WINDOW) =>
    request<Overview>(`/api/overview?${new URLSearchParams({ window, timezone: browserTimeZone })}`),
  settings: () => request<Record<string, string>>("/api/settings"),
  publicBranding: () => request<InstanceBranding>("/api/public/branding"),
  patchSettings: (body: {
    public_url?: string;
    retention_days?: number;
    theme?: string;
    timezone?: string;
    brand_name?: string;
    logo_url?: string;
    favicon_url?: string;
  }) =>
    request<Record<string, string>>("/api/settings", {
      method: "PATCH",
      body: JSON.stringify(body),
    }),
  uploadMedia: (file: File) => {
    const body = new FormData();
    body.append("file", file);
    return request<{ url: string }>("/api/media", { method: "POST", body });
  },
  listChecks: (params?: {
    state?: string;
    type?: string;
    agent_id?: number;
    window?: string;
    limit?: number;
    offset?: number;
  }) => {
    const q = new URLSearchParams();
    q.set("timezone", browserTimeZone);
    if (params?.state) q.set("state", params.state);
    if (params?.type) q.set("type", params.type);
    if (params?.agent_id) q.set("agent_id", String(params.agent_id));
    if (params?.window) q.set("window", params.window);
    if (params?.limit != null) q.set("limit", String(params.limit));
    if (params?.offset != null) q.set("offset", String(params.offset));
    const qs = q.toString();
    return request<Page<Check>>(`/api/checks${qs ? `?${qs}` : ""}`);
  },
  createCheck: (body: CheckInput) =>
    request<Check>("/api/checks", { method: "POST", body: JSON.stringify(body) }),
  getCheck: (
    id: number,
    window = "24h",
    range?: { from?: string; to?: string; end?: string },
  ) => {
    const q = new URLSearchParams();
    q.set("timezone", browserTimeZone);
    if (range?.from && range?.to) {
      q.set("from", range.from);
      q.set("to", range.to);
      q.set("window", "custom");
    } else {
      q.set("window", window);
      if (range?.end) q.set("end", range.end);
    }
    return request<CheckDetail>(`/api/checks/${id}?${q.toString()}`);
  },
  updateCheck: (id: number, body: CheckInput) =>
    request<Check>(`/api/checks/${id}`, { method: "PUT", body: JSON.stringify(body) }),
  deleteCheck: (id: number) =>
    request<{ status: string }>(`/api/checks/${id}`, { method: "DELETE" }),
  setCheckAssignments: (id: number, agentIds: number[]) =>
    request<Check>(`/api/checks/${id}/assignments`, {
      method: "PUT",
      body: JSON.stringify({ agent_ids: agentIds }),
    }),
  muteCheck: (id: number, muteUntil: string) =>
    request<CheckDetail>(`/api/checks/${id}/mute`, {
      method: "POST",
      body: JSON.stringify({ mute_until: muteUntil }),
    }),
  unmuteCheck: (id: number) =>
    request<CheckDetail>(`/api/checks/${id}/mute`, { method: "DELETE" }),
  listAgents: (params?: { limit?: number; offset?: number; health?: boolean; status?: string }) => {
    const q = new URLSearchParams();
    if (params?.status) q.set("status", params.status);
    if (params?.limit != null) q.set("limit", String(params.limit));
    if (params?.offset != null) q.set("offset", String(params.offset));
    if (params?.health) q.set("health", "1");
    const qs = q.toString();
    return request<Page<Agent>>(`/api/agents${qs ? `?${qs}` : ""}`);
  },
  getAgent: (id: number, health = false, history?: "24h" | number) =>
    request<Agent>(`/api/agents/${id}${health ? "?health=1" : ""}${
      history === "24h" ? "&health_window=24h" : history == null ? "" : `&health_since=${history}`
    }`),
  getAgentHealthSettings: (id: number) =>
    request<AgentHealthSettings | null>(`/api/agents/${id}/health-settings`),
  updateAgentHealthSettings: (id: number, settings: AgentHealthSettings) =>
    request<AgentHealthSettings>(`/api/agents/${id}/health-settings`, {
      method: "PUT",
      body: JSON.stringify(settings),
    }),
  createAgent: (body: AgentInput) =>
    request<Agent>("/api/agents", { method: "POST", body: JSON.stringify(body) }),
  updateAgent: (id: number, body: AgentInput) =>
    request<Agent>(`/api/agents/${id}`, { method: "PATCH", body: JSON.stringify(body) }),
  setAgentAssignments: (id: number, checkIds: number[]) =>
    request<Agent>(`/api/agents/${id}/assignments`, {
      method: "PUT",
      body: JSON.stringify({ check_ids: checkIds }),
    }),
  bulkAssignments: (body: { check_ids: number[]; agent_ids: number[]; op: "assign" | "detach" }) =>
    request<{ status: string }>("/api/assignments", {
      method: "POST",
      body: JSON.stringify(body),
    }),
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
  listIncidents: (params?: {
    opened_at?: string;
    interval?: string;
    from?: string;
    through?: string;
    severity?: string;
    agent_match?: string;
    status?: string;
    check_id?: number;
    agent_id?: number;
    limit?: number;
    offset?: number;
  }) => {
    const q = new URLSearchParams();
    if (params?.status) q.set("status", params.status);
    q.set("timezone", browserTimeZone);
    q.set("open_first", "true");
    q.set("latest_update", "true");
    if (params?.from) q.set("from", params.from);
    if (params?.through) q.set("through", params.through);
    if (params?.severity) q.set("severity", params.severity);
    if (params?.agent_id && params.agent_match) q.set("agent_match", params.agent_match);
    if (params?.opened_at && params.interval) {
      q.set("opened_at", params.opened_at);
      q.set("interval", params.interval);
    }
    if (params?.check_id) q.set("check_id", String(params.check_id));
    if (params?.agent_id) q.set("agent_id", String(params.agent_id));
    if (params?.limit != null) q.set("limit", String(params.limit));
    if (params?.offset != null) q.set("offset", String(params.offset));
    const qs = q.toString();
    return request<Page<Incident>>(`/api/incidents?${qs}`, { signal: AbortSignal.timeout(15_000) });
  },
  getIncident: (id: number) => request<IncidentDetail>(`/api/incidents/${id}`),
  putIncidentDescription: (id: number, description: string) =>
    request<{ description: string }>(`/api/incidents/${id}/description`, {
      method: "PUT",
      body: JSON.stringify({ description }),
    }),
  postIncidentUpdate: (id: number, body: IncidentUpdateInput) =>
    request<IncidentUpdate>(`/api/incidents/${id}/updates`, {
      method: "POST",
      body: JSON.stringify(body),
    }),
  editIncidentUpdate: (id: number, updateId: number, body: IncidentUpdateInput) =>
    request<IncidentUpdate>(`/api/incidents/${id}/updates/${updateId}`, {
      method: "PUT",
      body: JSON.stringify(body),
    }),
  deleteIncidentUpdate: (id: number, updateId: number) =>
    request<void>(`/api/incidents/${id}/updates/${updateId}`, { method: "DELETE" }),
  listAlertChannels: (params?: { limit?: number; offset?: number }) => {
    const q = new URLSearchParams();
    if (params?.limit != null) q.set("limit", String(params.limit));
    if (params?.offset != null) q.set("offset", String(params.offset));
    const qs = q.toString();
    return request<Page<AlertChannel>>(`/api/alerts/channels${qs ? `?${qs}` : ""}`);
  },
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
  testAlertChannel: (id: number) =>
    request<{ status: string; detail?: string }>(`/api/alerts/channels/${id}/test`, {
      method: "POST",
    }),
  listAlertRules: (params?: { limit?: number; offset?: number; agent_id?: number }) => {
    const q = new URLSearchParams();
    if (params?.agent_id != null) q.set("agent_id", String(params.agent_id));
    if (params?.limit != null) q.set("limit", String(params.limit));
    if (params?.offset != null) q.set("offset", String(params.offset));
    const qs = q.toString();
    return request<Page<AlertRule>>(`/api/alerts/rules${qs ? `?${qs}` : ""}`);
  },
  createAlertRule: (body: {
    agent_id?: number;
    name: string;
    triggers: string[];
    channel_ids: number[];
    cooldown_sec: number;
    enabled: boolean;
  }) => request<AlertRule>("/api/alerts/rules", { method: "POST", body: JSON.stringify(body) }),
  updateAlertRule: (
    id: number,
    body: {
      agent_id?: number;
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
  listAlertEvents: (params?: {
    limit?: number;
    offset?: number;
    status?: string;
    channel_id?: number;
    rule_id?: number;
  }) => {
    const q = new URLSearchParams();
    if (params?.limit != null) q.set("limit", String(params.limit));
    if (params?.offset != null) q.set("offset", String(params.offset));
    if (params?.status) q.set("status", params.status);
    if (params?.channel_id != null) q.set("channel_id", String(params.channel_id));
    if (params?.rule_id != null) q.set("rule_id", String(params.rule_id));
    const qs = q.toString();
    return request<Page<AlertEvent>>(`/api/alerts/events${qs ? `?${qs}` : ""}`);
  },
  listMaintenanceWindows: (params?: { limit?: number; offset?: number }) => {
    const q = new URLSearchParams();
    if (params?.limit != null) q.set("limit", String(params.limit));
    if (params?.offset != null) q.set("offset", String(params.offset));
    const qs = q.toString();
    return request<Page<MaintenanceWindow>>(`/api/maintenance-windows${qs ? `?${qs}` : ""}`);
  },
  getMaintenanceWindow: (id: number) =>
    request<MaintenanceWindow>(`/api/maintenance-windows/${id}`),
  createMaintenanceWindow: (body: MaintenanceWindowInput) =>
    request<MaintenanceWindow>("/api/maintenance-windows", {
      method: "POST",
      body: JSON.stringify(body),
    }),
  updateMaintenanceWindow: (id: number, body: MaintenanceWindowInput) =>
    request<MaintenanceWindow>(`/api/maintenance-windows/${id}`, {
      method: "PUT",
      body: JSON.stringify(body),
    }),
  deleteMaintenanceWindow: (id: number) =>
    request<{ status: string }>(`/api/maintenance-windows/${id}`, { method: "DELETE" }),
};
