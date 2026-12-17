CREATE TABLE sso_bindings (
    issuer TEXT NOT NULL, subject TEXT NOT NULL, local_user_id VARCHAR(36) NOT NULL UNIQUE,
    qunl_origin TEXT NOT NULL, qunl_user_id TEXT NOT NULL,
    PRIMARY KEY (issuer, subject), UNIQUE (qunl_origin, qunl_user_id)
);
CREATE TABLE sso_flows (
    state TEXT PRIMARY KEY, browser_hash TEXT NOT NULL, nonce TEXT NOT NULL,
    verifier TEXT NOT NULL, client_id TEXT NOT NULL, issuer TEXT NOT NULL,
    reauth BOOLEAN NOT NULL, consent BOOLEAN NOT NULL, interactive BOOLEAN NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX idx_sso_flows_expiry ON sso_flows(expires_at);
CREATE TABLE sso_sessions (
    id VARCHAR(36) PRIMARY KEY, issuer TEXT NOT NULL, client_id TEXT NOT NULL,
    sid TEXT NOT NULL, subject TEXT NOT NULL, user_id VARCHAR(36) NOT NULL,
    ticket_hash TEXT UNIQUE, ticket_until TIMESTAMPTZ NOT NULL, revoked BOOLEAN NOT NULL DEFAULT FALSE
);
CREATE INDEX idx_sso_sessions_sid ON sso_sessions(issuer,client_id,sid);
CREATE TABLE sso_logouts (
    issuer TEXT NOT NULL, client_id TEXT NOT NULL, jti TEXT NOT NULL, sid TEXT NOT NULL,
    processed_at TIMESTAMPTZ NOT NULL, PRIMARY KEY (issuer,client_id,jti)
);
CREATE INDEX idx_sso_logouts_sid ON sso_logouts(issuer,client_id,sid);
ALTER TABLE auth_tokens ADD COLUMN sso_session_id VARCHAR(36);
CREATE INDEX idx_auth_tokens_sso_session ON auth_tokens(sso_session_id);
