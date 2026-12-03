import i18n from "i18next";
import { initReactI18next } from "react-i18next";
import en from "@/locales/en.json";
import fa from "@/locales/fa.json";

export const LOCALES = [
  { code: "en", label: "English", dir: "ltr" as const },
  { code: "fa", label: "فارسی", dir: "rtl" as const },
] as const;

export type LocaleCode = (typeof LOCALES)[number]["code"];

export const LOCALE_STORAGE_KEY = "status_locale";

export function isLocaleCode(value: string | null | undefined): value is LocaleCode {
  return LOCALES.some((l) => l.code === value);
}

export function localeMeta(code: string) {
  return LOCALES.find((l) => l.code === code) ?? LOCALES[0];
}

export function applyDocumentLocale(code: string) {
  const meta = localeMeta(code);
  document.documentElement.lang = meta.code;
  document.documentElement.dir = meta.dir;
}

function detectLocale(): LocaleCode {
  try {
    const stored = localStorage.getItem(LOCALE_STORAGE_KEY);
    if (isLocaleCode(stored)) return stored;
  } catch {
    /* ignore */
  }
  const nav = typeof navigator !== "undefined" ? navigator.language : "en";
  if (nav.toLowerCase().startsWith("fa")) return "fa";
  return "en";
}

const initial = detectLocale();
applyDocumentLocale(initial);

void i18n.use(initReactI18next).init({
  resources: {
    en: { translation: en },
    fa: { translation: fa },
  },
  lng: initial,
  fallbackLng: "en",
  interpolation: { escapeValue: false },
});

i18n.on("languageChanged", (lng) => {
  applyDocumentLocale(lng);
  try {
    localStorage.setItem(LOCALE_STORAGE_KEY, lng);
  } catch {
    /* ignore */
  }
});

export default i18n;
