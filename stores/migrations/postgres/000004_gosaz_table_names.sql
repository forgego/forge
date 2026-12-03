ALTER TABLE forge_sessions RENAME TO gosaz_sessions;
ALTER INDEX forge_sessions_expires_at_idx RENAME TO gosaz_sessions_expires_at_idx;

ALTER TABLE forge_rate_limits RENAME TO gosaz_rate_limits;
ALTER INDEX forge_rate_limits_reset_at_idx RENAME TO gosaz_rate_limits_reset_at_idx;

ALTER TABLE forge_admin_tokens RENAME TO gosaz_admin_tokens;
ALTER INDEX forge_admin_tokens_expires_at_idx RENAME TO gosaz_admin_tokens_expires_at_idx;

ALTER TABLE forge_admin_saved_views RENAME TO gosaz_admin_saved_views;
ALTER TABLE gosaz_admin_saved_views RENAME CONSTRAINT forge_admin_saved_views_name_key TO gosaz_admin_saved_views_name_key;

ALTER TABLE forge_admin_log RENAME TO gosaz_admin_log;
ALTER INDEX forge_admin_log_object_idx RENAME TO gosaz_admin_log_object_idx;

ALTER TABLE forge_saved_filters RENAME TO gosaz_saved_filters;
ALTER INDEX forge_saved_filters_owner_idx RENAME TO gosaz_saved_filters_owner_idx;

-- forge:down
ALTER INDEX gosaz_saved_filters_owner_idx RENAME TO forge_saved_filters_owner_idx;
ALTER TABLE gosaz_saved_filters RENAME TO forge_saved_filters;

ALTER INDEX gosaz_admin_log_object_idx RENAME TO forge_admin_log_object_idx;
ALTER TABLE gosaz_admin_log RENAME TO forge_admin_log;

ALTER TABLE gosaz_admin_saved_views RENAME CONSTRAINT gosaz_admin_saved_views_name_key TO forge_admin_saved_views_name_key;
ALTER TABLE gosaz_admin_saved_views RENAME TO forge_admin_saved_views;

ALTER INDEX gosaz_admin_tokens_expires_at_idx RENAME TO forge_admin_tokens_expires_at_idx;
ALTER TABLE gosaz_admin_tokens RENAME TO forge_admin_tokens;

ALTER INDEX gosaz_rate_limits_reset_at_idx RENAME TO forge_rate_limits_reset_at_idx;
ALTER TABLE gosaz_rate_limits RENAME TO forge_rate_limits;

ALTER INDEX gosaz_sessions_expires_at_idx RENAME TO forge_sessions_expires_at_idx;
ALTER TABLE gosaz_sessions RENAME TO forge_sessions;
