import { Fragment, useCallback, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Link, useSearchParams } from "react-router-dom";
import { CheckStateLabel } from "@/components/CheckStateLabel";
import { EmptyState, Feedback } from "@/components/Feedback";
import { FilterBar, FilterSelect } from "@/components/FilterBar";
import { HistoryNavigation, HistoryPresets } from "@/components/HistoryNavigation";
import { LiveBadge } from "@/components/LiveBadge";
import { PageHeader } from "@/components/PageHeader";
import { ADMIN_PAGE_SIZE, Pagination } from "@/components/Pagination";
import { ADMIN_STATS_WINDOWS, api, statusWindowMs, type CheckStats, type MonitoringRow, type MonitoringPageData, type MonitoringRange } from "@/lib/api";
import { formatWallClock, useDisplayTimeZone, wallClockToIso } from "@/lib/timezone";
import { LocationCharts } from "./Checks";

const columns = ["check", "agent", "status", "uptime", "latest", "average"] as const;

function isLiveRange(range: MonitoringRange) {
  return !range.end && range.window !== "custom";
}

function useMonitoringData<T>(load: (signal: AbortSignal) => Promise<T>, range: MonitoringRange, enabled = true) {
  const live = isLiveRange(range);
  const [data, setData] = useState<T>();
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    if (!enabled) return;
    const controller = new AbortController();
    let timer: number;
    async function refresh() {
      try {
        const result = await load(controller.signal);
        if (!controller.signal.aborted) {
          setData(result);
          setFailed(false);
        }
      } catch {
        if (!controller.signal.aborted) setFailed(true);
      }
      if (live && !controller.signal.aborted) timer = window.setTimeout(refresh, 5000);
    }
    void refresh();
    return () => {
      controller.abort();
      window.clearTimeout(timer);
    };
  }, [load, live, enabled]);
  return { data, failed };
}

function History({ row, range }: { row: MonitoringRow; range: MonitoringRange }) {
  const { t } = useTranslation();
  const { check_id, agent_id } = row;
  const load = useCallback((signal: AbortSignal) =>
    api.monitoringHistory(check_id, agent_id, range, signal), [check_id, agent_id, range]);
  const container = useRef<HTMLDivElement>(null);
  const [visible, setVisible] = useState(false);
  useEffect(() => {
    const observer = new IntersectionObserver(([entry]) => setVisible(entry.isIntersecting), {
      rootMargin: "300px 0px",
    });
    observer.observe(container.current!);
    return () => observer.disconnect();
  }, []);
  const { data, failed } = useMonitoringData<CheckStats>(load, range, visible);
  return (
    <div ref={container} className="sticky start-0 w-[100cqw] min-h-[28rem] sm:min-h-[32rem] p-4 whitespace-normal">
      {failed && <Feedback kind="error">{t("monitoring.error")}</Feedback>}
      {data ? (
        <LocationCharts showGaps history={data.history ?? []} latency={data.latency}
          rangeStart={Date.parse(data.range_start ?? "")} rangeEnd={Date.parse(data.range_end ?? "")} />
      ) : visible && !failed && <Feedback kind="loading">{t("loading")}</Feedback>}
    </div>
  );
}

