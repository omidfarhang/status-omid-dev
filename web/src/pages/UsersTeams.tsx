import * as DropdownMenu from "@radix-ui/react-dropdown-menu";
import { Feedback } from "@/components/Feedback";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { useConfirm } from "@/components/ConfirmDialog";
import { useTranslation } from "react-i18next";
import { Link, useNavigate, useOutletContext, useParams } from "react-router-dom";
import { IconMoreVertical } from "@/components/icons";
import { ADMIN_PAGE_SIZE, Pagination } from "@/components/Pagination";
import { PageHeader } from "@/components/PageHeader";
import { api, type Team, type User } from "@/lib/api";
import { localeMeta } from "@/i18n";

const fieldClass = "ui-field mt-1 w-full px-3 py-2";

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
  onDelete: (opener: HTMLButtonElement | null) => void;
}) {
  const { t, i18n } = useTranslation();
  const trigger = useRef<HTMLButtonElement>(null);
  const openingConfirmation = useRef(false);
  return (
    <div className="flex justify-end">
      <DropdownMenu.Root dir={localeMeta(i18n.language).dir} modal={false}>
        <DropdownMenu.Trigger asChild>
          <button ref={trigger} type="button" className="ui-button size-8 p-0" aria-label={t("dialogs.userActions", { name: user.username })}>
            <IconMoreVertical size={16} aria-hidden />
          </button>
        </DropdownMenu.Trigger>
        <DropdownMenu.Portal>
          <DropdownMenu.Content
            align="end"
            sideOffset={6}
            collisionPadding={8}
            className="ui-menu-surface min-w-36"
            onCloseAutoFocus={(event) => {
              if (openingConfirmation.current) event.preventDefault();
              openingConfirmation.current = false;
            }}
          >
            <DropdownMenu.Item asChild className="ui-menu-item">
              <Link to={`/admin/users/${user.id}`}>{t("dialogs.edit")}</Link>
            </DropdownMenu.Item>
            <DropdownMenu.Item className="ui-menu-item" onSelect={onToggleDisabled}>
              {t(user.disabled ? "dialogs.enable" : "dialogs.disable")}
            </DropdownMenu.Item>
            {!isSelf ? (
              <DropdownMenu.Item className="ui-menu-item ui-menu-danger" onSelect={() => {
                openingConfirmation.current = true;
                onDelete(trigger.current);
              }}>
                {t("dialogs.delete")}
              </DropdownMenu.Item>
            ) : null}
          </DropdownMenu.Content>
        </DropdownMenu.Portal>
      </DropdownMenu.Root>
    </div>
  );
}

export function UsersPage() {
  const confirmAction = useConfirm();
  const { t: translate } = useTranslation();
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

  async function removeUser(u: User, opener: HTMLButtonElement | null) {
    if (u.id === me.id) return;
    if (!await confirmAction(translate("dialogs.deleteUser", { name: u.username }), { opener })) return;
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
      {error ? <Feedback kind="error">{error}</Feedback> : null}

      <form
        className="space-y-3 rounded-2xl border p-6"
        style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
        onSubmit={(e) => void onCreate(e)}
      >
        <h2 className="text-base font-semibold">
          Create local user
        </h2>
        <div className="grid gap-3 sm:grid-cols-2">
          <label className="block text-sm">
            <span style={{ color: "var(--fg-muted)" }}>Username</span>
            <input className={fieldClass} value={username} onChange={(e) => setUsername(e.target.value)} required />
          </label>
          <label className="block text-sm">
            <span style={{ color: "var(--fg-muted)" }}>Password</span>
            <input className={fieldClass} type="password" value={password} onChange={(e) => setPassword(e.target.value)} required minLength={12} />
          </label>
          <label className="block text-sm">
            <span style={{ color: "var(--fg-muted)" }}>Role</span>
            <select className={fieldClass} value={role} onChange={(e) => setRole(e.target.value)}>
              <option value="viewer">Viewer</option>
              <option value="admin">Admin</option>
            </select>
          </label>
          <label className="block text-sm">
            <span style={{ color: "var(--fg-muted)" }}>Email (optional)</span>
            <input className={fieldClass} type="email" value={email} onChange={(e) => setEmail(e.target.value)} />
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

      <div className="ui-table-frame">
        <table className="ui-table min-w-[720px]">
          <thead>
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
                    onDelete={(opener) => void removeUser(u, opener)}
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
  const confirmAction = useConfirm();
  const { t: translate } = useTranslation();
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
    if (!await confirmAction(translate("dialogs.deleteUser", { name: user.username }))) return;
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
      {error ? <Feedback kind="error">{error}</Feedback> : null}
      {!user ? (
        <Feedback kind="loading">Loading…</Feedback>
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
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                required
              />
            </label>
            <label className="block text-sm">
              <span style={{ color: "var(--fg-muted)" }}>Display name</span>
              <input
                className={fieldClass}
                value={displayName}
                onChange={(e) => setDisplayName(e.target.value)}
              />
            </label>
            <label className="block text-sm">
              <span style={{ color: "var(--fg-muted)" }}>Email</span>
              <input
                className={fieldClass}
                type="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
              />
            </label>
            <label className="block text-sm">
              <span style={{ color: "var(--fg-muted)" }}>Role</span>
              <select className={fieldClass} value={role} onChange={(e) => setRole(e.target.value)}>
                <option value="viewer">Viewer</option>
                <option value="admin">Admin</option>
              </select>
            </label>
            <label className="block text-sm">
              <span style={{ color: "var(--fg-muted)" }}>Provider</span>
              <input className={fieldClass} value={user.auth_provider} disabled />
            </label>
            <label className="block text-sm">
              <span style={{ color: "var(--fg-muted)" }}>2Fa</span>
              <div className="mt-2">{mfaBadge(user)}</div>
            </label>
            <label className="block text-sm sm:col-span-2">
              <span style={{ color: "var(--fg-muted)" }}>New password (optional)</span>
              <input
                className={fieldClass}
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
  const confirmAction = useConfirm();
  const { t: translate } = useTranslation();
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
    if (!await confirmAction(translate("dialogs.deleteTeam", { name: t.name }))) return;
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
      {error ? <Feedback kind="error">{error}</Feedback> : null}

      {isAdmin ? (
        <form
          className="space-y-3 rounded-2xl border p-6"
          style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
          onSubmit={(e) => void onCreate(e)}
        >
          <h2 className="text-base font-semibold">
            Create team
          </h2>
          <label className="block text-sm">
            <span style={{ color: "var(--fg-muted)" }}>Name</span>
            <input className={fieldClass} value={name} onChange={(e) => setName(e.target.value)} required />
          </label>
          <label className="block text-sm">
            <span style={{ color: "var(--fg-muted)" }}>Description</span>
            <input className={fieldClass} value={description} onChange={(e) => setDescription(e.target.value)} />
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

