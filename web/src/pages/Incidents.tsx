import { useEffect, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Link, useOutletContext, useParams } from "react-router-dom";
import { ADMIN_PAGE_SIZE, Pagination } from "@/components/Pagination";
import { PageHeader } from "@/components/PageHeader";
import { api, displayedIncidentSeverity, type Agent, type Check, type Incident, type IncidentDetail } from "@/lib/api";

function formatDuration(sec?: number): string {
  if (sec == null || sec < 0) return "—";
  if (sec < 60) return `${sec}s`;
  if (sec < 3600) return `${Math.floor(sec / 60)}m ${sec % 60}s`;
  const h = Math.floor(sec / 3600);
  const m = Math.floor((sec % 3600) / 60);
  return `${h}h ${m}m`;
}

export function IncidentsListPage() {
  const { t } = useTranslation();
  const [status, setStatus] = useState("");
  const [checkId, setCheckId] = useState("");
  const [agentId, setAgentId] = useState("");
  const [checks, setChecks] = useState<Check[]>([]);
  const [agents, setAgents] = useState<Agent[]>([]);
  const [incidents, setIncidents] = useState<Incident[] | null>(null);
  const [total, setTotal] = useState(0);
  const [offset, setOffset] = useState(0);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    Promise.all([api.listChecks(), api.listAgents()])
      .then(([c, a]) => {
        setChecks(c.items);
        setAgents(a.items);
      })
      .catch(() => {
        /* filters optional */
      });
  }, []);

  useEffect(() => {
    setOffset(0);
  }, [status, checkId, agentId]);

  useEffect(() => {
    let cancelled = false;
    setIncidents(null);
    api
      .listIncidents({
        status: status || undefined,
        check_id: checkId ? Number(checkId) : undefined,
        agent_id: agentId ? Number(agentId) : undefined,
        limit: ADMIN_PAGE_SIZE,
        offset,
      })
      .then((page) => {
        if (!cancelled) {
          setIncidents(page.items);
          setTotal(page.total);
          setError(null);
        }
      })
      .catch((e: Error) => {
        if (!cancelled) setError(e.message);
      });
    return () => {
      cancelled = true;
    };
  }, [status, checkId, agentId, offset]);

  const field = "rounded-md border px-3 py-1.5 text-sm";
  const fieldStyle = { borderColor: "var(--border)", background: "var(--bg)" };
  const hasExtraFilters = Boolean(checkId || agentId);

  return (
    <div className="space-y-6">
      <PageHeader title="Incidents" subtitle="Open and historical outages across all checks." />
      {error ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}

      <div className="flex flex-wrap gap-2">
        {[
          { value: "", label: "All" },
          { value: "open", label: "Open" },
          { value: "resolved", label: "Resolved" },
        ].map((opt) => (
          <button
            key={opt.value || "all"}
            type="button"
            className="rounded-md border px-3 py-1.5 text-sm"
            style={{
              borderColor: "var(--border)",
              background: status === opt.value ? "var(--accent)" : "var(--bg-elevated)",
              color: status === opt.value ? "var(--accent-fg)" : "inherit",
            }}
            onClick={() => {
              setStatus(opt.value);
            }}
          >
            {opt.label}
          </button>
        ))}
      </div>

      <div className="flex flex-wrap items-end gap-3">
        <label className="text-sm">
          <span className="mb-1 block text-xs" style={{ color: "var(--fg-muted)" }}>
            Check
          </span>
          <select
            className={field}
            style={fieldStyle}
            value={checkId}
            onChange={(e) => setCheckId(e.target.value)}
          >
            <option value="">All checks</option>
            {checks.map((c) => (
              <option key={c.id} value={c.id}>
                {c.name}
              </option>
            ))}
          </select>
        </label>
        <label className="text-sm">
          <span className="mb-1 block text-xs" style={{ color: "var(--fg-muted)" }}>
            Agent
          </span>
          <select
            className={field}
            style={fieldStyle}
            value={agentId}
            onChange={(e) => setAgentId(e.target.value)}
          >
            <option value="">All agents</option>
            {agents.map((a) => (
              <option key={a.id} value={a.id}>
                {a.name}
              </option>
            ))}
          </select>
        </label>
        {hasExtraFilters ? (
          <button
            type="button"
            className="text-sm underline-offset-2 hover:underline"
            style={{ color: "var(--fg-muted)" }}
            onClick={() => {
              setCheckId("");
              setAgentId("");
            }}
          >
            Clear filters
          </button>
        ) : null}
      </div>

      {!incidents ? (
        <p style={{ color: "var(--fg-muted)" }}>Loading…</p>
      ) : incidents.length === 0 ? (
        <Empty>
          {status || hasExtraFilters ? "No incidents match these filters." : "No incidents yet."}
        </Empty>
      ) : (
        <div className="overflow-x-auto rounded-2xl border" style={{ borderColor: "var(--border)" }}>
          <table className="w-full min-w-[720px] text-left text-sm">
            <thead style={{ background: "var(--bg-elevated)", color: "var(--fg-muted)" }}>
              <tr>
                <th className="px-4 py-3 font-medium">Check</th>
                <th className="px-4 py-3 font-medium">Status</th>
                <th className="px-4 py-3 font-medium">{t("incidentSeverity.label")}</th>
                <th className="px-4 py-3 font-medium">Opened</th>
                <th className="px-4 py-3 font-medium">Duration</th>
                <th className="px-4 py-3 font-medium">Agents</th>
              </tr>
            </thead>
            <tbody>
              {incidents.map((inc) => (
                <tr key={inc.id} className="border-t" style={{ borderColor: "var(--border)" }}>
                  <td className="px-4 py-3">
                    <Link to={`/admin/incidents/${inc.id}`} className="font-medium hover:underline">
                      {inc.check_name || `Check #${inc.check_id}`}
                    </Link>
                  </td>
                  <td className="px-4 py-3">{inc.status}</td>
                  <td className="px-4 py-3" style={{ color: displayedIncidentSeverity(inc) === "minor" ? "var(--warn)" : "var(--danger)" }}>
                    {t(`incidentSeverity.${displayedIncidentSeverity(inc)}`)}
                  </td>
                  <td className="px-4 py-3 whitespace-nowrap">
                    {new Date(inc.opened_at).toLocaleString()}
                  </td>
                  <td className="px-4 py-3">{formatDuration(inc.duration_sec)}</td>
                  <td className="px-4 py-3">
                    {(inc.confirming_agents ?? []).join(", ") || "—"}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      {incidents && incidents.length > 0 ? (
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

const incidentUpdateStatuses = ["investigating", "monitoring", "resolved"];

export function IncidentDetailPage() {
  const { id } = useParams();
  return <IncidentDetailView key={id} incidentId={Number(id)} />;
}

function IncidentDetailView({ incidentId }: { incidentId: number }) {
  const { t } = useTranslation();
  const { isAdmin } = useOutletContext<{ isAdmin: boolean }>();
  const [detail, setDetail] = useState<IncidentDetail | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [updateStatus, setUpdateStatus] = useState("monitoring");
  const [updateMessage, setUpdateMessage] = useState("");
  const [editing, setEditing] = useState<{ id: number; status: string; message: string } | null>(null);
  const [updateBusy, setUpdateBusy] = useState(false);
  const [updateError, setUpdateError] = useState<string | null>(null);
  const [descriptionDraft, setDescriptionDraft] = useState<string | null>(null);
  const [descriptionBusy, setDescriptionBusy] = useState(false);
  const [descriptionFeedback, setDescriptionFeedback] = useState<"saved" | "saveFailed" | null>(null);

  useEffect(() => {
    api
      .getIncident(incidentId)
      .then(setDetail)
      .catch((e: Error) => setError(e.message));
  }, [incidentId]);

  async function onSaveDescription(description: string) {
    setDescriptionBusy(true);
    setDescriptionFeedback(null);
    try {
      const saved = await api.putIncidentDescription(incidentId, description);
      setDetail((current) => current ? { ...current, description: saved.description } : current);
      setDescriptionDraft(null);
      setDescriptionFeedback("saved");
    } catch {
      setDescriptionFeedback("saveFailed");
    } finally {
      setDescriptionBusy(false);
    }
  }

  async function onSaveUpdate() {
    setUpdateBusy(true);
    setUpdateError(null);
    try {
      const body = { status: editing?.status ?? updateStatus, message: editing?.message ?? updateMessage };
      if (editing) {
        const saved = await api.editIncidentUpdate(incidentId, editing.id, body);
        setDetail((current) => current ? {
          ...current, updates: current.updates.map((update) => update.id === saved.id ? saved : update),
        } : current);
        setEditing(null);
      } else {
        await api.postIncidentUpdate(incidentId, body);
        setUpdateMessage("");
        setDetail(await api.getIncident(incidentId));
      }
    } catch {
      setUpdateError(t("incidentUpdates.saveFailed"));
    } finally {
      setUpdateBusy(false);
    }
  }

  async function onDeleteUpdate(updateId: number) {
    if (!confirm(t("incidentUpdates.deleteConfirm"))) return;
    setUpdateBusy(true);
    setUpdateError(null);
    try {
      await api.deleteIncidentUpdate(incidentId, updateId);
      setDetail((current) => current ? {
        ...current, updates: current.updates.filter((update) => update.id !== updateId),
      } : current);
    } catch {
      setUpdateError(t("incidentUpdates.deleteFailed"));
    } finally {
      setUpdateBusy(false);
    }
  }

  if (error && !detail) return <p style={{ color: "var(--danger)" }}>{error}</p>;
  if (!detail) return <p style={{ color: "var(--fg-muted)" }}>Loading…</p>;

  const field = "mt-1 w-full rounded-md border px-3 py-2 text-sm";
  const fieldStyle = { borderColor: "var(--border)", background: "var(--bg)" };
  const description = descriptionDraft ?? detail.description ?? "";
  const mutationBusy = updateBusy || descriptionBusy;
  const secondaryButton = "rounded-md border px-3 py-1.5 text-sm font-medium disabled:opacity-50";
  const updateForm = (
    <form
      className={editing ? "mt-3 space-y-3" : "mt-4 space-y-3 rounded-2xl border p-4"}
      style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
      onSubmit={(event) => {
        event.preventDefault();
        void onSaveUpdate();
      }}
    >
      <h3 className="text-sm font-semibold">{t(editing ? "incidentUpdates.edit" : "incidentUpdates.post")}</h3>
      <label className="block text-sm">
        {t("incidentUpdates.status")}
        <select
          className={field}
          style={fieldStyle}
          disabled={mutationBusy}
          value={editing?.status ?? updateStatus}
          onChange={({ target: { value } }) => editing ? setEditing({ ...editing, status: value }) : setUpdateStatus(value)}
        >
          {incidentUpdateStatuses.map((status) => (
            <option key={status} value={status}>{t(`public.incidentUpdate.${status}`)}</option>
          ))}
        </select>
      </label>
      <label className="block text-sm">
        {t("incidentUpdates.message")}
        <textarea
          className={field}
          style={fieldStyle}
          rows={2}
          dir="auto"
          disabled={mutationBusy}
          value={editing?.message ?? updateMessage}
          onChange={({ target: { value } }) => editing ? setEditing({ ...editing, message: value }) : setUpdateMessage(value)}
          placeholder={t("incidentUpdates.placeholder")}
        />
      </label>
      <div className="flex flex-wrap gap-2">
        <button
          type="submit"
          disabled={mutationBusy}
          className="rounded-md px-3 py-1.5 text-sm font-medium disabled:opacity-50"
          style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
        >
          {t(updateBusy ? "common.saving" : editing ? "common.save" : "incidentUpdates.add")}
        </button>
        {editing ? (
          <button
            type="button"
            disabled={mutationBusy}
            className={secondaryButton}
            style={{ borderColor: "var(--border)" }}
            onClick={() => { setEditing(null); setUpdateError(null); }}
          >
            {t("common.cancel")}
          </button>
        ) : null}
      </div>
    </form>
  );

  return (
    <div className="space-y-6">
      <PageHeader
        title={`Incident #${detail.id}`}
        subtitle={`${detail.check_name || `Check #${detail.check_id}`} · ${detail.status} · ${t(`incidentSeverity.${displayedIncidentSeverity(detail)}`)}`}
        crumbs={[
          { label: t("nav.incidents"), to: "/admin/incidents" },
          { label: t("breadcrumb.incident", { id: detail.id }) },
        ]}
      />

      {error ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}

      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <Stat label="Opened" value={new Date(detail.opened_at).toLocaleString()} />
        <Stat
          label="Resolved"
          value={detail.resolved_at ? new Date(detail.resolved_at).toLocaleString() : "—"}
        />
        <Stat label="Duration" value={formatDuration(detail.duration_sec)} />
        <Stat
          label="Confirming agents"
          value={(detail.confirming_agents ?? []).join(", ") || "—"}
        />
      </div>

      {detail.summary ? (
        <p className="rounded-2xl border px-4 py-3 text-sm" style={{ borderColor: "var(--border)" }}>
          {detail.summary}
        </p>
      ) : null}

      <div className="flex gap-3 text-sm">
        <Link to={`/admin/checks/${detail.check_id}?incident=${detail.id}`} className="hover:underline">
          View on check detail
        </Link>
      </div>

      {isAdmin ? (
        <form
          className="space-y-3 rounded-2xl border p-4"
          style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
          onSubmit={(event) => {
            event.preventDefault();
            void onSaveDescription(description.trim());
          }}
        >
          <label className="block text-sm">
            <span className="font-semibold">{t("incidentDescription.label")}</span>
            <textarea
              className={field}
              style={fieldStyle}
              rows={3}
              dir="auto"
              aria-describedby="incident-description-hint"
              value={description}
              disabled={descriptionBusy}
              onChange={(event) => {
                setDescriptionDraft(event.target.value);
                setDescriptionFeedback(null);
              }}
            />
          </label>
          <p id="incident-description-hint" className="text-sm" style={{ color: "var(--fg-muted)" }}>
            {t("incidentDescription.hint")}
          </p>
          <div className="flex flex-wrap items-center gap-3 text-sm">
            <button
              type="submit"
              disabled={mutationBusy || description.trim() === (detail.description ?? "")}
              className="rounded-md px-3 py-1.5 font-medium disabled:opacity-50"
              style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
            >
              {t(descriptionBusy ? "incidentDescription.saving" : "incidentDescription.save")}
            </button>
            {descriptionFeedback ? (
              <span role="status" style={{ color: descriptionFeedback === "saved" ? "var(--ok)" : "var(--danger)" }}>
                {t(`incidentDescription.${descriptionFeedback}`)}
              </span>
            ) : null}
          </div>
        </form>
      ) : detail.description ? (
        <p dir="auto" className="whitespace-pre-wrap break-words text-sm">{detail.description}</p>
      ) : null}

      <section>
        <h2 className="text-lg font-semibold" style={{ fontFamily: "var(--font-display)" }}>
          {t("incidentUpdates.timeline")}
        </h2>
        {updateError ? <p role="alert" className="mt-2 text-sm" style={{ color: "var(--danger)" }}>{updateError}</p> : null}
        {(detail.updates ?? []).length === 0 ? (
          <p className="mt-2 text-sm" style={{ color: "var(--fg-muted)" }}>
            {t("incidentUpdates.empty")}
          </p>
        ) : (
          <ol className="mt-3 space-y-3">
            {detail.updates.map((u) => (
              <li
                key={u.id}
                className="rounded-xl border px-4 py-3 text-sm"
                style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
              >
                <div className="flex flex-wrap items-start justify-between gap-2">
                  <div>
                    <div className="font-medium">
                      {t(`public.incidentUpdate.${u.status}`, { defaultValue: u.status })}
                      {u.severity ? ` · ${t(`incidentSeverity.${u.severity}`)}` : ""}
                    </div>
                    <time dateTime={u.created_at} style={{ color: "var(--fg-muted)" }}>
                      {new Date(u.created_at).toLocaleString()}
                    </time>
                  </div>
                  {isAdmin && !u.automatic && editing?.id !== u.id ? (
                    <div className="flex flex-wrap gap-2">
                      <button
                        type="button"
                        className={secondaryButton}
                        style={{ borderColor: "var(--border)" }}
                        disabled={mutationBusy || editing !== null}
                        onClick={() => {
                          setUpdateError(null);
                          setEditing({ id: u.id, status: u.status, message: u.message ?? "" });
                        }}
                      >
                        {t("common.edit")}
                      </button>
                      <button
                        type="button"
                        className={secondaryButton}
                        style={{ borderColor: "var(--border)", color: "var(--danger)" }}
                        disabled={mutationBusy || editing !== null}
                        onClick={() => void onDeleteUpdate(u.id)}
                      >
                        {t("common.delete")}
                      </button>
                    </div>
                  ) : null}
                </div>
                {editing?.id === u.id && isAdmin ? updateForm : u.message ? (
                  <div dir="auto" className="mt-1 whitespace-pre-wrap break-words">{u.message}</div>
                ) : null}
              </li>
            ))}
          </ol>
        )}

        {isAdmin && !editing ? updateForm : null}
      </section>
    </div>
  );
}

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <div className="rounded-2xl border p-4" style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}>
      <div className="text-xs uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
        {label}
      </div>
      <div className="mt-2 text-sm font-medium">{value}</div>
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
