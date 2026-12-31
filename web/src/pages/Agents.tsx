import { FormEvent, useEffect, useId, useMemo, useRef, useState } from "react";
import { EmptyState, Feedback } from "@/components/Feedback";
import { useConfirm } from "@/components/ConfirmDialog";
import { useDisplayTimeZone } from "@/lib/timezone";
import { useTranslation } from "react-i18next";
import { Link, useNavigate, useOutletContext, useParams, useSearchParams } from "react-router-dom";
import { FilterBar, FilterSelect } from "@/components/FilterBar";
import { AssignmentBulkModal } from "@/components/AssignmentBulkModal";
import { BrandAssetField } from "@/components/BrandAssetField";
import { FormField } from "@/components/FormField";
import { LiveBadge } from "@/components/LiveBadge";
import { ADMIN_PAGE_SIZE, Pagination } from "@/components/Pagination";
import { PageHeader } from "@/components/PageHeader";
import { IconMonitor } from "@/components/icons";
import { relativeTime } from "@/lib/relativeTime";
import { AgentHealthDetails, AgentHealthSummary } from "./AgentHealth";
import { AGENT_COMPOSE_FILE, AGENT_ENV_FILE, AGENT_IMAGE, agentCompose } from "@/lib/agentCompose";
import {
  api,
  STATUS_INTERVALS,
  STATUS_WINDOWS,
  type Agent,
  type AgentControlDirection,
  type AgentInput,
  type AgentHealthSettings,
  type AgentHealthSample,
  type AgentStatusPageConfig,
  type Check,
} from "@/lib/api";

const field = "ui-field mt-1 w-full px-3 py-2";

function OnlinePill({ online }: { online: boolean }) {
  const { t } = useTranslation();
  const color = online ? "var(--ok)" : "var(--fg-muted)";
  return (
    <span
      className="inline-flex items-center gap-1.5 rounded-md px-1.5 py-0.5 text-xs font-medium"
      style={{
        color,
        background: `color-mix(in oklab, ${color} 14%, transparent)`,
      }}
    >
      <span className="h-1.5 w-1.5 rounded-full" style={{ background: color }} aria-hidden />
      {online ? t("agents.status.online") : t("agents.status.offline")}
    </span>
  );
}

function KindPill({ isLocal }: { isLocal: boolean }) {
  const { t } = useTranslation();
  return (
    <span
      className="inline-flex items-center rounded-md px-1.5 py-0.5 text-xs font-medium"
      style={{
        color: "var(--fg-muted)",
        background: "color-mix(in oklab, var(--fg-muted) 12%, transparent)",
      }}
    >
      {isLocal ? t("agents.kind.local") : t("agents.kind.remote")}
    </span>
  );
}

function OutdatedPill({ expected }: { expected?: string | null }) {
  const { t } = useTranslation();
  return (
    <span
      className="inline-flex items-center rounded-md px-1.5 py-0.5 text-xs font-medium"
      style={{
        color: "var(--warn)",
        background: "color-mix(in oklab, var(--warn) 14%, transparent)",
      }}
      title={expected ? t("agents.outdatedExpected", { version: expected }) : undefined}
    >
      {t("agents.status.outdated")}
    </span>
  );
}

function LabelChips({ labelsJson }: { labelsJson?: string | null }) {
  const { t } = useTranslation();
  const raw = (labelsJson || "").trim() || "{}";
  let entries: [string, string][] = [];
  let invalid = false;
  try {
    const parsed = JSON.parse(raw) as unknown;
    if (parsed && typeof parsed === "object" && !Array.isArray(parsed)) {
      entries = Object.entries(parsed as Record<string, unknown>).map(([k, v]) => [
        k,
        typeof v === "string" ? v : JSON.stringify(v),
      ]);
    } else {
      invalid = true;
    }
  } catch {
    invalid = true;
  }
  if (invalid) {
    return (
      <span className="font-mono text-sm" style={{ color: "var(--fg-muted)" }}>
        {t("agents.labelsInvalid")}
      </span>
    );
  }
  if (entries.length === 0) {
    return (
      <span className="text-sm" style={{ color: "var(--fg-muted)" }}>
        {t("agents.labelsEmpty")}
      </span>
    );
  }
  return (
    <ul className="flex flex-wrap gap-1.5">
      {entries.map(([k, v]) => (
        <li
          key={k}
          className="rounded-md border px-2 py-0.5 font-mono text-xs"
          style={{ borderColor: "var(--border)", background: "var(--bg)" }}
        >
          <span style={{ color: "var(--fg-muted)" }}>{k}=</span>
          {v}
        </li>
      ))}
    </ul>
  );
}

/** GHCR tag for the expected agent build (mirrors internal/version.ImageTag). */
function agentImageTag(expectedVersion?: string | null): string {
  const v = (expectedVersion || "").trim();
  if (!v || v === "dev") return "latest";
  if (v === "beta" || v === "latest") return v;
  if (v.startsWith("v") || v.startsWith("V")) return `v${v.slice(1)}`;
  return `v${v}`;
}

function installSnippet(
  publicURL: string,
  token: string,
  direction: AgentControlDirection,
  /** Inside the container; Docker publish needs 0.0.0.0. Prefer host bind 127.0.0.1. */
  controlListen = "0.0.0.0:8091",
  /** When replacing an existing agent (e.g. after token rotate), stop/rm first. */
  replaceExisting = false,
  imageTag = "latest",
): string {
  const base = (publicURL || window.location.origin).replace(/\/$/, "");
  const image = `${AGENT_IMAGE}:${imageTag}`;
  const startPrefix = replaceExisting
    ? `docker stop status-agent
docker rm status-agent
`
    : `docker run --rm --user root --entrypoint chown \\
  -v status-agent-data:/data \\
  ${image} 65534:65534 /data && \\
`;
  if (direction === "main_to_agent") {
    // Host publish defaults to loopback (tunnel / local TLS proxy). Inside Docker the
    // process must still listen on 0.0.0.0 for published ports to work (control +
    // optional status page). Publish 8090 now so enabling the page later just works.
    return `${startPrefix}docker run -d --restart unless-stopped \\
  --name status-agent \\
  -e STATUS_CONTROL_LISTEN=${controlListen} \\
  -e STATUS_TOKEN=${token} \\
  -e DATA_DIR=/data \\
  -p 127.0.0.1:8091:8091 \\
  -p 127.0.0.1:8090:8090 \\
  -v status-agent-data:/data \\
  --cap-add=NET_RAW \\
  ${image}`;
  }
  return `${startPrefix}docker run -d --restart unless-stopped \\
  --name status-agent \\
  -e STATUS_URL=${base} \\
  -e STATUS_TOKEN=${token} \\
  -e DATA_DIR=/data \\
  -p 127.0.0.1:8090:8090 \\
  -v status-agent-data:/data \\
  --cap-add=NET_RAW \\
  ${image}`;
}

/** Pull new image and recreate the named container, keeping STATUS_TOKEN from the old one. */
function updateSnippet(
  publicURL: string,
  direction: AgentControlDirection,
  expectedVersion?: string | null,
  controlListen = "0.0.0.0:8091",
): string {
  const base = (publicURL || window.location.origin).replace(/\/$/, "");
  const image = `${AGENT_IMAGE}:${agentImageTag(expectedVersion)}`;
  const tokenCapture = `TOKEN=$(docker inspect -f '{{range .Config.Env}}{{println .}}{{end}}' status-agent | sed -n 's/^STATUS_TOKEN=//p')`;
  if (direction === "main_to_agent") {
    return `docker pull ${image}
${tokenCapture}
docker stop status-agent
docker rm status-agent
docker run -d --restart unless-stopped \\
  --name status-agent \\
  -e STATUS_CONTROL_LISTEN=${controlListen} \\
  -e STATUS_TOKEN="$TOKEN" \\
  -e DATA_DIR=/data \\
  -p 127.0.0.1:8091:8091 \\
  -p 127.0.0.1:8090:8090 \\
  -v status-agent-data:/data \\
  --cap-add=NET_RAW \\
  ${image}`;
  }
  return `docker pull ${image}
${tokenCapture}
docker stop status-agent
docker rm status-agent
docker run -d --restart unless-stopped \\
  --name status-agent \\
  -e STATUS_URL=${base} \\
  -e STATUS_TOKEN="$TOKEN" \\
  -e DATA_DIR=/data \\
  -p 127.0.0.1:8090:8090 \\
  -v status-agent-data:/data \\
  --cap-add=NET_RAW \\
  ${image}`;
}

function DeploymentSnippet({ label, content, filename }: { label: string; content: string; filename?: string }) {
  const { t } = useTranslation();
  const [copied, setCopied] = useState(false);
  const timer = useRef<number>(undefined);
  useEffect(() => () => window.clearTimeout(timer.current), []);

  async function copy() {
    try {
      await navigator.clipboard.writeText(content);
      setCopied(true);
      window.clearTimeout(timer.current);
      timer.current = window.setTimeout(() => setCopied(false), 2000);
    } catch {
      /* ignore */
    }
  }

  function download() {
    const url = URL.createObjectURL(new Blob([content], { type: "text/plain;charset=utf-8" }));
    const link = document.createElement("a");
    link.href = url;
    link.download = filename ?? "";
    link.click();
    window.setTimeout(() => URL.revokeObjectURL(url), 1000);
  }

  return (
    <div>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="text-sm font-medium" dir={filename ? "ltr" : undefined}>{label}</span>
        <div className="flex flex-wrap gap-2">
          <button type="button" className="ui-button ui-button-quiet" onClick={() => void copy()}>
            {t(copied ? "settings.copy.copied" : "settings.copy.copy")}
          </button>
          {filename ? (
            <button type="button" className="ui-button" onClick={download}
              aria-label={t("agents.deployment.downloadFile", { filename })}>
              {t("agents.deployment.download")}
            </button>
          ) : null}
        </div>
      </div>
      <pre dir="ltr" className="mt-1 overflow-x-auto rounded-md border border-[var(--border)] bg-[var(--bg)] p-3 text-left text-xs">
        {content}
      </pre>
    </div>
  );
}

