-- SQLite cannot drop NOT NULL constraints in place. Rebuild the table while
-- preserving old QUNL values as nullable audit columns and remove the old
-- QUNL uniqueness requirement.
ALTER TABLE sso_bindings RENAME TO sso_bindings_legacy;
CREATE TABLE sso_bindings (
    issuer TEXT NOT NULL,
    subject TEXT NOT NULL,
    local_user_id VARCHAR(36) NOT NULL UNIQUE,
    qunl_origin TEXT,
    qunl_user_id TEXT,
    PRIMARY KEY (issuer, subject)
);
INSERT INTO sso_bindings (issuer, subject, local_user_id, qunl_origin, qunl_user_id)
    SELECT issuer, subject, local_user_id, qunl_origin, qunl_user_id
    FROM sso_bindings_legacy;
DROP TABLE sso_bindings_legacy;
