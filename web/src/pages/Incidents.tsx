import { useEffect, useState } from "react";
import { EmptyState, Feedback } from "@/components/Feedback";
import { useConfirm } from "@/components/ConfirmDialog";
import { useTranslation } from "react-i18next";
import { Link, useOutletContext, useParams, useSearchParams } from "react-router-dom";
import { FilterBar, FilterSelect } from "@/components/FilterBar";
import { ADMIN_PAGE_SIZE, Pagination } from "@/components/Pagination";
import { PageHeader } from "@/components/PageHeader";
import { api, displayedIncidentSeverity, type Agent, type Check, type Incident, type IncidentDetail } from "@/lib/api";
import { incidentTitle } from "@/lib/incidentTitle";

function formatDuration(sec?: number): string {
  if (sec == null || sec < 0) return "—";
  if (sec < 60) return `${sec}s`;
  if (sec < 3600) return `${Math.floor(sec / 60)}m ${sec % 60}s`;
  const h = Math.floor(sec / 3600);
  const m = Math.floor((sec % 3600) / 60);
  return `${h}h ${m}m`;
}

export function IncidentsListPage() {
  const { t, i18n } = useTranslation();
  const [params, setParams] = useSearchParams();
  const openedAt = params.get("opened_at") ?? "";
  const interval = params.get("interval") ?? "";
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
  }, [status, checkId, agentId, openedAt, interval]);

  useEffect(() => {
    let cancelled = false;
    setIncidents(null);
    api
      .listIncidents({
        opened_at: openedAt,
        interval,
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
  }, [status, checkId, agentId, openedAt, interval, offset]);

  const hasExtraFilters = Boolean(checkId || agentId || openedAt);

  return (
    <div className="space-y-6">
      <PageHeader title="Incidents" subtitle="Open and historical outages across all checks." />
      {error ? <Feedback kind="error">{error}</Feedback> : null}

      <div className="flex flex-wrap gap-2">
        {[
          { value: "", label: t("incidentFilters.all") },
          { value: "open", label: t("public.incidentOpen") },
          { value: "resolved", label: t("public.incidentResolved") },
        ].map((opt) => (
          <button
            key={opt.value || "all"}
            type="button"
            className={`ui-button ${status === opt.value ? "ui-button-primary" : ""}`}
            aria-pressed={status === opt.value}
            onClick={() => {
              setStatus(opt.value);
            }}
          >
            {opt.label}
          </button>
        ))}
      </div>

      <FilterBar>
        {openedAt && (
          <span className="text-sm">
            {t("incidentFilters.openedDuring", { time: openedAt.slice(0, interval === "day" ? 10 : 16).replace("T", " "), interval: t(`incidentFilters.${interval}`) })}
          </span>
        )}
        <FilterSelect label={t("incidentFilters.check")} value={checkId} onChange={(event) => setCheckId(event.target.value)}>
          <option value="">{t("incidentFilters.allChecks")}</option>
          {checks.map((check) => (
            <option key={check.id} value={check.id}>{check.name}</option>
          ))}
        </FilterSelect>
        <FilterSelect label={t("checks.filter.agent")} value={agentId} onChange={(event) => setAgentId(event.target.value)}>
          <option value="">{t("checks.filter.allAgents")}</option>
          {agents.map((agent) => (
            <option key={agent.id} value={agent.id}>{agent.name}</option>
          ))}
        </FilterSelect>
        {hasExtraFilters ? (
          <button
            type="button"
            className="ui-button ui-button-quiet"
            onClick={() => {
              setCheckId("");
              setAgentId("");
              setParams({}, { replace: true });
            }}
          >
            {t("checks.filter.clear")}
          </button>
        ) : null}
      </FilterBar>

      {!incidents ? (
        <Feedback kind="loading">Loading…</Feedback>
      ) : incidents.length === 0 ? (
        <EmptyState filtered={Boolean(status || hasExtraFilters)}>
          <p>{t(status || hasExtraFilters ? "incidentFilters.emptyFiltered" : "incidentFilters.empty")}</p>
        </EmptyState>
      ) : (
        <div className="ui-table-frame">
          <table className="ui-table min-w-[720px]">
            <thead>
              <tr>
                <th className="px-4 py-3 font-medium">{t("public.incident")}</th>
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
                      {incidentTitle(inc, t, i18n.language)}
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
  const confirmAction = useConfirm();
  const { t, i18n } = useTranslation();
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
    if (!await confirmAction(t("incidentUpdates.deleteConfirm"))) return;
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
  if (!detail) return <Feedback kind="loading">Loading…</Feedback>;

  const field = "ui-field mt-1 w-full px-3 py-2 text-sm";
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
        title={incidentTitle(detail, t, i18n.language)}
        subtitle={t(detail.status === "resolved" ? "public.incidentResolved" : "public.incidentOpen")}
        crumbs={[
          { label: t("nav.incidents"), to: "/admin/incidents" },
          { label: t("breadcrumb.incident", { id: detail.id }) },
        ]}
      />

      {error ? <Feedback kind="error">{error}</Feedback> : null}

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
        <h2 className="text-base font-semibold">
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
