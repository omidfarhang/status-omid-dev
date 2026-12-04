import { useEffect, useState, type FormEvent, type ReactNode } from "react";
import { useNavigate, useSearchParams } from "react-router-dom";
import { api, type SSOPublicStatus } from "@/lib/api";
import { useDocumentTitle } from "@/lib/branding";
import {
  credentialToJSON,
  requestOptionsFromServer,
  type ServerRequestOptions,
} from "@/lib/webauthn";

type Props = {
  onAuthed: () => void;
};

export function SetupPage({ onAuthed }: Props) {
  const navigate = useNavigate();
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [setupToken, setSetupToken] = useState("");
  const [tokenRequired, setTokenRequired] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  useDocumentTitle("Setup");

  useEffect(() => {
    api
      .setupStatus()
      .then((s) => setTokenRequired(Boolean(s.setup_token_required)))
      .catch(() => setTokenRequired(false));
  }, []);

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await api.setup(username, password, tokenRequired ? setupToken : undefined);
      onAuthed();
      navigate("/admin");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Setup failed");
    } finally {
      setBusy(false);
    }
  }

  return (
    <AuthCard title="Create admin account" subtitle="First-run bootstrap for this Status install.">
      <form className="space-y-4" onSubmit={(e) => void onSubmit(e)}>
        <Field label="Username" value={username} onChange={setUsername} autoComplete="username" />
        <Field
          label="Password"
          type="password"
          value={password}
          onChange={setPassword}
          autoComplete="new-password"
          minLength={12}
          hint="At least 12 characters, with a letter and a number"
        />
        {tokenRequired ? (
          <Field
            label="Setup token"
            type="password"
            value={setupToken}
            onChange={setSetupToken}
            autoComplete="off"
            hint="Required by SETUP_TOKEN on the server"
          />
        ) : null}
        {error ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}
        <button
          type="submit"
          disabled={busy}
          className="w-full rounded-lg px-4 py-2.5 font-medium disabled:opacity-60"
          style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
        >
          {busy ? "Creating…" : "Create admin"}
        </button>
      </form>
    </AuthCard>
  );
}

type MfaChallenge = {
  token: string;
  methods: string[];
};

