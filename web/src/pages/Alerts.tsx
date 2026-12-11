import { FormEvent, useCallback, useEffect, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Link, Navigate, NavLink, Route, Routes, useOutletContext, useSearchParams } from "react-router-dom";
import { ADMIN_PAGE_SIZE, Pagination } from "@/components/Pagination";
import { PageHeader } from "@/components/PageHeader";
import { api, type Agent, type AlertChannel, type AlertEvent, type AlertRule } from "@/lib/api";

const field = "mt-1 w-full rounded-md border px-3 py-2";
const fieldStyle = { borderColor: "var(--border)", background: "var(--bg)" };

const TRIGGER_IDS = ["down", "minor", "recovery", "ssl_warn", "ssl_crit", "agent_health"] as const;

type HeaderRow = { key: string; value: string };

type AdminCtx = { isAdmin: boolean };

function triggerLabelKey(id: string): string {
  switch (id) {
    case "down":
      return "alerts.triggers.down";
    case "minor":
      return "alerts.triggers.minor";
    case "recovery":
      return "alerts.triggers.recovery";
    case "ssl_warn":
      return "alerts.triggers.sslWarn";
    case "ssl_crit":
      return "alerts.triggers.sslCrit";
    case "agent_health":
      return "alerts.triggers.agentHealth";
    case "test":
      return "alerts.triggers.test";
    default:
      return id;
  }
}

function formatCooldown(sec: number): string {
  if (sec <= 0) return "0s";
  if (sec % 3600 === 0) return `${sec / 3600}h`;
  if (sec % 60 === 0) return `${sec / 60}m`;
  return `${sec}s`;
}

function AlertsNav() {
  const { t } = useTranslation();
  const linkClass = ({ isActive }: { isActive: boolean }) =>
    `rounded-md border px-3 py-1.5 text-sm ${isActive ? "font-medium" : ""}`;
  const linkStyle = ({ isActive }: { isActive: boolean }) => ({
    borderColor: "var(--border)",
    background: isActive ? "var(--accent)" : "var(--bg-elevated)",
    color: isActive ? "var(--accent-fg)" : "inherit",
  });

  return (
    <div className="flex flex-wrap gap-2">
      <NavLink to="/admin/alerts/channels" className={linkClass} style={linkStyle}>
        {t("alerts.nav.channels")}
      </NavLink>
      <NavLink to="/admin/alerts/rules" className={linkClass} style={linkStyle}>
        {t("alerts.nav.rules")}
      </NavLink>
      <NavLink to="/admin/alerts/delivery" className={linkClass} style={linkStyle}>
        {t("alerts.nav.delivery")}
      </NavLink>
    </div>
  );
}

export function AlertsRoutes() {
  return (
    <Routes>
      <Route index element={<Navigate to="channels" replace />} />
      <Route path="channels" element={<ChannelsPage />} />
      <Route path="rules" element={<RulesPage />} />
      <Route path="delivery" element={<DeliveryPage />} />
      <Route path="*" element={<Navigate to="channels" replace />} />
    </Routes>
  );
}

function ChannelsPage() {
  const { t } = useTranslation();
  const { isAdmin } = useOutletContext<AdminCtx>();
  const [channels, setChannels] = useState<AlertChannel[] | null>(null);
  const [total, setTotal] = useState(0);
  const [offset, setOffset] = useState(0);
  const [error, setError] = useState<string | null>(null);
  const [editing, setEditing] = useState<AlertChannel | "new" | null>(null);
  const [testMsg, setTestMsg] = useState<Record<number, { ok: boolean; text: string }>>({});
  const [testingId, setTestingId] = useState<number | null>(null);

  const reload = useCallback(() => {
    api
      .listAlertChannels({ limit: ADMIN_PAGE_SIZE, offset })
      .then((page) => {
        setChannels(page.items);
        setTotal(page.total);
        setError(null);
      })
      .catch((e: Error) => setError(e.message));
  }, [offset]);

  useEffect(() => {
    void reload();
  }, [reload]);

  async function sendTest(id: number) {
    setTestingId(id);
    setTestMsg((prev) => {
      const next = { ...prev };
      delete next[id];
      return next;
    });
    try {
      const res = await api.testAlertChannel(id);
      setTestMsg((prev) => ({
        ...prev,
        [id]: {
          ok: res.status === "sent",
          text: res.status === "sent" ? t("alerts.testSent") : res.detail || t("alerts.testFailed"),
        },
      }));
    } catch (e) {
      setTestMsg((prev) => ({
        ...prev,
        [id]: { ok: false, text: e instanceof Error ? e.message : t("alerts.testFailed") },
      }));
    } finally {
      setTestingId(null);
    }
  }

  return (
    <div className="space-y-6">
      <PageHeader
        title={t("alerts.channelsTitle")}
        subtitle={t("alerts.channelsSubtitle")}
        action={
          isAdmin ? (
            <button
              type="button"
              className="rounded-md px-3 py-2 text-sm font-medium"
              style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
              onClick={() => setEditing((v) => (v === "new" ? null : "new"))}
            >
              {editing === "new" ? t("alerts.cancel") : t("alerts.addChannel")}
            </button>
          ) : undefined
        }
      />
      <AlertsNav />
      {error ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}
      {isAdmin && editing === "new" ? (
        <ChannelForm
          key="new"
          onSaved={async () => {
            setEditing(null);
            reload();
          }}
          onCancel={() => setEditing(null)}
        />
      ) : null}
      {isAdmin && editing && editing !== "new" ? (
        <ChannelForm
          key={editing.id}
          initial={editing}
          onSaved={async () => {
            setEditing(null);
            reload();
          }}
          onCancel={() => setEditing(null)}
        />
      ) : null}
      {!channels ? (
        <p style={{ color: "var(--fg-muted)" }}>{t("alerts.loading")}</p>
      ) : channels.length === 0 ? (
        <Empty>
          <p>{t("alerts.emptyChannels")}</p>
          {isAdmin ? (
            <button
              type="button"
              className="mt-3 rounded-md px-3 py-1.5 text-sm font-medium"
              style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
              onClick={() => setEditing("new")}
            >
              {t("alerts.addChannel")}
            </button>
          ) : null}
        </Empty>
      ) : (
        <ul className="space-y-3">
          {channels.map((ch) => (
            <li
              key={ch.id}
              className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border px-4 py-3"
              style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
            >
              <div className="min-w-0">
                <div className="font-medium">
                  {ch.name || t("alerts.channelFallback", { id: ch.id })}{" "}
                  <span className="text-xs uppercase" style={{ color: "var(--fg-muted)" }}>
                    {t(TYPE_LABELS[ch.type] ?? ch.type)}
                  </span>
                </div>
                <div className="mt-1 truncate text-xs" style={{ color: "var(--fg-muted)" }}>
                  {summarizeConfig(ch)}
                </div>
                {testMsg[ch.id] ? (
                  <p
                    className="mt-1 text-xs"
                    style={{ color: testMsg[ch.id].ok ? "var(--success, #16a34a)" : "var(--danger)" }}
                  >
                    {testMsg[ch.id].text}
                  </p>
                ) : null}
              </div>
              {isAdmin ? (
                <div className="flex flex-wrap gap-3 text-sm">
                  <button
                    type="button"
                    disabled={testingId === ch.id}
                    onClick={() => void sendTest(ch.id)}
                    className="underline-offset-2 hover:underline disabled:opacity-60"
                  >
                    {testingId === ch.id ? t("alerts.testing") : t("alerts.sendTest")}
                  </button>
                  <button
                    type="button"
                    onClick={() => setEditing(ch)}
                    className="underline-offset-2 hover:underline"
                  >
                    {t("alerts.edit")}
                  </button>
                  <button
                    type="button"
                    style={{ color: "var(--danger)" }}
                    onClick={() => {
                      if (!confirm(t("alerts.deleteChannelConfirm"))) return;
                      void api.deleteAlertChannel(ch.id).then(reload);
                    }}
                  >
                    {t("alerts.delete")}
                  </button>
                </div>
              ) : null}
            </li>
          ))}
        </ul>
      )}

      {channels && channels.length > 0 ? (
        <Pagination
          total={total}
          limit={ADMIN_PAGE_SIZE}
          offset={offset}
          onOffsetChange={setOffset}
        />
      ) : null}
    </div>
  );
}

