import { useEffect, useState, type FormEvent } from "react";
import { useOutletContext } from "react-router-dom";
import { api, type Team, type User } from "@/lib/api";

const fieldClass = "mt-1 w-full rounded-md border px-3 py-2";
const fieldStyle = { borderColor: "var(--border)", background: "var(--bg)", color: "var(--fg)" };

type Ctx = { user: User; isAdmin: boolean };

export function UsersPage() {
  const { user: me, isAdmin } = useOutletContext<Ctx>();
  const [users, setUsers] = useState<User[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [role, setRole] = useState("viewer");
  const [email, setEmail] = useState("");
  const [busy, setBusy] = useState(false);

  async function refresh() {
    const list = await api.listUsers();
    setUsers(list);
  }

  useEffect(() => {
    if (!isAdmin) return;
    refresh().catch((e: Error) => setError(e.message));
  }, [isAdmin]);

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

  async function setUserRole(u: User, next: string) {
    setError(null);
    try {
      await api.updateUser(u.id, { role: next });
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
            <input className={fieldClass} style={fieldStyle} type="password" value={password} onChange={(e) => setPassword(e.target.value)} required minLength={8} />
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
        <table className="w-full min-w-[640px] text-left text-sm">
          <thead style={{ background: "var(--bg-elevated)", color: "var(--fg-muted)" }}>
            <tr>
              <th className="px-4 py-3 font-medium">User</th>
              <th className="px-4 py-3 font-medium">Role</th>
              <th className="px-4 py-3 font-medium">Provider</th>
              <th className="px-4 py-3 font-medium">Status</th>
              <th className="px-4 py-3 font-medium">Actions</th>
            </tr>
          </thead>
          <tbody>
            {users.map((u) => (
              <tr key={u.id} className="border-t" style={{ borderColor: "var(--border)" }}>
                <td className="px-4 py-3">
                  <div className="font-medium">{u.username}</div>
                  <div className="text-xs" style={{ color: "var(--fg-muted)" }}>
                    {u.email || u.display_name || "—"}
                  </div>
                </td>
                <td className="px-4 py-3">
                  <select
                    className="rounded-md border px-2 py-1"
                    style={fieldStyle}
                    value={u.role}
                    onChange={(e) => void setUserRole(u, e.target.value)}
                  >
                    <option value="admin">admin</option>
                    <option value="viewer">viewer</option>
                  </select>
                </td>
                <td className="px-4 py-3">{u.auth_provider}</td>
                <td className="px-4 py-3">{u.disabled ? "disabled" : "active"}</td>
                <td className="px-4 py-3">
                  <div className="flex flex-wrap gap-2">
                    <button type="button" className="underline-offset-2 hover:underline" onClick={() => void toggleDisabled(u)}>
                      {u.disabled ? "Enable" : "Disable"}
                    </button>
                    {u.id !== me.id ? (
                      <button type="button" className="underline-offset-2 hover:underline" style={{ color: "var(--danger)" }} onClick={() => void removeUser(u)}>
                        Delete
                      </button>
                    ) : null}
                  </div>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}

export function TeamsPage() {
  const { isAdmin } = useOutletContext<Ctx>();
  const [teams, setTeams] = useState<Team[]>([]);
  const [users, setUsers] = useState<User[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [memberIDs, setMemberIDs] = useState<number[]>([]);
  const [busy, setBusy] = useState(false);

  async function refresh() {
    const [t, u] = await Promise.all([api.listTeams(), isAdmin ? api.listUsers() : Promise.resolve([])]);
    setTeams(t);
    setUsers(u);
  }

  useEffect(() => {
    refresh().catch((e: Error) => setError(e.message));
  }, [isAdmin]);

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
    </div>
  );
}

function PageHeader({ title, subtitle }: { title: string; subtitle: string }) {
  return (
    <div>
      <h1 className="text-3xl font-semibold" style={{ fontFamily: "var(--font-display)" }}>
        {title}
      </h1>
      <p className="mt-1" style={{ color: "var(--fg-muted)" }}>
        {subtitle}
      </p>
    </div>
  );
}
