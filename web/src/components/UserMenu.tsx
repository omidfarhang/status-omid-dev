import { useEffect, useId, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router-dom";
import { IconLogout, IconUser } from "@/components/icons";
import type { User } from "@/lib/api";
import { computeMenuPosition, type MenuCoords } from "@/lib/menuPosition";
import { usePresence } from "@/lib/presence";

type Props = {
  user: User;
};

const MENU_WIDTH = 208;

function initialsFor(user: User): string {
  const source = (user.display_name || user.username || "?").trim();
  const parts = source.split(/\s+/).filter(Boolean);
  if (parts.length >= 2) {
    return (parts[0]![0]! + parts[1]![0]!).toUpperCase();
  }
  return source.slice(0, 2).toUpperCase();
}

export function UserMenu({ user }: Props) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const [open, setOpen] = useState(false);
  const menu = usePresence(open);
  const [coords, setCoords] = useState<MenuCoords | null>(null);
  const buttonRef = useRef<HTMLButtonElement>(null);
  const menuRef = useRef<HTMLDivElement>(null);
  const menuId = useId();
  const display = user.display_name?.trim() || user.username;

  useLayoutEffect(() => {
    if (!open || !buttonRef.current) return;
    const anchor = buttonRef.current.getBoundingClientRect();
    const measured = menuRef.current?.getBoundingClientRect();
    const next = computeMenuPosition({
      anchor,
      menu: {
        width: measured?.width || MENU_WIDTH,
        height: measured?.height || 160,
      },
    });
    setCoords((prev) =>
      prev && prev.top === next.top && prev.left === next.left && prev.placement === next.placement
        ? prev
        : next,
    );
  }, [open, menu.present]);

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
    <div className="relative">
      <button
        ref={buttonRef}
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

      {menu.present && coords
        ? createPortal(
            <div
              ref={menuRef}
              id={menuId}
              role="menu"
              className="ui-menu fixed z-50 w-52 max-w-[calc(100vw-1rem)] overflow-hidden rounded-lg border py-1 shadow-lg"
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
              <div className="border-b px-3 py-2" style={{ borderColor: "var(--border)" }}>
                <div className="truncate text-sm font-medium">{display}</div>
                <div className="truncate text-xs capitalize" style={{ color: "var(--fg-muted)" }}>
                  {user.role || "viewer"}
                </div>
              </div>
              <button
                type="button"
                role="menuitem"
                tabIndex={menu.visible ? 0 : -1}
                className="flex w-full cursor-pointer items-center gap-2 px-3 py-2 text-start text-sm transition-colors hover:bg-[color-mix(in_oklab,var(--fg)_8%,transparent)] hover:text-[var(--fg)]"
                style={{ color: "var(--fg-muted)" }}
                onClick={() => {
                  setOpen(false);
                  navigate("/admin/account");
                }}
              >
                <IconUser size={16} />
                {t("account.menuLabel")}
              </button>
              <button
                type="button"
                role="menuitem"
                tabIndex={menu.visible ? 0 : -1}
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
            </div>,
            document.body,
          )
        : null}
    </div>
  );
}
