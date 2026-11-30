import { NavLink, Outlet, useNavigate } from "react-router-dom";
import { api, type User } from "@/lib/api";
import {
  normalizeTheme,
  persistTheme,
  toggleThemeQuick,
  type Theme,
} from "@/lib/theme";
import { useEffect, useState } from "react";

const nav = [
  { to: "/admin", end: true, label: "Overview" },
  { to: "/admin/checks", label: "Checks" },
  { to: "/admin/agents", label: "Agents" },
  { to: "/admin/incidents", label: "Incidents" },
  { to: "/admin/alerts", label: "Alerts" },
  { to: "/admin/status-page", label: "Status page" },
  { to: "/admin/settings", label: "Settings" },
];

type Props = {
  user: User;
  onLogout: () => void;
  onUserPatch: (patch: Partial<User>) => void;
};

export function AdminShell({ user, onLogout, onUserPatch }: Props) {
  const navigate = useNavigate();
  const [theme, setTheme] = useState<Theme>(() => normalizeTheme(user.theme) ?? "system");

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

  async function logout() {
    await api.logout();
    onLogout();
    navigate("/admin/login");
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
              Admin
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
            <span>{user.username}</span>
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
        <Outlet context={{ onUserPatch }} />
      </main>
    </div>
  );
}