function summarizeConfig(ch: AlertChannel): string {
  try {
    const cfg = JSON.parse(ch.config_json || "{}") as Record<string, unknown>;
    switch (ch.type) {
      case "smtp":
        return `${String(cfg.host ?? "")}:${String(cfg.port ?? 587)} → ${Array.isArray(cfg.to) ? cfg.to.join(", ") : ""}`;
      case "telegram":
        return `chat ${String(cfg.chat_id ?? "")}`;
      case "slack": {
        const channel = String(cfg.channel ?? "").trim();
        return channel ? `#${channel.replace(/^#/, "")}` : "Slack webhook";
      }
      case "discord":
        return "Discord webhook";
      case "teams":
        return "Microsoft Teams webhook";
      case "pagerduty":
        return `${String(cfg.region ?? "us").toUpperCase()} · ${String(cfg.severity ?? "auto")}`;
      case "opsgenie":
        return `${String(cfg.region ?? "us").toUpperCase()} · ${String(cfg.priority ?? "auto")}`;
      case "pushover": {
        const device = String(cfg.device ?? "").trim();
        return device ? `Pushover · ${device}` : "Pushover";
      }
      case "ntfy": {
        const server = String(cfg.server_url || "https://ntfy.sh").replace(/\/$/, "");
        return `${server}/${String(cfg.topic ?? "")}`;
      }
      default:
        return String(cfg.url ?? "");
    }
  } catch {
    return "";
  }
}

const CHANNEL_TYPES = [
  "smtp",
  "webhook",
  "telegram",
  "slack",
  "discord",
  "teams",
  "pagerduty",
  "opsgenie",
  "pushover",
  "ntfy",
] as const;

type ChannelType = (typeof CHANNEL_TYPES)[number];

const TYPE_LABELS: Record<string, string> = {
  smtp: "alerts.typeSmtp",
  webhook: "alerts.typeWebhook",
  telegram: "alerts.typeTelegram",
  slack: "alerts.typeSlack",
  discord: "alerts.typeDiscord",
  teams: "alerts.typeTeams",
  pagerduty: "alerts.typePagerDuty",
  opsgenie: "alerts.typeOpsgenie",
  pushover: "alerts.typePushover",
  ntfy: "alerts.typeNtfy",
};

type FieldDef = {
  key: string;
  kind: "text" | "password" | "number" | "checkbox" | "select";
  label: string;
  required?: boolean;
  secret?: boolean;
  numeric?: boolean;
  wide?: boolean;
  placeholder?: string;
  options?: { value: string; labelKey?: string; label?: string }[];
};

