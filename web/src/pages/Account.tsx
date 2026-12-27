import { useEffect, useState, type FormEvent } from "react";
import { Feedback } from "@/components/Feedback";
import { useTranslation } from "react-i18next";
import { Link, useOutletContext } from "react-router-dom";
import { PageHeader } from "@/components/PageHeader";
import { api, type MFAStatus, type User } from "@/lib/api";
import { browserTimeZone, useDisplayTimeZone } from "@/lib/timezone";
import { normalizeTheme, persistTheme } from "@/lib/theme";
import {
  creationOptionsFromServer,
  credentialToJSON,
  type ServerCreationOptions,
} from "@/lib/webauthn";

const fieldClass = "ui-field mt-1 w-full px-3 py-2";

type AccountCtx = {
  onUserPatch: (patch: Partial<User>) => void;
  user: User;
  isAdmin: boolean;
};

type PendingMFA =
  | { type: "disable-totp" }
  | { type: "remove-passkey"; id: number }
  | { type: "regen-codes" }
  | null;

function isSSO(user: User): boolean {
  return Boolean(user.auth_provider && user.auth_provider !== "local");
}

export function AccountPage() {
  const { t } = useTranslation();
  const { onUserPatch, user } = useOutletContext<AccountCtx>();
  const sso = isSSO(user);

  const [displayName, setDisplayName] = useState(user.display_name ?? "");
  const [email, setEmail] = useState(user.email ?? "");
  const [profileError, setProfileError] = useState<string | null>(null);
  const [profileSaving, setProfileSaving] = useState(false);
  const [profileSaved, setProfileSaved] = useState(false);

  const [timezone, setTimezone] = useState(user.timezone ?? "");
  const [theme, setTheme] = useState(() => normalizeTheme(user.theme) ?? "system");
  const [prefsError, setPrefsError] = useState<string | null>(null);
  const [prefsSaving, setPrefsSaving] = useState(false);
  const [prefsSaved, setPrefsSaved] = useState(false);

  const [currentPassword, setCurrentPassword] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [pwError, setPwError] = useState<string | null>(null);
  const [pwSaving, setPwSaving] = useState(false);
  const [pwSaved, setPwSaved] = useState(false);

  useEffect(() => {
    setDisplayName(user.display_name ?? "");
    setEmail(user.email ?? "");
  }, [user.display_name, user.email]);

  useEffect(() => {
    const next = normalizeTheme(user.theme);
    if (next) setTheme(next);
  }, [user.theme]);

  async function onSaveProfile(e: FormEvent) {
    e.preventDefault();
    setProfileSaving(true);
    setProfileError(null);
    setProfileSaved(false);
    try {
      const body: { display_name: string; email?: string } = {
        display_name: displayName.trim(),
      };
      if (!sso) body.email = email.trim();
      const next = await api.updateMe(body);
      onUserPatch?.({
        display_name: next.display_name,
        email: next.email,
      });
      setDisplayName(next.display_name ?? "");
      setEmail(next.email ?? "");
      setProfileSaved(true);
    } catch (err) {
      setProfileError(err instanceof Error ? err.message : t("account.profile.saveFailed"));
    } finally {
      setProfileSaving(false);
    }
  }

  async function onSavePrefs(e: FormEvent) {
    e.preventDefault();
    setPrefsSaving(true);
    setPrefsError(null);
    setPrefsSaved(false);
    try {
      const next = await api.patchSettings({ theme, timezone });
      const normalized = normalizeTheme(next.theme ?? theme);
      if (normalized) {
        setTheme(normalized);
        persistTheme(normalized);
        onUserPatch?.({ theme: normalized, timezone: next.timezone });
      }
      setPrefsSaved(true);
    } catch (err) {
      setPrefsError(err instanceof Error ? err.message : t("account.preferences.saveFailed"));
    } finally {
      setPrefsSaving(false);
    }
  }

  async function onChangePassword(e: FormEvent) {
    e.preventDefault();
    setPwError(null);
    setPwSaved(false);
    if (newPassword !== confirmPassword) {
      setPwError(t("account.password.mismatch"));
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
      setPwError(err instanceof Error ? err.message : t("account.password.failed"));
    } finally {
      setPwSaving(false);
    }
  }

  const roleLabel =
    user.role === "admin" ? t("role.admin") : user.role === "viewer" ? t("role.viewer") : user.role;

  return (
    <div className="space-y-6">
      <PageHeader title={t("account.title")} subtitle={t("account.subtitle")} />

      <form
        className="space-y-4 rounded-2xl border p-6"
        style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
        onSubmit={(e) => void onSaveProfile(e)}
      >
        <h2 className="text-base font-semibold">
          {t("account.profile.title")}
        </h2>
        <div className="grid gap-3 sm:grid-cols-2">
          <label className="block text-sm">
            <span style={{ color: "var(--fg-muted)" }}>{t("account.profile.username")}</span>
            <input className={fieldClass} value={user.username} disabled />
          </label>
          <label className="block text-sm">
            <span style={{ color: "var(--fg-muted)" }}>{t("account.profile.role")}</span>
            <input className={fieldClass} value={roleLabel} disabled />
          </label>
          <label className="block text-sm">
            <span style={{ color: "var(--fg-muted)" }}>{t("account.profile.provider")}</span>
            <input
              className={fieldClass}
              value={user.auth_provider || "local"}
              disabled
            />
          </label>
          <label className="block text-sm">
            <span style={{ color: "var(--fg-muted)" }}>{t("account.profile.displayName")}</span>
            <input
              className={fieldClass}
              value={displayName}
              onChange={(e) => {
                setProfileSaved(false);
                setDisplayName(e.target.value);
              }}
              autoComplete="name"
            />
          </label>
          <label className="block text-sm sm:col-span-2">
            <span style={{ color: "var(--fg-muted)" }}>{t("account.profile.email")}</span>
            <input
              className={fieldClass}
              type="email"
              value={email}
              disabled={sso}
              onChange={(e) => {
                setProfileSaved(false);
                setEmail(e.target.value);
              }}
              autoComplete="email"
            />
            {sso ? (
              <span className="mt-1 block text-xs" style={{ color: "var(--fg-muted)" }}>
                {t("account.profile.emailSsoHint")}
              </span>
            ) : null}
          </label>
        </div>
        {profileError ? <Feedback kind="error">{profileError}</Feedback> : null}
        <div className="flex flex-wrap items-center gap-3">
          <button
            type="submit"
            disabled={profileSaving}
            className="rounded-md px-4 py-2 text-sm font-medium disabled:opacity-60"
            style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
          >
            {profileSaving ? t("account.saving") : t("account.profile.save")}
          </button>
          {profileSaved ? (
            <Feedback kind="success">
              {t("account.saved")}
            </Feedback>
          ) : null}
        </div>
      </form>

      <form
        className="space-y-4 rounded-2xl border p-6"
        style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
        onSubmit={(e) => void onSavePrefs(e)}
      >
        <h2 className="text-base font-semibold">
          {t("account.preferences.title")}
        </h2>
        {prefsError ? <Feedback kind="error">{prefsError}</Feedback> : null}
        <label className="block text-sm">
          <span style={{ color: "var(--fg-muted)" }}>{t("account.preferences.theme")}</span>
          <select
            className={fieldClass}
            value={theme}
            onChange={(e) => {
              setPrefsSaved(false);
              setTheme(e.target.value as "light" | "dark" | "system");
            }}
          >
            <option value="system">{t("account.preferences.themeSystem")}</option>
            <option value="light">{t("account.preferences.themeLight")}</option>
            <option value="dark">{t("account.preferences.themeDark")}</option>
          </select>
        </label>
        <label className="block text-sm">
          <span className="text-[var(--fg-muted)]">{t("maintenance.timezone")}</span>
          <select className={fieldClass} value={timezone} onChange={(event) => {
            setPrefsSaved(false);
            setTimezone(event.target.value);
          }}>
            <option value="">{t("maintenance.timezoneBrowser")} ({browserTimeZone})</option>
            {Array.from(new Set(["UTC", timezone, ...Intl.supportedValuesOf("timeZone")])).filter(Boolean)
              .map((zone) => <option key={zone} value={zone}>{zone}</option>)}
          </select>
        </label>
        <div className="flex flex-wrap items-center gap-3">
          <button
            type="submit"
            disabled={prefsSaving}
            className="rounded-md px-4 py-2 text-sm font-medium disabled:opacity-60"
            style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
          >
            {prefsSaving ? t("account.saving") : t("account.preferences.save")}
          </button>
          {prefsSaved ? (
            <Feedback kind="success">
              {t("account.saved")}
            </Feedback>
          ) : null}
          <Link to="/" className="text-sm underline-offset-2 hover:underline" style={{ color: "var(--fg-muted)" }}>
            {t("account.preferences.viewPublic")}
          </Link>
        </div>
      </form>

      {user.has_password !== false ? (
        <form
          className="space-y-4 rounded-2xl border p-6"
          style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
          onSubmit={(e) => void onChangePassword(e)}
        >
          <h2 className="text-base font-semibold">
            {t("account.password.title")}
          </h2>
          <label className="block text-sm">
            <span style={{ color: "var(--fg-muted)" }}>{t("account.password.current")}</span>
            <input
              className={fieldClass}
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
            <span style={{ color: "var(--fg-muted)" }}>{t("account.password.new")}</span>
            <input
              className={fieldClass}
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
              {t("account.password.hint")}
            </span>
          </label>
          <label className="block text-sm">
            <span style={{ color: "var(--fg-muted)" }}>{t("account.password.confirm")}</span>
            <input
              className={fieldClass}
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
          {pwError ? <Feedback kind="error">{pwError}</Feedback> : null}
          <div className="flex flex-wrap items-center gap-3">
            <button
              type="submit"
              disabled={pwSaving}
              className="rounded-md px-4 py-2 text-sm font-medium disabled:opacity-60"
              style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
            >
              {pwSaving ? t("account.password.updating") : t("account.password.update")}
            </button>
            {pwSaved ? (
              <Feedback kind="success">
                {t("account.password.updated")}
              </Feedback>
            ) : null}
          </div>
        </form>
      ) : (
        <div
          className="rounded-2xl border p-6 text-sm"
          style={{ borderColor: "var(--border)", color: "var(--fg-muted)" }}
        >
          {t("account.password.ssoOnly")}
        </div>
      )}

      {user.has_password !== false ? <AccountMFASection /> : null}
    </div>
  );
}

