import { useEffect, useState } from "react";
import { EmptyState, Feedback } from "@/components/Feedback";
import { useConfirm } from "@/components/ConfirmDialog";
import { useDisplayTimeZone } from "@/lib/timezone";
import { useTranslation } from "react-i18next";
import { Link, useLocation, useOutletContext, useParams, useSearchParams } from "react-router-dom";
import { LiveBadge } from "@/components/LiveBadge";
import { Badge } from "@/components/Badge";
import { FilterBar, FilterSelect } from "@/components/FilterBar";
import { SearchableFilter } from "@/components/SearchableFilter";
import { relativeTime } from "@/lib/relativeTime";
import { ADMIN_PAGE_SIZE, Pagination } from "@/components/Pagination";
import { PageHeader } from "@/components/PageHeader";
import { IconMonitor } from "@/components/icons";
import { ADMIN_STATS_WINDOWS, api, displayedIncidentSeverity, statusWindowMs, type Agent, type Check, type Incident, type IncidentDetail, type IncidentUpdate, type Page } from "@/lib/api";
import { incidentTitle } from "@/lib/incidentTitle";

function incidentMonitoring(incident: Incident) {
  const query = new URLSearchParams({ check_id: String(incident.check_id) });
  const end = incident.resolved_at ? Date.parse(incident.resolved_at) : Date.now();
  const elapsed = end - Date.parse(incident.opened_at);
  query.set("window", ADMIN_STATS_WINDOWS.find(window => statusWindowMs(window) > elapsed) ?? "1y");
  if (incident.resolved_at) query.set("end", incident.resolved_at);
  return `/admin/monitoring?${query}`;
}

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

function IncidentBadges({ incident, update }: { incident: Incident; update?: IncidentUpdate }) {
  const { t } = useTranslation();
  const severity = update?.severity ?? displayedIncidentSeverity(incident);
  const severityColor = severity === "minor" ? "var(--warn)" : "var(--danger)";
  const resolved = incident.status === "resolved";
  return (
    <div className="flex flex-wrap items-center gap-1.5">
      {update ? (
        <Badge
          label={t(`public.incidentUpdate.${update.status}`, { defaultValue: update.status })}
          color={update.status === "resolved" ? "var(--ok)" : update.status === "monitoring" ? "var(--warn)" : severityColor}
        />
      ) : (
        <Badge label={t(resolved ? "public.incidentResolved" : "public.incidentOpen")}
          color={resolved ? "var(--ok)" : "var(--accent)"} />
      )}
      {(!update || update.severity) && <Badge label={t(`incidentSeverity.${severity}`)} color={severityColor} />}
    </div>
  );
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
      <SearchableFilter label={label} all={all} options={options} singleSelect
        selected={value ? [value] : []} onChange={ids => onChange(ids[0] ?? "")} />
      {failed && <Feedback kind="error">
        {t("incidentFilters.optionsFailed")}{" "}
        <button type="button" className="underline" onClick={() => setAttempt(attempt + 1)}>{t("incidentFilters.retry")}</button>
      </Feedback>}
    </div>
  );
}

function pageOffset(value: string | null) {
  const page = Number(value);
  return Number.isSafeInteger(page) && page > 1 ? (page - 1) * ADMIN_PAGE_SIZE : 0;
}

