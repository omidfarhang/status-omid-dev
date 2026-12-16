import type { TFunction } from "i18next";
import { displayedIncidentSeverity, type Incident } from "@/lib/api";

export function incidentTitle(
  incident: Pick<Incident, "check_id" | "check_name" | "status" | "severity" | "peak_severity" | "failure_scope">,
  translate: TFunction,
  locale: string,
): string {
  const name = incident.check_name?.trim() || translate("common.check", { id: incident.check_id });
  const scope = incident.failure_scope;
  if (scope?.locations.length) {
    if (scope.assigned_count > 1 && scope.locations.length === scope.assigned_count) {
      return translate("incidentTitle.allLocations", { name });
    }
    const locations = new Intl.ListFormat(locale).format(scope.locations);
    return translate("incidentTitle.namedLocations", { name, locations });
  }
  return translate(`incidentTitle.${displayedIncidentSeverity(incident)}`, { name });
}
