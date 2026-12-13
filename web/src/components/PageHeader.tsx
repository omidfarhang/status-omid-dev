import type { ReactNode } from "react";
import { Breadcrumb, type Crumb } from "@/components/Breadcrumb";

export function PageHeader({
  title,
  subtitle,
  status,
  action,
  crumbs,
}: {
  title: string;
  subtitle?: string;
  status?: ReactNode;
  action?: ReactNode;
  crumbs?: Crumb[];
}) {
  return (
    <div className="space-y-3">
      {crumbs && crumbs.length > 0 ? <Breadcrumb items={crumbs} /> : null}
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
            <h1 className="text-page font-semibold" tabIndex={-1}>
              {title}
            </h1>
            {status}
          </div>
          {subtitle ? (
            <p className="mt-1" style={{ color: "var(--fg-muted)" }}>
              {subtitle}
            </p>
          ) : null}
        </div>
        {action}
      </div>
    </div>
  );
}
