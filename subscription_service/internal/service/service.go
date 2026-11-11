package service

import (
	"context"
	"time"

	"github.com/Sergey-1214/knowledge-base/subscription-service/internal/domain"
	"github.com/Sergey-1214/knowledge-base/subscription-service/internal/repository"
	"github.com/google/uuid"
)

type Repository = repository.Repository

type Service struct {
	repo Repository
	ttl  time.Duration
	now  func() time.Time
}

func New(repo Repository, ttl time.Duration) *Service {
	return &Service{repo: repo, ttl: ttl, now: time.Now}
}

func validID(value string) bool {
	id, err := uuid.Parse(value)
	return err == nil && id != uuid.Nil && id.String() == value
}

func active(subscription *domain.Subscription, now time.Time) error {
	if subscription.Status != "active" || !now.Before(subscription.ExpiresAt) {
		return domain.ErrInactive
	}
	return nil
}

func (s *Service) withUserTransaction(ctx context.Context, userID string, fn func(repository.Transaction, time.Time) error) error {
	if !validID(userID) {
		return domain.ErrInvalidArgument
	}
	return s.repo.WithUserTransaction(ctx, userID, func(tx repository.Transaction) error {
		now := s.now().UTC()
		if err := expireReservations(ctx, tx, now); err != nil {
			return err
		}
		return fn(tx, now)
	})
}

func expireReservations(ctx context.Context, tx repository.Transaction, now time.Time) error {
	reservations, err := tx.ListExpiredReservations(ctx, now)
	if err != nil {
		return err
	}
	for _, reservation := range reservations {
		usage, err := tx.GetUsage(ctx, reservation.UsageID)
		if err != nil {
			return err
		}
		usage.Reserved -= reservation.Amount
		reservation.Status = "expired"
		if err := tx.UpdateUsage(ctx, usage); err != nil {
			return err
		}
		if err := tx.UpdateReservation(ctx, reservation); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) Cleanup(ctx context.Context, userID string) error {
	return s.withUserTransaction(ctx, userID, func(repository.Transaction, time.Time) error { return nil })
}
