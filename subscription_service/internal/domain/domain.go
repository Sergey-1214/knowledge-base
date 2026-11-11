package domain

import (
	"errors"
	"time"
)

var (
	ErrInvalidArgument    = errors.New("invalid argument")
	ErrNotFound           = errors.New("not found")
	ErrInactive           = errors.New("subscription inactive or expired")
	ErrConflict           = errors.New("operation conflicts with existing state")
	ErrInsufficientLimit  = errors.New("insufficient limit")
	ErrInvalidReservation = errors.New("reservation is no longer pending")
	ErrUsageNotFound      = ErrNotFound
)

type Limit struct {
	Metric string
	Kind   string
	Limit  int64
}
type Plan struct {
	ID     int64
	Name   string
	Limits []Limit
}

type Subscription struct {
	ID        string
	UserID    string
	PlanID    int64
	Status    string
	CreatedAt time.Time
	ExpiresAt time.Time
}
type UsageItem struct {
	ID          string
	Metric      string
	Used        int64
	Reserved    int64
	PeriodStart time.Time
	PeriodEnd   time.Time
}
type Reservation struct {
	ID        string
	RequestID string
	UsageID   string
	Metric    string
	Amount    int64
	Actual    int64
	Status    string
	ExpiresAt time.Time
}
type MetricView struct {
	Limit
	Used      int64
	Reserved  int64
	Remaining int64
	PeriodEnd time.Time
}
type Snapshot struct {
	Subscription Subscription
	Plan         string
	Metrics      []MetricView
}

func Week(now time.Time) (time.Time, time.Time) {
	now = now.UTC()
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	start = start.AddDate(0, 0, -(int(now.Weekday())+6)%7)
	return start, start.AddDate(0, 0, 7)
}
