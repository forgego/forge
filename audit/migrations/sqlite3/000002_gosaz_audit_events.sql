ALTER TABLE forge_audit_events RENAME TO gosaz_audit_events;

-- forge:down
ALTER TABLE gosaz_audit_events RENAME TO forge_audit_events;