export function LoginPage({ onAuthed }: Props) {
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [sso, setSso] = useState<SSOPublicStatus | null>(null);
  const [mfa, setMfa] = useState<MfaChallenge | null>(null);
  const [mfaCode, setMfaCode] = useState("");
  useDocumentTitle("Sign in");

  useEffect(() => {
    api.ssoStatus().then(setSso).catch(() => setSso(null));
    const err = params.get("error");
    if (err) {
      setError(`Sign-in failed (${err.replaceAll("_", " ")})`);
    }
  }, [params]);

  async function finishAuthed() {
    onAuthed();
    navigate("/admin");
  }

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const res = await api.login(username, password);
      if (res.mfa_required && res.mfa_token) {
        setMfa({ token: res.mfa_token, methods: res.mfa_methods ?? [] });
        return;
      }
      await finishAuthed();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Login failed");
    } finally {
      setBusy(false);
    }
  }

  async function onMfaTotp(e: FormEvent) {
    e.preventDefault();
    if (!mfa) return;
    setBusy(true);
    setError(null);
    try {
      await api.loginMfaTotp(mfa.token, mfaCode);
      await finishAuthed();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Verification failed");
    } finally {
      setBusy(false);
    }
  }

  async function onMfaPasskey() {
    if (!mfa) return;
    setBusy(true);
    setError(null);
    try {
      const begin = await api.loginMfaWebAuthnBegin(mfa.token);
      const options = requestOptionsFromServer(begin.publicKey as unknown as ServerRequestOptions);
      const cred = (await navigator.credentials.get({ publicKey: options })) as PublicKeyCredential | null;
      if (!cred) throw new Error("Passkey sign-in was cancelled");
      await api.loginMfaWebAuthnFinish(mfa.token, begin.session_id, credentialToJSON(cred));
      await finishAuthed();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Passkey verification failed");
    } finally {
      setBusy(false);
    }
  }

  const localEnabled = sso?.local_login_enabled !== false;
  const showSSO = Boolean(sso?.oidc_enabled || sso?.saml_enabled);
  const showTotp = Boolean(mfa?.methods.includes("totp"));
  const showPasskey = Boolean(mfa?.methods.includes("webauthn"));
  // Recovery codes are accepted by the TOTP verify endpoint for any enrolled 2FA.
  const showCodeForm = showTotp || Boolean(mfa);

  if (mfa) {
    return (
      <AuthCard title="Two-factor authentication" subtitle="Confirm it’s you with a second factor.">
        <div className="space-y-5">
          {showCodeForm ? (
            <form className="space-y-4" onSubmit={(e) => void onMfaTotp(e)}>
              <Field
                label={showTotp ? "Authenticator or recovery code" : "Recovery code"}
                value={mfaCode}
                onChange={setMfaCode}
                autoComplete="one-time-code"
              />
              {error && !showPasskey ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}
              {error && showPasskey && showTotp ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}
              <button
                type="submit"
                disabled={busy}
                className="w-full rounded-lg px-4 py-2.5 font-medium disabled:opacity-60"
                style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
              >
                {busy ? "Verifying…" : "Verify"}
              </button>
            </form>
          ) : null}

          {showPasskey ? (
            <div className={showCodeForm ? "border-t pt-5 space-y-3" : "space-y-3"} style={{ borderColor: "var(--border)" }}>
              {error && !showTotp ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}
              <button
                type="button"
                disabled={busy}
                onClick={() => void onMfaPasskey()}
                className="w-full rounded-lg border px-4 py-2.5 text-sm font-medium disabled:opacity-60"
                style={{ borderColor: "var(--border)" }}
              >
                {busy ? "Waiting for passkey…" : "Use a passkey"}
              </button>
            </div>
          ) : null}

          <button
            type="button"
            className="text-sm underline-offset-2 hover:underline"
            style={{ color: "var(--fg-muted)" }}
            onClick={() => {
              setMfa(null);
              setMfaCode("");
              setError(null);
              setPassword("");
            }}
          >
            Back to sign in
          </button>
        </div>
      </AuthCard>
    );
  }

  return (
    <AuthCard title="Sign in" subtitle="Session cookie auth for the control plane.">
      {localEnabled ? (
        <form className="space-y-4" onSubmit={(e) => void onSubmit(e)}>
          <Field label="Username" value={username} onChange={setUsername} autoComplete="username" />
          <Field
            label="Password"
            type="password"
            value={password}
            onChange={setPassword}
            autoComplete="current-password"
          />
          {error ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}
          <button
            type="submit"
            disabled={busy}
            className="w-full rounded-lg px-4 py-2.5 font-medium disabled:opacity-60"
            style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
          >
            {busy ? "Signing in…" : "Sign in"}
          </button>
        </form>
      ) : (
        <div className="space-y-3">
          <p className="text-sm" style={{ color: "var(--fg-muted)" }}>
            Local password login is disabled. Use SSO below.
          </p>
          {error ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}
        </div>
      )}

      {showSSO ? (
        <div className="mt-6 space-y-3 border-t pt-6" style={{ borderColor: "var(--border)" }}>
          <div className="text-xs uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
            Single sign-on
          </div>
          {sso?.oidc_enabled ? (
            <a
              href="/api/auth/oidc/start"
              className="block w-full rounded-lg border px-4 py-2.5 text-center text-sm font-medium"
              style={{ borderColor: "var(--border)" }}
            >
              Continue with OIDC
            </a>
          ) : null}
          {sso?.saml_enabled ? (
            <a
              href="/api/auth/saml/login"
              className="block w-full rounded-lg border px-4 py-2.5 text-center text-sm font-medium"
              style={{ borderColor: "var(--border)" }}
            >
              Continue with SAML
            </a>
          ) : null}
        </div>
      ) : null}
    </AuthCard>
  );
}

function AuthCard({
  title,
  subtitle,
  children,
}: {
  title: string;
  subtitle: string;
  children: ReactNode;
}) {
  return (
    <div className="mx-auto flex min-h-screen max-w-md flex-col justify-center px-4 py-12">
      <div className="mb-8">
        <div className="text-xs uppercase tracking-[0.2em]" style={{ color: "var(--fg-muted)" }}>
          Status
        </div>
        <h1 className="mt-2 text-3xl font-semibold" style={{ fontFamily: "var(--font-display)" }}>
          {title}
        </h1>
        <p className="mt-2" style={{ color: "var(--fg-muted)" }}>
          {subtitle}
        </p>
      </div>
      <div className="rounded-2xl border p-6" style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}>
        {children}
      </div>
    </div>
  );
}

function Field({
  label,
  value,
  onChange,
  type = "text",
  autoComplete,
  hint,
  minLength,
}: {
  label: string;
  value: string;
  onChange: (v: string) => void;
  type?: string;
  autoComplete?: string;
  hint?: string;
  minLength?: number;
}) {
  return (
    <label className="block space-y-1.5 text-sm">
      <span style={{ color: "var(--fg-muted)" }}>{label}</span>
      <input
        className="w-full rounded-lg border px-3 py-2 outline-none"
        style={{ borderColor: "var(--border)", background: "var(--bg)", color: "var(--fg)" }}
        type={type}
        value={value}
        autoComplete={autoComplete}
        onChange={(e) => onChange(e.target.value)}
        required
        minLength={minLength}
      />
      {hint ? (
        <span className="text-xs" style={{ color: "var(--fg-muted)" }}>
          {hint}
        </span>
      ) : null}
    </label>
  );
}
