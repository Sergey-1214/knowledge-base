BEGIN;
CREATE TABLE plans (id BIGINT PRIMARY KEY, name TEXT NOT NULL UNIQUE);
CREATE TABLE metrics (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY, 
    name TEXT NOT NULL UNIQUE, 
    kind TEXT NOT NULL CHECK(kind IN ('weekly','persistent','operation'))
);

CREATE TABLE metric_limits (
    plan_id BIGINT NOT NULL REFERENCES plans(id), 
    metric_id BIGINT NOT NULL REFERENCES metrics(id), 
    metric_limit BIGINT NOT NULL CHECK(metric_limit >= 0), 
    PRIMARY KEY(plan_id,metric_id)
);
CREATE VIEW plans_metrics AS SELECT plan_id,metric_id FROM metric_limits;

CREATE TABLE subscriptions (
 id UUID PRIMARY KEY, user_id UUID NOT NULL UNIQUE, plan_id BIGINT NOT NULL REFERENCES plans(id),
 status TEXT NOT NULL CHECK(status IN ('active','cancelled')), created_at TIMESTAMPTZ NOT NULL,
 expires_at TIMESTAMPTZ NOT NULL CHECK(expires_at > created_at)
);

CREATE TABLE usages (
 id UUID PRIMARY KEY, subscription_id UUID NOT NULL REFERENCES subscriptions(id), metric_id BIGINT NOT NULL REFERENCES metrics(id),
 used BIGINT NOT NULL DEFAULT 0 CHECK(used>=0), reserved BIGINT NOT NULL DEFAULT 0 CHECK(reserved>=0),
 period_start TIMESTAMPTZ NOT NULL, period_end TIMESTAMPTZ NOT NULL CHECK(period_end>period_start),
 UNIQUE(subscription_id,metric_id,period_start)
);

CREATE TABLE reservations (
 id UUID PRIMARY KEY, subscription_id UUID NOT NULL REFERENCES subscriptions(id), usage_id UUID NOT NULL REFERENCES usages(id),
 request_id TEXT NOT NULL CHECK(length(request_id) BETWEEN 1 AND 128), amount BIGINT NOT NULL CHECK(amount>0),
 actual BIGINT NOT NULL DEFAULT 0 CHECK(actual>=0 AND actual<=amount),
 status TEXT NOT NULL CHECK(status IN ('pending','committed','released','expired')),
 expires_at TIMESTAMPTZ NOT NULL, UNIQUE(subscription_id,request_id)
);

CREATE INDEX reservations_pending_expiry ON reservations(expires_at) WHERE status='pending';
CREATE INDEX reservations_subscription ON reservations(subscription_id);
INSERT INTO plans VALUES (1,'Free'),(2,'Pro'),(3,'Premium');
INSERT INTO metrics(name,kind) VALUES ('files_count','weekly'),('max_file_size_bytes','operation'),('ai_requests','weekly'),('ai_tokens','weekly'),('storage_bytes','persistent');
INSERT INTO metric_limits SELECT p.id,m.id, CASE m.name
 WHEN 'files_count' THEN CASE p.id WHEN 1 THEN 10 WHEN 2 THEN 100 ELSE 1000 END
 WHEN 'max_file_size_bytes' THEN CASE p.id WHEN 1 THEN 10485760 WHEN 2 THEN 104857600 ELSE 1073741824 END
 WHEN 'ai_requests' THEN CASE p.id WHEN 1 THEN 20 WHEN 2 THEN 200 ELSE 2000 END
 WHEN 'ai_tokens' THEN CASE p.id WHEN 1 THEN 10000 WHEN 2 THEN 100000 ELSE 1000000 END
 WHEN 'storage_bytes' THEN CASE p.id WHEN 1 THEN 104857600 WHEN 2 THEN 10737418240 ELSE 107374182400 END END
 FROM plans p CROSS JOIN metrics m;
COMMIT;
