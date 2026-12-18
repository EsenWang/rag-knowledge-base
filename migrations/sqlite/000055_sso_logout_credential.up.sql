ALTER TABLE sso_sessions ADD COLUMN id_token_encrypted TEXT NOT NULL DEFAULT '';
-- Previous releases used revoked for ticket consumption. Restore live sessions only.
UPDATE sso_sessions SET revoked = FALSE WHERE EXISTS (SELECT 1 FROM auth_tokens WHERE auth_tokens.sso_session_id = sso_sessions.id AND auth_tokens.is_revoked = FALSE);
