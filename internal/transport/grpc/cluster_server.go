package grpc

import (
	"context"

	"rate-limiter/internal/app"
	"rate-limiter/internal/domain"
	clusterv1 "rate-limiter/proto/cluster/v1"

	"google.golang.org/grpc"
)

type ClusterServer struct {
	clusterv1.UnimplementedClusterServiceServer
	limiter *app.LimiterService
}

func NewClusterServer(limiter *app.LimiterService) *grpc.Server {
	s := grpc.NewServer()
	srv := &ClusterServer{limiter: limiter}
	clusterv1.RegisterClusterServiceServer(s, srv)
	return s
}

func (s *ClusterServer) NodeCheck(ctx context.Context, req *clusterv1.NodeCheckRequest) (*clusterv1.NodeCheckResponse, error) {
	resp, err := s.limiter.Check(domain.CheckRequest{
		Key:  req.Key,
		Rule: req.Rule,
		Cost: req.Cost,
	})
	if err != nil {
		return nil, err
	}

	return &clusterv1.NodeCheckResponse{
		Allowed:      resp.Allowed,
		Remaining:    resp.Remaining,
		RetryAfterMs: resp.RetryAfterMs,
		Limit:        resp.Limit,
	}, nil
}
