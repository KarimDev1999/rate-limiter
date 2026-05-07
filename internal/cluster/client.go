package cluster

import (
	"context"
	"fmt"
	"sync"
	"time"

	"rate-limiter/internal/domain"
	"rate-limiter/internal/metrics"
	clusterv1 "rate-limiter/proto/cluster/v1"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type GRPCChecker struct {
	mu      sync.Mutex
	conns   map[string]*grpc.ClientConn
	timeout time.Duration
	met     *metrics.Metrics
}

func NewGRPCChecker(timeout time.Duration, met *metrics.Metrics) *GRPCChecker {
	return &GRPCChecker{
		conns:   make(map[string]*grpc.ClientConn),
		timeout: timeout,
		met:     met,
	}
}

func (g *GRPCChecker) Check(ctx context.Context, addr string, key string, rule domain.Rule, cost int64) (domain.CheckResponse, error) {
	start := time.Now()

	conn, err := g.getConn(addr)
	if err != nil {
		if g.met != nil {
			g.met.RecordRemoteCheck(false, time.Since(start))
		}
		return domain.CheckResponse{}, err
	}

	client := clusterv1.NewClusterServiceClient(conn)

	reqCtx, cancel := context.WithTimeout(ctx, g.timeout)
	defer cancel()

	resp, err := client.NodeCheck(reqCtx, &clusterv1.NodeCheckRequest{
		Key:       key,
		Rule:      rule.Name,
		Cost:      cost,
		Limit:     rule.Limit,
		WindowMs:  rule.Window.Milliseconds(),
		Algorithm: string(rule.Algorithm),
	})
	if err != nil {
		if g.met != nil {
			g.met.RecordRemoteCheck(false, time.Since(start))
		}
		return domain.CheckResponse{}, err
	}

	if g.met != nil {
		g.met.RecordRemoteCheck(true, time.Since(start))
	}

	return domain.CheckResponse{
		Allowed:      resp.Allowed,
		Remaining:    resp.Remaining,
		RetryAfterMs: resp.RetryAfterMs,
		Limit:        resp.Limit,
	}, nil
}

func (g *GRPCChecker) getConn(addr string) (*grpc.ClientConn, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if conn, ok := g.conns[addr]; ok {
		return conn, nil
	}

	conn, err := grpc.NewClient(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		return nil, fmt.Errorf("grpc dial to %s: %w", addr, err)
	}

	g.conns[addr] = conn
	return conn, nil
}

func (g *GRPCChecker) Close() error {
	g.mu.Lock()
	defer g.mu.Unlock()

	var firstErr error
	for addr, conn := range g.conns {
		if err := conn.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
		delete(g.conns, addr)
	}
	return firstErr
}