const deploymentTabs = ["compose", "run"] as const;

function AgentDeployment({
  files,
  snippet,
  mode,
  image,
}: {
  files: ReturnType<typeof agentCompose>;
  snippet: string;
  mode: "install" | "rotate" | "update";
  image: string;
}) {
  const { t } = useTranslation();
  const id = useId();
  const [active, setActive] = useState<(typeof deploymentTabs)[number]>("compose");
  const tabList = useRef<HTMLDivElement>(null);

  return (
    <div className="space-y-3">
      <div ref={tabList} role="tablist" aria-label={t("agents.deployment.method")} className="flex flex-wrap gap-2">
        {deploymentTabs.map((tab) => (
          <button
            key={tab}
            type="button"
            id={`${id}-${tab}-tab`}
            role="tab"
            aria-selected={active === tab}
            aria-controls={`${id}-${tab}-panel`}
            tabIndex={active === tab ? 0 : -1}
            className={`ui-button ${active === tab ? "ui-button-primary" : ""}`}
            onClick={() => setActive(tab)}
            onKeyDown={(event) => {
              const next = event.key === "Home" ? "compose" : event.key === "End" ? "run"
                : event.key === "ArrowLeft" || event.key === "ArrowRight"
                  ? (tab === "compose" ? "run" : "compose") : null;
              if (!next) return;
              event.preventDefault();
              setActive(next);
              tabList.current?.querySelectorAll<HTMLButtonElement>('[role="tab"]')[deploymentTabs.indexOf(next)]?.focus();
            }}
          >
            {t(`agents.deployment.${tab}`)}
          </button>
        ))}
      </div>
      <div id={`${id}-compose-panel`} role="tabpanel" aria-labelledby={`${id}-compose-tab`}
        hidden={active !== "compose"} tabIndex={0} className="space-y-3">
        {mode !== "install" ? (
          <p className="text-sm text-[var(--fg-muted)]">
            {t(`agents.deployment.existingCompose.${mode}`, { image })}
          </p>
        ) : null}
        <p className="text-sm text-[var(--fg-muted)]">{t(`agents.deployment.composeHelp.${mode}`)}</p>
        <DeploymentSnippet label={AGENT_COMPOSE_FILE} filename={AGENT_COMPOSE_FILE} content={files.config} />
        <DeploymentSnippet label={AGENT_ENV_FILE} filename={AGENT_ENV_FILE} content={files.env} />
        <DeploymentSnippet label={t("agents.deployment.command")} content={files.command} />
      </div>
      <div id={`${id}-run-panel`} role="tabpanel" aria-labelledby={`${id}-run-tab`}
        hidden={active !== "run"} tabIndex={0} className="space-y-3">
        <DeploymentSnippet label={t("agents.deployment.command")} content={snippet} />
        <p className="text-sm text-[var(--fg-muted)]">{t(`agents.deployment.runHelp.${mode}`)}</p>
      </div>
    </div>
  );
}

function TokenReveal({
  token,
  publicURL,
  title,
  direction = "main_to_agent",
  controlListen,
  replaceExisting = false,
  expectedVersion,
}: {
  token: string;
  publicURL: string;
  title: string;
  direction?: AgentControlDirection;
  controlListen?: string;
  replaceExisting?: boolean;
  expectedVersion?: string | null;
}) {
  const mode = replaceExisting ? "rotate" : "install";
  const imageTag = agentImageTag(expectedVersion);
  const snippet = installSnippet(publicURL, token, direction, controlListen, replaceExisting, imageTag);
  const files = agentCompose({
    mode, direction, controlListen, imageTag, token,
    baseURL: (publicURL || window.location.origin).replace(/\/$/, ""),
  });

  return (
    <div
      className="space-y-4 rounded-2xl border p-6"
      style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
    >
      <div>
        <h2 className="text-base font-semibold">
          {title}
        </h2>
        <p className="mt-1 text-sm" style={{ color: "var(--fg-muted)" }}>
          Copy it now — it will not be shown again.
        </p>
      </div>

      <DeploymentSnippet label="STATUS_TOKEN" content={token} />

      <AgentDeployment files={files} snippet={snippet} mode={mode} image={`${AGENT_IMAGE}:${imageTag}`} />
      <div>
        <p className="mt-2 text-sm" style={{ color: "var(--fg-muted)" }}>
          For the agent binary, use{" "}
          {direction === "main_to_agent" ? (
            <>
              <code>STATUS_CONTROL_LISTEN</code> (prefer{" "}
              <code>127.0.0.1:8091</code> behind a TLS proxy), <code>STATUS_TOKEN</code>
            </>
          ) : (
            <>
              <code>STATUS_URL</code>, <code>STATUS_TOKEN</code>
            </>
          )}
          , optional <code>DATA_DIR</code> (default <code>./agent-data</code>), optional{" "}
          <code>STATUS_RETENTION</code> (default/min <code>24h</code>), and optional{" "}
          <code>STATUS_LABELS</code> (JSON object).
          {direction === "main_to_agent" ? (
            <>
              {" "}
              The snippet publishes control (<code>8091</code>) and the optional status page
              (<code>8090</code>) on host loopback; for remote main use a TLS reverse proxy
              and set control address to <code>https://…</code>, or publish a reachable
              interface and firewall it. When enabling the agent status page, set listen to{" "}
              <code>0.0.0.0:8090</code> (not <code>127.0.0.1</code>) so Docker port publish
              can reach it.
            </>
          ) : (
            <>
              {" "}
              The snippet publishes optional status page port <code>8090</code> on host
              loopback; when enabling that page set listen to <code>0.0.0.0:8090</code>.
            </>
          )}{" "}
          ICMP checks may need <code>setcap cap_net_raw+ep</code> on the binary (or{" "}
          <code>--cap-add=NET_RAW</code> for Docker). See{" "}
          <a
            href="https://github.com/omidfarhang/status-omid-dev/blob/master/docs/deploy.md"
            target="_blank"
            rel="noreferrer"
            className="underline-offset-2 hover:underline"
            style={{ color: "var(--accent)" }}
          >
            install docs
          </a>
          .
        </p>
      </div>
    </div>
  );
}

function UpdateReveal({
  publicURL,
  direction = "main_to_agent",
  expectedVersion,
  currentVersion,
  controlListen,
  onClose,
}: {
  publicURL: string;
  direction?: AgentControlDirection;
  expectedVersion?: string | null;
  currentVersion?: string | null;
  controlListen?: string;
  onClose?: () => void;
}) {
  const { t } = useTranslation();
  const snippet = updateSnippet(publicURL, direction, expectedVersion, controlListen);
  const imageTag = agentImageTag(expectedVersion);
  const files = agentCompose({
    mode: "update", direction, controlListen, imageTag,
    baseURL: (publicURL || window.location.origin).replace(/\/$/, ""),
  });

  return (
    <div
      className="space-y-4 rounded-2xl border p-6"
      style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
    >
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div>
          <h2 className="text-base font-semibold">
            {t("agents.detail.update")}
          </h2>
          <p className="mt-1 text-sm" style={{ color: "var(--fg-muted)" }}>
            {t("agents.deployment.runningVersion", { version: currentVersion || "—" })}{" "}
            {expectedVersion ? t("agents.deployment.expectedVersion", { version: expectedVersion }) : null}
          </p>
        </div>
        {onClose ? (
          <button
            type="button"
            className="text-xs hover:underline"
            style={{ color: "var(--fg-muted)" }}
            onClick={onClose}
          >
            {t("agents.deployment.dismiss")}
          </button>
        ) : null}
      </div>

      <AgentDeployment files={files} snippet={snippet} mode="update" image={`${AGENT_IMAGE}:${imageTag}`} />
    </div>
  );
}

type FormState = {
  name: string;
  labels_json: string;
  probe_address: string;
  control_direction: AgentControlDirection;
  control_address: string;
};

function toInput(form: FormState): AgentInput {
  const labels = form.labels_json.trim() || "{}";
  const probe = form.probe_address.trim();
  const control = form.control_address.trim();
  return {
    name: form.name.trim(),
    labels_json: labels,
    probe_address: probe ? probe : null,
    control_direction: form.control_direction,
    control_address: control ? control : null,
  };
}

