import { FormEvent, useEffect, useState, type ReactNode } from "react";
import { Link, Navigate, Route, Routes } from "react-router-dom";
import { api, type AlertChannel, type AlertRule } from "@/lib/api";

function PageHeader({
  title,
  subtitle,
  action,
}: {
  title: string;
  subtitle: string;
  action?: ReactNode;
}) {
  return (
    <div className="flex flex-wrap items-end justify-between gap-4">
      <div>
        <h1 className="text-3xl font-semibold" style={{ fontFamily: "var(--font-display)" }}>
          {title}
        </h1>
        <p className="mt-1" style={{ color: "var(--fg-muted)" }}>
          {subtitle}
        </p>
      </div>
      {action}
    </div>
  );
}

const field = "mt-1 w-full rounded-md border px-3 py-2";
const fieldStyle = { borderColor: "var(--border)", background: "var(--bg)" };

const TRIGGERS = [
  { id: "down", label: "Down" },
  { id: "recovery", label: "Recovery" },
  { id: "ssl_warn", label: "SSL warning" },
  { id: "ssl_crit", label: "SSL critical" },
];

function AlertsNav() {
  return (
    <div className="flex gap-2 text-sm">
      <Link
        to="/admin/alerts/channels"
        className="rounded-md border px-3 py-1.5"
        style={{ borderColor: "var(--border)" }}
      >
        Channels
      </Link>
      <Link
        to="/admin/alerts/rules"
        className="rounded-md border px-3 py-1.5"
        style={{ borderColor: "var(--border)" }}
      >
        Rules
      </Link>
    </div>
  );
}

export function AlertsRoutes() {
  return (
    <Routes>
      <Route index element={<Navigate to="channels" replace />} />
      <Route path="channels" element={<ChannelsPage />} />
      <Route path="rules" element={<RulesPage />} />
      <Route path="*" element={<Navigate to="channels" replace />} />
    </Routes>
  );
}

