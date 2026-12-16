import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { Link, Navigate, useParams, useSearchParams } from "react-router-dom";
import { LocaleSwitcher } from "@/components/LocaleSwitcher";
import { Feedback } from "@/components/Feedback";
import { Pagination } from "@/components/Pagination";
import { ThemeCycleButton } from "@/components/ThemeCycleButton";
import { IconChecks, IconClock, IconIncidents, IconMaintenance, IconMonitor } from "@/components/icons";
import { api, displayedIncidentSeverity, type PublicHistory, type PublicIncident, type PublicMaintenanceWindow } from "@/lib/api";
import { incidentTitle } from "@/lib/incidentTitle";
import { useBranding, useDocumentTitle, useFavicon } from "@/lib/branding";
import { startPublicPolling } from "@/lib/publicPolling";
import { cycleTheme, loadStoredTheme, type Theme } from "@/lib/theme";

const pageDays = 7;
const linkClass = "underline underline-offset-2";
const linkStyle = { color: "var(--accent)" };
const eventBadgeClass = "inline-flex shrink-0 items-center gap-1 rounded-md border px-2 py-0.5 text-xs";
function eventBadgeStyle(tone: "danger" | "warn" | "maintenance-badge") {
  const color = `var(--${tone})`;
  return {
    color: `color-mix(in oklab, ${color} 75%, var(--fg))`,
    borderColor: `color-mix(in oklab, ${color} 38%, var(--border))`,
    backgroundColor: `color-mix(in oklab, ${color} 12%, var(--bg-elevated))`,
  };
}

function publicStatusPath(slug?: string) {
  return slug ? `/s/${encodeURIComponent(slug)}` : "/";
}

export function publicHistoryPath(slug?: string, date?: string) {
  const base = slug ? `${publicStatusPath(slug)}/history` : "/history";
  return date ? `${base}/${encodeURIComponent(date)}` : base;
}

function publicIncidentPath(id: number, slug?: string) {
  return `${slug ? publicStatusPath(slug) : ""}/incident/${id}`;
}

export function usePublicHistory(slug?: string, date?: string, offset?: string, preview = false) {
  const key = JSON.stringify([slug, date, offset, preview]);
  const [result, setResult] = useState<{ key: string; data?: PublicHistory; error?: boolean }>();
  useEffect(() => startPublicPolling(async (isCurrent) => {
      try {
        const data = await api.publicHistory({ slug, date, offset, preview });
        if (isCurrent()) setResult({ key, data });
        return data.refresh_interval_sec;
      } catch {
        if (isCurrent()) setResult((previous) => previous?.key === key && previous.data
          ? { ...previous, error: true }
          : { key, error: true });
        return undefined;
      }
  }, preview), [key, slug, date, offset, preview]);
  return result?.key === key ? result : undefined;
}

export function PublicStatusHeader({ page, title }: {
  page?: { title: string; logo_url?: string; blurb?: string } | null;
  title?: string;
}) {
  const { brandLabel, branding } = useBranding();
  const heading = title ?? page?.title ?? brandLabel;
  const context = title ? page?.title ?? brandLabel : brandLabel;
  const [theme, setTheme] = useState<Theme>(() => loadStoredTheme());
  return (
    <header className="mb-8">
      <div className="mb-2 flex flex-wrap items-center gap-2">
        {context !== heading ? (
          <p className="text-xs font-medium" style={{ color: "var(--fg-muted)" }}>{context}</p>
        ) : null}
        <div className="ms-auto flex items-center gap-2">
          <LocaleSwitcher compact />
          <ThemeCycleButton theme={theme} onCycle={() => setTheme(cycleTheme(theme))} />
        </div>
      </div>
      <div className="flex flex-wrap items-center gap-4">
        {page?.logo_url ? (
          <img
            src={page.logo_url}
            alt=""
            className="h-10 w-auto max-w-[12rem] object-contain"
          />
        ) : null}
        <h1 className={`min-w-0 break-words text-page font-semibold ${!title && !page?.logo_url && !branding.brand_name.trim() && heading === brandLabel ? "ui-wordmark" : ""}`}>
          {heading}
        </h1>
      </div>
      {page?.blurb ? (
        <p className="mt-3 max-w-xl text-base" style={{ color: "var(--fg-muted)" }}>
          {page.blurb}
        </p>
      ) : null}
    </header>
  );
}

