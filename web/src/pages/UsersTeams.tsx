import { useEffect, useId, useLayoutEffect, useRef, useState, type FormEvent } from "react";
import { createPortal } from "react-dom";
import { useNavigate, useOutletContext, useParams } from "react-router-dom";
import { IconMoreVertical } from "@/components/icons";
import { ADMIN_PAGE_SIZE, Pagination } from "@/components/Pagination";
import { PageHeader } from "@/components/PageHeader";
import { api, type Team, type User } from "@/lib/api";
import { computeMenuPosition, type MenuCoords } from "@/lib/menuPosition";
import { usePresence } from "@/lib/presence";

const fieldClass = "mt-1 w-full rounded-md border px-3 py-2";
const fieldStyle = { borderColor: "var(--border)", background: "var(--bg)", color: "var(--fg)" };

type Ctx = { user: User; isAdmin: boolean };

function Badge({ label, color }: { label: string; color: string }) {
  return (
    <span
      className="inline-flex items-center rounded-md px-1.5 py-0.5 text-xs font-medium capitalize"
      style={{
        color,
        background: `color-mix(in oklab, ${color} 14%, transparent)`,
      }}
    >
      {label}
    </span>
  );
}

function roleBadge(role: string) {
  const color = role === "admin" ? "var(--accent)" : "var(--fg-muted)";
  return <Badge label={role || "viewer"} color={color} />;
}

function statusBadge(disabled: boolean) {
  return disabled ? (
    <Badge label="disabled" color="var(--danger)" />
  ) : (
    <Badge label="active" color="var(--ok)" />
  );
}

function mfaLabel(u: User): string {
  const totp = Boolean(u.totp_enabled);
  const passkey = (u.passkey_count ?? 0) > 0;
  if (totp && passkey) return "both";
  if (totp) return "totp";
  if (passkey) return "passkey";
  return "off";
}

function mfaBadge(u: User) {
  const label = mfaLabel(u);
  const color =
    label === "off" ? "var(--fg-muted)" : label === "both" ? "var(--ok)" : "var(--accent)";
  return <Badge label={label} color={color} />;
}

