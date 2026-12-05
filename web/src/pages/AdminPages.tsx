import { useEffect, useState, type FormEvent, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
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
import { BrandAssetField } from "@/components/BrandAssetField";
import { MiniStatusStrip } from "@/components/MiniStatusStrip";
import {
  ADMIN_STATS_WINDOWS,
  CHECK_LIST_WINDOWS,
  api,
  type Check,
  type MFAStatus,
  type Overview,
  type SSOConfig,
  type User,
} from "@/lib/api";
import { useBranding } from "@/lib/branding";
import { normalizeTheme, persistTheme } from "@/lib/theme";
import {
  creationOptionsFromServer,
  credentialToJSON,
  type ServerCreationOptions,
} from "@/lib/webauthn";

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

export function OverviewPage() {
  const { t } = useTranslation();
  const [histWindow, setHistWindow] = useState("7d");
  const [stripWindow, setStripWindow] = useState<string>("60m");
  const [data, setData] = useState<Overview | null>(null);
  const [checks, setChecks] = useState<Check[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    const load = () =>
      Promise.all([
        api.overview(histWindow),
        api.listChecks({ limit: 25, window: stripWindow }),
      ])
        .then(([ov, page]) => {
          if (cancelled) return;
          setData(ov);
          setChecks(page.items);
          setError(null);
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
  }, [histWindow, stripWindow]);

  const totalChecks =
    (data?.checks_up ?? 0) +
    (data?.checks_down ?? 0) +
    (data?.checks_warn ?? 0) +
    (data?.checks_unknown ?? 0) +
    (data?.checks_maintenance ?? 0);

  const health = overviewHealth(data, t);

  const metrics: { label: string; value?: number; accent?: string }[] = [
    { label: t("overview.stat.checksUp"), value: data?.checks_up, accent: "var(--ok)" },
    { label: t("overview.stat.checksDown"), value: data?.checks_down, accent: "var(--danger)" },
    { label: t("overview.stat.warn"), value: data?.checks_warn, accent: "var(--warn)" },
    { label: t("overview.stat.unknown"), value: data?.checks_unknown },
    { label: t("overview.stat.maintenance"), value: data?.checks_maintenance, accent: "var(--warn)" },
    { label: t("overview.stat.agentsOnline"), value: data?.agents_online, accent: "var(--ok)" },
    { label: t("overview.stat.agentsOffline"), value: data?.agents_offline, accent: "var(--danger)" },
  ];

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <PageHeader title={t("overview.title")} subtitle={t("overview.subtitle")} />
        <span
          className="inline-flex items-center gap-1.5 rounded-md border px-2 py-1 text-[11px] uppercase tracking-wide"
          style={{ borderColor: "var(--border)", color: "var(--fg-muted)" }}
        >
          <span className="relative flex h-2 w-2">
            <span
              className="absolute inline-flex h-full w-full animate-ping rounded-full opacity-60"
              style={{ background: "var(--ok)" }}
            />
            <span className="relative inline-flex h-2 w-2 rounded-full" style={{ background: "var(--ok)" }} />
          </span>
          {t("overview.live")}
        </span>
      </div>
      {error ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}

      <div
        className="flex flex-wrap items-center gap-3 rounded-xl border px-4 py-3"
        style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
      >
        <div className="h-2.5 w-2.5 rounded-full" style={{ background: health.color }} aria-hidden />
        <div className="min-w-0">
          <div className="text-[11px] uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
            {t("overview.overallHealth")}
          </div>
          <div className="text-lg font-semibold leading-tight" style={{ color: health.color }}>
            {health.label}
          </div>
        </div>
        {data ? (
          <p className="ms-auto text-xs sm:text-sm" style={{ color: "var(--fg-muted)" }}>
            {t("overview.counts.up", { count: data.checks_up })} ·{" "}
            {t("overview.counts.down", { count: data.checks_down })} ·{" "}
            {t("overview.counts.warn", { count: data.checks_warn ?? 0 })} ·{" "}
            {t("overview.counts.unknown", { count: data.checks_unknown })} ·{" "}
            {t("overview.counts.maintenance", { count: data.checks_maintenance })}
          </p>
        ) : null}
      </div>

      <div
        className="grid grid-cols-2 gap-px overflow-hidden rounded-xl border sm:grid-cols-4 lg:grid-cols-7"
        style={{ borderColor: "var(--border)", background: "var(--border)" }}
      >
        {metrics.map((m) => (
          <div key={m.label} className="px-3 py-2.5" style={{ background: "var(--bg-elevated)" }}>
            <div className="text-[10px] uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
              {m.label}
            </div>
            <div className="mt-0.5 text-xl font-semibold tabular-nums" style={{ color: m.accent }}>
              {m.value ?? "—"}
            </div>
          </div>
        ))}
      </div>

      {data && totalChecks === 0 ? (
        <EmptyHint>
          {t("overview.empty")}{" "}
          <Link to="/admin/checks/new" className="underline-offset-2 hover:underline">
            {t("overview.createCheck")}
          </Link>{" "}
          {t("overview.emptyHint")}
        </EmptyHint>
      ) : null}

      <div className="grid gap-4 lg:grid-cols-5">
        <section className="lg:col-span-3">
          <div className="flex flex-wrap items-end justify-between gap-2">
            <div>
              <h2 className="text-base font-semibold" style={{ fontFamily: "var(--font-display)" }}>
                {t("overview.history")}
              </h2>
              <p className="mt-0.5 text-[11px]" style={{ color: "var(--fg-muted)" }}>
                {t("overview.retentionHint")}
              </p>
            </div>
            <div className="flex flex-wrap gap-1">
              {ADMIN_STATS_WINDOWS.map((w) => (
                <button
                  key={w}
                  type="button"
                  className="rounded-md border px-2 py-0.5 text-[11px]"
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
            className="mt-2 h-44 rounded-xl border p-2 sm:h-52"
            style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
          >
            {(data?.history?.length ?? 0) === 0 ? (
              <p className="flex h-full items-center justify-center text-sm" style={{ color: "var(--fg-muted)" }}>
                {t("overview.noHistory")}
              </p>
            ) : (
              <ResponsiveContainer width="100%" height="100%">
                <ComposedChart data={data?.history ?? []}>
                  <CartesianGrid strokeDasharray="3 3" stroke="var(--border)" yAxisId="left" />
                  <XAxis dataKey="bucket" tick={{ fontSize: 10 }} stroke="var(--fg-muted)" />
                  <YAxis
                    yAxisId="left"
                    domain={[0, 100]}
                    tick={{ fontSize: 10 }}
                    stroke="var(--fg-muted)"
                    unit="%"
                    width={36}
                  />
                  <YAxis
                    yAxisId="right"
                    orientation="right"
                    allowDecimals={false}
                    tick={{ fontSize: 10 }}
                    stroke="var(--fg-muted)"
                    width={28}
                  />
                  <Tooltip />
                  <Line
                    yAxisId="left"
                    type="monotone"
                    dataKey="uptime_pct"
                    name={t("overview.uptimePct")}
                    stroke="var(--ok)"
                    strokeWidth={2}
                    dot={false}
                  />
                  <Bar
                    yAxisId="right"
                    dataKey="incidents_opened"
                    name={t("overview.incidents")}
                    fill="var(--danger)"
                    opacity={0.55}
                  />
                </ComposedChart>
              </ResponsiveContainer>
            )}
          </div>
        </section>

        <div className="flex flex-col gap-4 lg:col-span-2">
          <section>
            <h2 className="text-base font-semibold" style={{ fontFamily: "var(--font-display)" }}>
              {t("overview.topProblems")}
            </h2>
            {(data?.top_problems?.length ?? 0) === 0 ? (
              <p className="mt-2 text-sm" style={{ color: "var(--fg-muted)" }}>
                {t("overview.noProblems")}
              </p>
            ) : (
              <ul className="mt-2 divide-y rounded-xl border" style={{ borderColor: "var(--border)" }}>
                {data!.top_problems.map((c) => (
                  <li key={c.id} style={{ borderColor: "var(--border)" }}>
                    <Link
                      to={`/admin/checks/${c.id}`}
                      className="flex items-center justify-between gap-2 px-3 py-2 text-sm hover:opacity-90"
                      style={{ background: "var(--bg-elevated)" }}
                    >
                      <span className="truncate font-medium">{c.name}</span>
                      <StatePill state={c.state} />
                    </Link>
                  </li>
                ))}
              </ul>
            )}
          </section>

          <section>
            <h2 className="text-base font-semibold" style={{ fontFamily: "var(--font-display)" }}>
              {t("overview.recentIncidents")}
            </h2>
            {(data?.recent_incidents?.length ?? 0) === 0 ? (
              <p className="mt-2 text-sm" style={{ color: "var(--fg-muted)" }}>
                {t("public.noIncidents")}
              </p>
            ) : (
              <ul className="mt-2 divide-y rounded-xl border" style={{ borderColor: "var(--border)" }}>
                {data!.recent_incidents.map((inc) => (
                  <li
                    key={inc.id}
                    className="px-3 py-2 text-sm"
                    style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
                  >
                    <Link to={`/admin/incidents/${inc.id}`} className="font-medium hover:underline">
                      {inc.check_name || t("common.check", { id: inc.check_id })}
                    </Link>
                    <span className="mx-1.5" style={{ color: "var(--fg-muted)" }}>
                      · {inc.status}
                    </span>
                    <div className="text-xs" style={{ color: "var(--fg-muted)" }}>
                      {new Date(inc.opened_at).toLocaleString()}
                      {inc.summary ? ` — ${inc.summary}` : ""}
                    </div>
                  </li>
                ))}
              </ul>
            )}
          </section>
        </div>
      </div>

      {checks && checks.length > 0 ? (
        <section>
          <div className="mb-2 flex flex-wrap items-end justify-between gap-2">
            <h2 className="text-base font-semibold" style={{ fontFamily: "var(--font-display)" }}>
              {t("overview.allChecks")}
            </h2>
            <div className="flex flex-wrap items-center gap-3">
              <label className="flex items-center gap-1.5 text-xs" style={{ color: "var(--fg-muted)" }}>
                <span>{t("checks.filter.window")}</span>
                <select
                  className="rounded-md border px-2 py-0.5 text-xs"
                  style={{
                    borderColor: "var(--border)",
                    background: "var(--bg-elevated)",
                    color: "var(--fg)",
                  }}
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
              <Link
                to="/admin/checks"
                className="text-xs underline-offset-2 hover:underline"
                style={{ color: "var(--fg-muted)" }}
              >
                {t("overview.viewAll")}
              </Link>
            </div>
          </div>
          <div className="overflow-x-auto rounded-xl border" style={{ borderColor: "var(--border)" }}>
            <table className="w-full min-w-[640px] text-left text-sm">
              <thead style={{ background: "var(--bg-elevated)", color: "var(--fg-muted)" }}>
                <tr className="text-[11px] uppercase tracking-wide">
                  <th className="px-3 py-2 font-medium">{t("overview.checkCol")}</th>
                  <th className="px-3 py-2 font-medium">{t("overview.typeCol")}</th>
                  <th className="px-3 py-2 font-medium">{t("overview.stateCol")}</th>
                  <th className="min-w-[10rem] px-3 py-2 font-medium">{t("checks.cols.status")}</th>
                  <th className="px-3 py-2 font-medium">{t("overview.intervalCol")}</th>
                </tr>
              </thead>
              <tbody>
                {checks.map((c) => (
                  <tr key={c.id} className="border-t" style={{ borderColor: "var(--border)" }}>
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
                    <td className="px-3 py-1.5 tabular-nums" style={{ color: "var(--fg-muted)" }}>
                      {c.interval_sec}s
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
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
      <PageHeader title="Personal settings" subtitle="Theme, password, and two-factor authentication." />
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
              minLength={12}
            />
            <span className="mt-1 block text-xs" style={{ color: "var(--fg-muted)" }}>
              At least 12 characters, with a letter and a number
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
              minLength={12}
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
          This account uses SSO and has no local password. Two-factor for password login does not apply; rely on your IdP MFA.
        </div>
      )}

      {user.has_password !== false ? <AccountMFASection /> : null}
    </div>
  );
}

function AccountMFASection() {
  const [status, setStatus] = useState<MFAStatus | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [totpSetup, setTotpSetup] = useState<{ secret: string; qr: string } | null>(null);
  const [totpCode, setTotpCode] = useState("");
  const [recoveryCodes, setRecoveryCodes] = useState<string[] | null>(null);
  const [password, setPassword] = useState("");
  const [passkeyName, setPasskeyName] = useState("Passkey");

  async function refresh() {
    const st = await api.getMfaStatus();
    setStatus(st);
  }

  useEffect(() => {
    refresh().catch((e: Error) => setError(e.message));
  }, []);

  async function startTotp() {
    setBusy(true);
    setError(null);
    try {
      const res = await api.totpBegin();
      setTotpSetup({ secret: res.secret, qr: res.qr_data_url });
      setTotpCode("");
    } catch (e) {
      setError(e instanceof Error ? e.message : "failed to start TOTP");
    } finally {
      setBusy(false);
    }
  }

  async function confirmTotp(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const res = await api.totpConfirm(totpCode);
      setTotpSetup(null);
      setTotpCode("");
      setRecoveryCodes(res.recovery_codes);
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : "invalid code");
    } finally {
      setBusy(false);
    }
  }

  async function disableTotp() {
    if (!password) {
      setError("Enter your password to disable TOTP");
      return;
    }
    setBusy(true);
    setError(null);
    try {
      await api.totpDisable(password);
      setPassword("");
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : "failed to disable TOTP");
    } finally {
      setBusy(false);
    }
  }

  async function addPasskey() {
    setBusy(true);
    setError(null);
    try {
      const begin = await api.webauthnRegisterBegin();
      const options = creationOptionsFromServer(begin.publicKey as unknown as ServerCreationOptions);
      const cred = (await navigator.credentials.create({ publicKey: options })) as PublicKeyCredential | null;
      if (!cred) throw new Error("Passkey registration was cancelled");
      const res = await api.webauthnRegisterFinish(begin.session_id, passkeyName, credentialToJSON(cred));
      if (res.recovery_codes?.length) setRecoveryCodes(res.recovery_codes);
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : "passkey registration failed");
    } finally {
      setBusy(false);
    }
  }

  async function removePasskey(id: number) {
    if (!password) {
      setError("Enter your password to remove a passkey");
      return;
    }
    setBusy(true);
    setError(null);
    try {
      await api.webauthnDelete(id, password);
      setPassword("");
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : "failed to remove passkey");
    } finally {
      setBusy(false);
    }
  }

  async function regenCodes() {
    if (!password) {
      setError("Enter your password to regenerate recovery codes");
      return;
    }
    setBusy(true);
    setError(null);
    try {
      const res = await api.regenerateRecoveryCodes(password);
      setPassword("");
      setRecoveryCodes(res.recovery_codes);
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : "failed to regenerate codes");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-4 rounded-2xl border p-6" style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}>
      <div>
        <h2 className="text-lg font-semibold" style={{ fontFamily: "var(--font-display)" }}>
          Two-factor authentication
        </h2>
        <p className="mt-1 text-sm" style={{ color: "var(--fg-muted)" }}>
          Required at password sign-in when TOTP or a passkey is enrolled. SSO users keep using IdP MFA.
        </p>
      </div>

      {error ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}

      {recoveryCodes ? (
        <div className="rounded-lg border p-4 text-sm" style={{ borderColor: "var(--border)", background: "var(--bg)" }}>
          <p className="font-medium">Save these recovery codes now — they won’t be shown again.</p>
          <ul className="mt-3 grid gap-1 font-mono text-sm sm:grid-cols-2">
            {recoveryCodes.map((c) => (
              <li key={c}>{c}</li>
            ))}
          </ul>
          <button
            type="button"
            className="mt-3 text-sm underline-offset-2 hover:underline"
            style={{ color: "var(--fg-muted)" }}
            onClick={() => setRecoveryCodes(null)}
          >
            I’ve saved them
          </button>
        </div>
      ) : null}

      <div className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <div className="font-medium">Authenticator app (TOTP)</div>
            <div className="text-sm" style={{ color: "var(--fg-muted)" }}>
              {status?.totp_enabled ? "Enabled (Google Authenticator, Authy, etc.)" : "Not enabled"}
            </div>
          </div>
          {status?.totp_enabled ? (
            <button
              type="button"
              disabled={busy}
              onClick={() => void disableTotp()}
              className="rounded-md border px-3 py-1.5 text-sm disabled:opacity-60"
              style={{ borderColor: "var(--border)" }}
            >
              Disable
            </button>
          ) : !totpSetup ? (
            <button
              type="button"
              disabled={busy}
              onClick={() => void startTotp()}
              className="rounded-md px-3 py-1.5 text-sm font-medium disabled:opacity-60"
              style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
            >
              Set up
            </button>
          ) : null}
        </div>

        {totpSetup ? (
          <form className="space-y-3 rounded-lg border p-4" style={{ borderColor: "var(--border)" }} onSubmit={(e) => void confirmTotp(e)}>
            <img src={totpSetup.qr} alt="TOTP QR code" className="mx-auto h-[200px] w-[200px] rounded bg-white p-2" />
            <p className="text-center font-mono text-xs break-all" style={{ color: "var(--fg-muted)" }}>
              {totpSetup.secret}
            </p>
            <label className="block text-sm">
              <span style={{ color: "var(--fg-muted)" }}>Enter code from app</span>
              <input
                className={fieldClass}
                style={fieldStyle}
                value={totpCode}
                onChange={(e) => setTotpCode(e.target.value)}
                autoComplete="one-time-code"
                required
              />
            </label>
            <div className="flex flex-wrap gap-2">
              <button
                type="submit"
                disabled={busy}
                className="rounded-md px-3 py-1.5 text-sm font-medium disabled:opacity-60"
                style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
              >
                Confirm
              </button>
              <button
                type="button"
                className="rounded-md border px-3 py-1.5 text-sm"
                style={{ borderColor: "var(--border)" }}
                onClick={() => setTotpSetup(null)}
              >
                Cancel
              </button>
            </div>
          </form>
        ) : null}
      </div>

      <div className="space-y-3 border-t pt-4" style={{ borderColor: "var(--border)" }}>
        <div className="font-medium">Passkeys</div>
        {status?.webauthn_credentials?.length ? (
          <ul className="space-y-2 text-sm">
            {status.webauthn_credentials.map((c) => (
              <li key={c.id} className="flex flex-wrap items-center justify-between gap-2">
                <span>
                  {c.name}{" "}
                  <span style={{ color: "var(--fg-muted)" }}>
                    · {new Date(c.created_at).toLocaleString()}
                  </span>
                </span>
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => void removePasskey(c.id)}
                  className="rounded-md border px-2 py-1 text-xs disabled:opacity-60"
                  style={{ borderColor: "var(--border)" }}
                >
                  Remove
                </button>
              </li>
            ))}
          </ul>
        ) : (
          <p className="text-sm" style={{ color: "var(--fg-muted)" }}>
            No passkeys registered.
          </p>
        )}
        <div className="flex flex-wrap items-end gap-2">
          <label className="block text-sm">
            <span style={{ color: "var(--fg-muted)" }}>Name</span>
            <input
              className={fieldClass}
              style={fieldStyle}
              value={passkeyName}
              onChange={(e) => setPasskeyName(e.target.value)}
            />
          </label>
          <button
            type="button"
            disabled={busy}
            onClick={() => void addPasskey()}
            className="rounded-md px-3 py-2 text-sm font-medium disabled:opacity-60"
            style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
          >
            Add passkey
          </button>
        </div>
      </div>

      {status?.required ? (
        <div className="space-y-3 border-t pt-4" style={{ borderColor: "var(--border)" }}>
          <div className="text-sm" style={{ color: "var(--fg-muted)" }}>
            Recovery codes left: {status.recovery_codes_left}
          </div>
          <button
            type="button"
            disabled={busy}
            onClick={() => void regenCodes()}
            className="rounded-md border px-3 py-1.5 text-sm disabled:opacity-60"
            style={{ borderColor: "var(--border)" }}
          >
            Regenerate recovery codes
          </button>
        </div>
      ) : null}

      {(status?.totp_enabled || (status?.webauthn_credentials?.length ?? 0) > 0) ? (
        <label className="block text-sm border-t pt-4" style={{ borderColor: "var(--border)" }}>
          <span style={{ color: "var(--fg-muted)" }}>Confirm password for disable / remove / regenerate</span>
          <input
            className={fieldClass}
            style={fieldStyle}
            type="password"
            autoComplete="current-password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
          />
        </label>
      ) : null}
    </div>
  );
}

export function SettingsPage() {
  const { isAdmin } = useOutletContext<{
    onUserPatch: (patch: Partial<User>) => void;
    user: User;
    isAdmin: boolean;
  }>();
  const { setBranding, refresh: refreshBranding } = useBranding();
  const [settings, setSettings] = useState<Record<string, string> | null>(null);
  const [publicURL, setPublicURL] = useState("");
  const [retentionDays, setRetentionDays] = useState("30");
  const [brandName, setBrandName] = useState("");
  const [logoURL, setLogoURL] = useState("");
  const [faviconURL, setFaviconURL] = useState("");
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
        setBrandName(s.brand_name ?? "");
        setLogoURL(s.logo_url ?? "");
        setFaviconURL(s.favicon_url ?? "");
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
      const next = await api.patchSettings({
        public_url: publicURL,
        retention_days: days,
        brand_name: brandName,
        logo_url: logoURL,
        favicon_url: faviconURL,
      });
      setSettings(next);
      setPublicURL(next.public_url ?? publicURL);
      setRetentionDays(next.retention_days ?? String(days));
      setBrandName(next.brand_name ?? brandName);
      setLogoURL(next.logo_url ?? logoURL);
      setFaviconURL(next.favicon_url ?? faviconURL);
      setBranding({
        brand_name: next.brand_name ?? "",
        logo_url: next.logo_url ?? "",
        favicon_url: next.favicon_url ?? "",
      });
      await refreshBranding();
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

            <div className="space-y-4 border-t pt-4" style={{ borderColor: "var(--border)" }}>
              <h3 className="text-base font-semibold" style={{ fontFamily: "var(--font-display)" }}>
                Branding
              </h3>
              <p className="text-sm" style={{ color: "var(--fg-muted)" }}>
                Shown in the admin panel and inherited by agent status pages when they leave brand
                fields blank. Public status pages keep their own logo/favicon.
              </p>
              <label className="block text-sm">
                <span style={{ color: "var(--fg-muted)" }}>Brand name</span>
                <input
                  className={fieldClass}
                  style={fieldStyle}
                  value={brandName}
                  onChange={(e) => {
                    setSaved(false);
                    setBrandName(e.target.value);
                  }}
                  placeholder="Status"
                />
              </label>
              <BrandAssetField
                label="Logo (optional)"
                value={logoURL}
                onChange={(v) => {
                  setSaved(false);
                  setLogoURL(v);
                }}
                preview="logo"
              />
              <BrandAssetField
                label="Favicon (optional)"
                value={faviconURL}
                onChange={(v) => {
                  setSaved(false);
                  setFaviconURL(v);
                }}
                preview="favicon"
              />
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

function overviewHealth(
  data: Overview | null,
  t: (key: string) => string,
): { label: string; color: string } {
  if (!data) {
    return { label: t("overview.health.loading"), color: "var(--fg-muted)" };
  }
  const warn = data.checks_warn ?? 0;
  const total =
    data.checks_up + data.checks_down + warn + data.checks_unknown + data.checks_maintenance;
  if (total === 0) {
    return { label: t("overview.health.none"), color: "var(--fg-muted)" };
  }
  if (data.checks_down === total) {
    return { label: t("overview.health.major"), color: "var(--danger)" };
  }
  if (data.checks_down > 0) {
    return { label: t("overview.health.partial"), color: "var(--danger)" };
  }
  if (warn > 0 || data.checks_unknown > 0) {
    return { label: t("overview.health.degraded"), color: "var(--warn)" };
  }
  if (data.checks_maintenance === total) {
    return { label: t("overview.health.maintenance"), color: "var(--warn)" };
  }
  return { label: t("overview.health.ok"), color: "var(--ok)" };
}

function PageHeader({ title, subtitle }: { title: string; subtitle: string }) {
  return (
    <div>
      <h1 className="text-2xl font-semibold sm:text-3xl" style={{ fontFamily: "var(--font-display)" }}>
        {title}
      </h1>
      <p className="mt-0.5 text-sm" style={{ color: "var(--fg-muted)" }}>
        {subtitle}
      </p>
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
