package transport

import (
	"context"
	"crypto/subtle"
	"errors"
	"log/slog"
	"strings"
	"time"

	pb "github.com/Sergey-1214/knowledge-base/subscription-service/gen/subscription/v1"
	"github.com/Sergey-1214/knowledge-base/subscription-service/internal/domain"
	"github.com/Sergey-1214/knowledge-base/subscription-service/internal/service"
	"github.com/golang-jwt/jwt/v5"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type principal struct {
	user     string
	internal bool
	admin    bool
}

type principalKey struct{}

func Auth(jwtSecret, serviceToken string) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		if info.FullMethod == "/grpc.health.v1.Health/Check" {
			return handler(ctx, req)
		}
		ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		md, _ := metadata.FromIncomingContext(ctx)
		values := md.Get("authorization")
		if len(values) != 1 || !strings.HasPrefix(values[0], "Bearer ") {
			return nil, status.Error(codes.Unauthenticated, "bearer credentials required")
		}
		token := strings.TrimPrefix(values[0], "Bearer ")
		p := principal{}
		if len(serviceToken) >= 32 && subtle.ConstantTimeCompare([]byte(token), []byte(serviceToken)) == 1 {
			p.internal = true
		} else {
			claims := &struct {
				Role       string `json:"role"`
				LegacyRole string `json:"Role"`
				jwt.RegisteredClaims
			}{}
			parsed, err := jwt.ParseWithClaims(token, claims, func(*jwt.Token) (any, error) { return []byte(jwtSecret), nil }, jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired())
			if err != nil || !parsed.Valid || claims.Subject == "" {
				return nil, status.Error(codes.Unauthenticated, "invalid access token")
			}
			p.user = claims.Subject
			role := claims.Role
			if role == "" {
				role = claims.LegacyRole
			}
			p.admin = role == "admin"
		}
		return handler(context.WithValue(ctx, principalKey{}, p), req)
	}
}

type Server struct {
	pb.UnimplementedSubscriptionServiceServer
	service *service.Service
}

func New(s *service.Service) *Server { return &Server{service: s} }
func allowed(ctx context.Context, user string, internal bool) error {
	p, ok := ctx.Value(principalKey{}).(principal)
	if !ok {
		return status.Error(codes.Unauthenticated, "authentication required")
	}

	if internal && !p.internal || !p.internal && p.user != user {
		return status.Error(codes.PermissionDenied, "operation is not permitted")
	}
	return nil
}

func allowedAdmin(ctx context.Context) error {
	p, ok := ctx.Value(principalKey{}).(principal)
	if !ok {
		return status.Error(codes.Unauthenticated, "authentication required")
	}
	if !p.internal && !p.admin {
		return status.Error(codes.PermissionDenied, "admin role required")
	}
	return nil
}

func rpcError(err error) error {
	if err == nil {
		return nil
	}
	code := codes.Internal
	switch {
	case errors.Is(err, domain.ErrInvalidArgument):
		code = codes.InvalidArgument
	case errors.Is(err, domain.ErrNotFound):
		code = codes.NotFound
	case errors.Is(err, domain.ErrInactive), errors.Is(err, domain.ErrConflict), errors.Is(err, domain.ErrInvalidReservation):
		code = codes.FailedPrecondition
	case errors.Is(err, domain.ErrInsufficientLimit):
		code = codes.ResourceExhausted
	case errors.Is(err, context.Canceled):
		code = codes.Canceled
	case errors.Is(err, context.DeadlineExceeded):
		code = codes.DeadlineExceeded
	}
	if code == codes.Internal {
		slog.Error("subscription request failed", "error", err)
		return status.Error(code, "internal error")
	}
	return status.Error(code, err.Error())
}

func ts(t time.Time) *timestamppb.Timestamp {
	if t.IsZero() {
		return nil
	}
	return timestamppb.New(t)
}

func (s *Server) GetSubscription(ctx context.Context, r *pb.UserRequest) (*pb.Subscription, error) {
	if err := allowed(ctx, r.GetUserId(), false); err != nil {
		return nil, err
	}
	v, err := s.service.GetSubscription(ctx, r.GetUserId())
	if err != nil {
		return nil, rpcError(err)
	}
	sub := v.Subscription
	out := &pb.Subscription{Id: sub.ID, UserId: sub.UserID, PlanId: sub.PlanID, PlanName: v.Plan, Status: sub.Status, CreatedAt: ts(sub.CreatedAt), ExpiresAt: ts(sub.ExpiresAt)}
	for _, m := range v.Metrics {
		out.Metrics = append(out.Metrics, &pb.Metric{Name: m.Metric, Kind: m.Kind, Limit: m.Limit.Limit, Used: m.Used, Reserved: m.Reserved, Remaining: m.Remaining, PeriodEnd: ts(m.PeriodEnd)})
	}
	return out, nil
}

