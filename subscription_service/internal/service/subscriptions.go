package service

import (
	"context"
	"errors"
	"time"

	"github.com/Sergey-1214/knowledge-base/subscription-service/internal/domain"
	"github.com/Sergey-1214/knowledge-base/subscription-service/internal/repository"
	"github.com/google/uuid"
)

func (s *Service) GetSubscription(ctx context.Context, userID string) (domain.Snapshot, error) {
	var snapshot domain.Snapshot
	err := s.withUserTransaction(ctx, userID, func(tx repository.Transaction, now time.Time) error {
		subscription, err := tx.GetSubscription(ctx)
		if err != nil {
			return err
		}
		plan, err := tx.GetPlan(ctx, subscription.PlanID)
		if err != nil {
			return err
		}

		snapshot.Subscription = *subscription
		snapshot.Plan = plan.Name
		if subscription.Status == "active" && !now.Before(subscription.ExpiresAt) {
			snapshot.Subscription.Status = "expired"
		}
		for _, limit := range plan.Limits {
			metric := domain.MetricView{Limit: limit, Remaining: limit.Limit}
			if limit.Kind != "operation" {
				usage, err := currentUsage(ctx, tx, limit, now)
				if err != nil {
					return err
				}
				metric.Used = usage.Used
				metric.Reserved = usage.Reserved
				metric.Remaining = max(0, limit.Limit-usage.Used-usage.Reserved)
				metric.PeriodEnd = usage.PeriodEnd
			}
			snapshot.Metrics = append(snapshot.Metrics, metric)
		}
		return nil
	})
	return snapshot, err
}

func (s *Service) GetPlanLimits(ctx context.Context, userID string, planID int64) (domain.Plan, error) {
	var plan domain.Plan
	err := s.withUserTransaction(ctx, userID, func(tx repository.Transaction, _ time.Time) error {
		var err error
		plan, err = tx.GetPlan(ctx, planID)
		return err
	})
	return plan, err
}

func (s *Service) CreateSubscription(ctx context.Context, userID string, planID int64, expiresAt time.Time) error {
	return s.withUserTransaction(ctx, userID, func(tx repository.Transaction, now time.Time) error {
		plan, err := tx.GetPlan(ctx, planID)
		if err != nil {
			return err
		}
		if !expiresAt.After(now) {
			return domain.ErrInvalidArgument
		}

		subscription, err := tx.GetSubscription(ctx)
		if errors.Is(err, domain.ErrNotFound) {
			return tx.InsertSubscription(ctx, domain.Subscription{
				ID: uuid.NewString(), UserID: userID, PlanID: planID,
				Status: "active", CreatedAt: now, ExpiresAt: expiresAt,
			})
		}
		if err != nil {
			return err
		}
		if active(subscription, now) == nil {
			return domain.ErrConflict
		}
		if err := checkPlanChange(ctx, tx, plan, now); err != nil {
			return err
		}

		subscription.PlanID = planID
		subscription.Status = "active"
		subscription.ExpiresAt = expiresAt
		return tx.UpdateSubscription(ctx, *subscription)
	})
}

func (s *Service) ChangePlan(ctx context.Context, userID string, planID int64) error {
	return s.withUserTransaction(ctx, userID, func(tx repository.Transaction, now time.Time) error {
		subscription, err := tx.GetSubscription(ctx)
		if err != nil {
			return err
		}
		if err := active(subscription, now); err != nil {
			return err
		}
		plan, err := tx.GetPlan(ctx, planID)
		if err != nil {
			return err
		}
		if err := checkPlanChange(ctx, tx, plan, now); err != nil {
			return err
		}

		subscription.PlanID = planID
		return tx.UpdateSubscription(ctx, *subscription)
	})
}

func checkPlanChange(ctx context.Context, tx repository.Transaction, plan domain.Plan, now time.Time) error {
	usages, err := tx.ListUsagesForPlanChange(ctx, now)
	if err != nil {
		return err
	}
	limits := make(map[string]int64, len(plan.Limits))
	for _, limit := range plan.Limits {
		limits[limit.Metric] = limit.Limit
	}
	for _, usage := range usages {
		limit, found := limits[usage.Metric]
		if !found {
			if usage.Used > 0 || usage.Reserved > 0 {
				return domain.ErrInsufficientLimit
			}
			continue
		}
		if usage.Used > limit || usage.Reserved > limit-usage.Used {
			return domain.ErrInsufficientLimit
		}
	}
	return nil
}

func (s *Service) CancelSubscription(ctx context.Context, userID string) error {
	return s.withUserTransaction(ctx, userID, func(tx repository.Transaction, _ time.Time) error {
		subscription, err := tx.GetSubscription(ctx)
		if err != nil {
			return err
		}
		subscription.Status = "cancelled"
		return tx.UpdateSubscription(ctx, *subscription)
	})
}
