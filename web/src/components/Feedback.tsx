import type { ReactNode } from "react";

const tones = {
  loading: "text-[var(--fg-muted)]",
  error: "text-[var(--danger)]",
  success: "text-[var(--ok)]",
};

export function Feedback({ children, kind, className }: {
  children: ReactNode;
  kind: keyof typeof tones;
  className?: string;
}) {
  return <p className={`text-sm ${tones[kind]} ${className ?? ""}`} role={kind === "error" ? "alert" : "status"}>{children}</p>;
}

export function EmptyState({ children, action, filtered = false, className }: {
  children: ReactNode;
  action?: ReactNode;
  filtered?: boolean;
  className?: string;
}) {
  return (
    <div className={`space-y-3 rounded-xl border border-[var(--border)] p-6 text-sm text-[var(--fg-muted)] ${filtered ? "" : "border-dashed"} ${className ?? ""}`}>
      {children}
      {action}
    </div>
  );
}