export function ActiveIncident({ incident, slug }: { incident: PublicIncident; slug?: string }) {
  const { t, i18n } = useTranslation();
  const latest = incident.updates?.at(-1);
  const timestamp = latest?.created_at ?? incident.opened_at;
  const severity = displayedIncidentSeverity(incident);
  return (
    <article className="border-b border-[var(--border)] py-3 last:border-b-0">
      <div className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1">
        <h3 className="font-medium">
          <Link to={publicIncidentPath(incident.id, slug)} className={linkClass} style={linkStyle}>
            {incidentTitle(incident, t, i18n.language)}
          </Link>
        </h3>
        <span className={eventBadgeClass} style={eventBadgeStyle(severity === "minor" ? "warn" : "danger")}>
          <IconIncidents size={12} />
          {t(`incidentSeverity.${severity}`)}
        </span>
      </div>
      <p className="mt-1 text-sm text-[var(--fg-muted)]">
        {latest ? t(`public.incidentUpdate.${latest.status}`, { defaultValue: t("public.incidentOpen") }) : t("public.incidentOpen")}
        {" · "}
        <time dateTime={timestamp}>{new Date(timestamp).toLocaleString(i18n.language, { dateStyle: "medium", timeStyle: "short" })}</time>
      </p>
      {latest?.message || incident.description || incident.summary ? (
        <p dir="auto" className="mt-1 whitespace-pre-wrap break-words text-sm">{latest?.message || incident.description || incident.summary}</p>
      ) : null}
    </article>
  );
}

export function IncidentBlock({ incident, historical = false, permalink }: { incident: PublicIncident; historical?: boolean; permalink?: string }) {
  const { t, i18n } = useTranslation();
  const formatTime = (value: string) => new Date(value).toLocaleString(i18n.language, {
    dateStyle: "medium", timeStyle: "short", timeZone: historical ? "UTC" : undefined,
  });
  const severity = displayedIncidentSeverity(incident);
  const isOpen = incident.status === "open";
  return (
    <article className="border-b py-4 last:border-b-0" style={{ borderColor: "var(--border)" }}>
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <div className="flex flex-wrap items-center gap-2">
          {historical ? (
            <span className={eventBadgeClass} style={eventBadgeStyle("danger")}>
              <IconIncidents size={12} /> {t("public.incident")}
            </span>
          ) : null}
          {permalink ? (
            <h3 className="font-medium">
              <Link to={permalink} className={linkClass} style={linkStyle}>{incidentTitle(incident, t, i18n.language)}</Link>
            </h3>
          ) : null}
        </div>
        <span className="inline-flex items-center gap-1 text-xs uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
          {isOpen ? <IconIncidents size={14} style={{ color: severity === "minor" ? "var(--warn)" : "var(--danger)" }} />
            : <IconChecks size={14} style={{ color: "var(--ok)" }} />}
          {t(`incidentSeverity.${severity}`)} · {t(isOpen ? "public.incidentOpen" : "public.incidentResolved")}
        </span>
      </div>
      <p className="mt-1 text-sm" style={{ color: "var(--fg-muted)" }}>
        {t("public.incidentOpenedAt", { time: formatTime(incident.opened_at) })}
        {incident.resolved_at ? ` · ${t("public.incidentResolvedAt", { time: formatTime(incident.resolved_at) })}` : ""}
      </p>
      {incident.description ? (
        <p dir="auto" className="mt-2 whitespace-pre-wrap break-words text-sm">{incident.description}</p>
      ) : null}
      {incident.summary && incident.updates?.[0]?.message !== incident.summary ? (
        <p className="mt-2 text-sm" style={{ color: "var(--fg-muted)" }}>{incident.summary}</p>
      ) : null}
      {(incident.updates?.length ?? 0) > 0 ? (
        <ul className="mt-3 space-y-2 border-s-2 ps-3" style={{ borderColor: "var(--border)" }}>
          {incident.updates.map((update) => {
            const StageIcon = update.status === "resolved" ? IconChecks
              : update.status === "monitoring" ? IconMonitor
              : update.status === "investigating" ? IconIncidents : undefined;
            const stageColor = update.status === "resolved" ? "var(--ok)"
              : update.status === "investigating" && (update.severity ?? severity) === "major" ? "var(--danger)"
              : "var(--warn)";
            return (
              <li key={update.id} className="text-sm">
                <div className="flex flex-wrap items-center gap-x-2 gap-y-0.5">
                  <span className="inline-flex items-center gap-1.5 font-medium">
                    {StageIcon ? <StageIcon size={14} style={{ color: stageColor }} /> : null}
                    {t(`public.incidentUpdate.${update.status}`, { defaultValue: update.status })}
                    {update.severity ? ` · ${t(`incidentSeverity.${update.severity}`)}` : ""}
                  </span>
                  <time dateTime={update.created_at} style={{ color: "var(--fg-muted)" }}>{formatTime(update.created_at)}</time>
                </div>
                {update.message ? <div style={{ color: "var(--fg-muted)" }}>{update.message}</div> : null}
              </li>
            );
          })}
        </ul>
      ) : null}
    </article>
  );
}

