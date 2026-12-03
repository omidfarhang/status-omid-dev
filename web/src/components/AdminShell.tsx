import { useEffect, useState, type ComponentType, type SVGProps } from "react";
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
import { ThemeCycleButton } from "@/components/ThemeCycleButton";
import { UserMenu } from "@/components/UserMenu";
import { api, type User } from "@/lib/api";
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

export function AdminShell({ user, onUserPatch }: Props) {
  const location = useLocation();
  const [theme, setTheme] = useState<Theme>(() => normalizeTheme(user.theme) ?? "system");
  const [collapsed, setCollapsed] = useState(loadSidebarCollapsed);
  const [mobileOpen, setMobileOpen] = useState(false);
  const isAdmin = user.role === "admin";

  const nav: NavItem[] = [
    { to: "/admin", end: true, label: "Overview", icon: IconOverview },
    { to: "/admin/checks", label: "Checks", icon: IconChecks },
    { to: "/admin/agents", label: "Agents", icon: IconAgents },
    { to: "/admin/incidents", label: "Incidents", icon: IconIncidents },
    { to: "/admin/maintenance", label: "Maintenance", icon: IconMaintenance },
    { to: "/admin/alerts", label: "Alerts", icon: IconAlerts },
    { to: "/admin/status-page", label: "Status pages", icon: IconStatusPage },
    ...(isAdmin ? [{ to: "/admin/users", label: "Users", icon: IconUsers } satisfies NavItem] : []),
    { to: "/admin/teams", label: "Teams", icon: IconTeams },
    ...(isAdmin ? [{ to: "/admin/settings", label: "Settings", icon: IconSettings } satisfies NavItem] : []),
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
      <nav className="flex flex-1 flex-col gap-1 px-2 py-3" aria-label="Admin">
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
                `group flex items-center gap-3 rounded-md px-2.5 py-2 text-sm transition ${
                  isActive ? "font-semibold" : "opacity-80 hover:opacity-100"
                } ${opts.compact ? "justify-center" : ""}`
              }
              style={({ isActive }) =>
                isActive
                  ? { background: "color-mix(in oklab, var(--accent) 16%, transparent)", color: "var(--fg)" }
                  : { color: "var(--fg-muted)" }
              }
            >
              <Icon size={18} className="shrink-0" />
              {!opts.compact ? <span className="truncate">{item.label}</span> : null}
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
            aria-label={mobileOpen ? "Close navigation" : "Open navigation"}
            onClick={() => setMobileOpen((v) => !v)}
          >
            <IconMenu size={18} />
          </button>
          <button
            type="button"
            className="hidden h-9 w-9 items-center justify-center rounded-md border lg:inline-flex"
            style={{ borderColor: "var(--border)", color: "var(--fg-muted)" }}
            aria-label={collapsed ? "Expand sidebar" : "Collapse sidebar"}
            onClick={() => setCollapsed((v) => !v)}
          >
            <IconPanelLeft size={18} />
          </button>

          <div className="min-w-0">
            <div className="text-[0.65rem] uppercase tracking-[0.18em]" style={{ color: "var(--fg-muted)" }}>
              {isAdmin ? "Admin" : "Viewer"}
            </div>
            <div className="truncate text-lg font-semibold leading-tight" style={{ fontFamily: "var(--font-display)" }}>
              Status
            </div>
          </div>

          <div className="ml-auto flex items-center gap-2">
            <ThemeCycleButton theme={theme} onCycle={() => void onThemeCycle()} />
            <UserMenu user={user} />
          </div>
        </div>
      </header>

      <div className="flex min-h-[calc(100vh-3.5rem)]">
        {/* Desktop sidebar */}
        <aside
          className="sticky top-14 hidden h-[calc(100vh-3.5rem)] shrink-0 flex-col border-r lg:flex"
          style={{
            width: sidebarWidth,
            borderColor: "var(--border)",
            background: "color-mix(in oklab, var(--bg-elevated) 55%, transparent)",
          }}
        >
          {renderNav({ compact: collapsed })}
        </aside>

        {/* Mobile drawer */}
        {mobileOpen ? (
          <div className="fixed inset-0 z-30 lg:hidden">
            <button
              type="button"
              className="absolute inset-0 bg-black/40"
              aria-label="Close navigation"
              onClick={() => setMobileOpen(false)}
            />
            <aside
              className="absolute inset-y-0 left-0 flex w-[min(18rem,85vw)] flex-col border-r shadow-xl"
              style={{
                borderColor: "var(--border)",
                background: "var(--bg-elevated)",
              }}
            >
              <div className="flex h-14 items-center border-b px-4" style={{ borderColor: "var(--border)" }}>
                <div className="text-lg font-semibold" style={{ fontFamily: "var(--font-display)" }}>
                  Status
                </div>
              </div>
              {renderNav({ compact: false, onNavigate: () => setMobileOpen(false) })}
            </aside>
          </div>
        ) : null}

        <main className="min-w-0 flex-1 px-4 py-8 sm:px-6">
          <div className="mx-auto max-w-7xl">
            <Outlet context={{ onUserPatch, user, isAdmin }} />
          </div>
        </main>
      </div>
    </div>
  );
}
