-- Keep rows created without legacy QUNL values. A partial unique index
-- restores the historical uniqueness where both audit values are present.
CREATE UNIQUE INDEX IF NOT EXISTS sso_bindings_qunl_origin_qunl_user_id_key
    ON sso_bindings (qunl_origin, qunl_user_id)
    WHERE qunl_origin IS NOT NULL AND qunl_user_id IS NOT NULL;
