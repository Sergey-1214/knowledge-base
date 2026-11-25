CREATE TABLE subscription_requests (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL,
    user_email TEXT NOT NULL,
    plan_id BIGINT NOT NULL REFERENCES plans(id),
    status TEXT NOT NULL CHECK (status IN ('pending','approved','rejected')) DEFAULT 'pending',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    resolved_at TIMESTAMPTZ,
    resolved_by UUID
);
CREATE UNIQUE INDEX subscription_requests_one_pending_per_plan
    ON subscription_requests(user_id, plan_id) WHERE status='pending';