export function IncidentsListPage() {
  const { t, i18n } = useTranslation();
  const timeZone = useDisplayTimeZone();
  const [params, setParams] = useSearchParams();
  const status = params.get("status") ?? "";
  const severity = params.get("severity") ?? "";
  const checkId = params.get("check_id") ?? "";
  const agentId = params.get("agent_id") ?? "";
  const monitoring = new URLSearchParams({ problems: "1" });
  if (checkId) monitoring.set("check_id", checkId);
  if (agentId) monitoring.set("agent_id", agentId);
  const agentMatch = params.get("agent_match") === "assigned" ? "assigned" : "reported";
  const from = params.get("from") ?? "";
  const through = params.get("through") ?? "";
  const openedAt = params.get("opened_at") ?? "";
  const interval = params.get("interval") ?? "";
  const openKey = status === "open" ? "page" : "open_page";
  const openOffset = pageOffset(params.get(openKey));
  const resolvedOffset = pageOffset(params.get("page"));
  const filtered = Boolean(status || severity || checkId || agentId || from || through || openedAt);
  const invalidRange = Boolean(from && through && from > through);
  const [snapshot, setSnapshot] = useState<{ groups: { group: string; page: Page<Incident> }[]; updatedAt: Date } | null>(null);
  const [error, setError] = useState<string | null>(null);

  function filter(key: string, value: string) {
    const next = new URLSearchParams(params);
    next.delete("page");
    next.delete("open_page");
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
        const groups = await Promise.all(["open", "resolved"].filter(group => !status || status === group).map(async group => {
          const page = await api.listIncidents({
            status: group, severity, from, through, opened_at: openedAt, interval,
            check_id: Number(checkId), agent_id: Number(agentId), agent_match: agentMatch,
            limit: ADMIN_PAGE_SIZE, offset: group === "open" ? openOffset : resolvedOffset,
          });
          return { group, page };
        }));
        if (cancelled) return;
        setSnapshot({ groups, updatedAt: new Date() });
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
  }, [status, severity, from, through, openedAt, interval, checkId, agentId, agentMatch, openOffset, resolvedOffset, invalidRange]);

  const results = snapshot?.groups;
  const total = results?.reduce((sum, { page }) => sum + page.total, 0) ?? 0;
  useEffect(() => {
    const invalid = results?.filter(({ page }) => page.offset > 0 && page.offset >= page.total);
    if (!invalid?.length) return;
    const next = new URLSearchParams(params);
    for (const { group } of invalid) next.delete(group === "open" ? openKey : "page");
    setParams(next, { replace: true });
  }, [results, params, openKey, setParams]);
  const dateTime = (value: string) => new Date(value).toLocaleString(i18n.language, { timeZone });
  return (
    <div className="space-y-4">
      <PageHeader title={t("nav.incidents")} status={error ? (
        <span className="text-sm text-[var(--warn)]">{t("overview.stale")}</span>
      ) : <LiveBadge />} action={
        <Link to={`/admin/monitoring?${monitoring}`} className="ui-button">{t("nav.monitoring")}</Link>
      } />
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
        {t("incidentFilters.openedDuring", { time: dateTime(openedAt), interval: t(`incidentFilters.${interval}`) })}
        <button className="ui-button ui-button-quiet" type="button" onClick={() => filter("opened_at", "")}>{t("incidentFilters.clearTime")}</button>
      </div>}
      {invalidRange && <Feedback kind="error">{t("incidentFilters.invalidRange")}</Feedback>}
      {error && <Feedback kind="error">{error}</Feedback>}
      {snapshot && <div className="flex flex-wrap justify-between gap-2 text-sm text-[var(--fg-muted)]">
        <span>{t("incidentFilters.matches", { count: total })}</span>
        <span>{t("overview.lastUpdated", { time: snapshot.updatedAt.toLocaleString(i18n.language, { timeZone }) })}</span>
      </div>}
      {!results ? (!error && !invalidRange && <Feedback kind="loading">{t("loading")}</Feedback>) : total === 0 ? (
        <EmptyState filtered={filtered}>
          <p>{t(filtered ? "incidentFilters.emptyFiltered" : "incidentFilters.empty")}</p>
        </EmptyState>
      ) : (
        results.map(({ group, page }) => page.total > 0 && (
          <IncidentTable key={group} results={page}
            heading={t(group === "open" ? "incidentFilters.openTable" : "incidentFilters.resolvedTable", {
              count: page.total.toLocaleString(i18n.language),
            })}
            onOffsetChange={next => {
              const query = new URLSearchParams(params);
              const key = group === "open" ? openKey : "page";
              if (next) query.set(key, String(next / ADMIN_PAGE_SIZE + 1));
              else query.delete(key);
              setParams(query);
            }} />
        ))
      )}
    </div>
  );
}

