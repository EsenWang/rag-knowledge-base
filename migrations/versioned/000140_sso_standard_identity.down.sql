-- Restore the historical uniqueness constraint only when existing data can
-- satisfy it. The columns stay nullable so a rollback cannot destroy rows
-- created under the standard OIDC contract.
CREATE UNIQUE INDEX IF NOT EXISTS sso_bindings_qunl_origin_qunl_user_id_key
    ON sso_bindings (qunl_origin, qunl_user_id)
    WHERE qunl_origin IS NOT NULL AND qunl_user_id IS NOT NULL;
