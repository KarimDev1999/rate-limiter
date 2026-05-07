package app

import (
	"time"

	"rate-limiter/internal/domain"
	"rate-limiter/internal/infrastructure/store"
	"rate-limiter/internal/metrics"
)

type LimiterService struct {
	store   store.Store
	config  *ConfigManager
	metrics *metrics.Metrics
}

func NewLimiterService(store store.Store, config *ConfigManager, m *metrics.Metrics) *LimiterService {
	return &LimiterService{
		store:   store,
		config:  config,
		metrics: m,
	}
}

func (s *LimiterService) Check(req domain.CheckRequest) (domain.CheckResponse, error) {
	rule, err := s.config.GetRule(req.Rule)
	if err != nil {
		return domain.CheckResponse{}, err
	}

	cost := req.Cost
	if cost <= 0 {
		cost = 1
	}

	key := req.Key + ":" + req.Rule

	start := time.Now()
	resp := s.store.Check(key, rule, time.Now(), cost)
	elapsed := time.Since(start)

	if s.metrics != nil {
		s.metrics.Record(req.Rule, resp.Allowed, elapsed)
	}

	return resp, nil
}

func (s *LimiterService) CheckBatch(reqs []domain.CheckRequest) []domain.CheckResponse {
	responses := make([]domain.CheckResponse, len(reqs))
	for i, req := range reqs {
		resp, err := s.Check(req)
		if err != nil {
			responses[i] = domain.CheckResponse{Allowed: false, Limit: 0}
			continue
		}
		responses[i] = resp
	}
	return responses
}

func (s *LimiterService) ListRules() map[string]domain.Rule {
	return s.config.ListRules()
}
