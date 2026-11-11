package postgres

import (
	"context"
	"fmt"

	"github.com/Sergey-1214/knowledge-base/subscription-service/internal/domain"
)

func (t *userTransaction) GetSubscription(ctx context.Context) (*domain.Subscription, error) {
	const query = `
  SELECT id::text, user_id::text, plan_id, status, created_at, expires_at
  FROM subscriptions WHERE user_id = $1 FOR UPDATE`
	var subscription domain.Subscription
	err := t.tx.QueryRow(ctx, query, t.userID).Scan(
		&subscription.ID, &subscription.UserID, &subscription.PlanID,
		&subscription.Status, &subscription.CreatedAt, &subscription.ExpiresAt,
	)
	if err != nil {
		return nil, queryError("get subscription", err)
	}
	return &subscription, nil
}

func (t *userTransaction) InsertSubscription(ctx context.Context, subscription domain.Subscription) error {
	if subscription.UserID != t.userID {
		return domain.ErrInvalidArgument
	}
	const query = `
  INSERT INTO subscriptions (id, user_id, plan_id, status, created_at, expires_at)
  VALUES ($1, $2, $3, $4, $5, $6)`
	return t.exec(ctx, "insert subscription", query, subscription.ID, t.userID,
		subscription.PlanID, subscription.Status, subscription.CreatedAt, subscription.ExpiresAt)
}

func (t *userTransaction) UpdateSubscription(ctx context.Context, subscription domain.Subscription) error {
	const query = `
  UPDATE subscriptions SET plan_id = $1, status = $2, expires_at = $3
  WHERE id = $4 AND user_id = $5`
	return t.exec(ctx, "update subscription", query, subscription.PlanID,
		subscription.Status, subscription.ExpiresAt, subscription.ID, t.userID)
}

func (t *userTransaction) GetPlan(ctx context.Context, id int64) (domain.Plan, error) {
	const query = `
  SELECT p.id, p.name, m.name, m.kind, l.metric_limit
  FROM plans p
  JOIN metric_limits l ON l.plan_id = p.id
  JOIN metrics m ON m.id = l.metric_id
  WHERE p.id = $1 ORDER BY m.name
  FOR SHARE OF p, l, m`
	rows, err := t.tx.Query(ctx, query, id)
	if err != nil {
		return domain.Plan{}, fmt.Errorf("get plan: %w", err)
	}
	defer rows.Close()
	var plan domain.Plan
	for rows.Next() {
		var limit domain.Limit
		if err := rows.Scan(&plan.ID, &plan.Name, &limit.Metric, &limit.Kind, &limit.Limit); err != nil {
			return domain.Plan{}, fmt.Errorf("scan plan limit: %w", err)
		}
		plan.Limits = append(plan.Limits, limit)
	}
	if err := rows.Err(); err != nil {
		return domain.Plan{}, fmt.Errorf("read plan limits: %w", err)
	}
	if len(plan.Limits) == 0 {
		return domain.Plan{}, domain.ErrNotFound
	}
	return plan, nil
}
