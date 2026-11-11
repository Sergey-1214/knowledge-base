package client

import (
	"context"
	"fmt"

	pb "github.com/Sergey-1214/knowledge-base/api_gateway/gen/subscription/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
)

// NewSubscriptionClient authenticates gateway calls using the internal service
// token. Incoming HTTP Authorization headers are never forwarded upstream.
func NewSubscriptionClient(address, token string) (pb.SubscriptionServiceClient, *grpc.ClientConn, error) {
	if len(token) < 32 {
		return nil, nil, fmt.Errorf("SUBSCRIPTION_SERVICE_TOKEN must contain at least 32 bytes")
	}
	conn, err := grpc.NewClient(address,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithUnaryInterceptor(func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoke grpc.UnaryInvoker, options ...grpc.CallOption) error {
			md, _ := metadata.FromOutgoingContext(ctx)
			md = md.Copy()
			md.Set("authorization", "Bearer "+token)
			return invoke(metadata.NewOutgoingContext(ctx, md), method, req, reply, cc, options...)
		}),
	)
	if err != nil {
		return nil, nil, fmt.Errorf("create subscription client: %w", err)
	}
	return pb.NewSubscriptionServiceClient(conn), conn, nil
}
