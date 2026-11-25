package quota

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	pb "github.com/Sergey-1214/knowledge-base/subscription-service/gen/subscription/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	FilesCount  = "files_count"
	MaxFileSize = "max_file_size_bytes"
	Storage     = "storage_bytes"
	AIRequests  = "ai_requests"
	AITokens    = "ai_tokens"
)

var ErrExhausted = errors.New("subscription limit exceeded")

type Client struct{ rpc pb.SubscriptionServiceClient }

func NewClient(address, token string) (*Client, *grpc.ClientConn, error) {
	if address == "" || len(token) < 32 {
		return nil, nil, errors.New("SUBSCRIPTION_SERVICE_ADDRESS and SUBSCRIPTION_SERVICE_TOKEN (at least 32 bytes) are required")
	}
	conn, err := grpc.NewClient(address, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithUnaryInterceptor(
		func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoke grpc.UnaryInvoker, opts ...grpc.CallOption) error {
			ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+token)
			return invoke(ctx, method, req, reply, cc, opts...)
		},
	))
	if err != nil {
		return nil, nil, err
	}
	return &Client{rpc: pb.NewSubscriptionServiceClient(conn)}, conn, nil
}

func (c *Client) Check(ctx context.Context, user, metric string, amount int64) error {
	_, err := c.rpc.CheckOperation(ctx, &pb.CheckRequest{UserId: user, Metric: metric, Amount: amount})
	return wrap(metric, err)
}

func (c *Client) ProvisionFree(ctx context.Context, userID string) error {
	const freePlanID = 1
	request := &pb.CreateRequest{
		UserId: userID, PlanId: freePlanID,
		ExpiresAt: timestamppb.New(time.Date(9999, time.December, 31, 0, 0, 0, 0, time.UTC)),
	}
	_, err := c.rpc.CreateSubscription(ctx, request)
	if code := status.Code(err); code == codes.Unavailable || code == codes.DeadlineExceeded {
		_, err = c.rpc.CreateSubscription(ctx, request)
	}
	if status.Code(err) == codes.FailedPrecondition {
		subscription, lookupErr := c.rpc.GetSubscription(ctx, &pb.UserRequest{UserId: userID})
		if lookupErr == nil && subscription.GetStatus() == "active" && subscription.GetPlanId() == freePlanID {
			return nil
		}
	}
	return err
}

func (c *Client) Remaining(ctx context.Context, user, metric string) (int64, error) {
	usage, err := c.rpc.GetUsage(ctx, &pb.UserRequest{UserId: user})
	if err != nil {
		return 0, wrap(metric, err)
	}
	if usage.GetStatus() != "active" {
		return 0, wrap(metric, status.Error(codes.FailedPrecondition, "subscription is inactive"))
	}
	for _, item := range usage.GetMetrics() {
		if item.GetName() == metric {
			return item.GetRemaining(), nil
		}
	}
	return 0, wrap(metric, status.Error(codes.NotFound, "subscription metric not found"))
}

func (c *Client) Reserve(ctx context.Context, user, metric, requestID string, amount int64) (*Reservation, error) {
	result, err := c.rpc.ReserveUsage(ctx, &pb.ReserveRequest{UserId: user, Metric: metric, RequestId: requestID, Amount: amount})
	if err != nil {
		return nil, wrap(metric, err)
	}
	if result.GetStatus() != "pending" {
		return nil, wrap(metric, status.Error(codes.FailedPrecondition, "reservation is no longer pending"))
	}
	return &Reservation{rpc: c.rpc, id: result.GetReservationId(), user: user, metric: metric}, nil
}

type Reservation struct {
	rpc              pb.SubscriptionServiceClient
	id, user, metric string
	finalized        bool
}

func (r *Reservation) Commit(ctx context.Context, actual int64) error {
	ctx = context.WithoutCancel(ctx)
	request := &pb.CommitRequest{UserId: r.user, ReservationId: r.id, Actual: actual}
	_, err := r.rpc.CommitUsage(ctx, request)
	if code := status.Code(err); code == codes.Unavailable || code == codes.DeadlineExceeded {
		_, err = r.rpc.CommitUsage(ctx, request)
	}
	r.finalized = err == nil
	return wrap(r.metric, err)
}

func (r *Reservation) Release(ctx context.Context) {
	if r.finalized {
		return
	}
	_, err := r.rpc.ReleaseUsage(context.WithoutCancel(ctx), &pb.ReservationRequest{UserId: r.user, ReservationId: r.id})
	if err != nil {
		slog.WarnContext(ctx, "release quota reservation", "metric", r.metric, "reservation_id", r.id, "error", err)
	}
}

type Error struct {
	Metric string
	Err    error
}

func (e *Error) Error() string { return fmt.Sprintf("%s: %v", e.Metric, e.Err) }
func (e *Error) Unwrap() error { return e.Err }

func wrap(metric string, err error) error {
	if err == nil {
		return nil
	}
	return &Error{Metric: metric, Err: err}
}

func HTTPStatus(err error) (int, string, bool) {
	var quotaErr *Error
	if errors.Is(err, ErrExhausted) {
		return http.StatusTooManyRequests, ErrExhausted.Error(), true
	}
	if !errors.As(err, &quotaErr) {
		return 0, "", false
	}
	switch status.Code(quotaErr.Err) {
	case codes.ResourceExhausted:
		if quotaErr.Metric == MaxFileSize {
			return http.StatusRequestEntityTooLarge, "file exceeds subscription size limit", true
		}
		return http.StatusTooManyRequests, "subscription limit exceeded: " + quotaErr.Metric, true
	case codes.NotFound, codes.FailedPrecondition:
		return http.StatusForbidden, "an active subscription is required", true
	default:
		return http.StatusServiceUnavailable, "subscription service unavailable", true
	}
}