func (s *Server) GetUsage(ctx context.Context, r *pb.UserRequest) (*pb.Subscription, error) {
	return s.GetSubscription(ctx, r)
}

func (s *Server) GetPlanLimits(ctx context.Context, r *pb.PlanRequest) (*pb.Plan, error) {
	if err := allowed(ctx, r.GetUserId(), false); err != nil {
		return nil, err
	}
	v, err := s.service.GetPlanLimits(ctx, r.GetUserId(), r.GetPlanId())
	if err != nil {
		return nil, rpcError(err)
	}
	out := &pb.Plan{Id: v.ID, Name: v.Name}
	for _, m := range v.Limits {
		out.Metrics = append(out.Metrics, &pb.Metric{Name: m.Metric, Kind: m.Kind, Limit: m.Limit, Remaining: m.Limit})
	}
	return out, nil
}

func (s *Server) CreateSubscription(ctx context.Context, r *pb.CreateRequest) (*emptypb.Empty, error) {
	if err := allowedAdmin(ctx); err != nil {
		return nil, err
	}
	if r.GetExpiresAt() == nil || r.GetExpiresAt().CheckValid() != nil {
		return nil, status.Error(codes.InvalidArgument, "valid expires_at required")
	}
	return &emptypb.Empty{}, rpcError(s.service.CreateSubscription(ctx, r.GetUserId(), r.GetPlanId(), r.GetExpiresAt().AsTime()))
}

func (s *Server) ChangePlan(ctx context.Context, r *pb.PlanRequest) (*emptypb.Empty, error) {
	if err := allowedAdmin(ctx); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, rpcError(s.service.ChangePlan(ctx, r.GetUserId(), r.GetPlanId()))
}

func (s *Server) CancelSubscription(ctx context.Context, r *pb.UserRequest) (*emptypb.Empty, error) {
	if err := allowedAdmin(ctx); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, rpcError(s.service.CancelSubscription(ctx, r.GetUserId()))
}

func (s *Server) ReserveUsage(ctx context.Context, r *pb.ReserveRequest) (*pb.Reservation, error) {
	if err := allowed(ctx, r.GetUserId(), true); err != nil {
		return nil, err
	}
	v, err := s.service.ReserveUsage(ctx, r.GetUserId(), r.GetMetric(), r.GetRequestId(), r.GetAmount())
	if err != nil {
		return nil, rpcError(err)
	}
	return &pb.Reservation{ReservationId: v.ID, RequestId: v.RequestID, Metric: v.Metric, Amount: v.Amount, Actual: v.Actual, Status: v.Status, ExpiresAt: ts(v.ExpiresAt)}, nil
}

func (s *Server) CommitUsage(ctx context.Context, r *pb.CommitRequest) (*emptypb.Empty, error) {
	if err := allowed(ctx, r.GetUserId(), true); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, rpcError(s.service.CommitUsage(ctx, r.GetUserId(), r.GetReservationId(), r.GetActual()))
}

func (s *Server) ReleaseUsage(ctx context.Context, r *pb.ReservationRequest) (*emptypb.Empty, error) {
	if err := allowed(ctx, r.GetUserId(), true); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, rpcError(s.service.ReleaseUsage(ctx, r.GetUserId(), r.GetReservationId()))
}

func (s *Server) RenewReservation(ctx context.Context, r *pb.ReservationRequest) (*emptypb.Empty, error) {
	if err := allowed(ctx, r.GetUserId(), true); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, rpcError(s.service.RenewReservation(ctx, r.GetUserId(), r.GetReservationId()))
}

func (s *Server) CheckOperation(ctx context.Context, r *pb.CheckRequest) (*emptypb.Empty, error) {
	if err := allowed(ctx, r.GetUserId(), true); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, rpcError(s.service.CheckOperation(ctx, r.GetUserId(), r.GetMetric(), r.GetAmount()))
}
