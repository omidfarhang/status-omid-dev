import type { ComponentPropsWithoutRef, ReactNode } from "react";

export function FilterBar({ children, end }: { children: ReactNode; end?: ReactNode }) {
  return (
    <div className="flex flex-wrap items-end justify-between gap-3">
      <div className="flex min-w-0 flex-wrap items-end gap-2">{children}</div>
      {end}
    </div>
  );
}

export function FilterSelect({ label, className, ...props }: ComponentPropsWithoutRef<"select"> & { label: string }) {
  return (
    <label className="min-w-0 max-w-full">
      <span className="mb-1 block text-xs text-[var(--fg-muted)]">{label}</span>
      <select {...props} className={`ui-field max-w-full ${className ?? ""}`} />
    </label>
  );
}
