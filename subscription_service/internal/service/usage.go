package service

import (
	"context"
	"errors"
	"time"

	"github.com/Sergey-1214/knowledge-base/subscription-service/internal/domain"
	"github.com/Sergey-1214/knowledge-base/subscription-service/internal/repository"
	"github.com/google/uuid"
)

func planLimit(plan domain.Plan, metric string) (domain.Limit, error) {
	for _, limit := range plan.Limits {
		if limit.Metric == metric {
			return limit, nil
		}
	}
	return domain.Limit{}, domain.ErrNotFound
}

func currentUsage(ctx context.Context, tx repository.Transaction, limit domain.Limit, now time.Time) (domain.UsageItem, error) {
	start, end := domain.Week(now)
	if limit.Kind != "weekly" {
		start = time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC)
		end = time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	usage, err := tx.FindUsage(ctx, limit.Metric, start)
	if err == nil {
		return usage, nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return domain.UsageItem{}, err
	}

	usage = domain.UsageItem{ID: uuid.NewString(), Metric: limit.Metric, PeriodStart: start, PeriodEnd: end}
	if err := tx.InsertUsage(ctx, usage); err != nil {
		return domain.UsageItem{}, err
	}
	return usage, nil
}

func (s *Service) ReserveUsage(ctx context.Context, userID, metric, requestID string, amount int64) (domain.Reservation, error) {
	if amount <= 0 || requestID == "" || len(requestID) > 128 || metric == "" {
		return domain.Reservation{}, domain.ErrInvalidArgument
	}
	var reservation domain.Reservation
	err := s.withUserTransaction(ctx, userID, func(tx repository.Transaction, now time.Time) error {
		existing, err := tx.FindReservationByRequest(ctx, requestID)
		if err == nil {
			if existing.Metric != metric || existing.Amount != amount {
				return domain.ErrConflict
			}
			reservation = existing
			return nil
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return err
		}

		subscription, err := tx.GetSubscription(ctx)
		if err != nil {
			return err
		}
		if err := active(subscription, now); err != nil {
			return err
		}
		plan, err := tx.GetPlan(ctx, subscription.PlanID)
		if err != nil {
			return err
		}
		limit, err := planLimit(plan, metric)
		if err != nil {
			return err
		}
		if limit.Kind == "operation" {
			return domain.ErrInvalidArgument
		}
		usage, err := currentUsage(ctx, tx, limit, now)
		if err != nil {
			return err
		}
		if usage.Used > limit.Limit || usage.Reserved > limit.Limit-usage.Used || amount > limit.Limit-usage.Used-usage.Reserved {
			return domain.ErrInsufficientLimit
		}

		reservation = domain.Reservation{
			ID: uuid.NewString(), RequestID: requestID, UsageID: usage.ID, Metric: metric,
			Amount: amount, Status: "pending", ExpiresAt: now.Add(s.ttl),
		}
		usage.Reserved += amount
		if err := tx.UpdateUsage(ctx, usage); err != nil {
			return err
		}
		return tx.InsertReservation(ctx, reservation)
	})
	return reservation, err
}

func (s *Service) CommitUsage(ctx context.Context, userID, reservationID string, actual int64) error {
	if actual < 0 || !validID(reservationID) {
		return domain.ErrInvalidArgument
	}
	return s.withUserTransaction(ctx, userID, func(tx repository.Transaction, _ time.Time) error {
		reservation, err := tx.GetReservation(ctx, reservationID)
		if err != nil {
			return err
		}
		if reservation.Status == "committed" {
			if reservation.Actual == actual {
				return nil
			}
			return domain.ErrConflict
		}
		if reservation.Status != "pending" {
			return domain.ErrInvalidReservation
		}
		if actual > reservation.Amount {
			return domain.ErrInsufficientLimit
		}

		usage, err := tx.GetUsage(ctx, reservation.UsageID)
		if err != nil {
			return err
		}
		usage.Reserved -= reservation.Amount
		usage.Used += actual
		reservation.Actual = actual
		reservation.Status = "committed"

		if err := tx.UpdateUsage(ctx, usage); err != nil {
			return err
		}
		return tx.UpdateReservation(ctx, reservation)
	})
}

func (s *Service) ReleaseUsage(ctx context.Context, userID, reservationID string) error {
	if !validID(reservationID) {
		return domain.ErrInvalidArgument
	}
	return s.withUserTransaction(ctx, userID, func(tx repository.Transaction, _ time.Time) error {
		reservation, err := tx.GetReservation(ctx, reservationID)
		if err != nil {
			return err
		}
		if reservation.Status == "released" || reservation.Status == "expired" {
			return nil
		}
		if reservation.Status != "pending" {
			return domain.ErrInvalidReservation
		}

		usage, err := tx.GetUsage(ctx, reservation.UsageID)
		if err != nil {
			return err
		}
		usage.Reserved -= reservation.Amount
		reservation.Status = "released"

		if err := tx.UpdateUsage(ctx, usage); err != nil {
			return err
		}
		return tx.UpdateReservation(ctx, reservation)
	})
}

func (s *Service) RenewReservation(ctx context.Context, userID, reservationID string) error {
	if !validID(reservationID) {
		return domain.ErrInvalidArgument
	}
	return s.withUserTransaction(ctx, userID, func(tx repository.Transaction, now time.Time) error {
		reservation, err := tx.GetReservation(ctx, reservationID)
		if err != nil {
			return err
		}
		if reservation.Status != "pending" {
			return domain.ErrInvalidReservation
		}
		reservation.ExpiresAt = now.Add(s.ttl)
		return tx.UpdateReservation(ctx, reservation)
	})
}

func (s *Service) CheckOperation(ctx context.Context, userID, metric string, amount int64) error {
	if amount < 0 {
		return domain.ErrInvalidArgument
	}
	return s.withUserTransaction(ctx, userID, func(tx repository.Transaction, now time.Time) error {
		subscription, err := tx.GetSubscription(ctx)
		if err != nil {
			return err
		}
		if err := active(subscription, now); err != nil {
			return err
		}
		plan, err := tx.GetPlan(ctx, subscription.PlanID)
		if err != nil {
			return err
		}
		limit, err := planLimit(plan, metric)
		if err != nil {
			return err
		}
		if limit.Kind != "operation" {
			return domain.ErrInvalidArgument
		}
		if amount > limit.Limit {
			return domain.ErrInsufficientLimit
		}
		return nil
	})
}
