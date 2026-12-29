-- Publish a new version without changing historical bills or disabled installations.
LOCK TABLE credit_settings IN SHARE ROW EXCLUSIVE MODE;
INSERT INTO credit_settings (config, operator_id)
SELECT jsonb_set(config, '{mode}', '"live"'), 'migration:142'
FROM (SELECT config FROM credit_settings ORDER BY version DESC LIMIT 1) current_settings
WHERE config->>'mode' = 'simulate';
