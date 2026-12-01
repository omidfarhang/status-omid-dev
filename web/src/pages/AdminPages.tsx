import { useEffect, useState, type FormEvent, type ReactNode } from "react";
import { Link, Navigate, useOutletContext } from "react-router-dom";
import {
  Bar,
  CartesianGrid,
  ComposedChart,
  Line,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import { api, type Overview, type SSOConfig, type User } from "@/lib/api";
import { normalizeTheme, persistTheme } from "@/lib/theme";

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

export function OverviewPage() {
  const [histWindow, setHistWindow] = useState("7d");
  const [data, setData] = useState<Overview | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    const load = () =>
      api
        .overview(histWindow)
        .then((d) => {
          if (!cancelled) setData(d);
        })
        .catch((e: Error) => {
          if (!cancelled) setError(e.message);
        });
    void load();
    const t = globalThis.setInterval(() => void load(), 10000);
    return () => {
      cancelled = true;
      globalThis.clearInterval(t);
    };
  }, [histWindow]);

  const totalChecks =
    (data?.checks_up ?? 0) +
    (data?.checks_down ?? 0) +
    (data?.checks_warn ?? 0) +
    (data?.checks_unknown ?? 0) +
    (data?.checks_maintenance ?? 0);

  const health = overviewHealth(data);

  return (
    <div className="space-y-6">
      <PageHeader title="Overview" subtitle="Calm summary of checks, agents, and incidents." />
      {error ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}

      <div
        className="flex flex-wrap items-center gap-4 rounded-2xl border px-5 py-4"
        style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
      >
        <div
          className="h-3 w-3 rounded-full"
          style={{ background: health.color }}
          aria-hidden
        />
        <div>
          <div className="text-xs uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
            Overall health
          </div>
          <div className="mt-0.5 text-xl font-semibold" style={{ color: health.color }}>
            {health.label}
          </div>
        </div>
        {data ? (
          <p className="ml-auto text-sm" style={{ color: "var(--fg-muted)" }}>
            {data.checks_up} up · {data.checks_down} down · {data.checks_warn ?? 0} warn ·{" "}
            {data.checks_unknown} unknown · {data.checks_maintenance} maintenance
          </p>
        ) : null}
      </div>

      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-7">
        <Stat label="Checks up" value={data?.checks_up} />
        <Stat label="Checks down" value={data?.checks_down} />
        <Stat label="Warn" value={data?.checks_warn} />
        <Stat label="Unknown" value={data?.checks_unknown} />
        <Stat label="Maintenance" value={data?.checks_maintenance} />
        <Stat label="Agents online" value={data?.agents_online} />
        <Stat label="Agents offline" value={data?.agents_offline} />
      </div>

      {data && totalChecks === 0 ? (
        <EmptyHint>
          No checks yet.{" "}
          <Link to="/admin/checks/new" className="underline-offset-2 hover:underline">
            Create a check
          </Link>{" "}
          assigned to the local agent to start monitoring.
        </EmptyHint>
      ) : null}

      <section>
        <div className="flex flex-wrap items-end justify-between gap-3">
          <h2 className="text-lg font-semibold" style={{ fontFamily: "var(--font-display)" }}>
            History
          </h2>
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
          className="mt-3 h-64 rounded-2xl border p-3"
          style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
        >
          {(data?.history?.length ?? 0) === 0 ? (
            <p className="flex h-full items-center justify-center text-sm" style={{ color: "var(--fg-muted)" }}>
              No history yet.
            </p>
          ) : (
            <ResponsiveContainer width="100%" height="100%">
              <ComposedChart data={data?.history ?? []}>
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

      {data && (data.top_problems?.length ?? 0) > 0 ? (
        <section>
          <h2 className="text-lg font-semibold" style={{ fontFamily: "var(--font-display)" }}>
            Top problems
          </h2>
          <ul className="mt-3 space-y-2">
            {data.top_problems.map((c) => (
              <li key={c.id}>
                <Link
                  to={`/admin/checks/${c.id}`}
                  className="flex items-center justify-between rounded-xl border px-4 py-3 text-sm hover:opacity-90"
                  style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
                >
                  <span className="font-medium">{c.name}</span>
                  <span style={{ color: stateColor(c.state) }}>{c.state}</span>
                </Link>
              </li>
            ))}
          </ul>
        </section>
      ) : null}

      {data && (data.recent_incidents?.length ?? 0) > 0 ? (
        <section>
          <h2 className="text-lg font-semibold" style={{ fontFamily: "var(--font-display)" }}>
            Recent incidents
          </h2>
          <ul className="mt-3 space-y-2">
            {data.recent_incidents.map((inc) => (
              <li
                key={inc.id}
                className="rounded-xl border px-4 py-3 text-sm"
                style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
              >
                <Link to={`/admin/incidents/${inc.id}`} className="font-medium hover:underline">
                  {inc.check_name || `Check #${inc.check_id}`}
                </Link>
                <span className="mx-2" style={{ color: "var(--fg-muted)" }}>
                  · {inc.status}
                </span>
                <div style={{ color: "var(--fg-muted)" }}>
                  {new Date(inc.opened_at).toLocaleString()}
                  {inc.summary ? ` — ${inc.summary}` : ""}
                </div>
              </li>
            ))}
          </ul>
        </section>
      ) : null}
    </div>
  );
}

const fieldClass = "mt-1 w-full rounded-md border px-3 py-2";
const fieldStyle = { borderColor: "var(--border)", background: "var(--bg)", color: "var(--fg)" };

export function AccountPage() {
  const { onUserPatch, user } = useOutletContext<{
    onUserPatch: (patch: Partial<User>) => void;
    user: User;
    isAdmin: boolean;
  }>();
  const [theme, setTheme] = useState(() => normalizeTheme(user.theme) ?? "system");
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);

  const [currentPassword, setCurrentPassword] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [pwError, setPwError] = useState<string | null>(null);
  const [pwSaving, setPwSaving] = useState(false);
  const [pwSaved, setPwSaved] = useState(false);

  useEffect(() => {
    const next = normalizeTheme(user.theme);
    if (next) setTheme(next);
  }, [user.theme]);

  async function onSaveAccount(e: FormEvent) {
    e.preventDefault();
    setSaving(true);
    setError(null);
    setSaved(false);
    try {
      const next = await api.patchSettings({ theme });
      const t = normalizeTheme(next.theme ?? theme);
      if (t) {
        setTheme(t);
        persistTheme(t);
        onUserPatch?.({ theme: t });
      }
      setSaved(true);
    } catch (err) {
      setError(err instanceof Error ? err.message : "save failed");
    } finally {
      setSaving(false);
    }
  }

  async function onChangePassword(e: FormEvent) {
    e.preventDefault();
    setPwError(null);
    setPwSaved(false);
    if (newPassword !== confirmPassword) {
      setPwError("New passwords do not match");
      return;
    }
    setPwSaving(true);
    try {
      await api.changePassword(currentPassword, newPassword);
      setCurrentPassword("");
      setNewPassword("");
      setConfirmPassword("");
      setPwSaved(true);
    } catch (err) {
      setPwError(err instanceof Error ? err.message : "password change failed");
    } finally {
      setPwSaving(false);
    }
  }

  return (
    <div className="space-y-6">
      <PageHeader title="Personal settings" subtitle="Theme and password for your account." />
      {error ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}

      <form
        className="space-y-4 rounded-2xl border p-6"
        style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
        onSubmit={(e) => void onSaveAccount(e)}
      >
        <h2 className="text-lg font-semibold" style={{ fontFamily: "var(--font-display)" }}>
          Preferences
        </h2>
        <label className="block text-sm">
          <span style={{ color: "var(--fg-muted)" }}>Theme</span>
          <select
            className={fieldClass}
            style={fieldStyle}
            value={theme}
            onChange={(e) => {
              setSaved(false);
              setTheme(e.target.value as "light" | "dark" | "system");
            }}
          >
            <option value="system">System</option>
            <option value="light">Light</option>
            <option value="dark">Dark</option>
          </select>
        </label>
        <div className="flex flex-wrap items-center gap-3">
          <button
            type="submit"
            disabled={saving}
            className="rounded-md px-4 py-2 text-sm font-medium disabled:opacity-60"
            style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
          >
            {saving ? "Saving…" : "Save preferences"}
          </button>
          {saved ? (
            <span className="text-sm" style={{ color: "var(--ok)" }}>
              Saved
            </span>
          ) : null}
          <Link to="/" className="text-sm underline-offset-2 hover:underline" style={{ color: "var(--fg-muted)" }}>
            View public page
          </Link>
        </div>
      </form>

      {user.has_password !== false ? (
        <form
          className="space-y-4 rounded-2xl border p-6"
          style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
          onSubmit={(e) => void onChangePassword(e)}
        >
          <h2 className="text-lg font-semibold" style={{ fontFamily: "var(--font-display)" }}>
            Change password
          </h2>
          <label className="block text-sm">
            <span style={{ color: "var(--fg-muted)" }}>Current password</span>
            <input
              className={fieldClass}
              style={fieldStyle}
              type="password"
              autoComplete="current-password"
              value={currentPassword}
              onChange={(e) => {
                setPwSaved(false);
                setCurrentPassword(e.target.value);
              }}
              required
            />
          </label>
          <label className="block text-sm">
            <span style={{ color: "var(--fg-muted)" }}>New password</span>
            <input
              className={fieldClass}
              style={fieldStyle}
              type="password"
              autoComplete="new-password"
              value={newPassword}
              onChange={(e) => {
                setPwSaved(false);
                setNewPassword(e.target.value);
              }}
              required
              minLength={8}
            />
            <span className="mt-1 block text-xs" style={{ color: "var(--fg-muted)" }}>
              At least 8 characters
            </span>
          </label>
          <label className="block text-sm">
            <span style={{ color: "var(--fg-muted)" }}>Confirm new password</span>
            <input
              className={fieldClass}
              style={fieldStyle}
              type="password"
              autoComplete="new-password"
              value={confirmPassword}
              onChange={(e) => {
                setPwSaved(false);
                setConfirmPassword(e.target.value);
              }}
              required
              minLength={8}
            />
          </label>
          {pwError ? <p style={{ color: "var(--danger)" }}>{pwError}</p> : null}
          <div className="flex flex-wrap items-center gap-3">
            <button
              type="submit"
              disabled={pwSaving}
              className="rounded-md px-4 py-2 text-sm font-medium disabled:opacity-60"
              style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
            >
              {pwSaving ? "Updating…" : "Update password"}
            </button>
            {pwSaved ? (
              <span className="text-sm" style={{ color: "var(--ok)" }}>
                Password updated
              </span>
            ) : null}
          </div>
        </form>
      ) : (
        <div className="rounded-2xl border p-6 text-sm" style={{ borderColor: "var(--border)", color: "var(--fg-muted)" }}>
          This account uses SSO and has no local password.
        </div>
      )}
    </div>
  );
}