export function MonitoringPage() {
  const { t } = useTranslation();
  const [params, setParams] = useSearchParams();
  const [showHistory, setShowHistory] = useState(true);
  const [options, setOptions] = useState<{ checks: {id: number; name: string}[]; agents: {id: number; name: string}[] }>();
  const [failed, setFailed] = useState(false);
  const check = params.get("check_id") ?? "";
  const agent = params.get("agent_id") ?? "";
  const problems = params.get("problems") === "1";
  const preset = ADMIN_STATS_WINDOWS.find((value) => value === params.get("window")) ?? "24h";
  const from = params.get("from") ?? "";
  const to = params.get("to") ?? "";
  const custom = Boolean(from && to);
  const rawEnd = params.get("end") ?? "";
  const end = !custom && Number.isFinite(Date.parse(rawEnd)) ? new Date(rawEnd).toISOString() : "";
  const range = { window: custom ? "custom" : preset, end, from, to };
  const sort = columns.find((value) => value === params.get("sort")) ?? "status";
  const descending = params.get("direction") === "desc";
  const offset = Math.max(0, Number.parseInt(params.get("offset") ?? "", 10) || 0);
  const timezone = useDisplayTimeZone();

  useEffect(() => {
    let active = true;
    Promise.all([api.listChecks(), api.listAgents()]).then(([checks, agents]) => {
      if (active) setOptions({ checks: checks.items, agents: agents.items });
    }).catch(() => { if (active) setFailed(true); });
    return () => { active = false; };
  }, []);

  function change(values: Record<string, string>) {
    const next = new URLSearchParams(params);
    next.delete("offset");
    for (const [key, value] of Object.entries(values)) {
      if (value) next.set(key, value);
      else next.delete(key);
    }
    setParams(next);
  }

  const query = new URLSearchParams({
    check_id: check, agent_id: agent, ...range, sort, direction: descending ? "desc" : "asc",
    limit: String(ADMIN_PAGE_SIZE), offset: String(offset), timezone, problems: problems ? "1" : "",
  });
  return (
    <div className="space-y-4">
      <PageHeader title={t("nav.monitoring")} status={isLiveRange(range) ? <LiveBadge /> : undefined} action={
        <button className="ui-button" aria-expanded={showHistory} onClick={() => setShowHistory(!showHistory)}>
          {t(showHistory ? "monitoring.hide" : "monitoring.show")}
        </button>
      } />
      <FilterBar>
        <FilterSelect label={t("monitoring.check")} value={check} onChange={(event) => change({ check_id: event.target.value })}>
          <option value="">{t("monitoring.allChecks")}</option>
          {options?.checks.map((item) => <option key={item.id} value={item.id}>{item.name}</option>)}
        </FilterSelect>
        <FilterSelect label={t("checks.detail.location")} value={agent} onChange={(event) => change({ agent_id: event.target.value })}>
          <option value="">{t("monitoring.allLocations")}</option>
          {options?.agents.map((item) => <option key={item.id} value={item.id}>{item.name}</option>)}
        </FilterSelect>
        <label className="flex cursor-pointer items-center gap-2 px-2 py-2 text-sm">
          <input type="checkbox" checked={problems} onChange={(event) => change({ problems: event.target.checked ? "1" : "" })} />
          {t("monitoring.problems")}
        </label>
        {(agent || check || problems) && <button className="ui-button ui-button-quiet" onClick={() => change({ check_id: "", agent_id: "", problems: "" })}>
          {t("checks.filter.clear")}
        </button>}
      </FilterBar>
      {failed && <Feedback kind="error">{t("monitoring.error")}</Feedback>}
      <Results key={query.toString()} query={query.toString()} change={change} range={range}
        sort={sort} descending={descending} filtered={Boolean(agent || check || problems)} showHistory={showHistory} />
    </div>
  );
}

