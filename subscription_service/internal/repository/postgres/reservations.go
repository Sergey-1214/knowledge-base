package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/Sergey-1214/knowledge-base/subscription-service/internal/domain"
)

const reservationSelect = `
 SELECT r.id::text, r.request_id, r.usage_id::text, m.name,
        r.amount, r.actual, r.status, r.expires_at
 FROM reservations r
 JOIN subscriptions s ON s.id = r.subscription_id
 JOIN usages u ON u.id = r.usage_id
 JOIN metrics m ON m.id = u.metric_id`

func scanReservation(row rowScanner) (domain.Reservation, error) {
	var reservation domain.Reservation
	err := row.Scan(&reservation.ID, &reservation.RequestID, &reservation.UsageID,
		&reservation.Metric, &reservation.Amount, &reservation.Actual, &reservation.Status, &reservation.ExpiresAt)
	if err != nil {
		return domain.Reservation{}, queryError("read reservation", err)
	}
	return reservation, nil
}

func (t *userTransaction) GetReservation(ctx context.Context, id string) (domain.Reservation, error) {
	return scanReservation(t.tx.QueryRow(ctx, reservationSelect+`
  WHERE s.user_id = $1 AND r.id = $2`, t.userID, id))
}

func (t *userTransaction) FindReservationByRequest(ctx context.Context, requestID string) (domain.Reservation, error) {
	return scanReservation(t.tx.QueryRow(ctx, reservationSelect+`
  WHERE s.user_id = $1 AND r.request_id = $2`, t.userID, requestID))
}

func (t *userTransaction) ListExpiredReservations(ctx context.Context, now time.Time) ([]domain.Reservation, error) {
	rows, err := t.tx.Query(ctx, reservationSelect+`
  WHERE s.user_id = $1 AND r.status = 'pending' AND r.expires_at <= $2`, t.userID, now)
	if err != nil {
		return nil, fmt.Errorf("list expired reservations: %w", err)
	}
	defer rows.Close()
	var reservations []domain.Reservation
	for rows.Next() {
		reservation, err := scanReservation(rows)
		if err != nil {
			return nil, err
		}
		reservations = append(reservations, reservation)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read expired reservations: %w", err)
	}
	return reservations, nil
}

func (t *userTransaction) InsertReservation(ctx context.Context, reservation domain.Reservation) error {
	const query = `
  INSERT INTO reservations (id, subscription_id, usage_id, request_id, amount, actual, status, expires_at)
  SELECT $1, s.id, u.id, $2, $3, $4, $5, $6
  FROM subscriptions s JOIN usages u ON u.subscription_id = s.id
  WHERE s.user_id = $7 AND u.id = $8`
	return t.exec(ctx, "insert reservation", query, reservation.ID, reservation.RequestID,
		reservation.Amount, reservation.Actual, reservation.Status, reservation.ExpiresAt, t.userID, reservation.UsageID)
}

func (t *userTransaction) UpdateReservation(ctx context.Context, reservation domain.Reservation) error {
	const query = `
  UPDATE reservations r SET actual = $1, status = $2, expires_at = $3
  FROM subscriptions s
  WHERE r.id = $4 AND r.subscription_id = s.id AND s.user_id = $5`
	return t.exec(ctx, "update reservation", query, reservation.Actual, reservation.Status,
		reservation.ExpiresAt, reservation.ID, t.userID)
}

func (r *Repository) ExpiredUsers(ctx context.Context) ([]string, error) {
	const query = `
  SELECT DISTINCT s.user_id::text
  FROM reservations r JOIN subscriptions s ON s.id = r.subscription_id
  WHERE r.status = 'pending' AND r.expires_at <= now() LIMIT 100`
	rows, err := r.DB.Pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list users with expired reservations: %w", err)
	}
	defer rows.Close()
	var users []string
	for rows.Next() {
		var userID string
		if err := rows.Scan(&userID); err != nil {
			return nil, fmt.Errorf("scan expired user: %w", err)
		}
		users = append(users, userID)
	}
	return users, rows.Err()
}
