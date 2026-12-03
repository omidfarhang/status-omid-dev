import { useEffect, useState, type ComponentType, type SVGProps } from "react";
import { useTranslation } from "react-i18next";
import { NavLink, Outlet, useLocation } from "react-router-dom";
import {
  IconAgents,
  IconAlerts,
  IconChecks,
  IconIncidents,
  IconMaintenance,
  IconMenu,
  IconOverview,
  IconPanelLeft,
  IconSettings,
  IconStatusPage,
  IconTeams,
  IconUsers,
} from "@/components/icons";
import { LocaleSwitcher } from "@/components/LocaleSwitcher";
import { ThemeCycleButton } from "@/components/ThemeCycleButton";
import { UserMenu } from "@/components/UserMenu";
import { api, type User } from "@/lib/api";
import { useBranding, useDocumentTitle } from "@/lib/branding";
import { usePresence } from "@/lib/presence";
import { cycleTheme, normalizeTheme, persistTheme, type Theme } from "@/lib/theme";

type Props = {
  user: User;
  onUserPatch: (patch: Partial<User>) => void;
};

type NavIcon = ComponentType<SVGProps<SVGSVGElement> & { size?: number }>;

type NavItem = {
  to: string;
  end?: boolean;
  label: string;
  icon: NavIcon;
};

const SIDEBAR_KEY = "status_sidebar_collapsed";

function loadSidebarCollapsed(): boolean {
  try {
    return localStorage.getItem(SIDEBAR_KEY) === "1";
  } catch {
    return false;
  }
}

function adminTitleForPath(pathname: string, t: (key: string) => string): string {
  if (pathname === "/admin" || pathname === "/admin/") return t("nav.overview");
  if (pathname.startsWith("/admin/checks")) return t("nav.checks");
  if (pathname.startsWith("/admin/agents")) return t("nav.agents");
  if (pathname.startsWith("/admin/incidents")) return t("nav.incidents");
  if (pathname.startsWith("/admin/maintenance")) return t("nav.maintenance");
  if (pathname.startsWith("/admin/alerts")) return t("nav.alerts");
  if (pathname.startsWith("/admin/status-page")) return t("nav.statusPages");
  if (pathname.startsWith("/admin/users")) return t("nav.users");
  if (pathname.startsWith("/admin/teams")) return t("nav.teams");
  if (pathname.startsWith("/admin/settings")) return t("nav.settings");
  if (pathname.startsWith("/admin/account")) return "Account";
  return t("nav.overview");
}

