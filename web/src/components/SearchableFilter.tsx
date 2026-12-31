import { useState } from "react";
import * as Menu from "@radix-ui/react-dropdown-menu";
import { localeMeta } from "@/i18n";
import { useTranslation } from "react-i18next";

export function SearchableFilter({ label, all, options, selected, onChange, singleSelect }: {
  label: string;
  all: string;
  options: { id: number; name: string }[];
  singleSelect?: boolean;
  selected: string[];
  onChange: (ids: string[]) => void;
}) {
  const { t, i18n } = useTranslation();
  const [search, setSearch] = useState("");
  const query = search.trim().toLowerCase();
  const matches = options.filter(({ name }) => name.toLowerCase().includes(query));
  const single = options.find(({ id }) => String(id) === selected[0]);
  const summary = !selected.length ? all : selected.length === 1 && single ? single.name :
    singleSelect ? `#${selected[0]}` : t("monitoring.selected", { count: selected.length });
  return (
    <Menu.Root modal={false} dir={localeMeta(i18n.language).dir} onOpenChange={() => setSearch("")}>
      <div className="min-w-0 max-w-full">
        <span className="mb-1 block text-xs text-[var(--fg-muted)]">{label}</span>
        <Menu.Trigger className="ui-field max-w-full truncate text-start" aria-label={label + ": " + summary}>
          {summary} ▾
        </Menu.Trigger>
      </div>
      <Menu.Portal>
        <Menu.Content className="ui-menu-surface w-72" align="start" sideOffset={4}>
          <input className="ui-field mx-2 my-1 w-[calc(100%-1rem)]" type="search" value={search}
            aria-label={t("monitoring.search")} placeholder={t("monitoring.search")}
            onChange={(event) => setSearch(event.target.value)}
            onKeyDown={(event) => {
              if (!["Escape", "Tab", "ArrowDown"].includes(event.key)) event.stopPropagation();
            }} />
          <Menu.CheckboxItem className="ui-menu-item" checked={!selected.length} onCheckedChange={() => onChange([])}>
            <span className="w-4"><Menu.ItemIndicator>✓</Menu.ItemIndicator></span>{all}
          </Menu.CheckboxItem>
          <div className="max-h-64 overflow-y-auto">
            {matches.map(({ id, name }) => {
              const value = String(id);
              return (
                <Menu.CheckboxItem key={id} checked={selected.includes(value)} className="ui-menu-item"
                  onSelect={(event) => { if (!singleSelect) event.preventDefault(); }}
                  onCheckedChange={(checked) => onChange(singleSelect ? [value] : checked ? [...selected, value] : selected.filter((entry) => entry !== value))}>
                  <span className="w-4 shrink-0"><Menu.ItemIndicator>✓</Menu.ItemIndicator></span>
                  <span className="break-all">{name}</span>
                </Menu.CheckboxItem>
              );
            })}
            {!matches.length && <p className="px-3 py-2 text-sm text-[var(--fg-muted)]">{t("monitoring.noMatches")}</p>}
          </div>
        </Menu.Content>
      </Menu.Portal>
    </Menu.Root>
  );
}
