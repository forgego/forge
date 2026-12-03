ALTER TABLE forge_sessions RENAME TO gosaz_sessions;
ALTER TABLE forge_rate_limits RENAME TO gosaz_rate_limits;
ALTER TABLE forge_admin_tokens RENAME TO gosaz_admin_tokens;
ALTER TABLE forge_admin_saved_views RENAME TO gosaz_admin_saved_views;
ALTER TABLE forge_admin_log RENAME TO gosaz_admin_log;
ALTER TABLE forge_saved_filters RENAME TO gosaz_saved_filters;

-- forge:down
ALTER TABLE gosaz_saved_filters RENAME TO forge_saved_filters;
ALTER TABLE gosaz_admin_log RENAME TO forge_admin_log;
ALTER TABLE gosaz_admin_saved_views RENAME TO forge_admin_saved_views;
ALTER TABLE gosaz_admin_tokens RENAME TO forge_admin_tokens;
ALTER TABLE gosaz_rate_limits RENAME TO forge_rate_limits;
ALTER TABLE gosaz_sessions RENAME TO forge_sessions;