export function SettingsPage() {
  const { isAdmin } = useOutletContext<{
    onUserPatch: (patch: Partial<User>) => void;
    user: User;
    isAdmin: boolean;
  }>();
  const [settings, setSettings] = useState<Record<string, string> | null>(null);
  const [publicURL, setPublicURL] = useState("");
  const [retentionDays, setRetentionDays] = useState("30");
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);

  const [sso, setSso] = useState<SSOConfig | null>(null);
  const [ssoError, setSsoError] = useState<string | null>(null);
  const [ssoSaving, setSsoSaving] = useState(false);
  const [ssoSaved, setSsoSaved] = useState(false);

  useEffect(() => {
    if (!isAdmin) return;
    api
      .settings()
      .then((s) => {
        setSettings(s);
        setPublicURL(s.public_url ?? "");
        setRetentionDays(s.retention_days ?? "30");
      })
      .catch((e: Error) => setError(e.message));
    api
      .getSSOConfig()
      .then(setSso)
      .catch((e: Error) => setSsoError(e.message));
  }, [isAdmin]);

  if (!isAdmin) {
    return <Navigate to="/admin/account" replace />;
  }

  async function onSaveSettings(e: FormEvent) {
    e.preventDefault();
    setSaving(true);
    setError(null);
    setSaved(false);
    const days = Number.parseInt(retentionDays, 10);
    if (!Number.isFinite(days) || days < 1) {
      setError("retention_days must be >= 1");
      setSaving(false);
      return;
    }
    try {
      const next = await api.patchSettings({ public_url: publicURL, retention_days: days });
      setSettings(next);
      setPublicURL(next.public_url ?? publicURL);
      setRetentionDays(next.retention_days ?? String(days));
      setSaved(true);
    } catch (err) {
      setError(err instanceof Error ? err.message : "save failed");
    } finally {
      setSaving(false);
    }
  }

  async function onSaveSSO(e: FormEvent) {
    e.preventDefault();
    if (!sso) return;
    setSsoSaving(true);
    setSsoError(null);
    setSsoSaved(false);
    try {
      const next = await api.putSSOConfig(sso);
      setSso(next);
      setSsoSaved(true);
    } catch (err) {
      setSsoError(err instanceof Error ? err.message : "save failed");
    } finally {
      setSsoSaving(false);
    }
  }

  return (
    <div className="space-y-6">
      <PageHeader title="Settings" subtitle="Instance configuration, retention, and SSO." />
      {error ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}

      <form
        className="space-y-4 rounded-2xl border p-6"
        style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
        onSubmit={(e) => void onSaveSettings(e)}
      >
        <h2 className="text-lg font-semibold" style={{ fontFamily: "var(--font-display)" }}>
          General
        </h2>
        {!settings ? (
          <p style={{ color: "var(--fg-muted)" }}>Loading…</p>
        ) : (
          <>
            <label className="block text-sm">
              <span style={{ color: "var(--fg-muted)" }}>Public URL</span>
              <input
                className={fieldClass}
                style={fieldStyle}
                value={publicURL}
                onChange={(e) => {
                  setSaved(false);
                  setPublicURL(e.target.value);
                }}
                placeholder="https://status.example.com"
              />
            </label>
            <label className="block text-sm">
              <span style={{ color: "var(--fg-muted)" }}>Main retention (days)</span>
              <input
                className={fieldClass}
                style={fieldStyle}
                type="number"
                min={1}
                value={retentionDays}
                onChange={(e) => {
                  setSaved(false);
                  setRetentionDays(e.target.value);
                }}
              />
              <span className="mt-1 block text-xs" style={{ color: "var(--fg-muted)" }}>
                Raw probe results older than this are pruned on main.
              </span>
            </label>
            <div className="rounded-xl border border-dashed px-4 py-3 text-sm" style={{ borderColor: "var(--border)" }}>
              <div className="text-xs uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
                Agent retention (documented)
              </div>
              <div className="mt-1 font-medium">{settings.agent_retention || "24h"}</div>
              <p className="mt-1 text-xs" style={{ color: "var(--fg-muted)" }}>
                Agent-local acked result retention via <code>STATUS_RETENTION</code> (Go duration, e.g.{" "}
                <code>48h</code>; minimum 24h). Not edited from main.
              </p>
            </div>
            <div className="flex flex-wrap items-center gap-3">
              <button
                type="submit"
                disabled={saving}
                className="rounded-md px-4 py-2 text-sm font-medium disabled:opacity-60"
                style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
              >
                {saving ? "Saving…" : "Save settings"}
              </button>
              {saved ? (
                <span className="text-sm" style={{ color: "var(--ok)" }}>
                  Saved
                </span>
              ) : null}
              <Link to="/" className="text-sm underline-offset-2 hover:underline" style={{ color: "var(--fg-muted)" }}>
                View public page
              </Link>
            </div>
          </>
        )}
      </form>

      {sso ? (
        <form
          className="space-y-4 rounded-2xl border p-6"
          style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
          onSubmit={(e) => void onSaveSSO(e)}
        >
          <h2 className="text-lg font-semibold" style={{ fontFamily: "var(--font-display)" }}>
            Single sign-on
          </h2>
          <p className="text-sm" style={{ color: "var(--fg-muted)" }}>
            Configure OIDC and/or SAML. New SSO users receive the default role on first login.
          </p>
          <label className="flex items-center gap-2 text-sm">
            <input
              type="checkbox"
              checked={sso.local_login_enabled}
              onChange={(e) => {
                setSsoSaved(false);
                setSso({ ...sso, local_login_enabled: e.target.checked });
              }}
            />
            Allow local username/password login
          </label>
          <label className="block text-sm">
            <span style={{ color: "var(--fg-muted)" }}>Default role for new SSO users</span>
            <select
              className={fieldClass}
              style={fieldStyle}
              value={sso.default_role}
              onChange={(e) => {
                setSsoSaved(false);
                setSso({ ...sso, default_role: e.target.value });
              }}
            >
              <option value="viewer">viewer</option>
              <option value="admin">admin</option>
            </select>
          </label>

          <div className="space-y-3 rounded-xl border p-4" style={{ borderColor: "var(--border)" }}>
            <label className="flex items-center gap-2 text-sm font-medium">
              <input
                type="checkbox"
                checked={sso.oidc.enabled}
                onChange={(e) => {
                  setSsoSaved(false);
                  setSso({ ...sso, oidc: { ...sso.oidc, enabled: e.target.checked } });
                }}
              />
              OpenID Connect
            </label>
            <label className="block text-sm">
              <span style={{ color: "var(--fg-muted)" }}>Issuer URL</span>
              <input
                className={fieldClass}
                style={fieldStyle}
                value={sso.oidc.issuer}
                onChange={(e) => {
                  setSsoSaved(false);
                  setSso({ ...sso, oidc: { ...sso.oidc, issuer: e.target.value } });
                }}
                placeholder="https://accounts.example.com"
              />
            </label>
            <label className="block text-sm">
              <span style={{ color: "var(--fg-muted)" }}>Client ID</span>
              <input
                className={fieldClass}
                style={fieldStyle}
                value={sso.oidc.client_id}
                onChange={(e) => {
                  setSsoSaved(false);
                  setSso({ ...sso, oidc: { ...sso.oidc, client_id: e.target.value } });
                }}
              />
            </label>
            <label className="block text-sm">
              <span style={{ color: "var(--fg-muted)" }}>Client secret</span>
              <input
                className={fieldClass}
                style={fieldStyle}
                type="password"
                value={sso.oidc.client_secret}
                onChange={(e) => {
                  setSsoSaved(false);
                  setSso({ ...sso, oidc: { ...sso.oidc, client_secret: e.target.value } });
                }}
                placeholder="unchanged if blank / ********"
              />
            </label>
            <p className="text-xs" style={{ color: "var(--fg-muted)" }}>
              Redirect URI: <code>{(settings?.public_url || "").replace(/\/$/, "")}/api/auth/oidc/callback</code>
            </p>
          </div>

          <div className="space-y-3 rounded-xl border p-4" style={{ borderColor: "var(--border)" }}>
            <label className="flex items-center gap-2 text-sm font-medium">
              <input
                type="checkbox"
                checked={sso.saml.enabled}
                onChange={(e) => {
                  setSsoSaved(false);
                  setSso({ ...sso, saml: { ...sso.saml, enabled: e.target.checked } });
                }}
              />
              SAML 2.0
            </label>
            <label className="block text-sm">
              <span style={{ color: "var(--fg-muted)" }}>IdP metadata URL</span>
              <input
                className={fieldClass}
                style={fieldStyle}
                value={sso.saml.idp_metadata_url}
                onChange={(e) => {
                  setSsoSaved(false);
                  setSso({ ...sso, saml: { ...sso.saml, idp_metadata_url: e.target.value } });
                }}
              />
            </label>
            <label className="block text-sm">
              <span style={{ color: "var(--fg-muted)" }}>IdP metadata XML (optional alternative)</span>
              <textarea
                className={fieldClass}
                style={fieldStyle}
                rows={4}
                value={sso.saml.idp_metadata_xml}
                onChange={(e) => {
                  setSsoSaved(false);
                  setSso({ ...sso, saml: { ...sso.saml, idp_metadata_xml: e.target.value } });
                }}
              />
            </label>
            <label className="block text-sm">
              <span style={{ color: "var(--fg-muted)" }}>SP entity ID (optional)</span>
              <input
                className={fieldClass}
                style={fieldStyle}
                value={sso.saml.sp_entity_id}
                onChange={(e) => {
                  setSsoSaved(false);
                  setSso({ ...sso, saml: { ...sso.saml, sp_entity_id: e.target.value } });
                }}
                placeholder="defaults to …/api/auth/saml/metadata"
              />
            </label>
            <p className="text-xs" style={{ color: "var(--fg-muted)" }}>
              ACS URL: <code>{(settings?.public_url || "").replace(/\/$/, "")}/api/auth/saml/acs</code>
              <br />
              Metadata: <code>{(settings?.public_url || "").replace(/\/$/, "")}/api/auth/saml/metadata</code>
            </p>
          </div>

          {ssoError ? <p style={{ color: "var(--danger)" }}>{ssoError}</p> : null}
          <div className="flex flex-wrap items-center gap-3">
            <button
              type="submit"
              disabled={ssoSaving}
              className="rounded-md px-4 py-2 text-sm font-medium disabled:opacity-60"
              style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
            >
              {ssoSaving ? "Saving…" : "Save SSO"}
            </button>
            {ssoSaved ? (
              <span className="text-sm" style={{ color: "var(--ok)" }}>
                Saved
              </span>
            ) : null}
          </div>
        </form>
      ) : ssoError ? (
        <p style={{ color: "var(--danger)" }}>{ssoError}</p>
      ) : null}
    </div>
  );
}

