import { useId, type ReactNode } from "react";

type ControlProps = {
  id: string;
  required?: boolean;
  "aria-describedby"?: string;
  "aria-invalid"?: true;
};

export function FormField({
  label,
  hint,
  error,
  required,
  className,
  children,
}: {
  label: ReactNode;
  hint?: ReactNode;
  error?: ReactNode;
  required?: boolean;
  className?: string;
  children: (props: ControlProps) => ReactNode;
}) {
  const id = useId();
  const description = [hint ? `${id}-hint` : "", error ? `${id}-error` : ""].filter(Boolean).join(" ");
  return (
    <div className={`space-y-1 ${className ?? ""}`}>
      <label htmlFor={id} className="block text-sm font-medium">
        {label}
        {required ? <span aria-hidden="true" className="ms-1 text-[var(--fg-muted)]">*</span> : null}
      </label>
      {children({
        id,
        required,
        "aria-describedby": description || undefined,
        "aria-invalid": error ? true : undefined,
      })}
      {hint ? <p id={`${id}-hint`} className="text-xs text-[var(--fg-muted)]">{hint}</p> : null}
      {error ? <p id={`${id}-error`} className="text-xs text-[var(--danger)]">{error}</p> : null}
    </div>
  );
}