function AccountMFASection() {
  const { t } = useTranslation();
  const timeZone = useDisplayTimeZone();
  const [status, setStatus] = useState<MFAStatus | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [totpSetup, setTotpSetup] = useState<{ secret: string; qr: string } | null>(null);
  const [totpCode, setTotpCode] = useState("");
  const [recoveryCodes, setRecoveryCodes] = useState<string[] | null>(null);
  const [copied, setCopied] = useState(false);
  const [password, setPassword] = useState("");
  const [passkeyName, setPasskeyName] = useState("Passkey");
  const [pending, setPending] = useState<PendingMFA>(null);

  async function refresh() {
    const st = await api.getMfaStatus();
    setStatus(st);
  }

  useEffect(() => {
    setLoading(true);
    refresh()
      .catch((e: Error) => setError(e.message))
      .finally(() => setLoading(false));
  }, []);

  function clearPending() {
    setPending(null);
    setPassword("");
  }

  async function startTotp() {
    setBusy(true);
    setError(null);
    try {
      const res = await api.totpBegin();
      setTotpSetup({ secret: res.secret, qr: res.qr_data_url });
      setTotpCode("");
    } catch (e) {
      setError(e instanceof Error ? e.message : t("account.mfa.totpStartFailed"));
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
      setError(err instanceof Error ? err.message : t("account.mfa.invalidCode"));
    } finally {
      setBusy(false);
    }
  }

  async function runPending() {
    if (!pending) return;
    if (!password) {
      setError(t("account.mfa.passwordRequired"));
      return;
    }
    setBusy(true);
    setError(null);
    try {
      if (pending.type === "disable-totp") {
        await api.totpDisable(password);
      } else if (pending.type === "remove-passkey") {
        await api.webauthnDelete(pending.id, password);
      } else {
        const res = await api.regenerateRecoveryCodes(password);
        setRecoveryCodes(res.recovery_codes);
      }
      clearPending();
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : t("account.mfa.actionFailed"));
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
      if (!cred) throw new Error(t("account.mfa.passkeyCancelled"));
      const res = await api.webauthnRegisterFinish(begin.session_id, passkeyName, credentialToJSON(cred));
      if (res.recovery_codes?.length) setRecoveryCodes(res.recovery_codes);
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : t("account.mfa.passkeyFailed"));
    } finally {
      setBusy(false);
    }
  }

  async function copyRecoveryCodes() {
    if (!recoveryCodes?.length) return;
    try {
      await navigator.clipboard.writeText(recoveryCodes.join("\n"));
      setCopied(true);
      window.setTimeout(() => setCopied(false), 2000);
    } catch {
      setError(t("account.mfa.copyFailed"));
    }
  }

  function confirmPanel(active: boolean) {
    if (!active) return null;
    return (
      <div className="mt-3 space-y-2 rounded-lg border p-3" style={{ borderColor: "var(--border)", background: "var(--bg)" }}>
        <label className="block text-sm">
          <span style={{ color: "var(--fg-muted)" }}>{t("account.mfa.confirmPassword")}</span>
          <input
            className={fieldClass}
            type="password"
            autoComplete="current-password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
          />
        </label>
        <div className="flex flex-wrap gap-2">
          <button
            type="button"
            disabled={busy}
            onClick={() => void runPending()}
            className="rounded-md px-3 py-1.5 text-sm font-medium disabled:opacity-60"
            style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
          >
            {t("account.mfa.confirm")}
          </button>
          <button
            type="button"
            disabled={busy}
            onClick={clearPending}
            className="rounded-md border px-3 py-1.5 text-sm disabled:opacity-60"
            style={{ borderColor: "var(--border)" }}
          >
            {t("account.mfa.cancel")}
          </button>
        </div>
      </div>
    );
  }

  const totpStatusLabel = loading
    ? t("loading")
    : status?.totp_enabled
      ? t("account.mfa.totpEnabled")
      : t("account.mfa.totpDisabled");

  return (
    <div className="space-y-4 rounded-2xl border p-6" style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}>
      <div>
        <h2 className="text-base font-semibold">
          {t("account.mfa.title")}
        </h2>
        <p className="mt-1 text-sm" style={{ color: "var(--fg-muted)" }}>
          {t("account.mfa.subtitle")}
        </p>
      </div>

      {error ? <Feedback kind="error">{error}</Feedback> : null}

      {recoveryCodes ? (
        <div className="rounded-lg border p-4 text-sm" style={{ borderColor: "var(--border)", background: "var(--bg)" }}>
          <p className="font-medium">{t("account.mfa.recoverySaveNow")}</p>
          <ul className="mt-3 grid gap-1 font-mono text-sm sm:grid-cols-2">
            {recoveryCodes.map((c) => (
              <li key={c}>{c}</li>
            ))}
          </ul>
          <div className="mt-3 flex flex-wrap gap-3">
            <button
              type="button"
              className="text-sm underline-offset-2 hover:underline"
              style={{ color: "var(--fg-muted)" }}
              onClick={() => void copyRecoveryCodes()}
            >
              {copied ? t("account.mfa.copied") : t("account.mfa.copyCodes")}
            </button>
            <button
              type="button"
              className="text-sm underline-offset-2 hover:underline"
              style={{ color: "var(--fg-muted)" }}
              onClick={() => {
                setRecoveryCodes(null);
                setCopied(false);
              }}
            >
              {t("account.mfa.codesSaved")}
            </button>
          </div>
        </div>
      ) : null}

      <div className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <div className="font-medium">{t("account.mfa.totpTitle")}</div>
            <div className="text-sm" style={{ color: "var(--fg-muted)" }}>
              {totpStatusLabel}
            </div>
          </div>
          {loading ? null : status?.totp_enabled ? (
            <button
              type="button"
              disabled={busy}
              onClick={() => {
                setError(null);
                setPending({ type: "disable-totp" });
                setPassword("");
              }}
              className="rounded-md border px-3 py-1.5 text-sm disabled:opacity-60"
              style={{ borderColor: "var(--border)" }}
            >
              {t("account.mfa.disable")}
            </button>
          ) : !totpSetup ? (
            <button
              type="button"
              disabled={busy}
              onClick={() => void startTotp()}
              className="rounded-md px-3 py-1.5 text-sm font-medium disabled:opacity-60"
              style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
            >
              {t("account.mfa.setup")}
            </button>
          ) : null}
        </div>
        {confirmPanel(pending?.type === "disable-totp")}

        {totpSetup ? (
          <form className="space-y-3 rounded-lg border p-4" style={{ borderColor: "var(--border)" }} onSubmit={(e) => void confirmTotp(e)}>
            <img src={totpSetup.qr} alt={t("account.mfa.qrAlt")} className="mx-auto h-[200px] w-[200px] rounded bg-white p-2" />
            <p className="text-center font-mono text-xs break-all" style={{ color: "var(--fg-muted)" }}>
              {totpSetup.secret}
            </p>
            <label className="block text-sm">
              <span style={{ color: "var(--fg-muted)" }}>{t("account.mfa.enterCode")}</span>
              <input
                className={fieldClass}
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
                {t("account.mfa.confirm")}
              </button>
              <button
                type="button"
                className="rounded-md border px-3 py-1.5 text-sm"
                style={{ borderColor: "var(--border)" }}
                onClick={() => setTotpSetup(null)}
              >
                {t("account.mfa.cancel")}
              </button>
            </div>
          </form>
        ) : null}
      </div>

      <div className="space-y-3 border-t pt-4" style={{ borderColor: "var(--border)" }}>
        <div className="font-medium">{t("account.mfa.passkeysTitle")}</div>
        {loading ? (
          <p className="text-sm" style={{ color: "var(--fg-muted)" }}>
            {t("loading")}
          </p>
        ) : status?.webauthn_credentials?.length ? (
          <ul className="space-y-2 text-sm">
            {status.webauthn_credentials.map((c) => (
              <li key={c.id}>
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <span>
                    {c.name}{" "}
                    <span style={{ color: "var(--fg-muted)" }}>
                      · {new Date(c.created_at).toLocaleString(undefined, { timeZone })}
                    </span>
                  </span>
                  <button
                    type="button"
                    disabled={busy}
                    onClick={() => {
                      setError(null);
                      setPending({ type: "remove-passkey", id: c.id });
                      setPassword("");
                    }}
                    className="rounded-md border px-2 py-1 text-xs disabled:opacity-60"
                    style={{ borderColor: "var(--border)" }}
                  >
                    {t("account.mfa.remove")}
                  </button>
                </div>
                {confirmPanel(pending?.type === "remove-passkey" && pending.id === c.id)}
              </li>
            ))}
          </ul>
        ) : (
          <p className="text-sm" style={{ color: "var(--fg-muted)" }}>
            {t("account.mfa.noPasskeys")}
          </p>
        )}
        <div className="flex flex-wrap items-end gap-2">
          <label className="block text-sm">
            <span style={{ color: "var(--fg-muted)" }}>{t("account.mfa.passkeyName")}</span>
            <input
              className={fieldClass}
              value={passkeyName}
              onChange={(e) => setPasskeyName(e.target.value)}
            />
          </label>
          <button
            type="button"
            disabled={busy || loading}
            onClick={() => void addPasskey()}
            className="rounded-md px-3 py-2 text-sm font-medium disabled:opacity-60"
            style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
          >
            {t("account.mfa.addPasskey")}
          </button>
        </div>
      </div>

      {status?.required ? (
        <div className="space-y-3 border-t pt-4" style={{ borderColor: "var(--border)" }}>
          <div className="text-sm" style={{ color: "var(--fg-muted)" }}>
            {t("account.mfa.recoveryLeft", { count: status.recovery_codes_left })}
          </div>
          <button
            type="button"
            disabled={busy}
            onClick={() => {
              setError(null);
              setPending({ type: "regen-codes" });
              setPassword("");
            }}
            className="rounded-md border px-3 py-1.5 text-sm disabled:opacity-60"
            style={{ borderColor: "var(--border)" }}
          >
            {t("account.mfa.regenerate")}
          </button>
          {confirmPanel(pending?.type === "regen-codes")}
        </div>
      ) : null}
    </div>
  );
}
