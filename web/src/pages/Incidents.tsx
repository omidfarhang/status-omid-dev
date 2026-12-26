import { useEffect, useState } from "react";
import { EmptyState, Feedback } from "@/components/Feedback";
import { useConfirm } from "@/components/ConfirmDialog";
import { useTranslation } from "react-i18next";
import { Link, useLocation, useOutletContext, useParams, useSearchParams } from "react-router-dom";
import { LiveBadge } from "@/components/LiveBadge";
import { FilterBar, FilterSelect } from "@/components/FilterBar";
import { ADMIN_PAGE_SIZE, Pagination } from "@/components/Pagination";
import { PageHeader } from "@/components/PageHeader";
import { api, displayedIncidentSeverity, type Agent, type Check, type Incident, type IncidentDetail, type Page } from "@/lib/api";
import { incidentTitle } from "@/lib/incidentTitle";

function formatDuration(seconds: number, locale: string) {
  const units = [
    ["hour", Math.floor(seconds / 3600)],
    ["minute", Math.floor(seconds / 60) % 60],
    ["second", seconds % 60],
  ] as const;
  return units.filter(([, value], index) => value || (index === 2 && !seconds))
    .map(([unit, value]) => new Intl.NumberFormat(locale, { style: "unit", unit, unitDisplay: "short" }).format(value))
    .join(" ");
}

function IncidentFilterSelect({ label, all, value, load, onChange }: {
  label: string;
  all: string;
  value: string;
  load: () => Promise<Page<Check | Agent>>;
  onChange: (value: string) => void;
}) {
  const { t } = useTranslation();
  const [options, setOptions] = useState<(Check | Agent)[]>([]);
  const [failed, setFailed] = useState(false);
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    let cancelled = false;
    setFailed(false);
    load().then(({ items }) => {
      if (!cancelled) setOptions(items);
    }).catch(() => {
      if (!cancelled) setFailed(true);
    });
    return () => { cancelled = true; };
  }, [load, attempt]);

  return (
    <div className="min-w-0 max-w-full">
      <FilterSelect label={label} value={value} onChange={event => onChange(event.target.value)}>
        <option value="">{all}</option>
        {value && !options.some(item => String(item.id) === value) && <option value={value}>#{value}</option>}
        {options.map(item => <option key={item.id} value={item.id}>{item.name}</option>)}
      </FilterSelect>
      {failed && <Feedback kind="error">
        {t("incidentFilters.optionsFailed")}{" "}
        <button type="button" className="underline" onClick={() => setAttempt(attempt + 1)}>{t("incidentFilters.retry")}</button>
      </Feedback>}
    </div>
  );
}

