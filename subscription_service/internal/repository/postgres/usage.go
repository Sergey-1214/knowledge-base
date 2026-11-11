package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/Sergey-1214/knowledge-base/subscription-service/internal/domain"
)

const usageSelect = `
 SELECT u.id::text, m.name, u.used, u.reserved, u.period_start, u.period_end
 FROM usages u
 JOIN subscriptions s ON s.id = u.subscription_id
 JOIN metrics m ON m.id = u.metric_id`

type rowScanner interface{ Scan(...any) error }

func scanUsage(row rowScanner) (domain.UsageItem, error) {
	var usage domain.UsageItem
	err := row.Scan(&usage.ID, &usage.Metric, &usage.Used, &usage.Reserved, &usage.PeriodStart, &usage.PeriodEnd)
	if err != nil {
		return domain.UsageItem{}, queryError("read usage", err)
	}
	return usage, nil
}

func (t *userTransaction) FindUsage(ctx context.Context, metric string, start time.Time) (domain.UsageItem, error) {
	return scanUsage(t.tx.QueryRow(ctx, usageSelect+`
  WHERE s.user_id = $1 AND m.name = $2 AND u.period_start = $3`, t.userID, metric, start))
}

func (t *userTransaction) GetUsage(ctx context.Context, id string) (domain.UsageItem, error) {
	return scanUsage(t.tx.QueryRow(ctx, usageSelect+`
  WHERE s.user_id = $1 AND u.id = $2`, t.userID, id))
}

func (t *userTransaction) InsertUsage(ctx context.Context, usage domain.UsageItem) error {
	const query = `
  INSERT INTO usages (id, subscription_id, metric_id, used, reserved, period_start, period_end)
  SELECT $1, s.id, m.id, $2, $3, $4, $5
  FROM subscriptions s CROSS JOIN metrics m
  WHERE s.user_id = $6 AND m.name = $7`
	return t.exec(ctx, "insert usage", query, usage.ID, usage.Used, usage.Reserved,
		usage.PeriodStart, usage.PeriodEnd, t.userID, usage.Metric)
}

func (t *userTransaction) UpdateUsage(ctx context.Context, usage domain.UsageItem) error {
	const query = `
  UPDATE usages u SET used = $1, reserved = $2
  FROM subscriptions s
  WHERE u.id = $3 AND u.subscription_id = s.id AND s.user_id = $4`
	return t.exec(ctx, "update usage", query, usage.Used, usage.Reserved, usage.ID, t.userID)
}

func (t *userTransaction) ListUsagesForPlanChange(ctx context.Context, now time.Time) ([]domain.UsageItem, error) {
	rows, err := t.tx.Query(ctx, usageSelect+`
  WHERE s.user_id = $1 AND (u.period_end > $2 OR u.reserved > 0)`, t.userID, now)
	if err != nil {
		return nil, fmt.Errorf("list usages for plan change: %w", err)
	}
	defer rows.Close()
	var usages []domain.UsageItem
	for rows.Next() {
		usage, err := scanUsage(rows)
		if err != nil {
			return nil, err
		}
		usages = append(usages, usage)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read usages for plan change: %w", err)
	}
	return usages, nil
}