function UserRowMenu({
  user,
  isSelf,
  onToggleDisabled,
  onDelete,
}: {
  user: User;
  isSelf: boolean;
  onToggleDisabled: () => void;
  onDelete: () => void;
}) {
  const navigate = useNavigate();
  const [open, setOpen] = useState(false);
  const menu = usePresence(open);
  const [coords, setCoords] = useState<MenuCoords | null>(null);
  const buttonRef = useRef<HTMLButtonElement>(null);
  const menuRef = useRef<HTMLDivElement>(null);
  const menuId = useId();
  const menuWidth = 176;
  const estimatedHeight = isSelf ? 88 : 128;

  useLayoutEffect(() => {
    if (!open || !buttonRef.current) return;
    const anchor = buttonRef.current.getBoundingClientRect();
    const measured = menuRef.current?.getBoundingClientRect();
    const next = computeMenuPosition({
      anchor,
      menu: {
        width: measured?.width || menuWidth,
        height: measured?.height || estimatedHeight,
      },
    });
    setCoords((prev) =>
      prev && prev.top === next.top && prev.left === next.left && prev.placement === next.placement
        ? prev
        : next,
    );
  }, [open, menu.present, estimatedHeight]);

  useEffect(() => {
    if (!menu.present) setCoords(null);
  }, [menu.present]);

  useEffect(() => {
    if (!open) return;
    function onPointerDown(e: MouseEvent) {
      const target = e.target as Node;
      if (buttonRef.current?.contains(target) || menuRef.current?.contains(target)) return;
      setOpen(false);
    }
    function onKey(e: KeyboardEvent) {
      if (e.key === "Escape") setOpen(false);
    }
    function onReposition() {
      setOpen(false);
    }
    document.addEventListener("mousedown", onPointerDown);
    document.addEventListener("keydown", onKey);
    window.addEventListener("resize", onReposition);
    window.addEventListener("scroll", onReposition, true);
    return () => {
      document.removeEventListener("mousedown", onPointerDown);
      document.removeEventListener("keydown", onKey);
      window.removeEventListener("resize", onReposition);
      window.removeEventListener("scroll", onReposition, true);
    };
  }, [open]);

  return (
    <div className="flex justify-end">
      <button
        ref={buttonRef}
        type="button"
        className="inline-flex h-8 w-8 cursor-pointer items-center justify-center rounded-md border transition hover:opacity-90"
        style={{ borderColor: "var(--border)", color: "var(--fg-muted)" }}
        aria-label={`Actions for ${user.username}`}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={menuId}
        onClick={() => setOpen((v) => !v)}
      >
        <IconMoreVertical size={16} />
      </button>
      {menu.present && coords
        ? createPortal(
            <div
              ref={menuRef}
              id={menuId}
              role="menu"
              className="ui-menu fixed z-50 w-44 max-w-[calc(100vw-1rem)] overflow-hidden rounded-lg border py-1 shadow-lg"
              data-open={menu.visible ? "true" : "false"}
              data-placement={coords.placement}
              aria-hidden={!menu.visible}
              style={{
                top: coords.top,
                left: coords.left,
                borderColor: "var(--border)",
                background: "var(--bg-elevated)",
                color: "var(--fg)",
              }}
            >
              <button
                type="button"
                role="menuitem"
                tabIndex={menu.visible ? 0 : -1}
                className="flex w-full cursor-pointer px-3 py-2 text-start text-sm transition-colors hover:bg-[color-mix(in_oklab,var(--fg)_8%,transparent)] hover:text-[var(--fg)]"
                style={{ color: "var(--fg-muted)" }}
                onClick={() => {
                  setOpen(false);
                  navigate(`/admin/users/${user.id}`);
                }}
              >
                Edit
              </button>
              <button
                type="button"
                role="menuitem"
                tabIndex={menu.visible ? 0 : -1}
                className="flex w-full cursor-pointer px-3 py-2 text-start text-sm transition-colors hover:bg-[color-mix(in_oklab,var(--fg)_8%,transparent)] hover:text-[var(--fg)]"
                style={{ color: "var(--fg-muted)" }}
                onClick={() => {
                  setOpen(false);
                  onToggleDisabled();
                }}
              >
                {user.disabled ? "Enable" : "Disable"}
              </button>
              {!isSelf ? (
                <button
                  type="button"
                  role="menuitem"
                  tabIndex={menu.visible ? 0 : -1}
                  className="flex w-full cursor-pointer px-3 py-2 text-start text-sm transition-colors hover:bg-[color-mix(in_oklab,var(--fg)_8%,transparent)]"
                  style={{ color: "var(--danger)" }}
                  onClick={() => {
                    setOpen(false);
                    onDelete();
                  }}
                >
                  Delete
                </button>
              ) : null}
            </div>,
            document.body,
          )
        : null}
    </div>
  );
}