export function MaintenanceBlock({ item, completed = false }: { item: PublicMaintenanceWindow; completed?: boolean }) {
  const { t, i18n } = useTranslation();
  const formatEventTime = (value: string) => new Date(value).toLocaleString(i18n.language, {
    dateStyle: "medium", timeStyle: "short", timeZone: completed ? "UTC" : undefined,
  });
  const StageIcon = completed ? IconChecks : item.active ? IconMaintenance : IconClock;
  return (
    <article className="border-b last:border-b-0 py-2 text-sm" style={{ borderColor: "var(--border)" }}>
      <div className="flex flex-wrap items-baseline justify-between gap-x-2">
        <div className="flex flex-wrap items-center gap-2">
          {completed ? (
            <span className={eventBadgeClass} style={eventBadgeStyle("maintenance-badge")}>
              <IconMaintenance size={12} /> {t("public.maintenance")}
            </span>
          ) : null}
          <span className="font-medium">{item.title}</span>
        </div>
        <span className="inline-flex items-center gap-1 text-xs" style={{ color: "var(--fg-muted)" }}>
          <StageIcon size={14} style={completed ? { color: "var(--ok)" } : undefined} />
          {t(completed ? "public.maintenanceCompleted" : item.active ? "public.maintenanceInProgress" : "public.maintenanceUpcoming")}
        </span>
      </div>
      {item.description ? <p className="mt-1" style={{ color: "var(--fg-muted)" }}>{item.description}</p> : null}
      <p className="mt-1 text-xs" style={{ color: "var(--fg-muted)" }}>
        {t("public.eventTimeRange", { start: formatEventTime(item.starts_at), end: formatEventTime(item.ends_at) })}
      </p>
      {item.check_names?.length ? (
        <p className="mt-1 text-xs" style={{ color: "var(--fg-muted)" }}>
          {t("public.affectedComponents", { names: new Intl.ListFormat(i18n.language).format(item.check_names) })}
        </p>
      ) : null}
    </article>
  );
}

export function HistoryDays({ days, slug, date }: { days: PublicHistory["days"]; slug?: string; date?: string }) {
  const { t, i18n } = useTranslation();
  const formatter = new Intl.DateTimeFormat(i18n.language, { dateStyle: "long", timeZone: "UTC" });
  if (!days.length) return <p style={{ color: "var(--fg-muted)" }}>{t("public.noHistoryEvents")}</p>;
  return (
    <div className="rounded-2xl border px-5" style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}>
      {days.map((day) => (
        <section key={day.date} className="border-b py-3 last:border-b-0" style={{ borderColor: "var(--border)" }}>
          <h3 className="text-sm font-medium">
            {date ? (
              <time dateTime={day.date}>{formatter.format(new Date(day.date))}</time>
            ) : (
              <Link to={publicHistoryPath(slug, day.date)} className={linkClass} style={linkStyle}>
                <time dateTime={day.date}>{formatter.format(new Date(day.date))}</time>
              </Link>
            )}
          </h3>
          {day.events.length === 0 ? (
            <p className="mt-1 text-sm" style={{ color: "var(--fg-muted)" }}>{t("public.noHistoryEvents")}</p>
          ) : day.events.map((event) => "incident" in event
            ? <IncidentBlock key={`incident-${event.incident.id}`} incident={event.incident} historical permalink={publicIncidentPath(event.incident.id, slug)} />
            : <MaintenanceBlock key={`maintenance-${event.maintenance.id}-${event.maintenance.starts_at}`} item={event.maintenance} completed />
          )}
          {day.total > day.events.length ? (
            <Link to={publicHistoryPath(slug, day.date)} className={`${linkClass} mt-2 inline-block text-sm`} style={linkStyle}>
              {t("public.viewDayHistory")}
            </Link>
          ) : null}
        </section>
      ))}
    </div>
  );
}