export function AdminShell({ user, onUserPatch }: Props) {
  const { t } = useTranslation();
  const location = useLocation();
  const { branding, brandLabel } = useBranding();
  const [theme, setTheme] = useState<Theme>(() => normalizeTheme(user.theme) ?? "system");
  const [collapsed, setCollapsed] = useState(loadSidebarCollapsed);
  const [mobileOpen, setMobileOpen] = useState(false);
  const mobileDrawer = usePresence(mobileOpen, 220);
  const isAdmin = user.role === "admin";
  useDocumentTitle(adminTitleForPath(location.pathname, t));

  const nav: NavItem[] = [
    { to: "/admin", end: true, label: t("nav.overview"), icon: IconOverview },
    { to: "/admin/checks", label: t("nav.checks"), icon: IconChecks },
    { to: "/admin/agents", label: t("nav.agents"), icon: IconAgents },
    { to: "/admin/incidents", label: t("nav.incidents"), icon: IconIncidents },
    { to: "/admin/maintenance", label: t("nav.maintenance"), icon: IconMaintenance },
    { to: "/admin/alerts", label: t("nav.alerts"), icon: IconAlerts },
    { to: "/admin/status-page", label: t("nav.statusPages"), icon: IconStatusPage },
    ...(isAdmin ? [{ to: "/admin/users", label: t("nav.users"), icon: IconUsers } satisfies NavItem] : []),
    { to: "/admin/teams", label: t("nav.teams"), icon: IconTeams },
    ...(isAdmin ? [{ to: "/admin/settings", label: t("nav.settings"), icon: IconSettings } satisfies NavItem] : []),
  ];

  useEffect(() => {
    const next = normalizeTheme(user.theme);
    if (next) {
      setTheme(next);
      persistTheme(next);
    }
  }, [user.theme]);

  useEffect(() => {
    setMobileOpen(false);
  }, [location.pathname]);

  useEffect(() => {
    if (!mobileOpen) return;
    function onKey(e: KeyboardEvent) {
      if (e.key === "Escape") setMobileOpen(false);
    }
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [mobileOpen]);

  useEffect(() => {
    try {
      localStorage.setItem(SIDEBAR_KEY, collapsed ? "1" : "0");
    } catch {
      /* ignore */
    }
  }, [collapsed]);

  async function onThemeCycle() {
    const next = cycleTheme(theme);
    setTheme(next);
    onUserPatch({ theme: next });
    try {
      await api.patchSettings({ theme: next });
    } catch {
      // Optimistic UI; next refresh will reconcile.
    }
  }

  const sidebarWidth = collapsed ? "4.5rem" : "15rem";

  function renderNav(opts: { compact: boolean; onNavigate?: () => void }) {
    return (
      <nav className="flex flex-1 flex-col gap-1 px-2 py-3" aria-label={t("nav.aria")}>
        {nav.map((item) => {
          const Icon = item.icon;
          return (
            <NavLink
              key={item.to}
              to={item.to}
              end={item.end}
              title={opts.compact ? item.label : undefined}
              onClick={opts.onNavigate}
              className={({ isActive }) =>
                `group flex items-center gap-3 rounded-md px-2.5 py-2 text-sm transition-[background-color,opacity,color,gap] duration-200 ${
                  isActive ? "font-semibold" : "opacity-80 hover:opacity-100"
                } ${opts.compact ? "justify-center gap-0" : ""}`
              }
              style={({ isActive }) =>
                isActive
                  ? { background: "color-mix(in oklab, var(--accent) 16%, transparent)", color: "var(--fg)" }
                  : { color: "var(--fg-muted)" }
              }
            >
              <Icon size={18} className="shrink-0" />
              <span
                className={`overflow-hidden whitespace-nowrap transition-[max-width,opacity] duration-200 ease-out ${
                  opts.compact ? "max-w-0 opacity-0" : "max-w-[10rem] opacity-100"
                }`}
              >
                {item.label}
              </span>
            </NavLink>
          );
        })}
      </nav>
    );
  }

  return (
    <div className="min-h-screen">
      <header
        className="sticky top-0 z-20 border-b backdrop-blur"
        style={{ borderColor: "var(--border)", background: "color-mix(in oklab, var(--bg) 85%, transparent)" }}
      >
        <div className="flex h-14 items-center gap-3 px-3 sm:px-4">
          <button
            type="button"
            className="inline-flex h-9 w-9 items-center justify-center rounded-md border lg:hidden"
            style={{ borderColor: "var(--border)", color: "var(--fg-muted)" }}
            aria-label={mobileOpen ? t("nav.closeNav") : t("nav.openNav")}
            onClick={() => setMobileOpen((v) => !v)}
          >
            <IconMenu size={18} />
          </button>
          <button
            type="button"
            className="hidden h-9 w-9 items-center justify-center rounded-md border lg:inline-flex"
            style={{ borderColor: "var(--border)", color: "var(--fg-muted)" }}
            aria-label={collapsed ? t("nav.expandSidebar") : t("nav.collapseSidebar")}
            onClick={() => setCollapsed((v) => !v)}
          >
            <IconPanelLeft size={18} />
          </button>

          <div className="min-w-0">
            <div className="text-[0.65rem] uppercase tracking-[0.18em]" style={{ color: "var(--fg-muted)" }}>
              {isAdmin ? t("role.admin") : t("role.viewer")}
            </div>
            {branding.logo_url ? (
              <img
                src={branding.logo_url}
                alt={brandLabel}
                className="mt-0.5 h-7 w-auto max-w-[10rem] object-contain"
              />
            ) : (
              <div className="truncate text-lg font-semibold leading-tight" style={{ fontFamily: "var(--font-display)" }}>
                {brandLabel}
              </div>
            )}
          </div>

          <div className="ms-auto flex items-center gap-2">
            <LocaleSwitcher compact />
            <ThemeCycleButton theme={theme} onCycle={() => void onThemeCycle()} />
            <UserMenu user={user} />
          </div>
        </div>
      </header>

      <div className="flex min-h-[calc(100vh-3.5rem)]">
        {/* Desktop sidebar */}
        <aside
          className="sticky top-14 hidden h-[calc(100vh-3.5rem)] shrink-0 flex-col overflow-hidden border-e transition-[width] duration-200 ease-out lg:flex"
          style={{
            width: sidebarWidth,
            borderColor: "var(--border)",
            background: "color-mix(in oklab, var(--bg-elevated) 55%, transparent)",
          }}
        >
          {renderNav({ compact: collapsed })}
        </aside>

        {/* Mobile drawer */}
        {mobileDrawer.present ? (
          <div className="fixed inset-0 z-30 lg:hidden" aria-hidden={!mobileDrawer.visible}>
            <button
              type="button"
              className="ui-drawer-backdrop absolute inset-0 bg-black/40"
              data-open={mobileDrawer.visible ? "true" : "false"}
              aria-label={t("nav.closeNav")}
              tabIndex={mobileDrawer.visible ? 0 : -1}
              onClick={() => setMobileOpen(false)}
            />
            <aside
              className="ui-drawer-panel absolute inset-y-0 start-0 flex w-[min(18rem,85vw)] flex-col border-e shadow-xl"
              data-open={mobileDrawer.visible ? "true" : "false"}
              style={{
                borderColor: "var(--border)",
                background: "var(--bg-elevated)",
              }}
            >
              <div className="flex h-14 items-center border-b px-4" style={{ borderColor: "var(--border)" }}>
                {branding.logo_url ? (
                  <img
                    src={branding.logo_url}
                    alt={brandLabel}
                    className="h-7 w-auto max-w-[10rem] object-contain"
                  />
                ) : (
                  <div className="text-lg font-semibold" style={{ fontFamily: "var(--font-display)" }}>
                    {brandLabel}
                  </div>
                )}
              </div>
              {renderNav({ compact: false, onNavigate: () => setMobileOpen(false) })}
            </aside>
          </div>
        ) : null}

        <main className="min-w-0 flex-1 px-4 py-5 sm:px-6 sm:py-6">
          <div className="mx-auto max-w-7xl">
            <Outlet context={{ onUserPatch, user, isAdmin }} />
          </div>
        </main>
      </div>
    </div>
  );
}
