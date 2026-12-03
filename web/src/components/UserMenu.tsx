import { useEffect, useId, useRef, useState } from "react";
import { useNavigate } from "react-router-dom";
import { IconLogout, IconUser } from "@/components/icons";
import type { User } from "@/lib/api";

type Props = {
  user: User;
};

function initialsFor(user: User): string {
  const source = (user.display_name || user.username || "?").trim();
  const parts = source.split(/\s+/).filter(Boolean);
  if (parts.length >= 2) {
    return (parts[0]![0]! + parts[1]![0]!).toUpperCase();
  }
  return source.slice(0, 2).toUpperCase();
}

export function UserMenu({ user }: Props) {
  const navigate = useNavigate();
  const [open, setOpen] = useState(false);
  const rootRef = useRef<HTMLDivElement>(null);
  const menuId = useId();
  const display = user.display_name?.trim() || user.username;

  useEffect(() => {
    if (!open) return;
    function onPointerDown(e: MouseEvent) {
      if (rootRef.current && !rootRef.current.contains(e.target as Node)) {
        setOpen(false);
      }
    }
    function onKey(e: KeyboardEvent) {
      if (e.key === "Escape") setOpen(false);
    }
    document.addEventListener("mousedown", onPointerDown);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onPointerDown);
      document.removeEventListener("keydown", onKey);
    };
  }, [open]);

  return (
    <div className="relative" ref={rootRef}>
      <button
        type="button"
        className="inline-flex cursor-pointer items-center gap-2 rounded-md border py-1 ps-1 pe-2 text-sm transition hover:opacity-90"
        style={{ borderColor: "var(--border)", color: "var(--fg)" }}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={menuId}
        onClick={() => setOpen((v) => !v)}
      >
        <span
          className="inline-flex h-7 w-7 items-center justify-center rounded-md text-xs font-semibold"
          style={{ background: "color-mix(in oklab, var(--accent) 22%, transparent)", color: "var(--fg)" }}
        >
          {initialsFor(user)}
        </span>
        <span className="hidden max-w-[10rem] truncate sm:inline">{display}</span>
      </button>

      {open ? (
        <div
          id={menuId}
          role="menu"
          className="absolute end-0 z-30 mt-2 w-52 overflow-hidden rounded-lg border py-1 shadow-lg"
          style={{
            borderColor: "var(--border)",
            background: "var(--bg-elevated)",
            color: "var(--fg)",
          }}
        >
          <div className="border-b px-3 py-2" style={{ borderColor: "var(--border)" }}>
            <div className="truncate text-sm font-medium">{display}</div>
            <div className="truncate text-xs capitalize" style={{ color: "var(--fg-muted)" }}>
              {user.role || "viewer"}
            </div>
          </div>
          <button
            type="button"
            role="menuitem"
            className="flex w-full cursor-pointer items-center gap-2 px-3 py-2 text-start text-sm transition-colors hover:bg-[color-mix(in_oklab,var(--fg)_8%,transparent)] hover:text-[var(--fg)]"
            style={{ color: "var(--fg-muted)" }}
            onClick={() => {
              setOpen(false);
              navigate("/admin/account");
            }}
          >
            <IconUser size={16} />
            Personal settings
          </button>
          <button
            type="button"
            role="menuitem"
            className="flex w-full cursor-pointer items-center gap-2 px-3 py-2 text-start text-sm transition-colors hover:bg-[color-mix(in_oklab,var(--fg)_8%,transparent)] hover:text-[var(--fg)]"
            style={{ color: "var(--fg-muted)" }}
            onClick={() => {
              setOpen(false);
              navigate("/admin/logout");
            }}
          >
            <IconLogout size={16} />
            Log out
          </button>
        </div>
      ) : null}
    </div>
  );
}