export function PublicHistoryRedirect() {
  const { slug, date } = useParams();
  const [params] = useSearchParams();
  return <Navigate to={{ pathname: publicHistoryPath(slug, date), search: params.toString() }} replace />;
}

export function PublicIncidentPage() {
  const { slug, id } = useParams();
  return <PublicIncidentDetail key={JSON.stringify([slug, id])} slug={slug} id={id ?? ""} />;
}

function PublicIncidentDetail({ slug, id }: { slug?: string; id: string }) {
  const { t, i18n } = useTranslation();
  const [data, setData] = useState<Awaited<ReturnType<typeof api.publicIncident>>>();
  const [error, setError] = useState(false);
  const title = data ? incidentTitle(data.incident, t, i18n.language) : t("public.incident");
  useFavicon(data?.favicon_url);
  useDocumentTitle(data?.title ? `${title} · ${data.title}` : title);
  useEffect(() => startPublicPolling(async (isCurrent) => {
    try {
      const next = await api.publicIncident(id, slug);
      if (isCurrent()) setData(next);
    } catch {
      if (isCurrent()) setError(true);
    }
    return undefined;
  }, false), [id, slug]);

  return (
    <main className="mx-auto flex min-h-screen max-w-3xl flex-col px-4 py-8 sm:px-6 sm:py-12">
      <PublicStatusHeader page={data} title={title} />
      <nav aria-label={t("public.incident")} className="mb-6 flex flex-wrap gap-x-4 gap-y-2 text-sm">
        <Link to={publicStatusPath(slug)} className={linkClass} style={linkStyle}>{t("public.backToStatus")}</Link>
        <Link to={publicHistoryPath(slug)} className={linkClass} style={linkStyle}>{t("public.viewFullHistory")}</Link>
      </nav>
      {data ? (
        <section className="rounded-2xl border border-[var(--border)] bg-[var(--bg-elevated)] px-5" aria-label={t("public.incident")}>
          <IncidentBlock incident={data.incident} />
        </section>
      ) : <Feedback kind={error ? "error" : "loading"}>{t(error ? "public.incidentUnavailable" : "loading")}</Feedback>}
    </main>
  );
}

export function PublicHistoryPage() {
  const { t } = useTranslation();
  const { slug, date } = useParams();
  const [params, setParams] = useSearchParams();
  const result = usePublicHistory(slug, date, date ? undefined : params.get("offset") ?? undefined);
  const data = result?.data;
  const title = t("public.statusHistory");

  useFavicon(data?.favicon_url);
  useDocumentTitle(data?.title ? `${title} · ${data.title}` : title);

  return (
    <main className="mx-auto flex min-h-screen max-w-3xl flex-col px-4 py-12 sm:py-16">
      <PublicStatusHeader page={data} title={title} />
      <nav aria-label={title} className="mb-6 flex flex-wrap gap-x-4 gap-y-2 text-sm">
        <Link to={publicStatusPath(slug)} className={linkClass} style={linkStyle}>{t("public.backToStatus")}</Link>
        {date ? <Link to={publicHistoryPath(slug)} className={linkClass} style={linkStyle}>{t("public.viewFullHistory")}</Link> : null}
      </nav>
      {result?.error ? (
        <p role="alert" style={{ color: "var(--danger)" }}>{t("public.historyUnavailable")}</p>
      ) : data ? (
        <>
          <p className="mb-3 text-sm" style={{ color: "var(--fg-muted)" }}>{t("public.historyTimezone")}</p>
          <HistoryDays days={data.days} slug={slug} date={date} />
          {!date ? (
            <Pagination
              total={data.total_days}
              limit={pageDays}
              offset={data.offset}
              onOffsetChange={(offset) => setParams(offset ? { offset: String(offset) } : {})}
            />
          ) : null}
        </>
      ) : <p style={{ color: "var(--fg-muted)" }}>{t("loading")}</p>}
    </main>
  );
}