function overviewHealth(data: Overview | null): { label: string; color: string } {
  if (!data) {
    return { label: "Loading…", color: "var(--fg-muted)" };
  }
  const warn = data.checks_warn ?? 0;
  const total =
    data.checks_up + data.checks_down + warn + data.checks_unknown + data.checks_maintenance;
  if (total === 0) {
    return { label: "No checks configured", color: "var(--fg-muted)" };
  }
  if (data.checks_down === total) {
    return { label: "Major outage", color: "var(--danger)" };
  }
  if (data.checks_down > 0) {
    return { label: "Partial outage", color: "var(--danger)" };
  }
  if (warn > 0 || data.checks_unknown > 0) {
    return { label: "Degraded", color: "var(--warn)" };
  }
  if (data.checks_maintenance === total) {
    return { label: "Under maintenance", color: "var(--warn)" };
  }
  return { label: "All systems operational", color: "var(--ok)" };
}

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

function Stat({ label, value }: { label: string; value?: number }) {
  return (
    <div className="rounded-2xl border p-4" style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}>
      <div className="text-xs uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
        {label}
      </div>
      <div className="mt-2 text-3xl font-semibold">{value ?? "—"}</div>
    </div>
  );
}

function EmptyHint({ children }: { children: ReactNode }) {
  return (
    <div
      className="rounded-2xl border border-dashed p-6 text-sm"
      style={{ borderColor: "var(--border)", color: "var(--fg-muted)" }}
    >
      {children}
    </div>
  );
}
