ALTER TABLE gosaz_admin_saved_views ADD COLUMN search TEXT NOT NULL DEFAULT '';

-- gosaz:down
ALTER TABLE gosaz_admin_saved_views DROP COLUMN search;
