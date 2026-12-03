import { useTranslation } from "react-i18next";
import { LOCALES, type LocaleCode } from "@/i18n";

type Props = {
  compact?: boolean;
};

export function LocaleSwitcher({ compact }: Props) {
  const { i18n, t } = useTranslation();
  const current = (LOCALES.some((l) => l.code === i18n.language) ? i18n.language : "en") as LocaleCode;

  return (
    <label className="inline-flex items-center gap-1.5 text-xs" style={{ color: "var(--fg-muted)" }}>
      {compact ? null : <span className="sr-only">{t("locale.label")}</span>}
      <select
        className="rounded-md border px-2 py-1.5 text-xs"
        style={{ borderColor: "var(--border)", background: "var(--bg)", color: "var(--fg)" }}
        aria-label={t("locale.label")}
        value={current}
        onChange={(e) => void i18n.changeLanguage(e.target.value)}
      >
        {LOCALES.map((l) => (
          <option key={l.code} value={l.code}>
            {t(`locale.${l.code}`)}
          </option>
        ))}
      </select>
    </label>
  );
}