function channelFields(type: string): FieldDef[] {
  switch (type) {
    case "telegram":
      return [
        {
          key: "bot_token",
          kind: "password",
          label: "alerts.botToken",
          required: true,
          secret: true,
          wide: true,
          placeholder: "123456789:AAH...",
        },
        { key: "chat_id", kind: "text", label: "alerts.chatId", required: true, placeholder: "-1001234567890" },
        { key: "message_thread_id", kind: "number", label: "alerts.messageThreadId" },
        { key: "disable_notification", kind: "checkbox", label: "alerts.disableNotification" },
      ];
    case "slack":
      return [
        {
          key: "webhook_url",
          kind: "password",
          label: "alerts.webhookUrl",
          required: true,
          secret: true,
          wide: true,
          placeholder: "https://hooks.slack.com/services/...",
        },
        { key: "channel", kind: "text", label: "alerts.channel", placeholder: "#alerts" },
      ];
    case "discord":
      return [
        {
          key: "webhook_url",
          kind: "password",
          label: "alerts.webhookUrl",
          required: true,
          secret: true,
          wide: true,
          placeholder: "https://discord.com/api/webhooks/...",
        },
      ];
    case "teams":
      return [
        {
          key: "webhook_url",
          kind: "password",
          label: "alerts.webhookUrl",
          required: true,
          secret: true,
          wide: true,
          placeholder: "https://...webhook.office.com/...",
        },
      ];
    case "pagerduty":
      return [
        {
          key: "routing_key",
          kind: "password",
          label: "alerts.routingKey",
          required: true,
          secret: true,
          wide: true,
        },
        {
          key: "severity",
          kind: "select",
          label: "alerts.severity",
          options: [
            { value: "", labelKey: "alerts.severityAuto" },
            { value: "critical", labelKey: "alerts.severityCritical" },
            { value: "error", labelKey: "alerts.severityError" },
            { value: "warning", labelKey: "alerts.severityWarning" },
            { value: "info", labelKey: "alerts.severityInfo" },
          ],
        },
        {
          key: "region",
          kind: "select",
          label: "alerts.region",
          options: [
            { value: "us", labelKey: "alerts.regionUs" },
            { value: "eu", labelKey: "alerts.regionEu" },
          ],
        },
      ];
    case "opsgenie":
      return [
        { key: "api_key", kind: "password", label: "alerts.apiKey", required: true, secret: true, wide: true },
        {
          key: "priority",
          kind: "select",
          label: "alerts.priority",
          options: [
            { value: "", labelKey: "alerts.priorityAuto" },
            { value: "P1", label: "P1" },
            { value: "P2", label: "P2" },
            { value: "P3", label: "P3" },
            { value: "P4", label: "P4" },
            { value: "P5", label: "P5" },
          ],
        },
        {
          key: "region",
          kind: "select",
          label: "alerts.region",
          options: [
            { value: "us", labelKey: "alerts.regionUs" },
            { value: "eu", labelKey: "alerts.regionEu" },
          ],
        },
      ];
    case "pushover":
      return [
        { key: "token", kind: "password", label: "alerts.appToken", required: true, secret: true, wide: true },
        { key: "user", kind: "password", label: "alerts.userKey", required: true, secret: true, wide: true },
        { key: "device", kind: "text", label: "alerts.device", placeholder: "phone" },
        { key: "sound", kind: "text", label: "alerts.sound", placeholder: "pushover" },
        {
          key: "priority",
          kind: "select",
          numeric: true,
          label: "alerts.priority",
          options: [
            { value: "", labelKey: "alerts.priorityAuto" },
            { value: "-2", labelKey: "alerts.pushLowest" },
            { value: "-1", labelKey: "alerts.pushLow" },
            { value: "0", labelKey: "alerts.pushNormal" },
            { value: "1", labelKey: "alerts.pushHigh" },
          ],
        },
      ];
    case "ntfy":
      return [
        { key: "server_url", kind: "text", label: "alerts.serverUrl", wide: true, placeholder: "https://ntfy.sh" },
        { key: "topic", kind: "text", label: "alerts.topic", required: true, placeholder: "status-alerts" },
        { key: "token", kind: "password", label: "alerts.accessToken", secret: true },
        {
          key: "priority",
          kind: "select",
          numeric: true,
          label: "alerts.priority",
          options: [
            { value: "", labelKey: "alerts.priorityAuto" },
            { value: "1", labelKey: "alerts.ntfyMin" },
            { value: "2", labelKey: "alerts.ntfyLow" },
            { value: "3", labelKey: "alerts.ntfyDefault" },
            { value: "4", labelKey: "alerts.ntfyHigh" },
            { value: "5", labelKey: "alerts.ntfyUrgent" },
          ],
        },
        { key: "tags", kind: "text", label: "alerts.tags", placeholder: "warning,server" },
      ];
    default:
      return [];
  }
}

function initialValuesFor(type: string, cfg: Record<string, unknown>): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  for (const f of channelFields(type)) {
    if (f.kind === "checkbox") {
      out[f.key] = Boolean(cfg[f.key]);
    } else if (f.kind === "select" && f.numeric) {
      out[f.key] = cfg[f.key] === undefined || cfg[f.key] === null ? "" : String(cfg[f.key]);
    } else {
      out[f.key] = cfg[f.key] === undefined || cfg[f.key] === null ? "" : String(cfg[f.key]);
    }
  }
  return out;
}

function parseHeaders(cfg: Record<string, unknown>): HeaderRow[] {
  const raw = cfg.headers;
  if (!raw || typeof raw !== "object" || Array.isArray(raw)) return [];
  return Object.entries(raw as Record<string, unknown>).map(([key, value]) => ({
    key,
    value: String(value ?? ""),
  }));
}

