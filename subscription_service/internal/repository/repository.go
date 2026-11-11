package repository

import (
	"context"
	"time"

	"github.com/Sergey-1214/knowledge-base/subscription-service/internal/domain"
)

type Repository interface {
	WithUserTransaction(ctx context.Context, userID string, fn func(Transaction) error) error
}

type Transaction interface {
	GetSubscription(context.Context) (*domain.Subscription, error)
	InsertSubscription(context.Context, domain.Subscription) error
	UpdateSubscription(context.Context, domain.Subscription) error
	GetPlan(context.Context, int64) (domain.Plan, error)
	FindUsage(context.Context, string, time.Time) (domain.UsageItem, error)
	GetUsage(context.Context, string) (domain.UsageItem, error)
	InsertUsage(context.Context, domain.UsageItem) error
	UpdateUsage(context.Context, domain.UsageItem) error
	ListUsagesForPlanChange(context.Context, time.Time) ([]domain.UsageItem, error)
	GetReservation(context.Context, string) (domain.Reservation, error)
	FindReservationByRequest(context.Context, string) (domain.Reservation, error)
	ListExpiredReservations(context.Context, time.Time) ([]domain.Reservation, error)
	InsertReservation(context.Context, domain.Reservation) error
	UpdateReservation(context.Context, domain.Reservation) error
}
