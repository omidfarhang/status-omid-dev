import type { ReactNode } from "react";
import { Breadcrumb, type Crumb } from "@/components/Breadcrumb";

export function PageHeader({
  title,
  subtitle,
  action,
  crumbs,
}: {
  title: string;
  subtitle?: string;
  action?: ReactNode;
  crumbs?: Crumb[];
}) {
  return (
    <div className="space-y-3">
      {crumbs && crumbs.length > 0 ? <Breadcrumb items={crumbs} /> : null}
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-3xl font-semibold" style={{ fontFamily: "var(--font-display)" }}>
            {title}
          </h1>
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
