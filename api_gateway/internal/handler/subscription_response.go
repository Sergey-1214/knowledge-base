package handler

import (
	"time"

	pb "github.com/Sergey-1214/knowledge-base/api_gateway/gen/subscription/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type metricJSON struct {
	Name      string     `json:"name"`
	Kind      string     `json:"kind"`
	Limit     int64      `json:"limit"`
	Used      int64      `json:"used"`
	Reserved  int64      `json:"reserved"`
	Remaining int64      `json:"remaining"`
	PeriodEnd *time.Time `json:"period_end,omitempty"`
}
type subscriptionJSON struct {
	ID        string       `json:"id"`
	UserID    string       `json:"user_id"`
	PlanID    int64        `json:"plan_id"`
	PlanName  string       `json:"plan_name"`
	Status    string       `json:"status"`
	CreatedAt *time.Time   `json:"created_at"`
	ExpiresAt *time.Time   `json:"expires_at"`
	Metrics   []metricJSON `json:"metrics"`
}
type planJSON struct {
	ID      int64        `json:"id"`
	Name    string       `json:"name"`
	Metrics []metricJSON `json:"metrics"`
}
type reservationJSON struct {
	ID        string     `json:"reservation_id"`
	RequestID string     `json:"request_id"`
	Metric    string     `json:"metric"`
	Amount    int64      `json:"amount"`
	Actual    int64      `json:"actual"`
	Status    string     `json:"status"`
	ExpiresAt *time.Time `json:"expires_at"`
}

func timestampJSON(value *timestamppb.Timestamp) *time.Time {
	if value == nil {
		return nil
	}
	result := value.AsTime()
	return &result
}
func metricResponses(metrics []*pb.Metric) []metricJSON {
	result := make([]metricJSON, 0, len(metrics))
	for _, metric := range metrics {
		result = append(result, metricJSON{Name: metric.GetName(), Kind: metric.GetKind(), Limit: metric.GetLimit(), Used: metric.GetUsed(), Reserved: metric.GetReserved(), Remaining: metric.GetRemaining(), PeriodEnd: timestampJSON(metric.GetPeriodEnd())})
	}
	return result
}
func subscriptionResponse(value *pb.Subscription) subscriptionJSON {
	return subscriptionJSON{ID: value.GetId(), UserID: value.GetUserId(), PlanID: value.GetPlanId(), PlanName: value.GetPlanName(), Status: value.GetStatus(), CreatedAt: timestampJSON(value.GetCreatedAt()), ExpiresAt: timestampJSON(value.GetExpiresAt()), Metrics: metricResponses(value.GetMetrics())}
}