function ChannelsPage() {
  const [channels, setChannels] = useState<AlertChannel[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [showForm, setShowForm] = useState(false);

  const reload = () =>
    api
      .listAlertChannels()
      .then(setChannels)
      .catch((e: Error) => setError(e.message));

  useEffect(() => {
    void reload();
  }, []);

  return (
    <div className="space-y-6">
      <PageHeader
        title="Alert channels"
        subtitle="SMTP and webhook endpoints for notifications."
        action={
          <button
            type="button"
            className="rounded-md px-3 py-2 text-sm font-medium"
            style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
            onClick={() => setShowForm((v) => !v)}
          >
            {showForm ? "Cancel" : "Add channel"}
          </button>
        }
      />
      <AlertsNav />
      {error ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}
      {showForm ? (
        <ChannelForm
          onSaved={async () => {
            setShowForm(false);
            await reload();
          }}
        />
      ) : null}
      {!channels ? (
        <p style={{ color: "var(--fg-muted)" }}>Loading…</p>
      ) : channels.length === 0 ? (
        <Empty>No channels yet. Add SMTP or a webhook URL.</Empty>
      ) : (
        <ul className="space-y-3">
          {channels.map((ch) => (
            <li
              key={ch.id}
              className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border px-4 py-3"
              style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
            >
              <div>
                <div className="font-medium">
                  {ch.name || `Channel #${ch.id}`}{" "}
                  <span className="text-xs uppercase" style={{ color: "var(--fg-muted)" }}>
                    {ch.type}
                  </span>
                </div>
                <div className="mt-1 text-xs" style={{ color: "var(--fg-muted)" }}>
                  {summarizeConfig(ch)}
                </div>
              </div>
              <button
                type="button"
                className="text-sm"
                style={{ color: "var(--danger)" }}
                onClick={() => {
                  if (!confirm("Delete this channel?")) return;
                  void api.deleteAlertChannel(ch.id).then(reload);
                }}
              >
                Delete
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

function summarizeConfig(ch: AlertChannel): string {
  try {
    const cfg = JSON.parse(ch.config_json || "{}") as Record<string, unknown>;
    if (ch.type === "smtp") {
      return `${String(cfg.host ?? "")}:${String(cfg.port ?? 587)} → ${Array.isArray(cfg.to) ? cfg.to.join(", ") : ""}`;
    }
    return String(cfg.url ?? "");
  } catch {
    return "";
  }
}

function ChannelForm({ onSaved }: { onSaved: () => Promise<void> }) {
  const [type, setType] = useState<"smtp" | "webhook">("webhook");
  const [name, setName] = useState("");
  const [url, setUrl] = useState("");
  const [host, setHost] = useState("");
  const [port, setPort] = useState(587);
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setSaving(true);
    setError(null);
    try {
      const config =
        type === "webhook"
          ? { url }
          : {
              host,
              port,
              username,
              password,
              from,
              to: to
                .split(",")
                .map((s) => s.trim())
                .filter(Boolean),
            };
      await api.createAlertChannel({ type, name, config });
      await onSaved();
    } catch (err) {
      setError(err instanceof Error ? err.message : "save failed");
    } finally {
      setSaving(false);
    }
  }

  return (
    <form
      onSubmit={(e) => void submit(e)}
      className="max-w-xl space-y-4 rounded-2xl border p-6"
      style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
    >
      {error ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}
      <label className="block text-sm">
        Name
        <input className={field} style={fieldStyle} value={name} onChange={(e) => setName(e.target.value)} />
      </label>
      <label className="block text-sm">
        Type
        <select
          className={field}
          style={fieldStyle}
          value={type}
          onChange={(e) => setType(e.target.value as "smtp" | "webhook")}
        >
          <option value="webhook">Webhook</option>
          <option value="smtp">SMTP email</option>
        </select>
      </label>
      {type === "webhook" ? (
        <label className="block text-sm">
          URL
          <input
            className={field}
            style={fieldStyle}
            value={url}
            onChange={(e) => setUrl(e.target.value)}
            required
            placeholder="https://hooks.slack.com/..."
          />
        </label>
      ) : (
        <div className="grid gap-3 sm:grid-cols-2">
          <label className="block text-sm sm:col-span-2">
            Host
            <input className={field} style={fieldStyle} value={host} onChange={(e) => setHost(e.target.value)} required />
          </label>
          <label className="block text-sm">
            Port
            <input
              type="number"
              className={field}
              style={fieldStyle}
              value={port}
              onChange={(e) => setPort(Number(e.target.value))}
            />
          </label>
          <label className="block text-sm">
            From
            <input className={field} style={fieldStyle} value={from} onChange={(e) => setFrom(e.target.value)} required />
          </label>
          <label className="block text-sm sm:col-span-2">
            To (comma-separated)
            <input className={field} style={fieldStyle} value={to} onChange={(e) => setTo(e.target.value)} required />
          </label>
          <label className="block text-sm">
            Username
            <input className={field} style={fieldStyle} value={username} onChange={(e) => setUsername(e.target.value)} />
          </label>
          <label className="block text-sm">
            Password
            <input
              type="password"
              className={field}
              style={fieldStyle}
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
          </label>
        </div>
      )}
      <button
        type="submit"
        disabled={saving}
        className="rounded-md px-4 py-2 text-sm font-medium disabled:opacity-60"
        style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
      >
        {saving ? "Saving…" : "Create channel"}
      </button>
    </form>
  );
}

function RulesPage() {
  const [rules, setRules] = useState<AlertRule[] | null>(null);
  const [channels, setChannels] = useState<AlertChannel[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [showForm, setShowForm] = useState(false);

  const reload = () =>
    Promise.all([api.listAlertRules(), api.listAlertChannels()])
      .then(([r, c]) => {
        setRules(r);
        setChannels(c);
      })
      .catch((e: Error) => setError(e.message));

  useEffect(() => {
    void reload();
  }, []);

  return (
    <div className="space-y-6">
      <PageHeader
        title="Alert rules"
        subtitle="Map triggers to channels with cooldown."
        action={
          <button
            type="button"
            className="rounded-md px-3 py-2 text-sm font-medium"
            style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
            onClick={() => setShowForm((v) => !v)}
          >
            {showForm ? "Cancel" : "Add rule"}
          </button>
        }
      />
      <AlertsNav />
      {error ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}
      {showForm ? (
        <RuleForm
          channels={channels}
          onSaved={async () => {
            setShowForm(false);
            await reload();
          }}
        />
      ) : null}
      {!rules ? (
        <p style={{ color: "var(--fg-muted)" }}>Loading…</p>
      ) : rules.length === 0 ? (
        <Empty>No rules yet. Create a channel first, then a rule.</Empty>
      ) : (
        <ul className="space-y-3">
          {rules.map((rule) => (
            <li
              key={rule.id}
              className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border px-4 py-3"
              style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
            >
              <div>
                <div className="font-medium">
                  {rule.name || `Rule #${rule.id}`}
                  {!rule.enabled ? (
                    <span className="ml-2 text-xs" style={{ color: "var(--fg-muted)" }}>
                      disabled
                    </span>
                  ) : null}
                </div>
                <div className="mt-1 text-xs" style={{ color: "var(--fg-muted)" }}>
                  {(rule.triggers ?? []).join(", ")} · cooldown {rule.cooldown_sec}s · channels{" "}
                  {(rule.channel_ids ?? []).join(", ") || "none"}
                </div>
              </div>
              <button
                type="button"
                className="text-sm"
                style={{ color: "var(--danger)" }}
                onClick={() => {
                  if (!confirm("Delete this rule?")) return;
                  void api.deleteAlertRule(rule.id).then(reload);
                }}
              >
                Delete
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

function RuleForm({
  channels,
  onSaved,
}: {
  channels: AlertChannel[];
  onSaved: () => Promise<void>;
}) {
  const [name, setName] = useState("");
  const [triggers, setTriggers] = useState<string[]>(["down", "recovery"]);
  const [channelIds, setChannelIds] = useState<number[]>([]);
  const [cooldown, setCooldown] = useState(300);
  const [enabled, setEnabled] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  function toggleTrigger(id: string) {
    setTriggers((prev) => (prev.includes(id) ? prev.filter((t) => t !== id) : [...prev, id]));
  }
  function toggleChannel(id: number) {
    setChannelIds((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]));
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    setSaving(true);
    setError(null);
    try {
      await api.createAlertRule({
        name,
        triggers,
        channel_ids: channelIds,
        cooldown_sec: cooldown,
        enabled,
      });
      await onSaved();
    } catch (err) {
      setError(err instanceof Error ? err.message : "save failed");
    } finally {
      setSaving(false);
    }
  }

  return (
    <form
      onSubmit={(e) => void submit(e)}
      className="max-w-xl space-y-4 rounded-2xl border p-6"
      style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
    >
      {error ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}
      <label className="block text-sm">
        Name
        <input className={field} style={fieldStyle} value={name} onChange={(e) => setName(e.target.value)} />
      </label>
      <fieldset>
        <legend className="text-sm font-medium">Triggers</legend>
        <div className="mt-2 space-y-2">
          {TRIGGERS.map((t) => (
            <label key={t.id} className="flex items-center gap-2 text-sm">
              <input
                type="checkbox"
                checked={triggers.includes(t.id)}
                onChange={() => toggleTrigger(t.id)}
              />
              {t.label}
            </label>
          ))}
        </div>
      </fieldset>
      <fieldset>
        <legend className="text-sm font-medium">Channels</legend>
        {channels.length === 0 ? (
          <p className="mt-2 text-sm" style={{ color: "var(--fg-muted)" }}>
            No channels — create one first.
          </p>
        ) : (
          <div className="mt-2 space-y-2">
            {channels.map((ch) => (
              <label key={ch.id} className="flex items-center gap-2 text-sm">
                <input
                  type="checkbox"
                  checked={channelIds.includes(ch.id)}
                  onChange={() => toggleChannel(ch.id)}
                />
                {ch.name || `#${ch.id}`} ({ch.type})
              </label>
            ))}
          </div>
        )}
      </fieldset>
      <label className="block text-sm">
        Cooldown (seconds)
        <input
          type="number"
          className={field}
          style={fieldStyle}
          min={0}
          value={cooldown}
          onChange={(e) => setCooldown(Number(e.target.value))}
        />
      </label>
      <label className="flex items-center gap-2 text-sm">
        <input type="checkbox" checked={enabled} onChange={(e) => setEnabled(e.target.checked)} />
        Enabled
      </label>
      <button
        type="submit"
        disabled={saving}
        className="rounded-md px-4 py-2 text-sm font-medium disabled:opacity-60"
        style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
      >
        {saving ? "Saving…" : "Create rule"}
      </button>
    </form>
  );
}

function Empty({ children }: { children: ReactNode }) {
  return (
    <div
      className="rounded-2xl border border-dashed p-6 text-sm"
      style={{ borderColor: "var(--border)", color: "var(--fg-muted)" }}
    >
      {children}
    </div>
  );
}
