import { useState, type FormEvent, type ReactNode } from "react";
import { useNavigate } from "react-router-dom";
import { api } from "@/lib/api";

type Props = {
  onAuthed: () => void;
};

export function SetupPage({ onAuthed }: Props) {
  const navigate = useNavigate();
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await api.setup(username, password);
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
          hint="At least 8 characters"
        />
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

export function LoginPage({ onAuthed }: Props) {
  const navigate = useNavigate();
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await api.login(username, password);
      onAuthed();
      navigate("/admin");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Login failed");
    } finally {
      setBusy(false);
    }
  }

  return (
    <AuthCard title="Admin sign-in" subtitle="Session cookie auth for the control plane.">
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
}: {
  label: string;
  value: string;
  onChange: (v: string) => void;
  type?: string;
  autoComplete?: string;
  hint?: string;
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
      />
      {hint ? (
        <span className="text-xs" style={{ color: "var(--fg-muted)" }}>
          {hint}
        </span>
      ) : null}
    </label>
  );
}