function ChannelForm({
  initial,
  onSaved,
  onCancel,
}: {
  initial?: AlertChannel;
  onSaved: () => Promise<void>;
  onCancel: () => void;
}) {
  const { t } = useTranslation();
  const editing = Boolean(initial);
  let initialCfg: Record<string, unknown> = {};
  if (initial) {
    try {
      initialCfg = JSON.parse(initial.config_json || "{}") as Record<string, unknown>;
    } catch {
      initialCfg = {};
    }
  }

  const initialType: ChannelType =
    initial && (CHANNEL_TYPES as readonly string[]).includes(initial.type)
      ? (initial.type as ChannelType)
      : "webhook";
  const [type, setType] = useState<ChannelType>(initialType);
  const [values, setValues] = useState<Record<string, unknown>>(() =>
    initialValuesFor(initialType, initialCfg),
  );
  const [name, setName] = useState(initial?.name ?? "");
  const [url, setUrl] = useState(String(initialCfg.url ?? ""));
  const [headers, setHeaders] = useState<HeaderRow[]>(() => parseHeaders(initialCfg));
  const [host, setHost] = useState(String(initialCfg.host ?? ""));
  const [port, setPort] = useState(Number(initialCfg.port ?? 587));
  const [username, setUsername] = useState(String(initialCfg.username ?? ""));
  const [password, setPassword] = useState("");
  const [passwordSet] = useState(Boolean(initialCfg.password_set));
  const [from, setFrom] = useState(String(initialCfg.from ?? ""));
  const [to, setTo] = useState(
    Array.isArray(initialCfg.to) ? (initialCfg.to as string[]).join(", ") : "",
  );
  const defaultTls = initialCfg.tls === undefined ? Number(initialCfg.port ?? 587) !== 25 : Boolean(initialCfg.tls);
  const [tls, setTls] = useState(defaultTls);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  const fields = type === "smtp" || type === "webhook" ? [] : channelFields(type);

  function setValue(key: string, value: unknown) {
    setValues((prev) => ({ ...prev, [key]: value }));
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    setSaving(true);
    setError(null);
    try {
      if (type === "webhook" && !url.trim()) {
        setError(t("alerts.errors.webhookUrl"));
        setSaving(false);
        return;
      }
      if (type === "smtp") {
        if (!host.trim() || !from.trim() || !to.trim()) {
          setError(t("alerts.errors.smtpRequired"));
          setSaving(false);
          return;
        }
      }
      const missing = fields.find((f) => {
        if (!f.required) return false;
        if (editing && f.secret && initialCfg[`${f.key}_set`]) return false;
        return !String(values[f.key] ?? "").trim();
      });
      if (missing) {
        setError(t("alerts.errors.fieldRequired", { field: t(missing.label) }));
        setSaving(false);
        return;
      }
      const headerMap: Record<string, string> = {};
      for (const row of headers) {
        const k = row.key.trim();
        if (!k) continue;
        headerMap[k] = row.value;
      }
      let config: Record<string, unknown>;
      if (type === "webhook") {
        config = { url: url.trim(), headers: headerMap };
      } else if (type === "smtp") {
        config = {
          host: host.trim(),
          port,
          username,
          password,
          from: from.trim(),
          to: to
            .split(",")
            .map((s) => s.trim())
            .filter(Boolean),
          tls,
        };
      } else {
        config = {};
        for (const f of fields) {
          const raw = values[f.key];
          if (f.kind === "checkbox") {
            config[f.key] = Boolean(raw);
            continue;
          }
          if (f.kind === "number" || (f.kind === "select" && f.numeric)) {
            if (raw === "" || raw === undefined || raw === null) continue;
            const n = Number(raw);
            if (!Number.isNaN(n)) config[f.key] = n;
            continue;
          }
          const s = String(raw ?? "").trim();
          if (!s || s === "***") continue;
          config[f.key] = s;
        }
      }
      if (editing && initial) {
        await api.updateAlertChannel(initial.id, { type, name, config });
      } else {
        await api.createAlertChannel({ type, name, config });
      }
      await onSaved();
    } catch (err) {
      setError(err instanceof Error ? err.message : t("alerts.saveFailed"));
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
      <h3 className="text-sm font-medium">{editing ? t("alerts.editChannel") : t("alerts.newChannel")}</h3>
      {error ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}
      <label className="block text-sm">
        {t("alerts.name")}
        <input className={field} style={fieldStyle} value={name} onChange={(e) => setName(e.target.value)} />
      </label>
      <label className="block text-sm">
        {t("alerts.type")}
        <select
          className={field}
          style={fieldStyle}
          value={type}
          disabled={editing}
          onChange={(e) => {
            const next = e.target.value as ChannelType;
            setType(next);
            setValues(initialValuesFor(next, {}));
          }}
        >
          {CHANNEL_TYPES.map((value) => (
            <option key={value} value={value}>
              {t(TYPE_LABELS[value])}
            </option>
          ))}
        </select>
      </label>
      {type === "webhook" ? (
        <>
          <label className="block text-sm">
            {t("alerts.url")}
            <input
              className={field}
              style={fieldStyle}
              value={url}
              onChange={(e) => setUrl(e.target.value)}
              required
              placeholder="https://hooks.slack.com/..."
            />
          </label>
          <div>
            <div className="flex items-center justify-between gap-2">
              <span className="text-sm font-medium">{t("alerts.headers")}</span>
              <button
                type="button"
                className="text-sm underline-offset-2 hover:underline"
                onClick={() => setHeaders((prev) => [...prev, { key: "", value: "" }])}
              >
                {t("alerts.addHeader")}
              </button>
            </div>
            <p className="mt-1 text-xs" style={{ color: "var(--fg-muted)" }}>
              {t("alerts.headersHint")}
            </p>
            {headers.length === 0 ? (
              <p className="mt-2 text-sm" style={{ color: "var(--fg-muted)" }}>
                {t("alerts.noHeaders")}
              </p>
            ) : (
              <div className="mt-2 space-y-2">
                {headers.map((row, idx) => (
                  <div key={idx} className="flex flex-wrap gap-2">
                    <input
                      className={`${field} mt-0 min-w-[8rem] flex-1`}
                      style={fieldStyle}
                      placeholder={t("alerts.headerName")}
                      value={row.key}
                      onChange={(e) =>
                        setHeaders((prev) =>
                          prev.map((h, i) => (i === idx ? { ...h, key: e.target.value } : h)),
                        )
                      }
                    />
                    <input
                      className={`${field} mt-0 min-w-[8rem] flex-1`}
                      style={fieldStyle}
                      placeholder={t("alerts.headerValue")}
                      value={row.value}
                      onChange={(e) =>
                        setHeaders((prev) =>
                          prev.map((h, i) => (i === idx ? { ...h, value: e.target.value } : h)),
                        )
                      }
                    />
                    <button
                      type="button"
                      className="text-sm"
                      style={{ color: "var(--danger)" }}
                      onClick={() => setHeaders((prev) => prev.filter((_, i) => i !== idx))}
                    >
                      {t("alerts.remove")}
                    </button>
                  </div>
                ))}
              </div>
            )}
          </div>
        </>
      ) : type === "smtp" ? (
        <div className="grid gap-3 sm:grid-cols-2">
          <label className="block text-sm sm:col-span-2">
            {t("alerts.host")}
            <input className={field} style={fieldStyle} value={host} onChange={(e) => setHost(e.target.value)} required />
          </label>
          <label className="block text-sm">
            {t("alerts.port")}
            <input
              type="number"
              className={field}
              style={fieldStyle}
              value={port}
              onChange={(e) => {
                const next = Number(e.target.value);
                setPort(next);
                if (initialCfg.tls === undefined) setTls(next !== 25);
              }}
            />
          </label>
          <label className="flex items-end gap-2 pb-2 text-sm">
            <input type="checkbox" checked={tls} onChange={(e) => setTls(e.target.checked)} />
            {t("alerts.tls")}
          </label>
          <label className="block text-sm">
            {t("alerts.from")}
            <input className={field} style={fieldStyle} value={from} onChange={(e) => setFrom(e.target.value)} required />
          </label>
          <label className="block text-sm sm:col-span-2">
            {t("alerts.to")}
            <input className={field} style={fieldStyle} value={to} onChange={(e) => setTo(e.target.value)} required />
          </label>
          <label className="block text-sm">
            {t("alerts.username")}
            <input className={field} style={fieldStyle} value={username} onChange={(e) => setUsername(e.target.value)} />
          </label>
          <label className="block text-sm">
            {t("alerts.password")}
            <input
              type="password"
              className={field}
              style={fieldStyle}
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              placeholder={editing && passwordSet ? t("alerts.passwordKeep") : undefined}
            />
          </label>
        </div>
      ) : (
        <div className="grid gap-3 sm:grid-cols-2">
          {fields.map((f) => {
            const secretSet = editing && Boolean(initialCfg[`${f.key}_set`]);
            if (f.kind === "checkbox") {
              return (
                <label key={f.key} className="flex items-end gap-2 pb-2 text-sm">
                  <input
                    type="checkbox"
                    checked={Boolean(values[f.key])}
                    onChange={(e) => setValue(f.key, e.target.checked)}
                  />
                  {t(f.label)}
                </label>
              );
            }
            if (f.kind === "select") {
              return (
                <label key={f.key} className={`block text-sm ${f.wide ? "sm:col-span-2" : ""}`}>
                  {t(f.label)}
                  <select
                    className={field}
                    style={fieldStyle}
                    value={String(values[f.key] ?? "")}
                    onChange={(e) => setValue(f.key, e.target.value)}
                  >
                    {f.options?.map((opt) => (
                      <option key={opt.value} value={opt.value}>
                        {opt.labelKey ? t(opt.labelKey) : opt.label}
                      </option>
                    ))}
                  </select>
                </label>
              );
            }
            return (
              <label key={f.key} className={`block text-sm ${f.wide ? "sm:col-span-2" : ""}`}>
                {t(f.label)}
                <input
                  type={f.kind === "password" ? "password" : f.kind === "number" ? "number" : "text"}
                  className={field}
                  style={fieldStyle}
                  value={String(values[f.key] ?? "")}
                  onChange={(e) => setValue(f.key, e.target.value)}
                  required={Boolean(f.required) && !(f.secret && secretSet)}
                  placeholder={f.secret && secretSet ? t("alerts.passwordKeep") : f.placeholder}
                />
              </label>
            );
          })}
        </div>
      )}
      <div className="flex flex-wrap gap-3">
        <button
          type="submit"
          disabled={saving}
          className="rounded-md px-4 py-2 text-sm font-medium disabled:opacity-60"
          style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
        >
          {saving ? t("alerts.saving") : editing ? t("alerts.saveChanges") : t("alerts.createChannel")}
        </button>
        <button
          type="button"
          className="rounded-md border px-4 py-2 text-sm"
          style={{ borderColor: "var(--border)" }}
          onClick={onCancel}
        >
          {t("alerts.cancel")}
        </button>
      </div>
    </form>
  );
}

function RulesPage() {
  const { t } = useTranslation();
  const { isAdmin } = useOutletContext<AdminCtx>();
  const [params] = useSearchParams();
  const agentParam = Number(params.get("agent_id"));
  const agentId = Number.isSafeInteger(agentParam) && agentParam > 0 ? agentParam : undefined;
  const [rules, setRules] = useState<AlertRule[] | null>(null);
  const [total, setTotal] = useState(0);
  const [offset, setOffset] = useState(0);
  const [channels, setChannels] = useState<AlertChannel[]>([]);
  const [agents, setAgents] = useState<Agent[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [editing, setEditing] = useState<AlertRule | "new" | null>(null);
  const [togglingId, setTogglingId] = useState<number | null>(null);

  const reload = useCallback(() => {
    Promise.all([
      api.listAlertRules({ limit: ADMIN_PAGE_SIZE, offset, agent_id: agentId }),
      api.listAlertChannels(),
    ])
      .then(([r, c]) => {
        setRules(r.items);
        setTotal(r.total);
        setChannels(c.items);
        setError(null);
      })
      .catch((e: Error) => setError(e.message));
  }, [offset, agentId]);

  useEffect(() => {
    void reload();
  }, [reload]);

  useEffect(() => {
    api.listAgents().then((page) => setAgents(page.items)).catch((err: Error) => setError(err.message));
  }, []);

  const channelById = new Map(channels.map((c) => [c.id, c]));
  const agentName = (id: number) => agents.find((agent) => agent.id === id)?.name ?? `#${id}`;

  async function toggleEnabled(rule: AlertRule) {
    if (!isAdmin) return;
    setTogglingId(rule.id);
    try {
      await api.updateAlertRule(rule.id, {
        agent_id: rule.agent_id,
        name: rule.name,
        triggers: rule.triggers ?? [],
        channel_ids: rule.channel_ids ?? [],
        cooldown_sec: rule.cooldown_sec,
        enabled: !rule.enabled,
      });
      reload();
    } catch (e) {
      setError(e instanceof Error ? e.message : t("alerts.saveFailed"));
    } finally {
      setTogglingId(null);
    }
  }

  return (
    <div className="space-y-6">
      <PageHeader
        title={t("alerts.rulesTitle")}
        subtitle={t("alerts.rulesSubtitle")}
        action={
          isAdmin ? (
            <button
              type="button"
              className="rounded-md px-3 py-2 text-sm font-medium"
              style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
              onClick={() => setEditing((v) => (v === "new" ? null : "new"))}
            >
              {editing === "new" ? t("alerts.cancel") : t("alerts.addRule")}
            </button>
          ) : undefined
        }
      />
      <AlertsNav />
      {agentId && (
        <p className="text-sm" style={{ color: "var(--fg-muted)" }}>
          {t("alerts.agentRulesFilter", { name: agentName(agentId) })}{" "}
          <Link to="/admin/alerts/rules" onClick={() => { setOffset(0); setEditing(null); }} className="underline-offset-2 hover:underline">
            {t("alerts.allRules")}
          </Link>
        </p>
      )}
      {error ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}
      {isAdmin && editing === "new" ? (
        <RuleForm
          key={agentId ?? "new"}
          channels={channels}
          agents={agents}
          defaultAgentId={agentId}
          onSaved={async () => {
            setEditing(null);
            reload();
          }}
          onCancel={() => setEditing(null)}
        />
      ) : null}
      {isAdmin && editing && editing !== "new" ? (
        <RuleForm
          key={editing.id}
          channels={channels}
          agents={agents}
          initial={editing}
          onSaved={async () => {
            setEditing(null);
            reload();
          }}
          onCancel={() => setEditing(null)}
        />
      ) : null}
      {!rules ? (
        <p style={{ color: "var(--fg-muted)" }}>{t("alerts.loading")}</p>
      ) : rules.length === 0 ? (
        <Empty>
          <p>{t("alerts.emptyRules")}</p>
          {channels.length === 0 ? (
            <Link
              to="/admin/alerts/channels"
              className="mt-3 inline-block text-sm font-medium underline-offset-2 hover:underline"
            >
              {t("alerts.createChannelFirst")}
            </Link>
          ) : isAdmin ? (
            <button
              type="button"
              className="mt-3 rounded-md px-3 py-1.5 text-sm font-medium"
              style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
              onClick={() => setEditing("new")}
            >
              {t("alerts.addRule")}
            </button>
          ) : null}
        </Empty>
      ) : (
        <ul className="space-y-3">
          {rules.map((rule) => {
            const channelLabels = (rule.channel_ids ?? []).map((id) => {
              const ch = channelById.get(id);
              if (!ch) return `#${id}`;
              return `${ch.name || `#${id}`} (${ch.type})`;
            });
            return (
              <li
                key={rule.id}
                className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border px-4 py-3"
                style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
              >
                <div className="min-w-0 space-y-2">
                  <div className="font-medium">
                    {rule.name || t("alerts.ruleFallback", { id: rule.id })}
                    {!rule.enabled ? (
                      <span className="ml-2 text-xs" style={{ color: "var(--fg-muted)" }}>
                        {t("alerts.disabled")}
                      </span>
                    ) : null}
                  </div>
                  <div className="flex flex-wrap gap-1.5">
                    {(rule.triggers ?? []).map((tr) => (
                      <span
                        key={tr}
                        className="rounded-md border px-2 py-0.5 text-xs"
                        style={{ borderColor: "var(--border)" }}
                      >
                        {t(triggerLabelKey(tr))}
                      </span>
                    ))}
                  </div>
                  <div className="text-xs" style={{ color: "var(--fg-muted)" }}>
                    {rule.triggers?.includes("agent_health")
                      ? rule.agent_id ? agentName(rule.agent_id) : t("alerts.allAgents")
                      : t("alerts.cooldownLabel", { value: formatCooldown(rule.cooldown_sec) })} ·{" "}
                    {channelLabels.length
                      ? channelLabels.join(", ")
                      : t("alerts.noChannelsSelected")}
                  </div>
                </div>
                {isAdmin ? (
                  <div className="flex flex-wrap items-center gap-3 text-sm">
                    <label className="flex items-center gap-2">
                      <input
                        type="checkbox"
                        checked={rule.enabled}
                        disabled={togglingId === rule.id}
                        onChange={() => void toggleEnabled(rule)}
                      />
                      {t("alerts.enabled")}
                    </label>
                    <button
                      type="button"
                      onClick={() => setEditing(rule)}
                      className="underline-offset-2 hover:underline"
                    >
                      {t("alerts.edit")}
                    </button>
                    <button
                      type="button"
                      style={{ color: "var(--danger)" }}
                      onClick={() => {
                        if (!confirm(t("alerts.deleteRuleConfirm"))) return;
                        void api.deleteAlertRule(rule.id).then(reload);
                      }}
                    >
                      {t("alerts.delete")}
                    </button>
                  </div>
                ) : null}
              </li>
            );
          })}
        </ul>
      )}

      {rules && rules.length > 0 ? (
        <Pagination
          total={total}
          limit={ADMIN_PAGE_SIZE}
          offset={offset}
          onOffsetChange={setOffset}
        />
      ) : null}
    </div>
  );
}

function RuleForm({
  channels,
  agents,
  defaultAgentId,
  initial,
  onSaved,
  onCancel,
}: {
  channels: AlertChannel[];
  agents: Agent[];
  defaultAgentId?: number;
  initial?: AlertRule;
  onSaved: () => Promise<void>;
  onCancel: () => void;
}) {
  const { t } = useTranslation();
  const editing = Boolean(initial);
  const [name, setName] = useState(initial?.name ?? "");
  const [triggers, setTriggers] = useState<string[]>(initial?.triggers ?? (defaultAgentId ? ["agent_health"] : ["down", "recovery"]));
  const [agentId, setAgentId] = useState(initial?.agent_id ?? defaultAgentId);
  const [channelIds, setChannelIds] = useState<number[]>(initial?.channel_ids ?? []);
  const [cooldown, setCooldown] = useState(initial?.cooldown_sec ?? 300);
  const [enabled, setEnabled] = useState(initial?.enabled ?? true);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const healthRule = triggers.includes("agent_health");

  function toggleTrigger(id: string) {
    setTriggers((prev) => {
      if (prev.includes(id)) return prev.filter((trigger) => trigger !== id);
      if (id === "agent_health") return [id];
      return [...prev.filter((trigger) => trigger !== "agent_health"), id];
    });
  }
  function toggleChannel(id: number) {
    setChannelIds((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]));
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    setSaving(true);
    setError(null);
    try {
      if (triggers.length === 0) {
        setError(t("alerts.errors.needTrigger"));
        setSaving(false);
        return;
      }
      if (channelIds.length === 0) {
        setError(t("alerts.errors.needChannel"));
        setSaving(false);
        return;
      }
      const body = {
        agent_id: healthRule ? agentId : undefined,
        name,
        triggers,
        channel_ids: channelIds,
        cooldown_sec: cooldown,
        enabled,
      };
      if (editing && initial) {
        await api.updateAlertRule(initial.id, body);
      } else {
        await api.createAlertRule(body);
      }
      await onSaved();
    } catch (err) {
      setError(err instanceof Error ? err.message : t("alerts.saveFailed"));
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
      <h3 className="text-sm font-medium">{editing ? t("alerts.editRule") : t("alerts.newRule")}</h3>
      {error ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}
      <label className="block text-sm">
        {t("alerts.name")}
        <input className={field} style={fieldStyle} value={name} onChange={(e) => setName(e.target.value)} />
      </label>
      <fieldset>
        <legend className="text-sm font-medium">{t("alerts.triggersLabel")}</legend>
        <div className="mt-2 space-y-2">
          {TRIGGER_IDS.map((id) => (
            <label key={id} className="flex items-center gap-2 text-sm">
              <input
                type="checkbox"
                checked={triggers.includes(id)}
                onChange={() => toggleTrigger(id)}
              />
              {t(triggerLabelKey(id))}
            </label>
          ))}
        </div>
      </fieldset>
      {healthRule && (
        <label className="block text-sm">
          {t("alerts.agentScope")}
          <select className={field} style={fieldStyle} value={agentId ?? ""} onChange={(event) => setAgentId(Number(event.target.value) || undefined)}>
            <option value="">{t("alerts.allAgents")}</option>
            {agentId && !agents.some((agent) => agent.id === agentId) && <option value={agentId}>#{agentId}</option>}
            {agents.map((agent) => <option key={agent.id} value={agent.id}>{agent.name}</option>)}
          </select>
          <span className="mt-1 block text-xs" style={{ color: "var(--fg-muted)" }}>{t("alerts.agentRuleHint")}</span>
        </label>
      )}
      <fieldset>
        <legend className="text-sm font-medium">{t("alerts.channelsLabel")}</legend>
        {channels.length === 0 ? (
          <p className="mt-2 text-sm" style={{ color: "var(--fg-muted)" }}>
            {t("alerts.noChannelsHint")}{" "}
            <Link to="/admin/alerts/channels" className="underline-offset-2 hover:underline">
              {t("alerts.createChannelFirst")}
            </Link>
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
      {!healthRule && <label className="block text-sm">
        {t("alerts.cooldownSecondsLabel")}
        <input
          type="number"
          className={field}
          style={fieldStyle}
          min={0}
          value={cooldown}
          onChange={(e) => setCooldown(Number(e.target.value))}
        />
      </label>}
      <label className="flex items-center gap-2 text-sm">
        <input type="checkbox" checked={enabled} onChange={(e) => setEnabled(e.target.checked)} />
        {t("alerts.enabled")}
      </label>
      <div className="flex flex-wrap gap-3">
        <button
          type="submit"
          disabled={saving}
          className="rounded-md px-4 py-2 text-sm font-medium disabled:opacity-60"
          style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
        >
          {saving ? t("alerts.saving") : editing ? t("alerts.saveChanges") : t("alerts.createRule")}
        </button>
        <button
          type="button"
          className="rounded-md border px-4 py-2 text-sm"
          style={{ borderColor: "var(--border)" }}
          onClick={onCancel}
        >
          {t("alerts.cancel")}
        </button>
      </div>
    </form>
  );
}

function StatusPill({ status }: { status: string }) {
  const { t } = useTranslation();
  let bg = "var(--bg)";
  let fg = "var(--fg-muted)";
  if (status === "sent") {
    bg = "color-mix(in srgb, var(--success, #16a34a) 18%, transparent)";
    fg = "var(--success, #16a34a)";
  } else if (status === "error") {
    bg = "color-mix(in srgb, var(--danger) 18%, transparent)";
    fg = "var(--danger)";
  } else if (status === "pending") {
    bg = "color-mix(in srgb, var(--accent) 18%, transparent)";
    fg = "var(--accent)";
  }
  const label =
    status === "sent"
      ? t("alerts.statusSent")
      : status === "error"
        ? t("alerts.statusError")
        : status === "pending"
          ? t("alerts.statusPending")
          : status;
  return (
    <span className="rounded-md px-2 py-0.5 text-xs font-medium" style={{ background: bg, color: fg }}>
      {label}
    </span>
  );
}

function DeliveryPage() {
  const { t, i18n } = useTranslation();
  const [events, setEvents] = useState<AlertEvent[] | null>(null);
  const [total, setTotal] = useState(0);
  const [offset, setOffset] = useState(0);
  const [channels, setChannels] = useState<AlertChannel[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [status, setStatus] = useState("");
  const [channelId, setChannelId] = useState<number | "">("");

  useEffect(() => {
    setOffset(0);
  }, [status, channelId]);

  const reload = useCallback(() => {
    const params: { limit: number; offset: number; status?: string; channel_id?: number } = {
      limit: ADMIN_PAGE_SIZE,
      offset,
    };
    if (status) params.status = status;
    if (channelId !== "") params.channel_id = channelId;
    Promise.all([api.listAlertEvents(params), api.listAlertChannels()])
      .then(([ev, ch]) => {
        setEvents(ev.items);
        setTotal(ev.total);
        setChannels(ch.items);
        setError(null);
      })
      .catch((e: Error) => setError(e.message));
  }, [status, channelId, offset]);

  useEffect(() => {
    void reload();
  }, [reload]);

  useEffect(() => {
    const onFocus = () => reload();
    window.addEventListener("focus", onFocus);
    return () => window.removeEventListener("focus", onFocus);
  }, [reload]);

  const statusOpts = [
    { value: "", label: t("alerts.filterAll") },
    { value: "sent", label: t("alerts.statusSent") },
    { value: "error", label: t("alerts.statusError") },
    { value: "pending", label: t("alerts.statusPending") },
  ];

  return (
    <div className="space-y-6">
      <PageHeader title={t("alerts.deliveryTitle")} subtitle={t("alerts.deliverySubtitle")} />
      <AlertsNav />
      {error ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}
      <div className="flex flex-wrap items-center gap-3">
        <div className="flex flex-wrap gap-2">
          {statusOpts.map((opt) => (
            <button
              key={opt.value || "all"}
              type="button"
              className="rounded-md border px-3 py-1.5 text-sm"
              style={{
                borderColor: "var(--border)",
                background: status === opt.value ? "var(--accent)" : "var(--bg-elevated)",
                color: status === opt.value ? "var(--accent-fg)" : "inherit",
              }}
              onClick={() => setStatus(opt.value)}
            >
              {opt.label}
            </button>
          ))}
        </div>
        <select
          className="rounded-md border px-3 py-1.5 text-sm"
          style={fieldStyle}
          value={channelId === "" ? "" : String(channelId)}
          onChange={(e) => setChannelId(e.target.value ? Number(e.target.value) : "")}
        >
          <option value="">{t("alerts.filterAllChannels")}</option>
          {channels.map((ch) => (
            <option key={ch.id} value={ch.id}>
              {ch.name || t("alerts.channelFallback", { id: ch.id })}
            </option>
          ))}
        </select>
      </div>
      {!events ? (
        <p style={{ color: "var(--fg-muted)" }}>{t("alerts.loading")}</p>
      ) : events.length === 0 ? (
        <Empty>
          <p>{t("alerts.emptyDelivery")}</p>
          <Link
            to="/admin/alerts/channels"
            className="mt-3 inline-block text-sm font-medium underline-offset-2 hover:underline"
          >
            {t("alerts.sendTestHint")}
          </Link>
        </Empty>
      ) : (
        <ul className="space-y-3">
          {events.map((ev) => {
            const when = new Date(ev.created_at).toLocaleString(i18n.language);
            const trigger = ev.trigger
              ? t(triggerLabelKey(ev.trigger), { defaultValue: ev.trigger })
              : "—";
            const rule =
              ev.rule_name ||
              (ev.rule_id != null ? t("alerts.ruleFallback", { id: ev.rule_id }) : t("alerts.noRule"));
            const channel =
              ev.channel_name ||
              (ev.channel_id != null
                ? t("alerts.channelFallback", { id: ev.channel_id })
                : t("alerts.unknownChannel"));
            return (
              <li
                key={ev.id}
                className="rounded-2xl border px-4 py-3"
                style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
              >
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex flex-wrap items-center gap-2 text-sm">
                    <StatusPill status={ev.status} />
                    <span className="font-medium">{trigger}</span>
                    <span style={{ color: "var(--fg-muted)" }}>{when}</span>
                  </div>
                </div>
                <div className="mt-2 text-xs" style={{ color: "var(--fg-muted)" }}>
                  {rule} · {channel}
                  {ev.check_id != null ? ` · ${t("alerts.checkId", { id: ev.check_id })}` : ""}
                </div>
                {ev.detail ? (
                  <p className="mt-2 truncate text-xs" style={{ color: "var(--danger)" }} title={ev.detail}>
                    {ev.detail}
                  </p>
                ) : null}
              </li>
            );
          })}
        </ul>
      )}

      {events && events.length > 0 ? (
        <Pagination
          total={total}
          limit={ADMIN_PAGE_SIZE}
          offset={offset}
          onOffsetChange={setOffset}
        />
      ) : null}
    </div>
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
