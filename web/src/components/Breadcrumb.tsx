import { Link } from "react-router-dom";
import { useTranslation } from "react-i18next";

export type Crumb = {
  label: string;
  to?: string;
};

export function Breadcrumb({ items }: { items: Crumb[] }) {
  const { t } = useTranslation();
  if (items.length === 0) return null;

  return (
    <nav aria-label={t("breadcrumb.aria")}>
      <ol className="flex flex-wrap items-center gap-1.5 text-sm" style={{ color: "var(--fg-muted)" }}>
        {items.map((item, i) => {
          const last = i === items.length - 1;
          return (
            <li key={`${item.label}-${i}`} className="inline-flex items-center gap-1.5">
              {i > 0 ? (
                <span aria-hidden className="select-none opacity-50">
                  /
                </span>
              ) : null}
              {item.to && !last ? (
                <Link to={item.to} className="underline-offset-2 hover:underline">
                  {item.label}
                </Link>
              ) : (
                <span
                  className={last ? "font-medium" : undefined}
                  style={last ? { color: "var(--fg)" } : undefined}
                  aria-current={last ? "page" : undefined}
                >
                  {item.label}
                </span>
              )}
            </li>
          );
        })}
      </ol>
    </nav>
  );
}
