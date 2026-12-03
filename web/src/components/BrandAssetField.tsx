import { useRef, useState } from "react";
import { api } from "@/lib/api";

const field =
  "mt-1 w-full rounded-md border px-3 py-2 text-sm outline-none focus:ring-2 focus:ring-[var(--accent)]";
const fieldStyle = {
  borderColor: "var(--border)",
  background: "var(--bg)",
  color: "var(--fg)",
} as const;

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
      setError(err instanceof Error ? err.message : "upload failed");
    } finally {
      setUploading(false);
      if (inputRef.current) inputRef.current.value = "";
    }
  }

  return (
    <div className="block text-sm">
      <span style={{ color: "var(--fg-muted)" }}>{label}</span>
      <div className="mt-1 flex flex-wrap items-center gap-2">
        <input
          className={`${field} mt-0 min-w-0 flex-1`}
          style={fieldStyle}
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
          className="rounded-md border px-3 py-2 text-sm disabled:opacity-60"
          style={{ borderColor: "var(--border)", color: "var(--fg)" }}
          onClick={() => inputRef.current?.click()}
        >
          {uploading ? "Uploading…" : "Upload"}
        </button>
      </div>
      {hint ? (
        <span className="mt-1 block text-xs" style={{ color: "var(--fg-muted)" }}>
          {hint}
        </span>
      ) : null}
      {error ? (
        <span className="mt-1 block text-xs" style={{ color: "var(--danger)" }}>
          {error}
        </span>
      ) : null}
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
