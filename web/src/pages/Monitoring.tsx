import { Fragment, useCallback, useEffect, useRef, useState } from "react";
import * as Menu from "@radix-ui/react-dropdown-menu";
import { localeMeta } from "@/i18n";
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

type Option = { id: number; name: string };
type Display = { uptime: boolean; latency: boolean };
type Cursor = { check: number; time: number } | null;

function Selection({ label, all, options, selected, onChange }: {
  label: string;
  all: string;
  options: Option[];
  selected: string[];
  onChange: (ids: string[]) => void;
}) {
  const { t, i18n } = useTranslation();
  const [search, setSearch] = useState("");
  const matches = options.filter(({ name }) => name.toLowerCase().includes(search.trim().toLowerCase()));
  const single = options.find(({ id }) => String(id) === selected[0]);
  const summary = !selected.length ? all : selected.length === 1 && single ? single.name :
    t("monitoring.selected", { count: selected.length });
  return (
    <Menu.Root modal={false} dir={localeMeta(i18n.language).dir} onOpenChange={() => setSearch("")}>
      <div className="min-w-0 max-w-full">
        <span className="mb-1 block text-xs text-[var(--fg-muted)]">{label}</span>
        <Menu.Trigger className="ui-field max-w-full truncate text-start" aria-label={label + ": " + summary}>
          {summary} ▾
        </Menu.Trigger>
      </div>
      <Menu.Portal>
        <Menu.Content className="ui-menu-surface w-72" align="start" sideOffset={4}>
          <input className="ui-field mx-2 my-1 w-[calc(100%-1rem)]" type="search" value={search}
            aria-label={t("monitoring.search")} placeholder={t("monitoring.search")}
            onChange={(event) => setSearch(event.target.value)}
            onKeyDown={(event) => {
              if (!["Escape", "Tab", "ArrowDown"].includes(event.key)) event.stopPropagation();
            }} />
          <Menu.CheckboxItem className="ui-menu-item" checked={!selected.length} onCheckedChange={() => onChange([])}>
            <span className="w-4"><Menu.ItemIndicator>✓</Menu.ItemIndicator></span>{all}
          </Menu.CheckboxItem>
          <div className="max-h-64 overflow-y-auto">
            {matches.map(({ id, name }) => {
              const value = String(id);
              return (
                <Menu.CheckboxItem key={id} checked={selected.includes(value)} className="ui-menu-item"
                  onSelect={(event) => event.preventDefault()}
                  onCheckedChange={(checked) => onChange(checked ? [...selected, value] : selected.filter((entry) => entry !== value))}>
                  <span className="w-4 shrink-0"><Menu.ItemIndicator>✓</Menu.ItemIndicator></span>
                  <span className="break-all">{name}</span>
                </Menu.CheckboxItem>
              );
            })}
            {!matches.length && <p className="px-3 py-2 text-sm text-[var(--fg-muted)]">{t("monitoring.noMatches")}</p>}
          </div>
        </Menu.Content>
      </Menu.Portal>
    </Menu.Root>
  );
}

function isLiveRange(range: MonitoringRange) {
  return !range.end && range.window !== "custom";
}

function useMonitoringData<T>(load: (signal: AbortSignal) => Promise<T>, range: MonitoringRange, enabled = true) {
  const live = isLiveRange(range);
  const [data, setData] = useState<T>();
  const [updated, setUpdated] = useState<Date>();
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
          setUpdated(new Date());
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
  return { data, failed, updated };
}

function History({ row, range, display, time, onTime }: {
  row: MonitoringRow;
  range: MonitoringRange;
  display: Display;
  time?: number;
  onTime: (time: number) => void;
}) {
  const { t } = useTranslation();
  const timezone = useDisplayTimeZone();
  const { check_id, agent_id } = row;
  const load = useCallback((signal: AbortSignal) =>
    api.monitoringHistory(check_id, agent_id, range, timezone, signal), [check_id, agent_id, range, timezone]);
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
    <div ref={container} className="sticky start-0 w-[100cqw] p-4 whitespace-normal"
      style={{ minHeight: display.uptime && display.latency ? "32rem" : "17rem" }}>
      {failed && <Feedback kind="error">{t("monitoring.error")}</Feedback>}
      {data ? (
        <LocationCharts showGaps display={display} comparison={{ peak: row.check_peak_ms, time, onTime }}
          history={data.history ?? []} latency={data.latency}
          rangeStart={Date.parse(data.range_start ?? "")} rangeEnd={Date.parse(data.range_end ?? "")} />
      ) : visible && !failed && <Feedback kind="loading">{t("loading")}</Feedback>}
    </div>
  );
}