function IncidentTable({ results, heading, onOffsetChange }: {
  results: Page<Incident>;
  heading: string;
  onOffsetChange: (offset: number) => void;
}) {
  const { t, i18n } = useTranslation();
  const timeZone = useDisplayTimeZone();
  const [params] = useSearchParams();
  const dateTime = (value: string) => new Date(value).toLocaleString(i18n.language, { timeZone });
  return (
    <section className="space-y-2">
      <h2 className="text-base font-semibold">{heading}</h2>
      <div className="ui-table-frame">
        <table className="ui-table table-fixed" aria-label={heading}>
          <thead>
            <tr>
              <th scope="col" className="w-10">
                <span className="sr-only">{t("nav.monitoring")}</span>
              </th>
              <th className="ps-2 pe-4 py-3 font-medium">{t("public.incident")}</th>
              <th className="hidden w-1/5 px-4 py-3 font-medium md:table-cell">{t("incidentUpdates.status")} / {t("incidentSeverity.label")}</th>
              <th className="hidden w-1/4 px-4 py-3 font-medium md:table-cell">{t("incidentFilters.opened")} / {t("incidentFilters.duration")}</th>
              <th className="hidden w-1/4 px-4 py-3 font-medium lg:table-cell">{t("incidentFilters.latest")}</th>
            </tr>
          </thead>
          <tbody>
            {results.items.map(incident => {
              const title = incidentTitle(incident, t, i18n.language);
              const update = incident.latest_update;
              const updated = relativeTime(update?.created_at, i18n.language, timeZone);
              const state = <IncidentBadges incident={incident} />;
              const duration = formatDuration(incident.duration_sec ?? 0, i18n.language);
              const timing = (
                <div className="text-[var(--fg-muted)]">
                  <div>{t("public.incidentOpenedAt", { time: dateTime(incident.opened_at) })}</div>
                  {incident.resolved_at && <div>{t("public.incidentResolvedAt", { time: dateTime(incident.resolved_at) })}</div>}
                  <div>{incident.status === "open" ? t("incidentFilters.openFor", { duration }) : duration}</div>
                </div>
              );
              const latest = update && (
                <div className="space-y-1 wrap-anywhere">
                  <div className="flex flex-wrap items-center gap-1.5">
                    <IncidentBadges incident={incident} update={update} />
                    {updated && <time dateTime={update.created_at} tabIndex={0} aria-label={updated.absolute}
                      className="group grid text-xs text-[var(--fg-muted)]">
                      <span className="col-start-1 row-start-1 group-hover:invisible group-focus:invisible">{updated.label}</span>
                      <span className="invisible col-start-1 row-start-1 group-hover:visible group-focus:visible">{updated.absolute}</span>
                    </time>}
                  </div>
                  {update.message && <p dir="auto" className="line-clamp-2 text-[var(--fg-muted)]">{update.message}</p>}
                </div>
              );
              return (
                <tr key={incident.id} className="border-t border-[var(--border)] align-top">
                  <td className="pt-2 text-center">
                    <Link to={incidentMonitoring(incident)} className="ui-button ui-button-quiet"
                      aria-label={t("monitoring.viewFor", { name: title })} title={t("nav.monitoring")}>
                      <IconMonitor size={16} />
                    </Link>
                  </td>
                  <td className="space-y-1 ps-2 pe-4 py-3 wrap-anywhere">
                    <Link to={`/admin/incidents/${incident.id}`} state={{ incidentFilters: params.toString() }} className="font-medium hover:underline">
                      {title}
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
      <Pagination total={results.total} limit={ADMIN_PAGE_SIZE} offset={results.offset} onOffsetChange={onOffsetChange} />
    </section>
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
  const timeZone = useDisplayTimeZone();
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
  const updateForm = (
    <form
      className={editing ? "mt-3 space-y-3" : "mt-4 space-y-3 rounded-xl border p-4"}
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
          className="ui-button ui-button-primary"
        >
          {t(updateBusy ? "common.saving" : editing ? "common.save" : "incidentUpdates.add")}
        </button>
        {editing ? (
          <button
            type="button"
            disabled={mutationBusy}
            className="ui-button"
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
        status={<IncidentBadges incident={detail} />}
        action={<Link to={incidentMonitoring(detail)} className="ui-button">{t("nav.monitoring")}</Link>}
        crumbs={[
          { label: t("nav.incidents"), to: filters ? `/admin/incidents?${filters}` : "/admin/incidents" },
          { label: t("breadcrumb.incident", { id: detail.id }) },
        ]}
      />

      {error ? <Feedback kind="error">{error}</Feedback> : null}

      <div className="grid gap-4 rounded-xl border border-[var(--border)] bg-[var(--bg-elevated)] p-4 sm:grid-cols-2 lg:grid-cols-4">
        <Stat label={t("incidentFilters.opened")} value={new Date(detail.opened_at).toLocaleString(i18n.language, { timeZone })} />
        <Stat
          label={t("public.incidentResolved")}
          value={detail.resolved_at ? new Date(detail.resolved_at).toLocaleString(i18n.language, { timeZone }) : "—"}
        />
        <Stat label={t("incidentFilters.duration")} value={formatDuration(detail.duration_sec ?? 0, i18n.language)} />
        <Stat
          label={t("incidentFilters.confirming")}
          value={(detail.confirming_agents ?? []).join(", ") || "—"}
        />
      </div>

      {detail.summary ? (
        <p className="wrap-anywhere rounded-xl border px-4 py-3 text-sm" style={{ borderColor: "var(--border)" }}>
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
          className="space-y-3 rounded-xl border p-4"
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
              className="ui-button ui-button-primary"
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
          <ol className="mt-3 divide-y divide-[var(--border)] rounded-xl border border-[var(--border)] bg-[var(--bg-elevated)]">
            {detail.updates.map((u) => (
              <li
                key={u.id}
                className="px-4 py-3 text-sm"
              >
                <div className="flex flex-wrap items-start justify-between gap-2">
                  <div className="space-y-1">
                    <IncidentBadges incident={detail} update={u} />
                    <time dateTime={u.created_at} style={{ color: "var(--fg-muted)" }}>
                      {new Date(u.created_at).toLocaleString(i18n.language, { timeZone })}
                    </time>
                  </div>
                  {isAdmin && !u.automatic && editing?.id !== u.id ? (
                    <div className="flex flex-wrap gap-2">
                      <button
                        type="button"
                        className="ui-button"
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
                        className="ui-button ui-button-danger"
                        disabled={mutationBusy || editing !== null}
                        onClick={() => void onDeleteUpdate(u.id)}
                      >
                        {t("common.delete")}
                      </button>
                    </div>
                  ) : null}
                </div>
                {editing?.id === u.id && isAdmin ? updateForm : u.message ? (
                  <div dir="auto" className="mt-2 whitespace-pre-wrap wrap-anywhere">{u.message}</div>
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
    <div className="min-w-0 wrap-anywhere">
      <div className="text-xs uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
        {label}
      </div>
      <div className="mt-2 text-sm font-medium">{value}</div>
    </div>
  );
}