function AgentForm({
  initial,
  nameOnly = false,
  submitLabel,
  onSubmit,
}: {
  initial: FormState;
  nameOnly?: boolean;
  submitLabel: string;
  onSubmit: (input: AgentInput) => Promise<void>;
}) {
  const { t } = useTranslation();
  const [form, setForm] = useState(initial);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [controlTouched, setControlTouched] = useState(Boolean(initial.control_address));

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setSaving(true);
    setError(null);
    try {
      await onSubmit(toInput(form));
    } catch (err) {
      setError(err instanceof Error ? err.message : "save failed");
      setSaving(false);
      return;
    }
    setSaving(false);
  }

  function setDirection(direction: AgentControlDirection) {
    setForm((prev) => {
      const next = { ...prev, control_direction: direction };
      if (direction === "main_to_agent" && !controlTouched && !prev.control_address.trim() && prev.probe_address.trim()) {
        next.control_address = prev.probe_address.trim();
      }
      return next;
    });
  }

  const tileBase =
    "flex flex-1 cursor-pointer items-start gap-3 rounded-xl border p-3 text-start text-sm transition-colors";

  return (
    <form onSubmit={(e) => void handleSubmit(e)} className="max-w-2xl space-y-4">
      {error ? <Feedback kind="error">{error}</Feedback> : null}

      <section
        className="space-y-4 rounded-2xl border p-6"
        style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
      >
        <h2 className="text-base font-semibold">
          {t("agents.form.identity")}
        </h2>
        <FormField label={t("agents.form.name")} required>
          {(control) => (
            <input
              {...control}
              className={field}
              value={form.name}
              onChange={(event) => setForm({ ...form, name: event.target.value })}
            />
          )}
        </FormField>
        {!nameOnly && <label className="block text-sm">
          {t("agents.form.labels")}
          <input
            className={field}
            value={form.labels_json}
            onChange={(e) => setForm({ ...form, labels_json: e.target.value })}
            placeholder='{"region":"eu"}'
          />
        </label>}
      </section>

      {!nameOnly && <section
        className="space-y-4 rounded-2xl border p-6"
        style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
      >
        <h2 className="text-base font-semibold">
          {t("agents.form.connectivity")}
        </h2>
        <label className="block text-sm">
          {t("agents.form.probe")}
          <input
            className={field}
            value={form.probe_address}
            onChange={(e) => {
              const probe_address = e.target.value;
              setForm((prev) => {
                const next = { ...prev, probe_address };
                if (prev.control_direction === "main_to_agent" && !controlTouched) {
                  next.control_address = probe_address.trim();
                }
                return next;
              });
            }}
            placeholder={t("agents.form.probeHint")}
          />
        </label>

        <fieldset className="space-y-2">
          <legend className="text-sm font-medium">{t("agents.form.controlDirection")}</legend>
          <p className="text-xs" style={{ color: "var(--fg-muted)" }}>
            {t("agents.form.controlDirectionHint")}
          </p>
          <div className="mt-2 flex flex-col gap-2 sm:flex-row">
            <button
              type="button"
              className={tileBase}
              style={{
                borderColor:
                  form.control_direction === "main_to_agent" ? "var(--accent)" : "var(--border)",
                background:
                  form.control_direction === "main_to_agent"
                    ? "color-mix(in oklab, var(--accent) 10%, var(--bg-elevated))"
                    : "var(--bg)",
              }}
              onClick={() => setDirection("main_to_agent")}
            >
              <span
                className="mt-1 h-3 w-3 shrink-0 rounded-full border-2"
                style={{
                  borderColor:
                    form.control_direction === "main_to_agent" ? "var(--accent)" : "var(--border)",
                  background:
                    form.control_direction === "main_to_agent" ? "var(--accent)" : "transparent",
                }}
                aria-hidden
              />
              <span>
                <span className="font-medium">{t("agents.form.mainToAgent")}</span>
                <span className="mt-0.5 block text-xs" style={{ color: "var(--fg-muted)" }}>
                  {t("agents.form.mainToAgentHint")}
                </span>
              </span>
            </button>
            <button
              type="button"
              className={tileBase}
              style={{
                borderColor:
                  form.control_direction === "agent_to_main" ? "var(--accent)" : "var(--border)",
                background:
                  form.control_direction === "agent_to_main"
                    ? "color-mix(in oklab, var(--accent) 10%, var(--bg-elevated))"
                    : "var(--bg)",
              }}
              onClick={() => setDirection("agent_to_main")}
            >
              <span
                className="mt-1 h-3 w-3 shrink-0 rounded-full border-2"
                style={{
                  borderColor:
                    form.control_direction === "agent_to_main" ? "var(--accent)" : "var(--border)",
                  background:
                    form.control_direction === "agent_to_main" ? "var(--accent)" : "transparent",
                }}
                aria-hidden
              />
              <span>
                <span className="font-medium">{t("agents.form.agentToMain")}</span>
                <span className="mt-0.5 block text-xs" style={{ color: "var(--fg-muted)" }}>
                  {t("agents.form.agentToMainHint")}
                </span>
              </span>
            </button>
          </div>
        </fieldset>

        {form.control_direction === "main_to_agent" ? (
          <label className="block text-sm">
            {t("agents.form.controlAddress")}
            <input
              className={field}
              value={form.control_address}
              onChange={(e) => {
                setControlTouched(true);
                setForm({ ...form, control_address: e.target.value });
              }}
              placeholder="https://agent.example:8091"
              required
            />
            <span className="mt-1 block text-xs" style={{ color: "var(--fg-muted)" }}>
              {t("agents.form.controlAddressHint")}
            </span>
          </label>
        ) : null}
      </section>}

      <button
        type="submit"
        disabled={saving || !form.name.trim()}
        className="rounded-md px-4 py-2 text-sm font-medium disabled:opacity-60"
        style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
      >
        {saving ? t("agents.form.saving") : submitLabel}
      </button>
    </form>
  );
}

