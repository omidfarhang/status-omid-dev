import { useEffect, useMemo, useState, type FormEvent } from "react";
import { useTranslation } from "react-i18next";
import { Link, Navigate, useOutletContext } from "react-router-dom";
import { BrandAssetField } from "@/components/BrandAssetField";
import { PageHeader } from "@/components/PageHeader";
import { api, type SSOConfig } from "@/lib/api";
import { useBranding } from "@/lib/branding";

const fieldClass = "mt-1 w-full rounded-md border px-3 py-2";
const fieldStyle = { borderColor: "var(--border)", background: "var(--bg)", color: "var(--fg)" };

const SECRET_PLACEHOLDER = "********";

function trimSlash(url: string): string {
  return url.replace(/\/+$/, "");
}

function isAbsoluteHttpUrl(value: string): boolean {
  const v = value.trim();
  if (!v) return false;
  try {
    const u = new URL(v);
    return u.protocol === "http:" || u.protocol === "https:";
  } catch {
    return false;
  }
}

function CopyRow({
  label,
  value,
  disabled,
}: {
  label: string;
  value: string;
  disabled?: boolean;
}) {
  const { t } = useTranslation();
  const [copied, setCopied] = useState(false);

  async function onCopy() {
    if (!value || disabled) return;
    try {
      await navigator.clipboard.writeText(value);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 2000);
    } catch {
      /* ignore */
    }
  }

  return (
    <div className="text-xs" style={{ color: "var(--fg-muted)" }}>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span>{label}</span>
        <button
          type="button"
          disabled={!value || disabled}
          className="text-xs hover:underline disabled:opacity-50 disabled:no-underline"
          style={{ color: "var(--accent)" }}
          onClick={() => void onCopy()}
        >
          {copied ? t("settings.copy.copied") : t("settings.copy.copy")}
        </button>
      </div>
      <code
        className="mt-1 block break-all rounded-md border px-2 py-1.5"
        style={{ borderColor: "var(--border)", background: "var(--bg)", color: "var(--fg)" }}
      >
        {value || "—"}
      </code>
    </div>
  );
}

