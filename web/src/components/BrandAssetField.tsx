import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { FormField } from "@/components/FormField";
import { api } from "@/lib/api";

type Props = {
  label: string;
  value: string;
  onChange: (next: string) => void;
  placeholder?: string;
  disabled?: boolean;
  hint?: string;
  preview?: "logo" | "favicon";
};

export function BrandAssetField({
  label,
  value,
  onChange,
  placeholder = "https://… or /media/…",
  disabled,
  hint,
  preview = "logo",
}: Props) {
  const { t } = useTranslation();
  const inputRef = useRef<HTMLInputElement>(null);
  const [uploading, setUploading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function onFile(file: File | undefined) {
    if (!file || disabled) return;
    setUploading(true);
    setError(null);
    try {
      const { url } = await api.uploadMedia(file);
      onChange(url);
    } catch (err) {
      setError(err instanceof Error ? err.message : t("brandAsset.uploadFailed"));
    } finally {
      setUploading(false);
      if (inputRef.current) inputRef.current.value = "";
    }
  }

  return (
    <div className="block text-sm">
      <FormField label={label} hint={hint} error={error}>
        {(props) => (
      <div className="flex flex-wrap items-center gap-2">
        <input
          {...props}
          className="ui-field min-w-0 flex-1"
          value={value}
          onChange={(e) => onChange(e.target.value)}
          placeholder={placeholder}
          disabled={disabled || uploading}
        />
        <input
          ref={inputRef}
          type="file"
          accept="image/png,image/jpeg,image/webp,image/gif,image/svg+xml,image/x-icon,.ico"
          className="hidden"
          disabled={disabled || uploading}
          onChange={(e) => void onFile(e.target.files?.[0])}
        />
        <button
          type="button"
          disabled={disabled || uploading}
          className="ui-button"
          onClick={() => inputRef.current?.click()}
        >
          {t(uploading ? "brandAsset.uploading" : "brandAsset.upload")}
        </button>
      </div>
        )}
      </FormField>
      {value ? (
        <div className="mt-2">
          {preview === "favicon" ? (
            <img src={value} alt="" className="h-6 w-6 object-contain" />
          ) : (
            <img src={value} alt="" className="h-10 w-auto max-w-[12rem] object-contain" />
          )}
        </div>
      ) : null}
    </div>
  );
}
