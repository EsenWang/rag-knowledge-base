-- QUNL fields remain as nullable audit history only. Runtime binding is
-- identified by the trusted issuer and OIDC subject.
ALTER TABLE sso_bindings
    ALTER COLUMN qunl_origin DROP NOT NULL,
    ALTER COLUMN qunl_user_id DROP NOT NULL;
ALTER TABLE sso_bindings
    DROP CONSTRAINT IF EXISTS sso_bindings_qunl_origin_qunl_user_id_key;
