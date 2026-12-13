import * as DropdownMenu from "@radix-ui/react-dropdown-menu";
import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";
import { IconLogout, IconUser } from "@/components/icons";
import { localeMeta } from "@/i18n";
import type { User } from "@/lib/api";

function initialsFor(user: User): string {
  const source = (user.display_name || user.username || "?").trim();
  const parts = source.split(/\s+/).filter(Boolean);
  if (parts.length >= 2) {
    return (parts[0]![0]! + parts[1]![0]!).toUpperCase();
  }
  return source.slice(0, 2).toUpperCase();
}

export function UserMenu({ user }: { user: User }) {
  const { t, i18n } = useTranslation();
  const display = user.display_name?.trim() || user.username;

  return (
    <DropdownMenu.Root dir={localeMeta(i18n.language).dir} modal={false}>
      <DropdownMenu.Trigger asChild>
        <button type="button" className="ui-button ps-1 pe-2 py-1" aria-label={t("account.menu", { name: display })}>
          <span className="inline-flex size-7 items-center justify-center rounded-md bg-[var(--selected)] text-xs font-semibold" aria-hidden="true">
            {initialsFor(user)}
          </span>
          <span className="hidden max-w-[10rem] truncate sm:inline">{display}</span>
        </button>
      </DropdownMenu.Trigger>

      <DropdownMenu.Portal>
        <DropdownMenu.Content
          align="end"
          sideOffset={6}
          collisionPadding={8}
          className="ui-menu-surface w-52"
        >
          <DropdownMenu.Label className="px-3 py-2">
            <div className="truncate text-sm font-medium">{display}</div>
            <div className="truncate text-xs text-[var(--fg-muted)]">
              {t(user.role === "admin" ? "role.admin" : "role.viewer")}
            </div>
          </DropdownMenu.Label>
          <DropdownMenu.Separator className="border-t border-[var(--border)]" />
          <DropdownMenu.Item asChild className="ui-menu-item">
            <Link to="/admin/account">
              <IconUser size={16} aria-hidden="true" />
              {t("account.menuLabel")}
            </Link>
          </DropdownMenu.Item>
          <DropdownMenu.Item asChild className="ui-menu-item">
            <Link to="/admin/logout">
              <IconLogout size={16} aria-hidden="true" />
              {t("account.signOut")}
            </Link>
          </DropdownMenu.Item>
        </DropdownMenu.Content>
      </DropdownMenu.Portal>
    </DropdownMenu.Root>
  );
}
