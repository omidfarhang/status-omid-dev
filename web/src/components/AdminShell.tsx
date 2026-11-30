import { NavLink, Outlet, useNavigate } from "react-router-dom";
import { api, type User } from "@/lib/api";
import {
  normalizeTheme,
  persistTheme,
  toggleThemeQuick,
  type Theme,
} from "@/lib/theme";
import { useEffect, useState } from "react";

type Props = {
  user: User;
  onUserPatch: (patch: Partial<User>) => void;
};

export function AdminShell({ user, onUserPatch }: Props) {
  const navigate = useNavigate();
  const [theme, setTheme] = useState<Theme>(() => normalizeTheme(user.theme) ?? "system");
  const isAdmin = user.role === "admin";

  const nav = [
    { to: "/admin", end: true, label: "Overview" },
    { to: "/admin/checks", label: "Checks" },
    { to: "/admin/agents", label: "Agents" },
    { to: "/admin/incidents", label: "Incidents" },
    { to: "/admin/maintenance", label: "Maintenance" },
    { to: "/admin/alerts", label: "Alerts" },
    { to: "/admin/status-page", label: "Status page" },
    ...(isAdmin
      ? [
          { to: "/admin/users", label: "Users" },
          { to: "/admin/teams", label: "Teams" },
        ]
      : [{ to: "/admin/teams", label: "Teams" }]),
    { to: "/admin/settings", label: "Settings" },
  ];

  useEffect(() => {
    const next = normalizeTheme(user.theme);
    if (next) {
      setTheme(next);
      persistTheme(next);
    }
  }, [user.theme]);

  async function onThemeClick() {
    const next = toggleThemeQuick(theme);
    setTheme(next);
    onUserPatch({ theme: next });
    try {
      await api.patchSettings({ theme: next });
    } catch {
      // Optimistic UI; next refresh will reconcile.
    }
  }

  function logout() {
    navigate("/admin/logout");
  }

  return (
    <div className="min-h-screen">
      <header
        className="sticky top-0 z-10 border-b backdrop-blur"
        style={{ borderColor: "var(--border)", background: "color-mix(in oklab, var(--bg) 85%, transparent)" }}
      >
        <div className="mx-auto flex max-w-6xl flex-wrap items-center gap-4 px-4 py-3">
          <div className="mr-2">
            <div className="text-xs uppercase tracking-[0.18em]" style={{ color: "var(--fg-muted)" }}>
              {isAdmin ? "Admin" : "Viewer"}
            </div>
            <div className="text-lg font-semibold" style={{ fontFamily: "var(--font-display)" }}>
              Status
            </div>
          </div>
          <nav className="flex flex-1 flex-wrap gap-1">
            {nav.map((item) => (
              <NavLink
                key={item.to}
                to={item.to}
                end={item.end}
                className={({ isActive }) =>
                  `rounded-md px-3 py-1.5 text-sm transition ${isActive ? "font-semibold" : "opacity-80 hover:opacity-100"}`
                }
                style={({ isActive }) =>
                  isActive
                    ? { background: "color-mix(in oklab, var(--accent) 16%, transparent)", color: "var(--fg)" }
                    : { color: "var(--fg-muted)" }
                }
              >
                {item.label}
              </NavLink>
            ))}
          </nav>
          <div className="flex items-center gap-2 text-sm" style={{ color: "var(--fg-muted)" }}>
            <span>
              {user.username}
              <span className="ml-1 text-xs opacity-70">({user.role || "admin"})</span>
            </span>
            <button
              type="button"
              className="rounded-md border px-2 py-1"
              style={{ borderColor: "var(--border)" }}
              onClick={() => void onThemeClick()}
            >
              Theme
            </button>
            <button
              type="button"
              className="rounded-md px-2 py-1"
              style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
              onClick={() => void logout()}
            >
              Log out
            </button>
          </div>
        </div>
      </header>
      <main className="mx-auto max-w-6xl px-4 py-8">
        <Outlet context={{ onUserPatch, user, isAdmin }} />
      </main>
    </div>
  );
}
