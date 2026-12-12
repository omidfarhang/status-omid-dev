ALTER TABLE incident_updates ADD COLUMN automatic BOOLEAN NOT NULL DEFAULT FALSE;

UPDATE incident_updates
SET automatic = TRUE
WHERE severity IS NOT NULL
   OR (status = 'investigating' AND id IN (
       SELECT MIN(id) FROM incident_updates GROUP BY incident_id
   ) AND message = (SELECT summary FROM incidents WHERE incidents.id = incident_updates.incident_id))
   OR (status = 'resolved' AND message = 'Check recovered' AND EXISTS (
       SELECT 1 FROM incidents WHERE incidents.id = incident_updates.incident_id AND incidents.resolved_at IS NOT NULL
   ));