export function AgentsListPage() {
  const { t } = useTranslation();
  const timeZone = useDisplayTimeZone();
  const [params, setParams] = useSearchParams();
  const status = params.get("status") ?? "";
  const { isAdmin } = useOutletContext<{ isAdmin: boolean }>();
  const [agents, setAgents] = useState<Agent[] | null>(null);
  const [total, setTotal] = useState(0);
  const [offset, setOffset] = useState(0);
  const [checks, setChecks] = useState<Check[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [selected, setSelected] = useState<number[]>([]);
  const [bulkMode, setBulkMode] = useState<"assign" | "detach" | null>(null);
  const [bulkBusy, setBulkBusy] = useState(false);
  const [bulkError, setBulkError] = useState<string | null>(null);

  useEffect(() => {
    api
      .listChecks()
      .then((page) => setChecks(page.items))
      .catch(() => setChecks([]));
  }, []);

  useEffect(() => {
    let cancelled = false;
    const load = () =>
      api
        .listAgents({ limit: ADMIN_PAGE_SIZE, offset, health: true, status })
        .then((page) => {
          if (!cancelled) {
            setAgents(page.items);
            setTotal(page.total);
            setError(null);
            setSelected((prev) => prev.filter((id) => page.items.some((a) => a.id === id)));
          }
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
  }, [offset, status]);

  function toggleRow(id: number) {
    setSelected((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]));
  }

  function toggleAll() {
    if (!agents) return;
    const ids = agents.map((a) => a.id);
    setSelected((prev) => (ids.every((id) => prev.includes(id)) ? [] : ids));
  }

  async function runBulk(checkIds: number[]) {
    if (!bulkMode || selected.length === 0) return;
    setBulkBusy(true);
    setBulkError(null);
    try {
      await api.bulkAssignments({
        check_ids: checkIds,
        agent_ids: selected,
        op: bulkMode,
      });
      const [agentPage, checkPage] = await Promise.all([
        api.listAgents({ limit: ADMIN_PAGE_SIZE, offset, health: true, status }),
        api.listChecks(),
      ]);
      setAgents(agentPage.items);
      setTotal(agentPage.total);
      setChecks(checkPage.items);
      setSelected([]);
      setBulkMode(null);
    } catch (e) {
      setBulkError(e instanceof Error ? e.message : t("assignment.failed"));
    } finally {
      setBulkBusy(false);
    }
  }

  const pageOnline = agents?.filter((a) => a.online).length ?? 0;
  const pageOffline = agents ? agents.length - pageOnline : 0;
  const pageOutdated = agents?.filter((a) => a.outdated).length ?? 0;

  return (
    <div className="space-y-6">
      <PageHeader
        title={t("agents.title")}
        subtitle={t("agents.subtitle")}
        status={<LiveBadge />}
        action={
          <div className="flex flex-wrap gap-2">
            <Link to={status === "offline" ? "/admin/monitoring?state=offline" : "/admin/monitoring"}
              className="ui-button">{t("nav.monitoring")}</Link>
            {isAdmin && <Link to="/admin/agents/new" className="ui-button ui-button-primary">
              {t("agents.add")}
            </Link>}
          </div>
        }
      />
      {error ? <Feedback kind="error">{error}</Feedback> : null}

      <FilterBar>
        <FilterSelect label={t("agents.cols.status")} value={status} onChange={(event) => {
          const value = event.target.value;
          setParams(value ? { status: value } : {}, { replace: true });
          setOffset(0);
          setSelected([]);
          setAgents(null);
        }}>
          <option value="">{t("checks.states.all")}</option>
          <option value="online">{t("agents.summary.online")}</option>
          <option value="offline">{t("agents.summary.offline")}</option>
        </FilterSelect>
      </FilterBar>
      {agents && agents.length > 0 ? (
        <div
          className="grid grid-cols-2 gap-px overflow-hidden rounded-xl border sm:grid-cols-4"
          style={{ borderColor: "var(--border)", background: "var(--border)" }}
        >
          {(
            [
              { label: t("agents.summary.online"), value: pageOnline, accent: "var(--ok)" },
              { label: t("agents.summary.offline"), value: pageOffline, accent: "var(--fg-muted)" },
              { label: t("agents.summary.outdated"), value: pageOutdated, accent: "var(--warn)" },
              { label: t("agents.summary.total"), value: total },
            ] as const
          ).map((m) => (
            <div key={m.label} className="px-3 py-2.5" style={{ background: "var(--bg-elevated)" }}>
              <div className="text-[10px] uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
                {m.label}
              </div>
              <div
                className="mt-0.5 text-xl font-semibold tabular-nums"
                style={"accent" in m && m.accent ? { color: m.accent } : undefined}
              >
                {m.value}
              </div>
            </div>
          ))}
        </div>
      ) : null}

      {isAdmin && selected.length > 0 ? (
        <div
          className="flex flex-wrap items-center gap-2 rounded-xl border px-3 py-2 text-sm"
          style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
        >
          <span className="text-[var(--fg-muted)]">{t("assignment.selected", { count: selected.length })}</span>
          <button
            type="button"
            className="ui-button ui-button-primary"
            onClick={() => {
              setBulkError(null);
              setBulkMode("assign");
            }}
          >
            {t("assignment.assignChecks")}
          </button>
          <button
            type="button"
            className="ui-button"
            onClick={() => {
              setBulkError(null);
              setBulkMode("detach");
            }}
          >
            {t("assignment.detachChecks")}
          </button>
          <button
            type="button"
            className="ui-button ui-button-quiet"
            onClick={() => setSelected([])}
          >
            {t("assignment.clear")}
          </button>
        </div>
      ) : null}

      {!agents ? (
        <Feedback kind="loading">{t("agents.loading")}</Feedback>
      ) : agents.length === 0 ? (
        <EmptyState
          className="text-center"
          filtered={Boolean(status)}
          action={!status && isAdmin ? (
            <Link to="/admin/agents/new" className="ui-button ui-button-primary">{t("agents.addFirst")}</Link>
          ) : undefined}
        >
          <p>{t(status ? "agents.emptyFiltered" : "agents.empty")}</p>
        </EmptyState>
      ) : (
        <div className="ui-table-frame">
          <table className="ui-table min-w-[640px]">
            <thead>
              <tr>
                {isAdmin ? (
                  <th className="w-10 px-3 py-3 font-medium">
                    <input
                      type="checkbox"
                      className="align-middle"
                      aria-label="Select all agents"
                      checked={agents.length > 0 && agents.every((a) => selected.includes(a.id))}
                      onChange={toggleAll}
                    />
                  </th>
                ) : null}
                <th scope="col" className="w-10">
                  <span className="sr-only">{t("nav.monitoring")}</span>
                </th>
                <th className="ps-2 pe-4 py-3 font-medium">{t("agents.cols.name")}</th>
                <th className="px-4 py-3 font-medium">{t("agents.cols.status")}</th>
                <th className="px-4 py-3 font-medium">{t("agents.health.title")}</th>
                <th className="px-4 py-3 font-medium">{t("agents.cols.version")}</th>
                <th className="px-4 py-3 font-medium">{t("agents.cols.checks")}</th>
                <th className="px-4 py-3 font-medium">{t("agents.cols.lastSeen")}</th>
                <th className="px-4 py-3 font-medium">{t("agents.cols.kind")}</th>
              </tr>
            </thead>
            <tbody>
              {agents.map((a) => {
                const seen = relativeTime(a.last_seen, undefined, timeZone);
                return (
                  <tr
                    key={a.id}
                    className="border-t transition-colors"
                    style={{ borderColor: "var(--border)" }}
                    onMouseEnter={(e) => {
                      e.currentTarget.style.background =
                        "color-mix(in oklab, var(--fg-muted) 6%, transparent)";
                    }}
                    onMouseLeave={(e) => {
                      e.currentTarget.style.background = "";
                    }}
                  >
                    {isAdmin ? (
                      <td className="px-3 py-3">
                        <input
                          type="checkbox"
                          className="align-middle"
                          aria-label={`Select ${a.name}`}
                          checked={selected.includes(a.id)}
                          onChange={() => toggleRow(a.id)}
                        />
                      </td>
                    ) : null}
                    <td className="text-center">
                      <Link to={`/admin/monitoring?agent_id=${a.id}`} className="ui-button ui-button-quiet"
                        aria-label={t("monitoring.viewFor", { name: a.name })} title={t("nav.monitoring")}>
                        <IconMonitor size={16} />
                      </Link>
                    </td>
                    <td className="ps-2 pe-4 py-3">
                      <Link to={`/admin/agents/${a.id}`} className="font-medium hover:underline">
                        {a.name}
                      </Link>
                      {a.slug === "local" ? (
                        <span className="ml-2 text-xs" style={{ color: "var(--fg-muted)" }}>
                          {t("agents.kind.builtIn")}
                        </span>
                      ) : null}
                    </td>
                    <td className="px-4 py-3">
                      <OnlinePill online={a.online} />
                    </td>
                    <td className="px-4 py-3"><AgentHealthSummary agent={a} /></td>
                    <td className="px-4 py-3">
                      <span className="inline-flex flex-wrap items-center gap-1.5">
                        <span>{a.version || "—"}</span>
                        {a.outdated ? <OutdatedPill expected={a.expected_version} /> : null}
                      </span>
                    </td>
                    <td className="px-4 py-3 tabular-nums">{a.assigned_check_ids?.length ?? 0}</td>
                    <td className="px-4 py-3">
                      {seen ? (
                        <span title={seen.absolute}>{seen.label}</span>
                      ) : (
                        t("agents.detail.neverSeen")
                      )}
                    </td>
                    <td className="px-4 py-3">
                      <KindPill isLocal={a.slug === "local"} />
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}

      {agents && agents.length > 0 ? (
        <Pagination
          total={total}
          limit={ADMIN_PAGE_SIZE}
          offset={offset}
          onOffsetChange={setOffset}
        />
      ) : null}

      {bulkMode ? (
        <AssignmentBulkModal
          title={t(bulkMode === "assign" ? "assignment.assignChecks" : "assignment.detachChecks")}
          subtitle={t("assignment.agentsSelected", { count: selected.length })}
          items={checks.map((c) => ({
            id: c.id,
            label: c.name,
            hint: c.type,
          }))}
          confirmLabel={t(bulkMode === "assign" ? "assignment.assign" : "assignment.detach")}
          busy={bulkBusy}
          error={bulkError}
          onClose={() => {
            if (!bulkBusy) setBulkMode(null);
          }}
          onConfirm={runBulk}
        />
      ) : null}
    </div>
  );
}

export function AgentCreatePage() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const [created, setCreated] = useState<Agent | null>(null);
  const [publicURL, setPublicURL] = useState("");

  useEffect(() => {
    api
      .settings()
      .then((s) => setPublicURL(s.public_url || ""))
      .catch(() => setPublicURL(""));
  }, []);

  if (created?.token) {
    return (
      <div className="space-y-6">
        <PageHeader
          title={t("agents.created")}
          subtitle={t("agents.createdSubtitle")}
          crumbs={[
            { label: t("nav.agents"), to: "/admin/agents" },
            { label: created.name },
          ]}
        />
        <div
          className="rounded-xl border px-4 py-3 text-sm"
          style={{
            borderColor: "var(--accent)",
            background: "color-mix(in oklab, var(--accent) 10%, var(--bg-elevated))",
            color: "var(--fg)",
          }}
        >
          <span className="font-medium">{created.name}</span>
          <span style={{ color: "var(--fg-muted)" }}> — copy the token now; it will not be shown again.</span>
        </div>
        <TokenReveal
          token={created.token}
          publicURL={publicURL}
          title="Enrollment token"
          direction={created.control_direction || "main_to_agent"}
          controlListen="0.0.0.0:8091"
        />
        <div className="flex flex-wrap gap-3">
          <Link
            to={`/admin/agents/${created.id}`}
            className="rounded-md px-3 py-2 text-sm font-medium"
            style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
          >
            {t("agents.viewAgent")}
          </Link>
        </div>
      </div>
    );
  }

  return (
    <div className="space-y-6">
      <PageHeader
        title={t("agents.addTitle")}
        subtitle={t("agents.addSubtitle")}
        crumbs={[
          { label: t("nav.agents"), to: "/admin/agents" },
          { label: t("breadcrumb.addAgent") },
        ]}
      />
      <AgentForm
        initial={{
          name: "",
          labels_json: "{}",
          probe_address: "",
          control_direction: "main_to_agent",
          control_address: "",
        }}
        submitLabel={t("agents.form.create")}
        onSubmit={async (input) => {
          const a = await api.createAgent(input);
          setCreated(a);
          if (!a.token) {
            navigate(`/admin/agents/${a.id}`);
          }
        }}
      />
    </div>
  );
}

export function AgentEditPage() {
  const { t } = useTranslation();
  const { id: idParam } = useParams();
  const navigate = useNavigate();
  const id = Number(idParam);
  const [initial, setInitial] = useState<FormState | null>(null);
  const [agentName, setAgentName] = useState<string | null>(null);
  const [isLocal, setIsLocal] = useState(false);
  const [health, setHealth] = useState<AgentHealthSettings | null>(null);
  const [filesystems, setFilesystems] = useState("");
  const [healthSample, setHealthSample] = useState<AgentHealthSample>();
  const [savingHealth, setSavingHealth] = useState(false);
  const [healthError, setHealthError] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!id) return;
    let cancelled = false;
    Promise.all([api.getAgent(id, true), api.getAgentHealthSettings(id)])
      .then(([a, settings]) => {
        if (cancelled) return;
        setAgentName(a.name);
        setIsLocal(a.slug === "local");
        setHealthSample(a.health_stale ? undefined : a.health);
        setHealth(settings ?? { dns_name: "", https_url: "", gateway: "", scope: "", filesystems: [] });
        setFilesystems(settings?.filesystems.join(", ") ?? "");
        setInitial({
          name: a.name,
          labels_json: a.labels_json || "{}",
          probe_address: a.probe_address ?? "",
          control_direction: a.control_direction || "main_to_agent",
          control_address: a.control_address ?? "",
        });
      })
      .catch((e: Error) => { if (!cancelled) setError(e.message); });
    return () => { cancelled = true; };
  }, [id]);

  async function saveHealth(event: FormEvent) {
    event.preventDefault();
    if (!health) return;
    setSavingHealth(true);
    setHealthError(false);
    try {
      await api.updateAgentHealthSettings(id, {
        ...health,
        filesystems: health.scope ? filesystems.split(",").map((path) => path.trim()).filter(Boolean) : [],
      });
      navigate(`/admin/agents/${id}`);
    } catch {
      setHealthError(true);
    } finally {
      setSavingHealth(false);
    }
  }

  return (
    <div className="space-y-6">
      <PageHeader
        title={t("agents.editTitle")}
        subtitle={t(isLocal ? "agents.editLocalSubtitle" : "agents.editSubtitle")}
        crumbs={[
          { label: t("nav.agents"), to: "/admin/agents" },
          {
            label: agentName ?? `#${id}`,
            to: `/admin/agents/${id}`,
          },
          { label: t("breadcrumb.editAgent") },
        ]}
      />
      {error ? <Feedback kind="error">{error}</Feedback> : null}
      {!initial && !error ? (
        <Feedback kind="loading">{t("agents.loading")}</Feedback>
      ) : initial ? (
        <AgentForm
          initial={initial}
          nameOnly={isLocal}
          submitLabel={t("agents.form.save")}
          onSubmit={async (input) => {
            await api.updateAgent(id, input);
            navigate(`/admin/agents/${id}`);
          }}
        />
      ) : null}
      {health ? (
        <form className="max-w-2xl space-y-4" onSubmit={saveHealth}>
          <section className="space-y-4 rounded-2xl border p-6" style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}>
            <div>
              <h2 className="text-base font-semibold">{t("agents.health.settings")}</h2>
              <p className="mt-1 text-sm" style={{ color: "var(--fg-muted)" }}>{t("agents.health.settingsHint")}</p>
            </div>
            {healthError ? <p role="alert" className="text-sm" style={{ color: "var(--danger)" }}>{t("agents.health.settingsError")}</p> : null}
            {([
              ["dns_name", "dnsTarget", "www.google.com", "text", undefined, undefined],
              ["dns_resolver", "dnsResolver", "192.0.2.53", "text", "dnsResolverHint", healthSample?.dns_resolvers?.join(", ")],
              ["https_url", "https", isLocal ? "https://www.google.com/" : "https://", "url", isLocal ? "httpsLocalHint" : "httpsRemoteHint", healthSample?.https_host],
              ["gateway", "gatewayAddress", "192.0.2.1 / fe80::1%eth0", "text", "gatewayAddressHint", [healthSample?.gateway_address, healthSample?.gateway_ipv6_address].filter(Boolean).join(", ")],
            ] as const).map(([key, label, placeholder, type, hint, reported]) => (
              <label key={key} className="block text-sm">
                {t(`agents.health.${label}`)}
                <input className={field} type={type} dir="ltr" placeholder={placeholder}
                  value={health[key] ?? ""} onChange={(event) => setHealth({ ...health, [key]: event.target.value })} />
                {hint && <span className="mt-1 block text-xs" style={{ color: "var(--fg-muted)" }}>{t(`agents.health.${hint}`)}</span>}
                {reported && <span className="mt-1 block text-xs" style={{ color: "var(--fg-muted)" }}>{t("agents.health.reportedTarget")} <bdi>{reported}</bdi></span>}
              </label>
            ))}
            <fieldset>
              <legend className="text-sm font-medium">{t("agents.health.failThresholds")}</legend>
              <p className="mt-1 text-xs" style={{ color: "var(--fg-muted)" }}>{t("agents.health.failThresholdHint")}</p>
              <div className="mt-2 grid gap-3 sm:grid-cols-2">
                {([
                  ["dns_fail_threshold", "dns"],
                  ["https_fail_threshold", "https"],
                ] as const).map(([key, label]) => (
                  <label key={key} className="block text-sm">
                    {t(`agents.health.${label}`)}
                    <input className={field} type="number" min={1} max={30} step={1}
                      placeholder="3" value={health[key] || ""}
                      onChange={(event) => setHealth({ ...health, [key]: event.target.value === "" ? undefined : Number(event.target.value) })} />
                  </label>
                ))}
              </div>
            </fieldset>
            <label className="block text-sm">
              {t("agents.health.resourceScope")}
              <select className={field} value={health.scope} onChange={(event) =>
                setHealth({ ...health, scope: event.target.value as AgentHealthSettings["scope"] })}
              >
                <option value="">{t("agents.health.resourcesOff")}</option>
                <option value="container">{t("agents.health.container")}</option>
                <option value="host">{t("agents.health.host")}</option>
              </select>
            </label>
            {health.scope ? (
              <label className="block text-sm">
                {t("agents.health.filesystems")}
                <input className={field} dir="ltr" placeholder={health.scope === "container" ? "/data" : "/"}
                  value={filesystems} onChange={(event) => setFilesystems(event.target.value)} />
                <span className="mt-1 block text-xs" style={{ color: "var(--fg-muted)" }}>{t("agents.health.filesystemsHint")}</span>
              </label>
            ) : null}
            <div className="space-y-2 text-sm">
              <p className="font-medium">{t("agents.health.alertChannels")}</p>
              <p style={{ color: "var(--fg-muted)" }}>{t("agents.health.alertChannelsHint")}</p>
              <Link to={`/admin/alerts/rules?agent_id=${id}`} className="underline-offset-2 hover:underline" style={{ color: "var(--accent)" }}>
                {t("agents.health.manageAlertRules")}
              </Link>
            </div>
          </section>
          <button type="submit" disabled={savingHealth} className="rounded-md px-4 py-2 text-sm font-medium disabled:opacity-60"
            style={{ background: "var(--accent)", color: "var(--accent-fg)" }}>
            {savingHealth ? t("agents.form.saving") : t("agents.health.save")}
          </button>
        </form>
      ) : null}
    </div>
  );
}

export function AgentDetailPage() {
  const confirmAction = useConfirm();
  const { t } = useTranslation();
  const timeZone = useDisplayTimeZone();
  const { isAdmin } = useOutletContext<{ isAdmin: boolean }>();
  const { id: idParam } = useParams();
  const navigate = useNavigate();
  const id = Number(idParam);
  const [agent, setAgent] = useState<Agent | null>(null);
  const [checks, setChecks] = useState<Check[]>([]);
  const [publicURL, setPublicURL] = useState("");
  const [revealedToken, setRevealedToken] = useState<string | null>(null);
  const [showUpdate, setShowUpdate] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [rotating, setRotating] = useState(false);
  const [assignBusy, setAssignBusy] = useState(false);
  const [assignDraft, setAssignDraft] = useState<number[] | null>(null);
  const [checkFilter, setCheckFilter] = useState("");
  const assignDraftRef = useRef(assignDraft);
  assignDraftRef.current = assignDraft;

  useEffect(() => {
    if (!id) return;
    let cancelled = false;
    const loadMeta = () =>
      Promise.all([api.listChecks(), api.settings()]).then(([checkPage, settings]) => {
        if (cancelled) return;
        setChecks(checkPage.items);
        setPublicURL(settings.public_url || "");
      });
    let loadingAgent = false;
    let history: AgentHealthSample[] = [];
    let cursor: "24h" | number = "24h";
    const loadAgent = async () => {
      if (loadingAgent) return;
      loadingAgent = true;
      try {
        const next = await api.getAgent(id, true, cursor);
        if (cancelled) return;
        const cutoff = Date.now() - 24 * 60 * 60_000;
        if (next.health_history?.length) {
          const firstBucket = Math.floor(Date.parse(next.health_history[0].sampled_at) / 30_000);
          history = [...history.filter((entry) => Math.floor(Date.parse(entry.sampled_at) / 30_000) < firstBucket),
            ...next.health_history];
          cursor = Date.parse(history[history.length - 1].sampled_at) + 1;
        }
        if (history.length && Date.parse(history[0].sampled_at) < cutoff) {
          history = history.filter((entry) => Date.parse(entry.sampled_at) >= cutoff);
        }
        setAgent({ ...next, health_history: history });
        setError(null);
      } catch (error) {
        if (!cancelled) setError((error as Error).message);
      } finally {
        loadingAgent = false;
      }
    };

    void loadMeta().catch((e: Error) => {
      if (!cancelled) setError(e.message);
    });
    void loadAgent();

    const timer = globalThis.setInterval(() => {
      if (assignDraftRef.current != null) return;
      void loadAgent();
    }, 5000);

    return () => {
      cancelled = true;
      globalThis.clearInterval(timer);
    };
  }, [id]);

  async function onRotate() {
    if (!await confirmAction(t("dialogs.rotateAgentMessage"), { action: t("dialogs.rotateAgent") })) {
      return;
    }
    setRotating(true);
    setError(null);
    try {
      const a = await api.rotateAgentToken(id);
      setAgent(a);
      setRevealedToken(a.token ?? null);
    } catch (err) {
      setError(err instanceof Error ? err.message : "rotate failed");
    } finally {
      setRotating(false);
    }
  }

  async function onDelete() {
    if (!await confirmAction(t("dialogs.deleteAgent"))) return;
    await api.deleteAgent(id);
    navigate("/admin/agents");
  }

  async function saveAssignments() {
    if (!assignDraft) return;
    setAssignBusy(true);
    setError(null);
    try {
      const a = await api.setAgentAssignments(id, assignDraft);
      setAgent(a);
      setAssignDraft(null);
      setCheckFilter("");
    } catch (err) {
      setError(err instanceof Error ? err.message : "assignment update failed");
    } finally {
      setAssignBusy(false);
    }
  }

  if (error && !agent) return <p style={{ color: "var(--danger)" }}>{error}</p>;
  if (!agent) return <Feedback kind="loading">{t("agents.loading")}</Feedback>;

  const isLocal = agent.slug === "local";
  const assigned = (agent.assigned_check_ids ?? []).map((cid) => ({
    id: cid,
    name: checks.find((c) => c.id === cid)?.name,
  }));
  const filteredChecks = checks.filter((c) => {
    const q = checkFilter.trim().toLowerCase();
    if (!q) return true;
    return c.name.toLowerCase().includes(q) || c.type.toLowerCase().includes(q);
  });
  const seen = relativeTime(agent.last_seen, undefined, timeZone);
  const controlLabel =
    agent.control_direction === "agent_to_main"
      ? t("agents.detail.controlAgentToMain")
      : t("agents.detail.controlMainToAgent");

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <PageHeader
          title={agent.name}
          subtitle={
            isLocal ? t("agents.detail.localSubtitle") : t("agents.detail.remoteSubtitle")
          }
          crumbs={[
            { label: t("nav.agents"), to: "/admin/agents" },
            { label: agent.name },
          ]}
          action={
            <div className="flex flex-wrap gap-2">
              <Link to={`/admin/monitoring?agent_id=${agent.id}`} className="ui-button">{t("nav.monitoring")}</Link>
              <Link
                to={`/admin/agents/${agent.id}/status-page`}
                className="rounded-md border px-3 py-2 text-sm"
                style={{ borderColor: "var(--border)" }}
              >
                {t("agents.detail.statusPage")}
              </Link>
              {isAdmin ? (
                <>
                  <Link
                    to={`/admin/agents/${agent.id}/edit`}
                    className="rounded-md border px-3 py-2 text-sm"
                    style={{ borderColor: "var(--border)" }}
                  >
                    {t("agents.detail.edit")}
                  </Link>
                  {agent.outdated ? (
                    <button
                      type="button"
                      className="rounded-md px-3 py-2 text-sm font-medium"
                      style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
                      onClick={() => {
                        setShowUpdate(true);
                        setRevealedToken(null);
                      }}
                    >
                      {t("agents.detail.update")}
                    </button>
                  ) : null}
                </>
              ) : null}
            </div>
          }
        />
        <LiveBadge />
      </div>

      {error ? <Feedback kind="error">{error}</Feedback> : null}

      {revealedToken ? (
        <TokenReveal
          token={revealedToken}
          publicURL={publicURL}
          title="New enrollment token"
          direction={agent.control_direction || "main_to_agent"}
          controlListen="0.0.0.0:8091"
          replaceExisting
          expectedVersion={agent.expected_version}
        />
      ) : null}

      {showUpdate && agent.outdated ? (
        <UpdateReveal
          publicURL={publicURL}
          direction={agent.control_direction || "main_to_agent"}
          expectedVersion={agent.expected_version}
          currentVersion={agent.version}
          controlListen="0.0.0.0:8091"
          onClose={() => setShowUpdate(false)}
        />
      ) : null}

      <div className="flex flex-wrap items-center gap-2">
        <div
          className="rounded-xl border px-3 py-2"
          style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
        >
          <div className="text-[10px] uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
            {t("agents.cols.status")}
          </div>
          <div className="mt-1">
            <OnlinePill online={agent.online} />
          </div>
        </div>
        <div
          className="rounded-xl border px-3 py-2"
          style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
        >
          <div className="text-[10px] uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
            {t("agents.detail.version")}
          </div>
          <div className="mt-0.5 flex flex-wrap items-center gap-1.5 text-xl font-semibold">
            {agent.version || "—"}
            {agent.outdated ? <OutdatedPill expected={agent.expected_version} /> : null}
          </div>
        </div>
        <div
          className="rounded-xl border px-3 py-2"
          style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
        >
          <div className="text-[10px] uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
            {t("agents.detail.lastSeen")}
          </div>
          <div className="mt-0.5 text-xl font-semibold" title={seen?.absolute}>
            {seen?.label ?? t("agents.detail.neverSeen")}
          </div>
        </div>
        <div
          className="rounded-xl border px-3 py-2"
          style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
        >
          <div className="text-[10px] uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
            {t("agents.detail.assigned")}
          </div>
          <div className="mt-0.5 text-xl font-semibold tabular-nums">
            {agent.assigned_check_ids?.length ?? 0}
          </div>
        </div>
        <div
          className="rounded-xl border px-3 py-2"
          style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
        >
          <div className="text-[10px] uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
            {t("agents.detail.control")}
          </div>
          <div className="mt-0.5 text-sm font-semibold sm:text-base">{controlLabel}</div>
        </div>
      </div>

      <AgentHealthDetails key={agent.id} agent={agent} />

      <section
        className="rounded-2xl border p-4"
        style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
      >
        <div className="mb-3">
          <h2 className="text-base font-semibold">
            {t("agents.detail.connection")}
          </h2>
          <p className="mt-1 text-sm" style={{ color: "var(--fg-muted)" }}>
            {t("agents.detail.connectionHint")}
          </p>
        </div>
        <dl className="grid gap-4 sm:grid-cols-2">
          <div>
            <dt className="text-xs uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
              {t("agents.detail.kind")}
            </dt>
            <dd className="mt-1">
              <KindPill isLocal={isLocal} />
              {isLocal ? (
                <span className="ml-2 text-xs" style={{ color: "var(--fg-muted)" }}>
                  {t("agents.kind.builtIn")}
                </span>
              ) : null}
            </dd>
          </div>
          <div>
            <dt className="text-xs uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
              {t("agents.detail.configVersion")}
            </dt>
            <dd className="mt-1 font-medium tabular-nums">{agent.config_version}</dd>
          </div>
          <div>
            <dt className="text-xs uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
              {t("agents.detail.controlAddress")}
            </dt>
            <dd className="mt-1 break-all font-medium font-mono text-sm">
              {agent.control_address || "—"}
            </dd>
          </div>
          <div>
            <dt className="text-xs uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
              {t("agents.detail.probeAddress")}
            </dt>
            <dd className="mt-1 break-all font-medium font-mono text-sm">
              {agent.probe_address || "—"}
            </dd>
          </div>
          <div className="sm:col-span-2">
            <dt className="text-xs uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
              {t("agents.detail.labels")}
            </dt>
            <dd className="mt-2">
              <LabelChips labelsJson={agent.labels_json} />
            </dd>
          </div>
        </dl>
      </section>

      <section
        className="rounded-2xl border p-4"
        style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
      >
        <div className="flex flex-wrap items-start justify-between gap-2">
          <div>
            <h2 className="text-base font-semibold">
              {t("agents.detail.assignedChecks")}
            </h2>
            <p className="mt-1 text-sm" style={{ color: "var(--fg-muted)" }}>
              {t("agents.detail.assignedHint")}
            </p>
          </div>
          {isAdmin && assignDraft == null ? (
            <button
              type="button"
              className="rounded-md border px-3 py-1.5 text-sm"
              style={{ borderColor: "var(--border)" }}
              onClick={() => setAssignDraft([...(agent.assigned_check_ids ?? [])])}
            >
              {t("agents.detail.editAssignments")}
            </button>
          ) : null}
        </div>
        {assignDraft == null ? (
          <ul className="mt-3 flex flex-wrap gap-2 text-sm">
            {assigned.length === 0 ? (
              <li style={{ color: "var(--fg-muted)" }}>{t("agents.detail.assignedNone")}</li>
            ) : (
              assigned.map((c) => (
                <li key={c.id}>
                  <Link
                    to={`/admin/checks/${c.id}`}
                    className="rounded-md border px-2.5 py-1 hover:underline"
                    style={{ borderColor: "var(--border)" }}
                  >
                    {c.name ?? `#${c.id}`}
                  </Link>
                </li>
              ))
            )}
          </ul>
        ) : (
          <div className="mt-3 space-y-3">
            <p className="text-sm" style={{ color: "var(--fg-muted)" }}>
              {t("agents.detail.assignWarning")}
            </p>
            <input
              type="search"
              className="w-full max-w-md rounded-md border px-2.5 py-1.5 text-sm"
              style={{ borderColor: "var(--border)", background: "var(--bg)" }}
              placeholder={t("agents.detail.filterChecks")}
              value={checkFilter}
              onChange={(e) => setCheckFilter(e.target.value)}
            />
            <div
              className="max-h-64 space-y-1 overflow-y-auto rounded-md border p-2"
              style={{ borderColor: "var(--border)" }}
            >
              {filteredChecks.length === 0 ? (
                <p className="py-2 text-center text-sm" style={{ color: "var(--fg-muted)" }}>
                  {t("agents.detail.noChecksMatch")}
                </p>
              ) : (
                filteredChecks.map((c) => (
                  <label key={c.id} className="flex items-center gap-2 text-sm">
                    <input
                      type="checkbox"
                      checked={assignDraft.includes(c.id)}
                      onChange={() =>
                        setAssignDraft((prev) => {
                          const cur = prev ?? [];
                          return cur.includes(c.id)
                            ? cur.filter((x) => x !== c.id)
                            : [...cur, c.id];
                        })
                      }
                    />
                    <span>
                      {c.name}
                      <span className="ml-2 text-xs uppercase" style={{ color: "var(--fg-muted)" }}>
                        {c.type}
                      </span>
                    </span>
                  </label>
                ))
              )}
            </div>
            <div className="flex flex-wrap gap-2">
              <button
                type="button"
                disabled={assignBusy}
                className="rounded-md px-3 py-1.5 text-sm font-medium disabled:opacity-60"
                style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
                onClick={() => void saveAssignments()}
              >
                {assignBusy
                  ? t("agents.detail.savingAssignments")
                  : t("agents.detail.saveAssignments")}
              </button>
              <button
                type="button"
                disabled={assignBusy}
                className="rounded-md border px-3 py-1.5 text-sm"
                style={{ borderColor: "var(--border)" }}
                onClick={() => {
                  setAssignDraft(null);
                  setCheckFilter("");
                }}
              >
                {t("agents.detail.cancel")}
              </button>
            </div>
          </div>
        )}
      </section>

      {!isLocal ? (
        <section
          className="rounded-2xl border p-4"
          style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
        >
          <h2 className="text-base font-semibold">
            {t("agents.detail.credentials")}
          </h2>
          <p className="mt-1 text-sm" style={{ color: "var(--fg-muted)" }}>
            {t("agents.detail.credentialsHint")}
          </p>
          <div className="mt-4 flex flex-wrap gap-2">
            <button
              type="button"
              disabled={rotating}
              className="rounded-md border px-3 py-2 text-sm disabled:opacity-60"
              style={{ borderColor: "var(--border)" }}
              onClick={() => void onRotate()}
            >
              {rotating ? t("agents.detail.rotating") : t("agents.detail.rotateToken")}
            </button>
            <button
              type="button"
              className="rounded-md border px-3 py-2 text-sm"
              style={{ borderColor: "var(--danger)", color: "var(--danger)" }}
              onClick={() => void onDelete()}
            >
              {t("agents.detail.delete")}
            </button>
          </div>
        </section>
      ) : null}
    </div>
  );
}

function toggleAllowed(list: string[], value: string, on: boolean): string[] {
  if (on) return list.includes(value) ? list : [...list, value];
  return list.filter((x) => x !== value);
}

export function AgentStatusPageSettings() {
  const { t } = useTranslation();
  const { id: idParam } = useParams();
  const id = Number(idParam);
  const [agent, setAgent] = useState<Agent | null>(null);
  const [checks, setChecks] = useState<Check[] | null>(null);
  const [enabled, setEnabled] = useState(false);
  const [listenAddr, setListenAddr] = useState("0.0.0.0:8090");
  const [title, setTitle] = useState("Status");
  const [blurb, setBlurb] = useState("");
  const [brandName, setBrandName] = useState("");
  const [logoURL, setLogoURL] = useState("");
  const [faviconURL, setFaviconURL] = useState("");
  const [selected, setSelected] = useState<number[]>([]);
  const [refreshSec, setRefreshSec] = useState(30);
  const [defaultInterval, setDefaultInterval] = useState("1d");
  const [allowedIntervals, setAllowedIntervals] = useState<string[]>(["1d"]);
  const [defaultWindow, setDefaultWindow] = useState("90d");
  const [allowedWindows, setAllowedWindows] = useState<string[]>(["90d"]);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);
  const [loaded, setLoaded] = useState(false);

  useEffect(() => {
    if (!id) return;
    let cancelled = false;
    Promise.all([api.getAgent(id), api.getAgentStatusPage(id), api.listChecks()])
      .then(([a, cfg, page]) => {
        if (cancelled) return;
        setAgent(a);
        setChecks(page.items);
        setEnabled(cfg.enabled);
        setListenAddr(cfg.listen_addr || "0.0.0.0:8090");
        setTitle(cfg.title || "Status");
        setBlurb(cfg.blurb || "");
        setBrandName(cfg.brand_name ?? "");
        setLogoURL(cfg.logo_url ?? "");
        setFaviconURL(cfg.favicon_url ?? "");
        setSelected(cfg.check_ids ?? []);
        setRefreshSec(cfg.refresh_interval_sec || 30);
        setDefaultInterval(cfg.default_interval || "1d");
        setAllowedIntervals(cfg.allowed_intervals?.length ? cfg.allowed_intervals : ["1d"]);
        setDefaultWindow(cfg.default_window || "90d");
        setAllowedWindows(cfg.allowed_windows?.length ? cfg.allowed_windows : ["90d"]);
        setLoaded(true);
      })
      .catch((e: Error) => {
        if (!cancelled) setError(e.message);
      });
    return () => {
      cancelled = true;
    };
  }, [id]);

  const assigned = useMemo(() => {
    const ids = new Set(agent?.assigned_check_ids ?? []);
    return (checks ?? []).filter((c) => ids.has(c.id));
  }, [agent, checks]);

  const selectedSet = useMemo(() => new Set(selected), [selected]);

  function toggle(checkId: number) {
    setSaved(false);
    setSelected((prev) =>
      prev.includes(checkId) ? prev.filter((x) => x !== checkId) : [...prev, checkId],
    );
  }

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setSaving(true);
    setError(null);
    setSaved(false);
    try {
      const intervals = allowedIntervals.includes(defaultInterval)
        ? allowedIntervals
        : [defaultInterval, ...allowedIntervals];
      const windows = allowedWindows.includes(defaultWindow)
        ? allowedWindows
        : [defaultWindow, ...allowedWindows];
      const body: AgentStatusPageConfig = {
        enabled,
        listen_addr: listenAddr.trim(),
        title: title.trim() || "Status",
        blurb: blurb.trim(),
        brand_name: brandName.trim(),
        logo_url: logoURL.trim(),
        favicon_url: faviconURL.trim(),
        check_ids: selected,
        refresh_interval_sec: refreshSec,
        default_interval: defaultInterval,
        allowed_intervals: intervals,
        default_window: defaultWindow,
        allowed_windows: windows,
      };
      const next = await api.putAgentStatusPage(id, body);
      setEnabled(next.enabled);
      setListenAddr(next.listen_addr);
      setTitle(next.title);
      setBlurb(next.blurb);
      setBrandName(next.brand_name ?? "");
      setLogoURL(next.logo_url ?? "");
      setFaviconURL(next.favicon_url ?? "");
      setSelected(next.check_ids ?? []);
      setRefreshSec(next.refresh_interval_sec || 30);
      setDefaultInterval(next.default_interval || "1d");
      setAllowedIntervals(next.allowed_intervals?.length ? next.allowed_intervals : ["1d"]);
      setDefaultWindow(next.default_window || "90d");
      setAllowedWindows(next.allowed_windows?.length ? next.allowed_windows : ["90d"]);
      setSaved(true);
    } catch (err) {
      setError(err instanceof Error ? err.message : "save failed");
    } finally {
      setSaving(false);
    }
  }

  if (error && !loaded) return <p style={{ color: "var(--danger)" }}>{error}</p>;
  if (!loaded || !agent) return <Feedback kind="loading">{t("agents.loading")}</Feedback>;

  const isLocal = agent.slug === "local";
  const mutedCard = !enabled
    ? { opacity: 0.55, pointerEvents: "none" as const }
    : undefined;

  return (
    <div className="space-y-6">
      <PageHeader
        title={`${agent.name} · ${t("agents.statusPageSettings.titleSuffix")}`}
        subtitle={t("agents.statusPageSettings.subtitle")}
        crumbs={[
          { label: t("nav.agents"), to: "/admin/agents" },
          { label: agent.name, to: `/admin/agents/${id}` },
          { label: t("breadcrumb.agentStatusPage") },
        ]}
      />

      {error ? <Feedback kind="error">{error}</Feedback> : null}

      {isLocal ? (
        <p className="text-sm" style={{ color: "var(--fg-muted)" }}>
          {t("agents.statusPageSettings.localNote")}
        </p>
      ) : null}

      <form onSubmit={(e) => void onSubmit(e)} className="max-w-2xl space-y-4">
        <div
          className="flex flex-wrap items-center gap-3 rounded-xl border px-4 py-3"
          style={{
            borderColor: enabled ? "var(--accent)" : "var(--border)",
            background: enabled
              ? "color-mix(in oklab, var(--accent) 12%, var(--bg-elevated))"
              : "var(--bg-elevated)",
          }}
        >
          <label className="flex items-center gap-2 text-sm font-medium">
            <input
              type="checkbox"
              checked={enabled}
              onChange={(e) => {
                setSaved(false);
                setEnabled(e.target.checked);
              }}
            />
            {t("agents.statusPageSettings.enable")}
          </label>
          <p className="w-full text-xs sm:ms-auto sm:w-auto" style={{ color: "var(--fg-muted)" }}>
            {enabled
              ? t("agents.statusPageSettings.enabledBanner")
              : t("agents.statusPageSettings.disabledBanner")}
          </p>
        </div>

        <section
          className="space-y-4 rounded-2xl border p-6"
          style={{
            borderColor: "var(--border)",
            background: "var(--bg-elevated)",
            ...mutedCard,
          }}
        >
          <div>
            <h2 className="text-base font-semibold">
              {t("agents.statusPageSettings.listener")}
            </h2>
            <p className="mt-1 text-sm" style={{ color: "var(--fg-muted)" }}>
              {t("agents.statusPageSettings.listenerHint")}
            </p>
          </div>
          <label className="block text-sm">
            {t("agents.statusPageSettings.listenAddr")}
            <input
              className={field}
              value={listenAddr}
              onChange={(e) => {
                setSaved(false);
                setListenAddr(e.target.value);
              }}
              placeholder="0.0.0.0:8090"
              disabled={!enabled}
            />
            <span className="mt-1 block text-xs" style={{ color: "var(--fg-muted)" }}>
              Docker: use <code>0.0.0.0:8090</code> inside the container and host publish{" "}
              <code>-p 127.0.0.1:8090:8090</code> (included in the install snippet). Binding{" "}
              <code>127.0.0.1</code> inside Docker is unreachable via <code>-p</code>. Bare-metal
              binary: prefer <code>127.0.0.1:8090</code> behind a TLS proxy.
            </span>
          </label>
        </section>

        <section
          className="space-y-4 rounded-2xl border p-6"
          style={{
            borderColor: "var(--border)",
            background: "var(--bg-elevated)",
            ...mutedCard,
          }}
        >
          <div>
            <h2 className="text-base font-semibold">
              {t("agents.statusPageSettings.content")}
            </h2>
            <p className="mt-1 text-sm" style={{ color: "var(--fg-muted)" }}>
              {t("agents.statusPageSettings.contentHint")}
            </p>
          </div>
          <label className="block text-sm">
            {t("agents.statusPageSettings.title")}
            <input
              className={field}
              value={title}
              onChange={(e) => {
                setSaved(false);
                setTitle(e.target.value);
              }}
              disabled={!enabled}
            />
          </label>
          <label className="block text-sm">
            {t("agents.statusPageSettings.blurb")}
            <textarea
              className={field}
              rows={2}
              value={blurb}
              onChange={(e) => {
                setSaved(false);
                setBlurb(e.target.value);
              }}
              disabled={!enabled}
            />
          </label>
          <div className="space-y-3 rounded-xl border p-4" style={{ borderColor: "var(--border)" }}>
            <h3 className="text-sm font-semibold">{t("agents.statusPageSettings.branding")}</h3>
            <p className="text-xs" style={{ color: "var(--fg-muted)" }}>
              {t("agents.statusPageSettings.brandingHint")}
            </p>
            <label className="block text-sm">
              {t("agents.statusPageSettings.brandName")}
              <input
                className={field}
                value={brandName}
                onChange={(e) => {
                  setSaved(false);
                  setBrandName(e.target.value);
                }}
                disabled={!enabled}
                placeholder="Inherit from Settings"
              />
            </label>
            <BrandAssetField
              label="Logo (optional)"
              value={logoURL}
              onChange={(v) => {
                setSaved(false);
                setLogoURL(v);
              }}
              disabled={!enabled}
              preview="logo"
              hint="Blank inherits instance logo"
            />
            <BrandAssetField
              label="Favicon (optional)"
              value={faviconURL}
              onChange={(v) => {
                setSaved(false);
                setFaviconURL(v);
              }}
              disabled={!enabled}
              preview="favicon"
              hint="Blank inherits instance favicon"
            />
          </div>
        </section>

        <section
          className="space-y-4 rounded-2xl border p-6"
          style={{
            borderColor: "var(--border)",
            background: "var(--bg-elevated)",
            ...mutedCard,
          }}
        >
          <div>
            <h2 className="text-base font-semibold">
              {t("agents.statusPageSettings.charts")}
            </h2>
            <p className="mt-1 text-sm" style={{ color: "var(--fg-muted)" }}>
              {t("agents.statusPageSettings.chartsHint")}
            </p>
          </div>
          <label className="block max-w-xs text-sm">
            {t("agents.statusPageSettings.refresh")}
            <input
              type="number"
              min={10}
              max={3600}
              className={field}
              value={refreshSec}
              onChange={(e) => {
                setSaved(false);
                setRefreshSec(Number(e.target.value) || 30);
              }}
              disabled={!enabled}
            />
          </label>
          <div className="grid gap-4 sm:grid-cols-2">
            <div>
              <div className="text-sm" style={{ color: "var(--fg-muted)" }}>
                {t("agents.statusPageSettings.allowedIntervals")}
              </div>
              <div className="mt-2 flex flex-wrap gap-3">
                {STATUS_INTERVALS.map((iv) => (
                  <label key={iv} className="flex items-center gap-1.5 text-sm">
                    <input
                      type="checkbox"
                      checked={allowedIntervals.includes(iv)}
                      disabled={!enabled}
                      onChange={(e) => {
                        setSaved(false);
                        setAllowedIntervals(toggleAllowed(allowedIntervals, iv, e.target.checked));
                      }}
                    />
                    {iv}
                  </label>
                ))}
              </div>
              <label className="mt-3 block text-sm">
                {t("agents.statusPageSettings.defaultInterval")}
                <select
                  className={field}
                  value={defaultInterval}
                  disabled={!enabled}
                  onChange={(e) => {
                    setSaved(false);
                    setDefaultInterval(e.target.value);
                  }}
                >
                  {(allowedIntervals.length ? allowedIntervals : [...STATUS_INTERVALS]).map((iv) => (
                    <option key={iv} value={iv}>
                      {iv}
                    </option>
                  ))}
                </select>
              </label>
            </div>
            <div>
              <div className="text-sm" style={{ color: "var(--fg-muted)" }}>
                {t("agents.statusPageSettings.allowedWindows")}
              </div>
              <div className="mt-2 flex flex-wrap gap-3">
                {STATUS_WINDOWS.map((w) => (
                  <label key={w} className="flex items-center gap-1.5 text-sm">
                    <input
                      type="checkbox"
                      checked={allowedWindows.includes(w)}
                      disabled={!enabled}
                      onChange={(e) => {
                        setSaved(false);
                        setAllowedWindows(toggleAllowed(allowedWindows, w, e.target.checked));
                      }}
                    />
                    {w}
                  </label>
                ))}
              </div>
              <label className="mt-3 block text-sm">
                {t("agents.statusPageSettings.defaultWindow")}
                <select
                  className={field}
                  value={defaultWindow}
                  disabled={!enabled}
                  onChange={(e) => {
                    setSaved(false);
                    setDefaultWindow(e.target.value);
                  }}
                >
                  {(allowedWindows.length ? allowedWindows : [...STATUS_WINDOWS]).map((w) => (
                    <option key={w} value={w}>
                      {w}
                    </option>
                  ))}
                </select>
              </label>
            </div>
          </div>
        </section>

        <section
          className="rounded-2xl border p-6"
          style={{
            borderColor: "var(--border)",
            background: "var(--bg-elevated)",
            ...mutedCard,
          }}
        >
          <h2 className="text-base font-semibold">
            {t("agents.statusPageSettings.visibleChecks")}
          </h2>
          <p className="mt-1 text-sm" style={{ color: "var(--fg-muted)" }}>
            {t("agents.statusPageSettings.visibleChecksHint")}
          </p>
          {assigned.length === 0 ? (
            <p className="mt-4 text-sm" style={{ color: "var(--fg-muted)" }}>
              {t("agents.statusPageSettings.noAssigned")}
            </p>
          ) : (
            <ul className="mt-4 space-y-2">
              {assigned.map((c) => (
                <li key={c.id}>
                  <label className="flex items-center gap-2 text-sm">
                    <input
                      type="checkbox"
                      checked={selectedSet.has(c.id)}
                      onChange={() => toggle(c.id)}
                      disabled={!enabled}
                    />
                    <span className="font-medium">{c.name}</span>
                    <span style={{ color: "var(--fg-muted)" }}>{c.type}</span>
                  </label>
                </li>
              ))}
            </ul>
          )}
        </section>

        <div className="flex flex-wrap items-center gap-3">
          <button
            type="submit"
            disabled={saving}
            className="rounded-md px-4 py-2 text-sm font-medium disabled:opacity-60"
            style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
          >
            {saving ? t("agents.statusPageSettings.saving") : t("agents.statusPageSettings.save")}
          </button>
          {saved ? (
            <span className="text-sm" style={{ color: "var(--ok)" }}>
              {t("agents.statusPageSettings.saved")}
            </span>
          ) : null}
        </div>
      </form>
    </div>
  );
}
