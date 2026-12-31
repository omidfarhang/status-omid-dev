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
import { ADMIN_STATS_WINDOWS, api, statusWindowMs, type CheckStats, type MonitoringRow, type MonitoringPageData } from "@/lib/api";
import { useDisplayTimeZone } from "@/lib/timezone";
import { LocationCharts } from "./Checks";

const columns = ["check", "agent", "status", "uptime", "latest", "average"] as const;

function useLiveData<T>(load: (signal: AbortSignal) => Promise<T>, enabled = true) {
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
      if (!controller.signal.aborted) timer = window.setTimeout(refresh, 5000);
    }
    void refresh();
    return () => {
      controller.abort();
      window.clearTimeout(timer);
    };
  }, [load, enabled]);
  return { data, failed };
}

function History({ row, range, end }: { row: MonitoringRow; range: string; end: string }) {
  const { t } = useTranslation();
  const { check_id, agent_id } = row;
  const load = useCallback((signal: AbortSignal) =>
    api.monitoringHistory(check_id, agent_id, range, end, signal), [check_id, agent_id, range, end]);
  const container = useRef<HTMLDivElement>(null);
  const [visible, setVisible] = useState(false);
  useEffect(() => {
    const observer = new IntersectionObserver(([entry]) => setVisible(entry.isIntersecting), {
      rootMargin: "300px 0px",
    });
    observer.observe(container.current!);
    return () => observer.disconnect();
  }, []);
  const { data, failed } = useLiveData<CheckStats>(load, visible);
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
  const range = ADMIN_STATS_WINDOWS.find((value) => value === params.get("window")) ?? "24h";
  const rawEnd = params.get("end") ?? "";
  const end = Number.isFinite(Date.parse(rawEnd)) ? new Date(rawEnd).toISOString() : "";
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
    check_id: check, agent_id: agent, window: range, end, sort, direction: descending ? "desc" : "asc",
    limit: String(ADMIN_PAGE_SIZE), offset: String(offset), timezone,
  });
  return (
    <div className="space-y-4">
      <PageHeader title={t("nav.monitoring")} status={end ? undefined : <LiveBadge />} action={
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
        {(agent || check) && <button className="ui-button ui-button-quiet" onClick={() => change({ check_id: "", agent_id: "" })}>
          {t("checks.filter.clear")}
        </button>}
      </FilterBar>
      {failed && <Feedback kind="error">{t("monitoring.error")}</Feedback>}
      <Results key={query.toString()} query={query.toString()} change={change} range={range} end={end}
        sort={sort} descending={descending} filtered={Boolean(agent || check)} showHistory={showHistory} />
    </div>
  );
}

function Results({ query, change, range, end, sort, descending, filtered, showHistory }: {
  end: string;
  showHistory: boolean;
  query: string;
  change: (values: Record<string, string>) => void;
  range: string;
  sort: string;
  descending: boolean;
  filtered: boolean;
}) {
  const { t, i18n } = useTranslation();
  const load = useCallback((signal: AbortSignal) => api.monitoring(new URLSearchParams(query), signal), [query]);
  const { data, failed } = useLiveData<MonitoringPageData>(load);
  const timeZone = useDisplayTimeZone();
  const labels = {
    check: t("monitoring.check"), agent: t("checks.detail.location"), status: t("checks.filter.state"),
    uptime: t("monitoring.uptime"), latest: t("monitoring.latest"), average: t("monitoring.average"),
  };
  function reading(value: number | null, unit: string) {
    return value == null ? "—" : <bdi>{value.toLocaleString(i18n.language, { maximumFractionDigits: 2 })}{unit}</bdi>;
  }
  return (
    <>
      <div className="flex flex-wrap items-center gap-2 text-xs text-[var(--fg-muted)]">
        <span className="font-medium">{t("checks.filter.window")} · {timeZone}</span>
        <div className="flex flex-wrap items-center gap-1">
          <HistoryPresets selected={range} onSelect={(window) => change({ window, end: "" })} />
        </div>
        <HistoryNavigation end={end} liveEnd={end ? undefined : data?.range_end} duration={statusWindowMs(range)}
          retentionDays={data?.retention_days ?? 30} onChange={(value) => change({ end: value ?? "" })} />
      </div>
      {end && data?.range_start && data.range_end && (
        <div className="text-xs text-[var(--fg-muted)]">
          {new Date(data.range_start).toLocaleString(i18n.language, { timeZone })} – {new Date(data.range_end).toLocaleString(i18n.language, { timeZone })}
        </div>
      )}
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
                          <td className="px-4 py-2"><CheckStateLabel state={row.state} /></td>
                          <td className="ui-reading px-4 py-2">{reading(row.uptime_pct, "%")}</td>
                          <td className="ui-reading px-4 py-2">{reading(row.latest_ms, " ms")}</td>
                          <td className="ui-reading px-4 py-2">{reading(row.average_ms, " ms")}</td>
                        </tr>
                        {showHistory && <tr><td colSpan={6}><History row={row} range={range} end={end} /></td></tr>}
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