export function IncidentsListPage() {
  const { t, i18n } = useTranslation();
  const [params, setParams] = useSearchParams();
  const status = params.get("status") ?? "";
  const severity = params.get("severity") ?? "";
  const checkId = params.get("check_id") ?? "";
  const agentId = params.get("agent_id") ?? "";
  const agentMatch = params.get("agent_match") === "assigned" ? "assigned" : "reported";
  const from = params.get("from") ?? "";
  const through = params.get("through") ?? "";
  const openedAt = params.get("opened_at") ?? "";
  const interval = params.get("interval") ?? "";
  const page = Number(params.get("page"));
  const offset = Number.isSafeInteger(page) && page > 1 ? (page - 1) * ADMIN_PAGE_SIZE : 0;
  const filtered = Boolean(status || severity || checkId || agentId || from || through || openedAt);
  const invalidRange = Boolean(from && through && from > through);
  const [snapshot, setSnapshot] = useState<{ page: Page<Incident>; updatedAt: Date } | null>(null);
  const [error, setError] = useState<string | null>(null);

  function filter(key: string, value: string) {
    const next = new URLSearchParams(params);
    next.delete("page");
    if (key === "from" || key === "through" || key === "opened_at") {
      next.delete("opened_at");
      next.delete("interval");
    }
    if (key === "agent_id" && !value) next.delete("agent_match");
    if (value) next.set(key, value);
    else next.delete(key);
    setParams(next);
  }

  useEffect(() => {
    setSnapshot(null);
    setError(null);
    if (invalidRange) return;
    let cancelled = false;
    let timer: ReturnType<typeof setTimeout>;
    async function refresh() {
      try {
        const result = await api.listIncidents({
          status, severity, from, through, opened_at: openedAt, interval,
          check_id: Number(checkId), agent_id: Number(agentId), agent_match: agentMatch,
          limit: ADMIN_PAGE_SIZE, offset,
        });
        if (cancelled) return;
        setSnapshot({ page: result, updatedAt: new Date() });
        setError(null);
      } catch (cause) {
        if (!cancelled) setError(cause instanceof Error ? cause.message : String(cause));
      } finally {
        if (!cancelled) timer = setTimeout(refresh, 5000);
      }
    }
    void refresh();
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [status, severity, from, through, openedAt, interval, checkId, agentId, agentMatch, offset, invalidRange]);

  const results = snapshot?.page;
  const dateTime = (value: string) => new Date(value).toLocaleString(i18n.language, { timeZone: "UTC" });
  return (
    <div className="space-y-4">
      <PageHeader title={t("nav.incidents")} status={error ? (
        <span className="text-sm text-[var(--warn)]">{t("overview.stale")}</span>
      ) : <LiveBadge />} />
      <FilterBar>
        <FilterSelect label={t("incidentUpdates.status")} value={status} onChange={event => filter("status", event.target.value)}>
          <option value="">{t("incidentFilters.all")}</option>
          <option value="open">{t("public.incidentOpen")}</option>
          <option value="resolved">{t("public.incidentResolved")}</option>
        </FilterSelect>
        <FilterSelect label={t("incidentSeverity.label")} value={severity} onChange={event => filter("severity", event.target.value)}>
          <option value="">{t("incidentFilters.all")}</option>
          <option value="minor">{t("incidentSeverity.minor")}</option>
          <option value="major">{t("incidentSeverity.major")}</option>
        </FilterSelect>
        <IncidentFilterSelect label={t("incidentFilters.check")} all={t("incidentFilters.allChecks")}
          value={checkId} load={api.listChecks} onChange={value => filter("check_id", value)} />
        <IncidentFilterSelect label={t("checks.filter.agent")} all={t("checks.filter.allAgents")}
          value={agentId} load={api.listAgents} onChange={value => filter("agent_id", value)} />
        {agentId && <FilterSelect label={t("incidentFilters.agentMatch")} value={agentMatch} onChange={event => filter("agent_match", event.target.value)}>
          <option value="reported">{t("incidentFilters.reported")}</option>
          <option value="assigned">{t("incidentFilters.assigned")}</option>
        </FilterSelect>}
        {(["from", "through"] as const).map(key => (
          <label key={key} className="min-w-0 max-w-full">
            <span className="mb-1 block text-xs text-[var(--fg-muted)]">{t(`incidentFilters.${key}`)}</span>
            <input type="date" className="ui-field max-w-full" value={key === "from" ? from : through}
              aria-invalid={invalidRange} onChange={event => filter(key, event.target.value)} />
          </label>
        ))}
        {filtered && <button type="button" className="ui-button ui-button-quiet" onClick={() => setParams({})}>
          {t("incidentFilters.clearAll")}
        </button>}
      </FilterBar>
      {openedAt && <div className="flex flex-wrap items-center gap-2 text-sm">
        {t("incidentFilters.openedDuring", { time: openedAt.slice(0, interval === "day" ? 10 : 16).replace("T", " "), interval: t(`incidentFilters.${interval}`) })}
        <button className="ui-button ui-button-quiet" type="button" onClick={() => filter("opened_at", "")}>{t("incidentFilters.clearTime")}</button>
      </div>}
      {invalidRange && <Feedback kind="error">{t("incidentFilters.invalidRange")}</Feedback>}
      {error && <Feedback kind="error">{error}</Feedback>}
      {snapshot && <div className="flex flex-wrap justify-between gap-2 text-sm text-[var(--fg-muted)]">
        <span>{t("incidentFilters.matches", { count: snapshot.page.total })}</span>
        <span>{t("overview.lastUpdated", { time: snapshot.updatedAt.toLocaleString(i18n.language) })}</span>
      </div>}
      {!results ? (!error && !invalidRange && <Feedback kind="loading">{t("loading")}</Feedback>) : results.items.length === 0 ? (
        <EmptyState filtered={filtered}>
          <p>{t(filtered ? "incidentFilters.emptyFiltered" : "incidentFilters.empty")}</p>
        </EmptyState>
      ) : (
        <div className="ui-table-frame">
          <table className="ui-table table-fixed">
            <thead>
              <tr>
                <th className="px-4 py-3 font-medium">{t("public.incident")}</th>
                <th className="hidden w-1/5 px-4 py-3 font-medium md:table-cell">{t("incidentUpdates.status")} / {t("incidentSeverity.label")}</th>
                <th className="hidden w-1/4 px-4 py-3 font-medium md:table-cell">{t("incidentFilters.opened")} / {t("incidentFilters.duration")}</th>
                <th className="hidden w-1/4 px-4 py-3 font-medium lg:table-cell">{t("incidentFilters.latest")}</th>
              </tr>
            </thead>
            <tbody>
              {results.items.map(incident => {
                const severity = displayedIncidentSeverity(incident);
                const update = incident.latest_update;
                const state = (
                  <div className="flex flex-wrap gap-x-2">
                    <span>{t(incident.status === "resolved" ? "public.incidentResolved" : "public.incidentOpen")}</span>
                    <span style={{ color: severity === "minor" ? "var(--warn)" : "var(--danger)" }}>
                      {t(`incidentSeverity.${severity}`)}
                    </span>
                  </div>
                );
                const timing = (
                  <div className="text-[var(--fg-muted)]">
                    <div>{dateTime(incident.opened_at)} UTC</div>
                    <div>{formatDuration(incident.duration_sec ?? 0, i18n.language)}</div>
                  </div>
                );
                const latest = update && (
                  <div className="wrap-anywhere">
                    <span className="font-medium">{t(`public.incidentUpdate.${update.status}`, { defaultValue: update.status })}</span>
                    {update.message && <p dir="auto" className="line-clamp-2 text-[var(--fg-muted)]">{update.message}</p>}
                  </div>
                );
                return (
                  <tr key={incident.id} className="border-t border-[var(--border)] align-top">
                    <td className="space-y-1 px-4 py-3 wrap-anywhere">
                      <Link to={`/admin/incidents/${incident.id}`} state={{ incidentFilters: params.toString() }} className="font-medium hover:underline">
                        {incidentTitle(incident, t, i18n.language)}
                      </Link>
                      {!incident.failure_scope?.locations.length && !!incident.confirming_agents?.length && (
                        <p className="text-[var(--fg-muted)]">{new Intl.ListFormat(i18n.language).format(incident.confirming_agents)}</p>
                      )}
                      <div className="space-y-1 md:hidden">{state}{timing}</div>
                      <div className="lg:hidden">{latest}</div>
                    </td>
                    <td className="hidden px-4 py-3 md:table-cell">{state}</td>
                    <td className="hidden px-4 py-3 md:table-cell">{timing}</td>
                    <td className="hidden px-4 py-3 lg:table-cell">{latest ?? "—"}</td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
      {results && <Pagination total={results.total} limit={ADMIN_PAGE_SIZE} offset={offset}
        onOffsetChange={next => {
          const query = new URLSearchParams(params);
          if (next) query.set("page", String(next / ADMIN_PAGE_SIZE + 1));
          else query.delete("page");
          setParams(query);
        }} />}
    </div>
  );
}
const incidentUpdateStatuses = ["investigating", "monitoring", "resolved"];

export function IncidentDetailPage() {
  const { id } = useParams();
  return <IncidentDetailView key={id} incidentId={Number(id)} />;
}

function IncidentDetailView({ incidentId }: { incidentId: number }) {
  const filters = useLocation().state?.incidentFilters;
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
  if (!detail) return <Feedback kind="loading">{t("loading")}</Feedback>;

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
          { label: t("nav.incidents"), to: filters ? `/admin/incidents?${filters}` : "/admin/incidents" },
          { label: t("breadcrumb.incident", { id: detail.id }) },
        ]}
      />

      {error ? <Feedback kind="error">{error}</Feedback> : null}

      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <Stat label={t("incidentFilters.opened")} value={new Date(detail.opened_at).toLocaleString(i18n.language)} />
        <Stat
          label={t("public.incidentResolved")}
          value={detail.resolved_at ? new Date(detail.resolved_at).toLocaleString(i18n.language) : "—"}
        />
        <Stat label={t("incidentFilters.duration")} value={formatDuration(detail.duration_sec ?? 0, i18n.language)} />
        <Stat
          label={t("incidentFilters.confirming")}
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
          {t("incidentFilters.viewCheck")}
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