export function UsersPage() {
  const { user: me, isAdmin } = useOutletContext<Ctx>();
  const [users, setUsers] = useState<User[]>([]);
  const [total, setTotal] = useState(0);
  const [offset, setOffset] = useState(0);
  const [error, setError] = useState<string | null>(null);
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [role, setRole] = useState("viewer");
  const [email, setEmail] = useState("");
  const [busy, setBusy] = useState(false);

  async function refresh() {
    const page = await api.listUsers({ limit: ADMIN_PAGE_SIZE, offset });
    setUsers(page.items);
    setTotal(page.total);
  }

  useEffect(() => {
    if (!isAdmin) return;
    refresh().catch((e: Error) => setError(e.message));
  }, [isAdmin, offset]);

  if (!isAdmin) {
    return <p style={{ color: "var(--danger)" }}>Admin role required.</p>;
  }

  async function onCreate(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await api.createUser({ username, password, role, email });
      setUsername("");
      setPassword("");
      setEmail("");
      setRole("viewer");
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : "create failed");
    } finally {
      setBusy(false);
    }
  }

  async function toggleDisabled(u: User) {
    setError(null);
    try {
      await api.updateUser(u.id, { disabled: !u.disabled });
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : "update failed");
    }
  }

  async function removeUser(u: User) {
    if (u.id === me.id) return;
    if (!globalThis.confirm(`Delete user ${u.username}?`)) return;
    setError(null);
    try {
      await api.deleteUser(u.id);
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : "delete failed");
    }
  }

  return (
    <div className="space-y-6">
      <PageHeader title="Users" subtitle="Invite admins and viewers. SSO users appear after first login." />
      {error ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}

      <form
        className="space-y-3 rounded-2xl border p-6"
        style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
        onSubmit={(e) => void onCreate(e)}
      >
        <h2 className="text-lg font-semibold" style={{ fontFamily: "var(--font-display)" }}>
          Create local user
        </h2>
        <div className="grid gap-3 sm:grid-cols-2">
          <label className="block text-sm">
            <span style={{ color: "var(--fg-muted)" }}>Username</span>
            <input className={fieldClass} style={fieldStyle} value={username} onChange={(e) => setUsername(e.target.value)} required />
          </label>
          <label className="block text-sm">
            <span style={{ color: "var(--fg-muted)" }}>Password</span>
            <input className={fieldClass} style={fieldStyle} type="password" value={password} onChange={(e) => setPassword(e.target.value)} required minLength={12} />
          </label>
          <label className="block text-sm">
            <span style={{ color: "var(--fg-muted)" }}>Role</span>
            <select className={fieldClass} style={fieldStyle} value={role} onChange={(e) => setRole(e.target.value)}>
              <option value="viewer">Viewer</option>
              <option value="admin">Admin</option>
            </select>
          </label>
          <label className="block text-sm">
            <span style={{ color: "var(--fg-muted)" }}>Email (optional)</span>
            <input className={fieldClass} style={fieldStyle} type="email" value={email} onChange={(e) => setEmail(e.target.value)} />
          </label>
        </div>
        <button
          type="submit"
          disabled={busy}
          className="rounded-md px-4 py-2 text-sm font-medium disabled:opacity-60"
          style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
        >
          {busy ? "Creating…" : "Create user"}
        </button>
      </form>

      <div className="overflow-x-auto rounded-2xl border" style={{ borderColor: "var(--border)" }}>
        <table className="w-full min-w-[720px] text-left text-sm">
          <thead style={{ background: "var(--bg-elevated)", color: "var(--fg-muted)" }}>
            <tr>
              <th className="px-4 py-3 font-medium">User</th>
              <th className="px-4 py-3 font-medium">Email</th>
              <th className="px-4 py-3 font-medium">Role</th>
              <th className="px-4 py-3 font-medium">Provider</th>
              <th className="px-4 py-3 font-medium">Status</th>
              <th className="px-4 py-3 font-medium">2Fa</th>
              <th className="px-4 py-3 font-medium text-end">Action</th>
            </tr>
          </thead>
          <tbody>
            {users.map((u) => (
              <tr key={u.id} className="border-t" style={{ borderColor: "var(--border)" }}>
                <td className="px-4 py-3">
                  <div className="font-medium">{u.username}</div>
                  {u.display_name ? (
                    <div className="text-xs" style={{ color: "var(--fg-muted)" }}>
                      {u.display_name}
                    </div>
                  ) : null}
                </td>
                <td className="px-4 py-3" style={{ color: u.email ? "var(--fg)" : "var(--fg-muted)" }}>
                  {u.email || "—"}
                </td>
                <td className="px-4 py-3">{roleBadge(u.role)}</td>
                <td className="px-4 py-3 capitalize">{u.auth_provider}</td>
                <td className="px-4 py-3">{statusBadge(u.disabled)}</td>
                <td className="px-4 py-3">{mfaBadge(u)}</td>
                <td className="px-4 py-3">
                  <UserRowMenu
                    user={u}
                    isSelf={u.id === me.id}
                    onToggleDisabled={() => void toggleDisabled(u)}
                    onDelete={() => void removeUser(u)}
                  />
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      {users.length > 0 ? (
        <Pagination
          total={total}
          limit={ADMIN_PAGE_SIZE}
          offset={offset}
          onOffsetChange={setOffset}
        />
      ) : null}
    </div>
  );
}

export function UserEditPage() {
  const { user: me, isAdmin } = useOutletContext<Ctx>();
  const { id: idParam } = useParams();
  const navigate = useNavigate();
  const id = Number(idParam);
  const [user, setUser] = useState<User | null>(null);
  const [username, setUsername] = useState("");
  const [displayName, setDisplayName] = useState("");
  const [email, setEmail] = useState("");
  const [role, setRole] = useState("viewer");
  const [disabled, setDisabled] = useState(false);
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!isAdmin || !id) return;
    api
      .getUser(id)
      .then((u) => {
        setUser(u);
        setUsername(u.username);
        setDisplayName(u.display_name || "");
        setEmail(u.email || "");
        setRole(u.role || "viewer");
        setDisabled(u.disabled);
      })
      .catch((e: Error) => setError(e.message));
  }, [id, isAdmin]);

  if (!isAdmin) {
    return <p style={{ color: "var(--danger)" }}>Admin role required.</p>;
  }

  async function onSave(e: FormEvent) {
    e.preventDefault();
    if (!user) return;
    setBusy(true);
    setError(null);
    try {
      const body: {
        username: string;
        role: string;
        email: string;
        display_name: string;
        disabled: boolean;
        password?: string;
      } = {
        username,
        role,
        email,
        display_name: displayName,
        disabled,
      };
      if (password.trim()) body.password = password;
      const updated = await api.updateUser(user.id, body);
      setUser(updated);
      setPassword("");
      navigate("/admin/users");
    } catch (err) {
      setError(err instanceof Error ? err.message : "update failed");
    } finally {
      setBusy(false);
    }
  }

  async function onDelete() {
    if (!user || user.id === me.id) return;
    if (!globalThis.confirm(`Delete user ${user.username}?`)) return;
    setError(null);
    try {
      await api.deleteUser(user.id);
      navigate("/admin/users");
    } catch (err) {
      setError(err instanceof Error ? err.message : "delete failed");
    }
  }

  return (
    <div className="space-y-6">
      <PageHeader
        title={user ? `Edit ${user.username}` : "Edit user"}
        subtitle="Update profile, role, status, and optional password reset."
        crumbs={[
          { label: "Users", to: "/admin/users" },
          { label: user?.username ?? `#${id}` },
        ]}
      />
      {error ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}
      {!user ? (
        <p style={{ color: "var(--fg-muted)" }}>Loading…</p>
      ) : (
        <form
          className="space-y-4 rounded-2xl border p-6"
          style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
          onSubmit={(e) => void onSave(e)}
        >
          <div className="grid gap-3 sm:grid-cols-2">
            <label className="block text-sm">
              <span style={{ color: "var(--fg-muted)" }}>Username</span>
              <input
                className={fieldClass}
                style={fieldStyle}
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                required
              />
            </label>
            <label className="block text-sm">
              <span style={{ color: "var(--fg-muted)" }}>Display name</span>
              <input
                className={fieldClass}
                style={fieldStyle}
                value={displayName}
                onChange={(e) => setDisplayName(e.target.value)}
              />
            </label>
            <label className="block text-sm">
              <span style={{ color: "var(--fg-muted)" }}>Email</span>
              <input
                className={fieldClass}
                style={fieldStyle}
                type="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
              />
            </label>
            <label className="block text-sm">
              <span style={{ color: "var(--fg-muted)" }}>Role</span>
              <select className={fieldClass} style={fieldStyle} value={role} onChange={(e) => setRole(e.target.value)}>
                <option value="viewer">Viewer</option>
                <option value="admin">Admin</option>
              </select>
            </label>
            <label className="block text-sm">
              <span style={{ color: "var(--fg-muted)" }}>Provider</span>
              <input className={fieldClass} style={fieldStyle} value={user.auth_provider} disabled />
            </label>
            <label className="block text-sm">
              <span style={{ color: "var(--fg-muted)" }}>2Fa</span>
              <div className="mt-2">{mfaBadge(user)}</div>
            </label>
            <label className="block text-sm sm:col-span-2">
              <span style={{ color: "var(--fg-muted)" }}>New password (optional)</span>
              <input
                className={fieldClass}
                style={fieldStyle}
                type="password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                minLength={12}
                placeholder={user.has_password ? "Leave blank to keep current" : "Set a password"}
              />
            </label>
            <label className="inline-flex items-center gap-2 text-sm sm:col-span-2">
              <input
                type="checkbox"
                checked={disabled}
                disabled={user.id === me.id}
                onChange={(e) => setDisabled(e.target.checked)}
              />
              Disabled
            </label>
          </div>
          <div className="flex flex-wrap items-center gap-3">
            <button
              type="submit"
              disabled={busy}
              className="rounded-md px-4 py-2 text-sm font-medium disabled:opacity-60"
              style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
            >
              {busy ? "Saving…" : "Save changes"}
            </button>
            <button
              type="button"
              className="rounded-md border px-4 py-2 text-sm"
              style={{ borderColor: "var(--border)" }}
              onClick={() => navigate("/admin/users")}
            >
              Cancel
            </button>
            {user.id !== me.id ? (
              <button
                type="button"
                className="ms-auto rounded-md px-4 py-2 text-sm"
                style={{ color: "var(--danger)" }}
                onClick={() => void onDelete()}
              >
                Delete user
              </button>
            ) : null}
          </div>
        </form>
      )}
    </div>
  );
}

