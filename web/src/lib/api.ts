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
  agents_online: number;
  agents_offline: number;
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
};
