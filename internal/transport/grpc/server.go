package grpc

import (
	"context"

	v1 "rate-limiter/proto/ratelimiter/v1"

	"rate-limiter/internal/app"
	"rate-limiter/internal/domain"

	"google.golang.org/grpc"
)

type Server struct {
	v1.UnimplementedRateLimiterServiceServer
	limiter *app.LimiterService
}

func NewServer(limiter *app.LimiterService) *grpc.Server {
	s := grpc.NewServer()
	srv := &Server{limiter: limiter}
	v1.RegisterRateLimiterServiceServer(s, srv)
	return s
}

func (s *Server) Check(ctx context.Context, req *v1.CheckRequest) (*v1.CheckResponse, error) {
	domainReq := domain.CheckRequest{
		Key:  req.Key,
		Rule: req.Rule,
		Cost: req.Cost,
	}

	resp, err := s.limiter.Check(domainReq)
	if err != nil {
		return nil, err
	}

	return &v1.CheckResponse{
		Allowed:      resp.Allowed,
		Remaining:    resp.Remaining,
		RetryAfterMs: resp.RetryAfterMs,
		Limit:        resp.Limit,
	}, nil
}

func (s *Server) CheckBatch(ctx context.Context, req *v1.CheckBatchRequest) (*v1.CheckBatchResponse, error) {
	domainReqs := make([]domain.CheckRequest, len(req.Requests))
	for i, r := range req.Requests {
		domainReqs[i] = domain.CheckRequest{
			Key:  r.Key,
			Rule: r.Rule,
			Cost: r.Cost,
		}
	}

	responses := s.limiter.CheckBatch(domainReqs)

	v1Responses := make([]*v1.CheckResponse, len(responses))
	for i, resp := range responses {
		v1Responses[i] = &v1.CheckResponse{
			Allowed:      resp.Allowed,
			Remaining:    resp.Remaining,
			RetryAfterMs: resp.RetryAfterMs,
			Limit:        resp.Limit,
		}
	}

	return &v1.CheckBatchResponse{Responses: v1Responses}, nil
}
