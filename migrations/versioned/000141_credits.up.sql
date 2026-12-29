-- Monetary values are integer millionths of a credit, rates are thousandths.
CREATE TABLE credit_settings (
    version bigserial PRIMARY KEY, config jsonb NOT NULL, operator_id text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO credit_settings(config,operator_id) VALUES
('{"mode":"simulate","unit":1000,"gift":100000000,"limit":50000000,"low":20000000,"admin_free":true,"contact":"","rates":[
{"kind":"chat","model":"deepseek-flash","input":500,"output":2000,"cache":10},
{"kind":"vision","model":"deepseek-flash","input":500,"output":2000,"cache":10},
{"kind":"embedding","model":"BAAI/bge-m3","input":10,"output":0,"cache":0},
{"kind":"rerank","model":"BAAI/bge-reranker-v2-m3","input":20,"output":0,"cache":0}]}','migration');
CREATE TABLE credit_wallets (
    user_id text PRIMARY KEY, balance bigint NOT NULL DEFAULT 0,
    frozen bigint NOT NULL DEFAULT 0 CHECK(frozen>=0 AND frozen<=balance),
    exempt boolean NOT NULL DEFAULT false
);
INSERT INTO credit_wallets(user_id) SELECT id FROM users ON CONFLICT DO NOTHING;
CREATE TABLE credit_transactions (
    id bigserial PRIMARY KEY, user_id text NOT NULL REFERENCES credit_wallets,
    kind text NOT NULL, amount bigint NOT NULL, balance bigint NOT NULL,
    operator_id text NOT NULL, ref text NOT NULL, remark text NOT NULL DEFAULT '',
    cents bigint NOT NULL DEFAULT 0, created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE(user_id,ref)
);
CREATE INDEX credit_history ON credit_transactions(user_id,id DESC);
CREATE FUNCTION credit_open_wallet() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE gift bigint;
BEGIN
    SELECT (config->>'gift')::bigint INTO gift FROM credit_settings ORDER BY version DESC LIMIT 1;
    INSERT INTO credit_wallets(user_id,balance) VALUES(NEW.id,gift) ON CONFLICT DO NOTHING;
    IF FOUND AND gift>0 THEN
        INSERT INTO credit_transactions(user_id,kind,amount,balance,operator_id,ref)
        VALUES(NEW.id,'gift',gift,gift,'system','signup');
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER credit_signup AFTER INSERT ON users FOR EACH ROW EXECUTE FUNCTION credit_open_wallet();
CREATE TABLE credit_tasks (
    user_id text NOT NULL, task text NOT NULL, version bigint NOT NULL REFERENCES credit_settings,
    PRIMARY KEY(user_id,task)
);
CREATE TABLE model_usage_records (
    id text PRIMARY KEY, user_id text NOT NULL, task text NOT NULL, tenant_id bigint NOT NULL,
    session_id text NOT NULL, knowledge_base_id text NOT NULL, model text NOT NULL, kind text NOT NULL, purpose text NOT NULL,
    version bigint NOT NULL REFERENCES credit_settings, status text NOT NULL,
    reserved bigint NOT NULL, cost bigint NOT NULL DEFAULT 0, charged bigint NOT NULL DEFAULT 0,
    input bigint NOT NULL DEFAULT 0, output bigint NOT NULL DEFAULT 0, cached bigint NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX usage_by_task ON model_usage_records(user_id,task);
CREATE INDEX usage_active ON model_usage_records(created_at) WHERE status='pending';
CREATE INDEX usage_by_time ON model_usage_records(created_at DESC);
CREATE INDEX usage_by_user ON model_usage_records(user_id,created_at DESC);