export function MonitoringPage() {
  const { t } = useTranslation();
  const [params, setParams] = useSearchParams();
  const display = { uptime: params.get("uptime") !== "0", latency: params.get("latency") !== "0" };
  const [options, setOptions] = useState<{ checks: Option[]; agents: Option[] }>();
  const [failed, setFailed] = useState(false);
  const checks = params.getAll("check_id").filter(Boolean);
  const agents = params.getAll("agent_id").filter(Boolean);
  const state = params.get("state") ?? "";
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

  function change(values: Record<string, string | string[]>) {
    const next = new URLSearchParams(params);
    if (!("uptime" in values || "latency" in values)) next.delete("offset");
    for (const [key, value] of Object.entries(values)) {
      next.delete(key);
      for (const item of Array.isArray(value) ? value : [value]) if (item) next.append(key, item);
    }
    setParams(next);
  }

  const query = new URLSearchParams({
    state, ...range, sort, direction: descending ? "desc" : "asc",
    limit: String(ADMIN_PAGE_SIZE), offset: String(offset), timezone, problems: problems ? "1" : "",
  });
  checks.forEach((id) => query.append("check_id", id));
  agents.forEach((id) => query.append("agent_id", id));
  const filtered = Boolean(checks.length || agents.length || problems || state);
  return (
    <div className="space-y-4">
      <PageHeader title={t("nav.monitoring")} status={isLiveRange(range) ? <LiveBadge /> : undefined} action={
        <div className="flex gap-2">
          {(["uptime", "latency"] as const).map((metric) => (
            <button key={metric} className="ui-button aria-pressed:bg-[var(--selected)]"
              aria-pressed={display[metric]} onClick={() => change({ [metric]: display[metric] ? "0" : "" })}>
              {t("monitoring." + metric)}
            </button>
          ))}
        </div>
      } />
      <FilterBar>
        <Selection label={t("monitoring.check")} all={t("monitoring.allChecks")} options={options?.checks ?? []}
          selected={checks} onChange={(ids) => change({ check_id: ids })} />
        <Selection label={t("checks.detail.location")} all={t("monitoring.allLocations")} options={options?.agents ?? []}
          selected={agents} onChange={(ids) => change({ agent_id: ids })} />
        <FilterSelect label={t("checks.filter.state")} value={state} onChange={(event) => change({ state: event.target.value })}>
          <option value="">{t("monitoring.allStates")}</option>
          <option value="offline">{t("monitoring.offline")}</option>
          <option value="no_samples">{t("monitoring.no_samples")}</option>
        </FilterSelect>
        <label className="flex cursor-pointer items-center gap-2 px-2 py-2 text-sm">
          <input type="checkbox" checked={problems} onChange={(event) => change({ problems: event.target.checked ? "1" : "" })} />
          {t("monitoring.problems")}
        </label>
        {filtered && <button className="ui-button ui-button-quiet" onClick={() => change({ check_id: "", agent_id: "", problems: "", state: "" })}>
          {t("checks.filter.clear")}
        </button>}
      </FilterBar>
      {failed && <Feedback kind="error">{t("monitoring.error")}</Feedback>}
      <Results key={query.toString()} query={query.toString()} change={change} range={range}
        sort={sort} descending={descending} filtered={filtered} display={display} problems={problems} />
    </div>
  );
}

function Results({ query, change, range, sort, descending, filtered, display, problems }: {
  display: Display;
  problems: boolean;
  query: string;
  change: (values: Record<string, string>) => void;
  range: MonitoringRange;
  sort: string;
  descending: boolean;
  filtered: boolean;
}) {
  const { t, i18n } = useTranslation();
  const load = useCallback((signal: AbortSignal) => api.monitoring(new URLSearchParams(query), signal), [query]);
  const { data, failed, updated } = useMonitoringData<MonitoringPageData>(load, range);
  const [pinned, setPinned] = useState<MonitoringRow[]>();
  const [cursor, setCursor] = useState<Cursor>(null);
  const showHistory = display.uptime || display.latency;
  const keyOf = (row: MonitoringRow) => row.check_id + ":" + row.agent_id;
  const latest = new Map(data?.items.map((row) => [keyOf(row), row]));
  const rows = pinned && showHistory ? pinned.map((row) => latest.get(keyOf(row)) ?? row) : data?.items;
  function release() {
    setPinned(undefined);
    setCursor(null);
  }
  useEffect(() => {
    if (!showHistory) release();
  }, [showHistory]);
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
        {updated && <span>{t("monitoring.updated")} {updated.toLocaleTimeString(i18n.language, { timeZone })}</span>}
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
          {!rows?.length ? (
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
                  {rows.map((row, index) => {
                    const key = keyOf(row);
                    const first = rows[index - 1]?.check_id !== row.check_id;
                    return (
                      <Fragment key={key}>
                        <tr className={first ? "border-t border-[var(--border)] bg-[var(--bg)]" : "border-t border-[var(--border)]"}>
                          <td className="px-4 py-3"><Link className="font-medium underline-offset-2 hover:underline" to={`/admin/checks/${row.check_id}`}>{row.check_name}</Link></td>
                          <td className="px-4 py-3"><Link className="underline-offset-2 hover:underline" to={`/admin/agents/${row.agent_id}`}>{row.agent_name}</Link></td>
                          <td className="px-4 py-2">
                            {row.state === "offline" || row.state === "no_samples" ? (
                              <span className="text-xs font-medium text-[var(--fg-muted)]">{t("monitoring." + row.state)}</span>
                            ) : <CheckStateLabel state={row.state} />}
                            {problems && row.failed_probes > 0 && (
                              <div className="mt-1 text-xs text-[var(--fg-muted)]">
                                {t("monitoring.failures", { count: row.failed_probes })}
                              </div>
                            )}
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
                        {showHistory && <tr onMouseEnter={() => setPinned(rows)} onMouseLeave={release}>
                          <td colSpan={6}>
                            <History row={row} range={range} display={display}
                              time={cursor?.check === row.check_id ? cursor.time : undefined}
                              onTime={(time) => setCursor({ check: row.check_id, time })} />
                          </td>
                        </tr>}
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
