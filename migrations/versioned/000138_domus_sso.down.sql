DROP INDEX idx_auth_tokens_sso_session;
ALTER TABLE auth_tokens DROP COLUMN sso_session_id;
DROP TABLE sso_logouts;
DROP TABLE sso_sessions;
DROP TABLE sso_flows;
DROP TABLE sso_bindings;