export function TeamsPage() {
  const { isAdmin } = useOutletContext<Ctx>();
  const [teams, setTeams] = useState<Team[]>([]);
  const [total, setTotal] = useState(0);
  const [offset, setOffset] = useState(0);
  const [users, setUsers] = useState<User[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [memberIDs, setMemberIDs] = useState<number[]>([]);
  const [busy, setBusy] = useState(false);

  async function refresh() {
    const [teamPage, userPage] = await Promise.all([
      api.listTeams({ limit: ADMIN_PAGE_SIZE, offset }),
      isAdmin ? api.listUsers() : Promise.resolve({ items: [] as User[] }),
    ]);
    setTeams(teamPage.items);
    setTotal(teamPage.total);
    setUsers(userPage.items);
  }

  useEffect(() => {
    refresh().catch((e: Error) => setError(e.message));
  }, [isAdmin, offset]);

  async function onCreate(e: FormEvent) {
    e.preventDefault();
    if (!isAdmin) return;
    setBusy(true);
    setError(null);
    try {
      await api.createTeam({ name, description, member_ids: memberIDs });
      setName("");
      setDescription("");
      setMemberIDs([]);
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : "create failed");
    } finally {
      setBusy(false);
    }
  }

  async function removeTeam(t: Team) {
    if (!isAdmin) return;
    if (!globalThis.confirm(`Delete team ${t.name}?`)) return;
    try {
      await api.deleteTeam(t.id);
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : "delete failed");
    }
  }

  function toggleMember(id: number) {
    setMemberIDs((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]));
  }

  return (
    <div className="space-y-6">
      <PageHeader
        title="Teams"
        subtitle="Optional ownership groups for checks and agents. Unowned resources stay visible to everyone."
      />
      {error ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}

      {isAdmin ? (
        <form
          className="space-y-3 rounded-2xl border p-6"
          style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
          onSubmit={(e) => void onCreate(e)}
        >
          <h2 className="text-lg font-semibold" style={{ fontFamily: "var(--font-display)" }}>
            Create team
          </h2>
          <label className="block text-sm">
            <span style={{ color: "var(--fg-muted)" }}>Name</span>
            <input className={fieldClass} style={fieldStyle} value={name} onChange={(e) => setName(e.target.value)} required />
          </label>
          <label className="block text-sm">
            <span style={{ color: "var(--fg-muted)" }}>Description</span>
            <input className={fieldClass} style={fieldStyle} value={description} onChange={(e) => setDescription(e.target.value)} />
          </label>
          <div className="text-sm">
            <div style={{ color: "var(--fg-muted)" }}>Members</div>
            <div className="mt-2 flex flex-wrap gap-2">
              {users.map((u) => (
                <label key={u.id} className="inline-flex items-center gap-2 rounded-md border px-2 py-1" style={{ borderColor: "var(--border)" }}>
                  <input type="checkbox" checked={memberIDs.includes(u.id)} onChange={() => toggleMember(u.id)} />
                  {u.username}
                </label>
              ))}
            </div>
          </div>
          <button
            type="submit"
            disabled={busy}
            className="rounded-md px-4 py-2 text-sm font-medium disabled:opacity-60"
            style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
          >
            {busy ? "Creating…" : "Create team"}
          </button>
        </form>
      ) : null}

      <div className="space-y-3">
        {teams.length === 0 ? (
          <p style={{ color: "var(--fg-muted)" }}>No teams yet.</p>
        ) : (
          teams.map((t) => (
            <div key={t.id} className="rounded-2xl border p-4" style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}>
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div>
                  <div className="font-semibold">{t.name}</div>
                  <div className="text-sm" style={{ color: "var(--fg-muted)" }}>
                    {t.description || "No description"}
                  </div>
                  <div className="mt-1 text-xs" style={{ color: "var(--fg-muted)" }}>
                    {(t.member_ids?.length ?? 0)} members
                  </div>
                </div>
                {isAdmin ? (
                  <button type="button" className="text-sm underline-offset-2 hover:underline" style={{ color: "var(--danger)" }} onClick={() => void removeTeam(t)}>
                    Delete
                  </button>
                ) : null}
              </div>
            </div>
          ))
        )}
      </div>

      {teams.length > 0 ? (
        <Pagination
          total={total}
          limit={ADMIN_PAGE_SIZE}
          offset={offset}
          onOffsetChange={setOffset}
        />
      ) : null}
    </div>
  );
}

