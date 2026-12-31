import { useCallback, useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { Navigate, Route, Routes, useLocation, useNavigate } from "react-router-dom";
import { DisplayTimeZone, displayTimeZone } from "@/lib/timezone";
import { AdminShell } from "@/components/AdminShell";
import { api, type MeResponse, type User } from "@/lib/api";
import { useFavicon } from "@/lib/branding";
import { applyTheme, loadStoredTheme } from "@/lib/theme";
import { OverviewPage } from "@/pages/AdminPages";
import { MonitoringPage } from "@/pages/Monitoring";
import { AccountPage } from "@/pages/Account";
import { SettingsPage } from "@/pages/Settings";
import { TeamsPage, UserEditPage, UsersPage } from "@/pages/UsersTeams";
import { StatusPageAdmin, StatusPagesList } from "@/pages/StatusPage";
import {
  AgentCreatePage,
  AgentDetailPage,
  AgentEditPage,
  AgentStatusPageSettings,
  AgentsListPage,
} from "@/pages/Agents";
import { AlertsRoutes } from "@/pages/Alerts";
import {
  CheckCreatePage,
  CheckDetailPage,
  CheckEditPage,
  ChecksListPage,
} from "@/pages/Checks";
import { IncidentDetailPage, IncidentsListPage } from "@/pages/Incidents";
import { MaintenancePage } from "@/pages/Maintenance";
import { PublicStatusPage } from "@/pages/PublicStatus";
import { PublicHistoryPage, PublicHistoryRedirect, PublicIncidentPage } from "@/pages/PublicHistory";
import { LoginPage, SetupPage } from "@/pages/Setup";

function LogoutPage({ onLoggedOut }: { onLoggedOut: () => void }) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  useEffect(() => {
    let cancelled = false;
    void (async () => {
      try {
        await api.logout();
      } catch {
        /* still clear local session */
      }
      if (!cancelled) {
        onLoggedOut();
        navigate("/admin/login", { replace: true });
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [navigate, onLoggedOut]);
  return (
    <div className="flex min-h-screen items-center justify-center" style={{ color: "var(--fg-muted)" }}>
      {t("signingOut")}
    </div>
  );
}

export default function App() {
  const { t } = useTranslation();
  const [me, setMe] = useState<MeResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const location = useLocation();
  const onPublic =
    location.pathname === "/" || /^\/(s|history|incident|incidents)(\/|$)/.test(location.pathname);
  useFavicon(undefined, { enabled: !onPublic });

  const refresh = useCallback(async () => {
    const data = await api.me();
    setMe(data);
    const theme = (data.user?.theme as "light" | "dark" | "system" | undefined) ?? loadStoredTheme();
    applyTheme(theme);
    return data;
  }, []);

  useEffect(() => {
    applyTheme(loadStoredTheme());
    refresh()
      .catch(() => setMe({ needs_setup: false, authenticated: false }))
      .finally(() => setLoading(false));
  }, [refresh]);

  if (loading && !onPublic) {
    return (
      <div className="flex min-h-screen items-center justify-center" style={{ color: "var(--fg-muted)" }}>
        {t("loading")}
      </div>
    );
  }

  const needsSetup = me?.needs_setup ?? false;
  const user: User | undefined = me?.user;
  const authed = Boolean(me?.authenticated && user);

  return (
    <DisplayTimeZone.Provider value={displayTimeZone(onPublic ? undefined : user?.timezone)}>
      <Routes>
      <Route path="/" element={<PublicStatusPage />} />
      <Route path="/s/:slug" element={<PublicStatusPage />} />
      <Route path="/history/:date?" element={<PublicHistoryPage />} />
      <Route path="/s/:slug/history/:date?" element={<PublicHistoryPage />} />
      <Route path="/incident/:id" element={<PublicIncidentPage />} />
      <Route path="/s/:slug/incident/:id" element={<PublicIncidentPage />} />
      <Route path="/incidents/:date?" element={<PublicHistoryRedirect />} />
      <Route path="/s/:slug/incidents/:date?" element={<PublicHistoryRedirect />} />

      <Route
        path="/admin/setup"
        element={
          needsSetup ? (
            <SetupPage onAuthed={() => void refresh()} />
          ) : (
            <Navigate to="/admin/login" replace />
          )
        }
      />
      <Route
        path="/admin/login"
        element={
          needsSetup ? (
            <Navigate to="/admin/setup" replace />
          ) : authed ? (
            <Navigate to="/admin" replace />
          ) : (
            <LoginPage onAuthed={() => void refresh()} />
          )
        }
      />
      <Route
        path="/admin/logout"
        element={
          <LogoutPage onLoggedOut={() => setMe({ needs_setup: false, authenticated: false })} />
        }
      />

      <Route
        path="/admin"
        element={
          needsSetup ? (
            <Navigate to="/admin/setup" replace state={{ from: location }} />
          ) : !authed || !user ? (
            <Navigate to="/admin/login" replace state={{ from: location }} />
          ) : (
            <AdminShell
              user={user}
              onUserPatch={(patch) =>
                setMe((prev) =>
                  prev?.user ? { ...prev, user: { ...prev.user, ...patch } } : prev,
                )
              }
            />
          )
        }
      >
        <Route index element={<OverviewPage />} />
        <Route path="monitoring" element={<MonitoringPage />} />
        <Route path="checks" element={<ChecksListPage />} />
        <Route path="checks/new" element={<CheckCreatePage />} />
        <Route path="checks/:id" element={<CheckDetailPage />} />
        <Route path="checks/:id/edit" element={<CheckEditPage />} />
        <Route path="agents" element={<AgentsListPage />} />
        <Route path="agents/new" element={<AgentCreatePage />} />
        <Route path="agents/:id" element={<AgentDetailPage />} />
        <Route path="agents/:id/edit" element={<AgentEditPage />} />
        <Route path="agents/:id/status-page" element={<AgentStatusPageSettings />} />
        <Route path="incidents" element={<IncidentsListPage />} />
        <Route path="incidents/:id" element={<IncidentDetailPage />} />
        <Route path="maintenance" element={<MaintenancePage />} />
        <Route path="alerts/*" element={<AlertsRoutes />} />
        <Route path="status-page" element={<StatusPagesList />} />
        <Route path="status-page/:id" element={<StatusPageAdmin />} />
        <Route path="users" element={<UsersPage />} />
        <Route path="users/:id" element={<UserEditPage />} />
        <Route path="teams" element={<TeamsPage />} />
        <Route path="account" element={<AccountPage />} />
        <Route path="settings" element={<SettingsPage />} />
      </Route>

      <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
    </DisplayTimeZone.Provider>
  );
}
