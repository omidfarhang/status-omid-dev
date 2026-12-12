import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { Link, Navigate, useParams, useSearchParams } from "react-router-dom";
import { LocaleSwitcher } from "@/components/LocaleSwitcher";
import { Pagination } from "@/components/Pagination";
import { ThemeCycleButton } from "@/components/ThemeCycleButton";
import { api, displayedIncidentSeverity, type PublicHistory, type PublicIncident, type PublicMaintenanceWindow } from "@/lib/api";
import { useBranding, useDocumentTitle, useFavicon } from "@/lib/branding";
import { cycleTheme, loadStoredTheme, type Theme } from "@/lib/theme";

const pageDays = 7;
const linkClass = "underline underline-offset-2";
const linkStyle = { color: "var(--accent)" };

function publicStatusPath(slug?: string) {
  return slug ? `/s/${encodeURIComponent(slug)}` : "/";
}

export function publicHistoryPath(slug?: string, date?: string) {
  const base = slug ? `${publicStatusPath(slug)}/history` : "/history";
  return date ? `${base}/${encodeURIComponent(date)}` : base;
}

export function usePublicHistory(slug?: string, date?: string, offset?: string, preview = false) {
  const key = JSON.stringify([slug, date, offset, preview]);
  const [result, setResult] = useState<{ key: string; data?: PublicHistory; error?: boolean }>();
  useEffect(() => {
    let cancelled = false;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const load = async () => {
      let delay = 30;
      try {
        const data = await api.publicHistory({ slug, date, offset, preview });
        if (!cancelled) setResult({ key, data });
        delay = Math.max(10, data.refresh_interval_sec);
      } catch {
        if (!cancelled) setResult((previous) => previous?.key === key && previous.data
          ? previous
          : { key, error: true });
      }
      if (preview && !cancelled) timer = setTimeout(() => void load(), delay * 1000);
    };
    void load();
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [key, slug, date, offset, preview]);
  return result?.key === key ? result : undefined;
}

export function PublicStatusHeader({ page, title }: {
  page?: { title: string; logo_url?: string; blurb?: string } | null;
  title?: string;
}) {
  const { brandLabel } = useBranding();
  const [theme, setTheme] = useState<Theme>(() => loadStoredTheme());
  return (
    <header className="mb-8">
      <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
        <p className="text-xs uppercase tracking-[0.2em]" style={{ color: "var(--fg-muted)" }}>
          {title ? page?.title ?? brandLabel : brandLabel}
        </p>
        <div className="flex items-center gap-2">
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
        <h1 className="text-4xl font-semibold tracking-tight" style={{ fontFamily: "var(--font-display)" }}>
          {title ?? page?.title ?? brandLabel}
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

export function IncidentBlock({ incident, historical = false }: { incident: PublicIncident; historical?: boolean }) {
  const { t, i18n } = useTranslation();
  const formatTime = (value: string) => new Date(value).toLocaleString(i18n.language, {
    dateStyle: "medium", timeStyle: "short", timeZone: historical ? "UTC" : undefined,
  });
  const severity = displayedIncidentSeverity(incident);
  return (
    <article className="border-b py-4 last:border-b-0" style={{ borderColor: "var(--border)" }}>
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <h3 className="font-medium">
          {incident.check_name || t("common.check", { id: incident.check_id })}
        </h3>
        <span
          className="text-xs uppercase tracking-wide"
          style={{ color: incident.status === "open" ? (severity === "minor" ? "var(--warn)" : "var(--danger)") : "var(--fg-muted)" }}
        >
          {t(`incidentSeverity.${severity}`)} · {t(incident.status === "open" ? "public.incidentOpen" : "public.incidentResolved")}
        </span>
      </div>
      <p className="mt-1 text-sm" style={{ color: "var(--fg-muted)" }}>
        {t("public.incidentOpenedAt", { time: formatTime(incident.opened_at) })}
        {incident.resolved_at ? ` · ${t("public.incidentResolvedAt", { time: formatTime(incident.resolved_at) })}` : ""}
      </p>
      {incident.summary && incident.updates?.[0]?.message !== incident.summary ? (
        <p className="mt-2 text-sm" style={{ color: "var(--fg-muted)" }}>{incident.summary}</p>
      ) : null}
      {(incident.updates?.length ?? 0) > 0 ? (
        <ul className="mt-3 space-y-2 border-s-2 ps-3" style={{ borderColor: "var(--border)" }}>
          {incident.updates.map((u) => (
            <li key={u.id} className="text-sm">
              <span className="font-medium capitalize">{t(`public.incidentUpdate.${u.status}`, { defaultValue: u.status })}{u.severity ? ` · ${t(`incidentSeverity.${u.severity}`)}` : ""}</span>
              <span className="mx-1.5" style={{ color: "var(--fg-muted)" }}>
                · {formatTime(u.created_at)}
              </span>
              {u.message ? <div style={{ color: "var(--fg-muted)" }}>{u.message}</div> : null}
            </li>
          ))}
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
  return (
    <article className="border-b last:border-b-0 py-2 text-sm" style={{ borderColor: "var(--border)" }}>
      <div className="flex flex-wrap items-baseline justify-between gap-x-2">
        <span className="font-medium">{item.title}</span>
        <span className="text-xs" style={{ color: "var(--fg-muted)" }}>
          {completed ? `${t("public.maintenance")} · ${t("public.maintenanceCompleted")}`
            : t(item.active ? "public.maintenanceInProgress" : "public.maintenanceUpcoming")}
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
            ? <IncidentBlock key={`incident-${event.incident.id}`} incident={event.incident} historical />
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
