export function relativeTime(iso?: string | null, locale?: string, timeZone?: string): { label: string; absolute: string } | null {
  if (!iso) return null;
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return null;
  const absolute = d.toLocaleString(locale, { timeZone });
  const diffSec = Math.round((Date.now() - d.getTime()) / 1000);
  const abs = Math.abs(diffSec);
  const rtf = new Intl.RelativeTimeFormat(locale, { numeric: "auto" });
  let label: string;
  if (abs < 60) label = rtf.format(-diffSec, "second");
  else if (abs < 3600) label = rtf.format(-Math.round(diffSec / 60), "minute");
  else if (abs < 86400) label = rtf.format(-Math.round(diffSec / 3600), "hour");
  else if (abs < 86400 * 30) label = rtf.format(-Math.round(diffSec / 86400), "day");
  else label = absolute;
  return { label, absolute };
}
