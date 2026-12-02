ALTER TABLE forge_admin_saved_views ADD COLUMN search TEXT NOT NULL DEFAULT '';

-- forge:down
ALTER TABLE forge_admin_saved_views DROP COLUMN search;