export function SettingsPage() {
  const { t } = useTranslation();
  const { isAdmin } = useOutletContext<{ isAdmin: boolean }>();
  const { setBranding, refresh: refreshBranding } = useBranding();

  const [settings, setSettings] = useState<Record<string, string> | null>(null);
  const [settingsLoading, setSettingsLoading] = useState(true);
  const [publicURL, setPublicURL] = useState("");
  const [retentionDays, setRetentionDays] = useState("30");
  const [brandName, setBrandName] = useState("");
  const [logoURL, setLogoURL] = useState("");
  const [faviconURL, setFaviconURL] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);
  const [generalDirty, setGeneralDirty] = useState(false);

  const [sso, setSso] = useState<SSOConfig | null>(null);
  const [ssoLoading, setSsoLoading] = useState(true);
  const [ssoError, setSsoError] = useState<string | null>(null);
  const [ssoSaving, setSsoSaving] = useState(false);
  const [ssoSaved, setSsoSaved] = useState(false);
  const [ssoDirty, setSsoDirty] = useState(false);

  useEffect(() => {
    if (!isAdmin) return;
    setSettingsLoading(true);
    api
      .settings()
      .then((s) => {
        setSettings(s);
        setPublicURL(s.public_url ?? "");
        setRetentionDays(s.retention_days ?? "30");
        setBrandName(s.brand_name ?? "");
        setLogoURL(s.logo_url ?? "");
        setFaviconURL(s.favicon_url ?? "");
        setGeneralDirty(false);
        setError(null);
      })
      .catch((e: Error) => setError(e.message))
      .finally(() => setSettingsLoading(false));

    setSsoLoading(true);
    api
      .getSSOConfig()
      .then((cfg) => {
        setSso(cfg);
        setSsoDirty(false);
        setSsoError(null);
      })
      .catch((e: Error) => setSsoError(e.message))
      .finally(() => setSsoLoading(false));
  }, [isAdmin]);

  const baseURL = useMemo(() => trimSlash(publicURL.trim()), [publicURL]);
  const publicURLValid = publicURL.trim() === "" || isAbsoluteHttpUrl(publicURL);
  const oidcRedirect = baseURL && isAbsoluteHttpUrl(publicURL) ? `${baseURL}/api/auth/oidc/callback` : "";
  const samlAcs = baseURL && isAbsoluteHttpUrl(publicURL) ? `${baseURL}/api/auth/saml/acs` : "";
  const samlMeta = baseURL && isAbsoluteHttpUrl(publicURL) ? `${baseURL}/api/auth/saml/metadata` : "";

  if (!isAdmin) {
    return <Navigate to="/admin/account" replace />;
  }

  function markGeneralDirty() {
    setSaved(false);
    setGeneralDirty(true);
  }

  function markSsoDirty() {
    setSsoSaved(false);
    setSsoDirty(true);
  }

  function patchSso(next: SSOConfig) {
    markSsoDirty();
    setSso(next);
  }

  function validateSSO(cfg: SSOConfig): string | null {
    if (!cfg.local_login_enabled && !cfg.oidc.enabled && !cfg.saml.enabled) {
      return t("settings.sso.errNoLoginMethod");
    }
    if (cfg.oidc.enabled) {
      if (!cfg.oidc.issuer.trim() || !cfg.oidc.client_id.trim()) {
        return t("settings.sso.errOidcRequired");
      }
      const secret = cfg.oidc.client_secret.trim();
      if (!secret) {
        return t("settings.sso.errOidcSecret");
      }
    }
    if (cfg.saml.enabled) {
      if (!cfg.saml.idp_metadata_url.trim() && !cfg.saml.idp_metadata_xml.trim()) {
        return t("settings.sso.errSamlMetadata");
      }
    }
    return null;
  }

  async function onSaveSettings(e: FormEvent) {
    e.preventDefault();
    setSaving(true);
    setError(null);
    setSaved(false);
    const trimmedURL = publicURL.trim();
    if (trimmedURL && !isAbsoluteHttpUrl(trimmedURL)) {
      setError(t("settings.general.errPublicUrl"));
      setSaving(false);
      return;
    }
    const days = Number.parseInt(retentionDays, 10);
    if (!Number.isFinite(days) || days < 1) {
      setError(t("settings.general.errRetention"));
      setSaving(false);
      return;
    }
    try {
      const next = await api.patchSettings({
        public_url: trimmedURL,
        retention_days: days,
        brand_name: brandName,
        logo_url: logoURL,
        favicon_url: faviconURL,
      });
      setSettings(next);
      setPublicURL(next.public_url ?? trimmedURL);
      setRetentionDays(next.retention_days ?? String(days));
      setBrandName(next.brand_name ?? brandName);
      setLogoURL(next.logo_url ?? logoURL);
      setFaviconURL(next.favicon_url ?? faviconURL);
      setBranding({
        brand_name: next.brand_name ?? "",
        logo_url: next.logo_url ?? "",
        favicon_url: next.favicon_url ?? "",
      });
      await refreshBranding();
      setGeneralDirty(false);
      setSaved(true);
    } catch (err) {
      setError(err instanceof Error ? err.message : t("settings.general.saveFailed"));
    } finally {
      setSaving(false);
    }
  }

  async function onSaveSSO(e: FormEvent) {
    e.preventDefault();
    if (!sso) return;
    const validation = validateSSO(sso);
    if (validation) {
      setSsoError(validation);
      return;
    }
    setSsoSaving(true);
    setSsoError(null);
    setSsoSaved(false);
    try {
      const next = await api.putSSOConfig(sso);
      setSso(next);
      setSsoDirty(false);
      setSsoSaved(true);
    } catch (err) {
      setSsoError(err instanceof Error ? err.message : t("settings.sso.saveFailed"));
    } finally {
      setSsoSaving(false);
    }
  }

  return (
    <div className="space-y-6">
      <PageHeader
        title={t("settings.title")}
        subtitle={t("settings.subtitle")}
        action={
          <Link
            to="/"
            className="text-sm underline-offset-2 hover:underline"
            style={{ color: "var(--fg-muted)" }}
          >
            {t("settings.viewPublic")}
          </Link>
        }
      />

      <form
        className="space-y-4 rounded-2xl border p-6"
        style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
        onSubmit={(e) => void onSaveSettings(e)}
      >
        <h2 className="text-lg font-semibold" style={{ fontFamily: "var(--font-display)" }}>
          {t("settings.general.title")}
        </h2>
        {settingsLoading ? (
          <p style={{ color: "var(--fg-muted)" }}>{t("settings.loading")}</p>
        ) : (
          <>
            <label className="block text-sm">
              <span style={{ color: "var(--fg-muted)" }}>{t("settings.general.publicUrl")}</span>
              <input
                className={fieldClass}
                style={fieldStyle}
                type="url"
                inputMode="url"
                autoComplete="url"
                value={publicURL}
                onChange={(e) => {
                  markGeneralDirty();
                  setPublicURL(e.target.value);
                }}
                placeholder="https://status.example.com"
              />
              <span className="mt-1 block text-xs" style={{ color: "var(--fg-muted)" }}>
                {t("settings.general.publicUrlHint")}
              </span>
              {!publicURLValid ? (
                <span className="mt-1 block text-xs" style={{ color: "var(--danger)" }}>
                  {t("settings.general.errPublicUrl")}
                </span>
              ) : null}
            </label>
            <label className="block text-sm">
              <span style={{ color: "var(--fg-muted)" }}>{t("settings.general.retention")}</span>
              <input
                className={fieldClass}
                style={fieldStyle}
                type="number"
                min={1}
                value={retentionDays}
                onChange={(e) => {
                  markGeneralDirty();
                  setRetentionDays(e.target.value);
                }}
              />
              <span className="mt-1 block text-xs" style={{ color: "var(--fg-muted)" }}>
                {t("settings.general.retentionHint")}
              </span>
            </label>
            <div
              className="rounded-xl border border-dashed px-4 py-3 text-sm"
              style={{ borderColor: "var(--border)" }}
            >
              <div className="text-xs uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
                {t("settings.general.agentRetention")}
              </div>
              <div className="mt-1 font-medium">{settings?.agent_retention || "24h"}</div>
              <p className="mt-1 text-xs" style={{ color: "var(--fg-muted)" }}>
                {t("settings.general.agentRetentionHint")}
              </p>
            </div>

            <div className="space-y-4 border-t pt-4" style={{ borderColor: "var(--border)" }}>
              <h3 className="text-base font-semibold" style={{ fontFamily: "var(--font-display)" }}>
                {t("settings.branding.title")}
              </h3>
              <p className="text-sm" style={{ color: "var(--fg-muted)" }}>
                {t("settings.branding.subtitle")}
              </p>
              <label className="block text-sm">
                <span style={{ color: "var(--fg-muted)" }}>{t("settings.branding.brandName")}</span>
                <input
                  className={fieldClass}
                  style={fieldStyle}
                  value={brandName}
                  onChange={(e) => {
                    markGeneralDirty();
                    setBrandName(e.target.value);
                  }}
                  placeholder="Status"
                />
              </label>
              <BrandAssetField
                label={t("settings.branding.logo")}
                value={logoURL}
                onChange={(v) => {
                  markGeneralDirty();
                  setLogoURL(v);
                }}
                hint={t("settings.branding.logoHint")}
                preview="logo"
              />
              <BrandAssetField
                label={t("settings.branding.favicon")}
                value={faviconURL}
                onChange={(v) => {
                  markGeneralDirty();
                  setFaviconURL(v);
                }}
                hint={t("settings.branding.faviconHint")}
                preview="favicon"
              />
            </div>

            {error ? <p style={{ color: "var(--danger)" }}>{error}</p> : null}
            <div className="flex flex-wrap items-center gap-3">
              <button
                type="submit"
                disabled={saving || !generalDirty || !publicURLValid}
                className="rounded-md px-4 py-2 text-sm font-medium disabled:opacity-60"
                style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
              >
                {saving ? t("settings.saving") : t("settings.general.save")}
              </button>
              {saved ? (
                <span className="text-sm" style={{ color: "var(--ok)" }}>
                  {t("settings.saved")}
                </span>
              ) : generalDirty ? (
                <span className="text-sm" style={{ color: "var(--fg-muted)" }}>
                  {t("settings.unsaved")}
                </span>
              ) : null}
            </div>
          </>
        )}
      </form>

      <form
        className="space-y-4 rounded-2xl border p-6"
        style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
        onSubmit={(e) => void onSaveSSO(e)}
      >
        <div>
          <h2 className="text-lg font-semibold" style={{ fontFamily: "var(--font-display)" }}>
            {t("settings.sso.title")}
          </h2>
          <p className="mt-1 text-sm" style={{ color: "var(--fg-muted)" }}>
            {t("settings.sso.subtitle")}
          </p>
          <p className="mt-1 text-xs" style={{ color: "var(--fg-muted)" }}>
            {t("settings.sso.passkeyHint")}
          </p>
        </div>

        {ssoLoading ? (
          <p style={{ color: "var(--fg-muted)" }}>{t("settings.loading")}</p>
        ) : sso ? (
          <>
            {!publicURL.trim() || !isAbsoluteHttpUrl(publicURL) ? (
              <div
                className="rounded-xl border px-4 py-3 text-sm"
                style={{
                  borderColor: "color-mix(in oklab, var(--warn) 40%, var(--border))",
                  background: "color-mix(in oklab, var(--warn) 10%, transparent)",
                  color: "var(--fg)",
                }}
              >
                {t("settings.sso.publicUrlWarning")}
              </div>
            ) : null}

            <label className="flex items-center gap-2 text-sm">
              <input
                type="checkbox"
                checked={sso.local_login_enabled}
                onChange={(e) =>
                  patchSso({ ...sso, local_login_enabled: e.target.checked })
                }
              />
              {t("settings.sso.localLogin")}
            </label>
            <label className="block text-sm">
              <span style={{ color: "var(--fg-muted)" }}>{t("settings.sso.defaultRole")}</span>
              <select
                className={fieldClass}
                style={fieldStyle}
                value={sso.default_role}
                onChange={(e) => patchSso({ ...sso, default_role: e.target.value })}
              >
                <option value="viewer">{t("role.viewer")}</option>
                <option value="admin">{t("role.admin")}</option>
              </select>
            </label>

            <div
              className="space-y-3 rounded-xl border p-4"
              style={{
                borderColor: "var(--border)",
                opacity: sso.oidc.enabled ? 1 : 0.85,
              }}
            >
              <label className="flex items-center gap-2 text-sm font-medium">
                <input
                  type="checkbox"
                  checked={sso.oidc.enabled}
                  onChange={(e) =>
                    patchSso({ ...sso, oidc: { ...sso.oidc, enabled: e.target.checked } })
                  }
                />
                {t("settings.sso.oidcTitle")}
              </label>
              {sso.oidc.enabled ? (
                <>
                  <div
                    className="rounded-md px-3 py-2 text-xs"
                    style={{
                      background: "color-mix(in oklab, var(--accent) 12%, transparent)",
                      color: "var(--fg)",
                    }}
                  >
                    {t("settings.sso.oidcEnabledBanner")}
                  </div>
                  <label className="block text-sm">
                    <span style={{ color: "var(--fg-muted)" }}>{t("settings.sso.issuer")}</span>
                    <input
                      className={fieldClass}
                      style={fieldStyle}
                      type="url"
                      inputMode="url"
                      autoComplete="url"
                      value={sso.oidc.issuer}
                      onChange={(e) =>
                        patchSso({ ...sso, oidc: { ...sso.oidc, issuer: e.target.value } })
                      }
                      placeholder="https://accounts.example.com"
                    />
                  </label>
                  <label className="block text-sm">
                    <span style={{ color: "var(--fg-muted)" }}>{t("settings.sso.clientId")}</span>
                    <input
                      className={fieldClass}
                      style={fieldStyle}
                      value={sso.oidc.client_id}
                      onChange={(e) =>
                        patchSso({ ...sso, oidc: { ...sso.oidc, client_id: e.target.value } })
                      }
                    />
                  </label>
                  <label className="block text-sm">
                    <span style={{ color: "var(--fg-muted)" }}>{t("settings.sso.clientSecret")}</span>
                    <input
                      className={fieldClass}
                      style={fieldStyle}
                      type="password"
                      value={sso.oidc.client_secret}
                      onChange={(e) =>
                        patchSso({
                          ...sso,
                          oidc: { ...sso.oidc, client_secret: e.target.value },
                        })
                      }
                      placeholder={
                        sso.oidc.client_secret === SECRET_PLACEHOLDER
                          ? t("settings.sso.secretOnFile")
                          : t("settings.sso.secretPlaceholder")
                      }
                    />
                    {sso.oidc.client_secret === SECRET_PLACEHOLDER ? (
                      <span className="mt-1 block text-xs" style={{ color: "var(--fg-muted)" }}>
                        {t("settings.sso.secretHint")}
                      </span>
                    ) : null}
                  </label>
                  <CopyRow label={t("settings.sso.redirectUri")} value={oidcRedirect} />
                </>
              ) : (
                <p className="text-xs" style={{ color: "var(--fg-muted)" }}>
                  {t("settings.sso.enableToConfigure")}
                </p>
              )}
            </div>

            <div
              className="space-y-3 rounded-xl border p-4"
              style={{
                borderColor: "var(--border)",
                opacity: sso.saml.enabled ? 1 : 0.85,
              }}
            >
              <label className="flex items-center gap-2 text-sm font-medium">
                <input
                  type="checkbox"
                  checked={sso.saml.enabled}
                  onChange={(e) =>
                    patchSso({ ...sso, saml: { ...sso.saml, enabled: e.target.checked } })
                  }
                />
                {t("settings.sso.samlTitle")}
              </label>
              {sso.saml.enabled ? (
                <>
                  <div
                    className="rounded-md px-3 py-2 text-xs"
                    style={{
                      background: "color-mix(in oklab, var(--accent) 12%, transparent)",
                      color: "var(--fg)",
                    }}
                  >
                    {t("settings.sso.samlEnabledBanner")}
                  </div>
                  <label className="block text-sm">
                    <span style={{ color: "var(--fg-muted)" }}>
                      {t("settings.sso.idpMetadataUrl")}
                    </span>
                    <input
                      className={fieldClass}
                      style={fieldStyle}
                      type="url"
                      inputMode="url"
                      value={sso.saml.idp_metadata_url}
                      onChange={(e) =>
                        patchSso({
                          ...sso,
                          saml: { ...sso.saml, idp_metadata_url: e.target.value },
                        })
                      }
                    />
                  </label>
                  <details className="text-sm">
                    <summary className="cursor-pointer" style={{ color: "var(--fg-muted)" }}>
                      {t("settings.sso.idpMetadataXml")}
                    </summary>
                    <textarea
                      className={`${fieldClass} mt-2`}
                      style={fieldStyle}
                      rows={4}
                      value={sso.saml.idp_metadata_xml}
                      onChange={(e) =>
                        patchSso({
                          ...sso,
                          saml: { ...sso.saml, idp_metadata_xml: e.target.value },
                        })
                      }
                    />
                  </details>
                  <label className="block text-sm">
                    <span style={{ color: "var(--fg-muted)" }}>{t("settings.sso.spEntityId")}</span>
                    <input
                      className={fieldClass}
                      style={fieldStyle}
                      value={sso.saml.sp_entity_id}
                      onChange={(e) =>
                        patchSso({
                          ...sso,
                          saml: { ...sso.saml, sp_entity_id: e.target.value },
                        })
                      }
                      placeholder={t("settings.sso.spEntityIdPlaceholder")}
                    />
                  </label>
                  <div className="space-y-2">
                    <CopyRow label={t("settings.sso.acsUrl")} value={samlAcs} />
                    <CopyRow label={t("settings.sso.metadataUrl")} value={samlMeta} />
                  </div>
                </>
              ) : (
                <p className="text-xs" style={{ color: "var(--fg-muted)" }}>
                  {t("settings.sso.enableToConfigure")}
                </p>
              )}
            </div>

            {ssoError ? <p style={{ color: "var(--danger)" }}>{ssoError}</p> : null}
            <div className="flex flex-wrap items-center gap-3">
              <button
                type="submit"
                disabled={ssoSaving || !ssoDirty}
                className="rounded-md px-4 py-2 text-sm font-medium disabled:opacity-60"
                style={{ background: "var(--accent)", color: "var(--accent-fg)" }}
              >
                {ssoSaving ? t("settings.saving") : t("settings.sso.save")}
              </button>
              {ssoSaved ? (
                <span className="text-sm" style={{ color: "var(--ok)" }}>
                  {t("settings.saved")}
                </span>
              ) : ssoDirty ? (
                <span className="text-sm" style={{ color: "var(--fg-muted)" }}>
                  {t("settings.unsaved")}
                </span>
              ) : null}
            </div>
          </>
        ) : (
          <p style={{ color: "var(--danger)" }}>
            {ssoError || t("settings.sso.loadFailed")}
          </p>
        )}
      </form>
    </div>
  );
}
