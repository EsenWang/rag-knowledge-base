-- Preserve any later administrator decision and all task version references.
LOCK TABLE credit_settings IN SHARE ROW EXCLUSIVE MODE;
INSERT INTO credit_settings (config, operator_id)
SELECT jsonb_set(config, '{mode}', '"simulate"'), 'rollback:142'
FROM (SELECT config, operator_id FROM credit_settings ORDER BY version DESC LIMIT 1) current_settings
WHERE operator_id = 'migration:142' AND config->>'mode' = 'live';
