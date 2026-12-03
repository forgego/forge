ALTER TABLE forge_audit_events RENAME TO gosaz_audit_events;
ALTER INDEX forge_audit_events_target_idx RENAME TO gosaz_audit_events_target_idx;

-- forge:down
ALTER INDEX gosaz_audit_events_target_idx RENAME TO forge_audit_events_target_idx;
ALTER TABLE gosaz_audit_events RENAME TO forge_audit_events;
