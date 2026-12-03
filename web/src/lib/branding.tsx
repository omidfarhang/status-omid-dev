import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from "react";
import { useTranslation } from "react-i18next";
import { api, type InstanceBranding } from "@/lib/api";

type BrandingContextValue = {
  branding: InstanceBranding;
  brandLabel: string;
  refresh: () => Promise<void>;
  setBranding: (next: InstanceBranding) => void;
};

const BrandingContext = createContext<BrandingContextValue | null>(null);

const empty: InstanceBranding = { brand_name: "", logo_url: "", favicon_url: "" };

export function BrandingProvider({ children }: { children: ReactNode }) {
  const { t } = useTranslation();
  const [branding, setBranding] = useState<InstanceBranding>(empty);

  const refresh = useCallback(async () => {
    try {
      const next = await api.publicBranding();
      setBranding({
        brand_name: next.brand_name ?? "",
        logo_url: next.logo_url ?? "",
        favicon_url: next.favicon_url ?? "",
      });
    } catch {
      /* keep previous / empty */
    }
  }, []);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  const brandLabel = branding.brand_name.trim() || t("brand");

  const value = useMemo(
    () => ({ branding, brandLabel, refresh, setBranding }),
    [branding, brandLabel, refresh],
  );

  return <BrandingContext.Provider value={value}>{children}</BrandingContext.Provider>;
}

export function useBranding(): BrandingContextValue {
  const ctx = useContext(BrandingContext);
  if (!ctx) {
    throw new Error("useBranding must be used within BrandingProvider");
  }
  return ctx;
}

/** Apply instance favicon (or an override) to document head. */
export function useFavicon(href?: string | null, opts?: { enabled?: boolean }) {
  const { branding } = useBranding();
  const enabled = opts?.enabled !== false;
  const url = (href && href.trim()) || branding.favicon_url.trim() || "";

  useEffect(() => {
    if (!enabled) return;
    const existing = document.querySelector<HTMLLinkElement>("link[data-instance-favicon]");
    if (!url) {
      existing?.remove();
      return;
    }
    const link = existing ?? document.createElement("link");
    link.rel = "icon";
    link.href = url;
    link.dataset.instanceFavicon = "1";
    if (!existing) document.head.appendChild(link);
  }, [url, enabled]);
}

/** Set document.title to `section · brand` (or just brand when section empty). */
export function useDocumentTitle(section?: string | null) {
  const { brandLabel } = useBranding();
  useEffect(() => {
    const part = section?.trim();
    document.title = part ? `${part} · ${brandLabel}` : brandLabel;
  }, [section, brandLabel]);
}