function Results({ query, change, range, sort, descending, filtered, showHistory }: {
  showHistory: boolean;
  query: string;
  change: (values: Record<string, string>) => void;
  range: MonitoringRange;
  sort: string;
  descending: boolean;
  filtered: boolean;
}) {
  const { t, i18n } = useTranslation();
  const load = useCallback((signal: AbortSignal) => api.monitoring(new URLSearchParams(query), signal), [query]);
  const { data, failed } = useMonitoringData<MonitoringPageData>(load, range);
  const timeZone = useDisplayTimeZone();
  const { end, from, to } = range;
  const [editing, setEditing] = useState(range.window === "custom");
  const [rangeError, setRangeError] = useState("");
  const now = Date.now();
  function applyRange(form: HTMLFormElement) {
    const fields = new FormData(form);
    const start = wallClockToIso(String(fields.get("from")), timeZone);
    const finish = wallClockToIso(String(fields.get("to")), timeZone);
    const duration = Date.parse(finish) - Date.parse(start);
    if (duration <= 0 || Date.parse(finish) > Date.now() || duration > 366 * 86400_000) {
      setRangeError(t("monitoring.invalidRange"));
      return;
    }
    setRangeError("");
    change({ window: "custom", from: start, to: finish, end: "" });
  }
  const probeFormat = new Intl.DateTimeFormat(i18n.language, { timeZone, dateStyle: "short", timeStyle: "medium" });
  const labels = {
    check: t("monitoring.check"), agent: t("checks.detail.location"), status: t("checks.filter.state"),
    uptime: t("monitoring.uptime"), latest: t("monitoring.latest"), average: t("monitoring.average"),
  };
  function reading(value: number | null, unit: string) {
    return value == null ? "—" : <bdi>{value.toLocaleString(i18n.language, { maximumFractionDigits: 2 })}{unit}</bdi>;
  }
  return (
    <>
      <div className="sticky top-14 z-10 space-y-2 border-b border-[var(--border)] bg-[var(--bg)] py-2 text-xs text-[var(--fg-muted)]">
      <div className="flex flex-wrap items-center gap-2">
        <span className="font-medium">{t("checks.filter.window")} · {timeZone}</span>
        <div className="flex flex-wrap items-center gap-1">
          <HistoryPresets selected={editing ? "custom" : range.window}
            onCustom={() => setEditing(true)}
            onSelect={(window) => {
              setEditing(false);
              change({ window, end: "", from: "", to: "" });
            }} />
        </div>
        {!editing && <HistoryNavigation end={end} liveEnd={end ? undefined : data?.range_end} duration={statusWindowMs(range.window)}
          retentionDays={data?.retention_days ?? 30} onChange={(value) => change({ end: value ?? "" })} />}
      </div>
      {editing && (
        <form className="flex flex-wrap items-end gap-2" onSubmit={(event) => {
          event.preventDefault();
          applyRange(event.currentTarget);
        }}>
          <label>{t("checks.detail.from")}
            <input className="ui-field mt-1 block" name="from" type="datetime-local" required
              defaultValue={formatWallClock(from || data?.range_start || new Date(now - 6 * 3600_000), timeZone)} />
          </label>
          <label>{t("checks.detail.to")}
            <input className="ui-field mt-1 block" name="to" type="datetime-local" required
              defaultValue={formatWallClock(to || (end && data?.range_end) || new Date(now), timeZone)} />
          </label>
          <button className="ui-button ui-button-primary" type="submit">{t("checks.detail.applyRange")}</button>
          <button className="ui-button" type="button" onClick={() => {
            setEditing(false);
            change({ window: "24h", end: "", from: "", to: "" });
          }}>{t("public.live")}</button>
        </form>
      )}
      {rangeError && editing && <Feedback kind="error">{rangeError}</Feedback>}
      {(end || from) && data?.range_start && data.range_end && (
        <div>
          {new Date(data.range_start).toLocaleString(i18n.language, { timeZone })} – {new Date(data.range_end).toLocaleString(i18n.language, { timeZone })}
        </div>
      )}
      </div>
      {failed && <Feedback kind="error">{t("monitoring.error")}</Feedback>}
      {!data && !failed && <Feedback kind="loading">{t("loading")}</Feedback>}
      {data && (
        <>
          {!data.items.length ? (
            <EmptyState filtered={filtered}>{t(filtered ? "monitoring.filtered" : "monitoring.empty")}</EmptyState>
          ) : (
            <div className="ui-table-frame @container">
              <table className="ui-table whitespace-nowrap">
                <thead><tr>
                  {columns.map((column) => (
                    <th key={column} scope="col" className={columns.indexOf(column) >= 3 ? "ui-reading" : ""}
                      aria-sort={sort === column ? descending ? "descending" : "ascending" : undefined}>
                      <button className="px-4 py-3 font-medium hover:text-[var(--fg)]"
                        onClick={() => change({ sort: column, direction: sort === column && !descending ? "desc" : "asc" })}>
                        {labels[column]} {sort === column && <span aria-hidden>{descending ? "↓" : "↑"}</span>}
                      </button>
                    </th>
                  ))}
                </tr></thead>
                <tbody>
                  {data.items.map((row) => {
                    const key = row.check_id + ":" + row.agent_id;
                    return (
                      <Fragment key={key}>
                        <tr className="border-t border-[var(--border)]">
                          <td className="px-4 py-3"><Link className="font-medium underline-offset-2 hover:underline" to={`/admin/checks/${row.check_id}`}>{row.check_name}</Link></td>
                          <td className="px-4 py-3"><Link className="underline-offset-2 hover:underline" to={`/admin/agents/${row.agent_id}`}>{row.agent_name}</Link></td>
                          <td className="px-4 py-2">
                            {row.state === "offline" || row.state === "no_samples" ? (
                              <span className="text-xs font-medium text-[var(--fg-muted)]">{t("monitoring." + row.state)}</span>
                            ) : <CheckStateLabel state={row.state} />}
                            {row.last_probe_at && (
                              <div className="mt-1 text-xs text-[var(--fg-muted)]">
                                {t("monitoring.lastProbe")}{" "}
                                <time dateTime={row.last_probe_at}>{probeFormat.format(new Date(row.last_probe_at))}</time>
                              </div>
                            )}
                          </td>
                          <td className="ui-reading px-4 py-2">{reading(row.uptime_pct, "%")}</td>
                          <td className="ui-reading px-4 py-2">{reading(row.latest_ms, " ms")}</td>
                          <td className="ui-reading px-4 py-2">{reading(row.average_ms, " ms")}</td>
                        </tr>
                        {showHistory && <tr><td colSpan={6}><History row={row} range={range} /></td></tr>}
                      </Fragment>
                    );
                  })}
                </tbody>
              </table>
            </div>
          )}
          <Pagination total={data.total} limit={ADMIN_PAGE_SIZE} offset={data.offset}
            onOffsetChange={(offset) => change({ offset: String(offset) })} />
        </>
      )}
    </>
  );
}
