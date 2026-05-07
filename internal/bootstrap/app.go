package bootstrap

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"rate-limiter/internal/app"
	"rate-limiter/internal/cluster"
	"rate-limiter/internal/config"
	"rate-limiter/internal/domain"
	"rate-limiter/internal/infrastructure/store"
	"rate-limiter/internal/metrics"
	grpcserver "rate-limiter/internal/transport/grpc"
	httpserver "rate-limiter/internal/transport/http"

	"google.golang.org/grpc"
)

type Bundle struct {
	Metrics        *metrics.Metrics
	Store          store.Store
	ConfigManager  *app.ConfigManager
	Limiter        *app.LimiterService
	ClusterManager *cluster.ClusterManager
	ClusterChecker *cluster.GRPCChecker
	HTTP           *http.Server
	GRPC           *grpc.Server
	Cluster        *grpc.Server
}

func Build(cfg config.AppConfig) (*Bundle, error) {
	m, mainStore, cm, clusterChecker, err := buildStore(cfg)
	if err != nil {
		return nil, err
	}

	configManager := app.NewConfigManager()

	rules := MakeRules(cfg.Rules)
	if err := configManager.LoadRules(rules); err != nil {
		return nil, fmt.Errorf("load rules: %w", err)
	}
	m.SetRulesLoaded(len(rules))

	limiter := app.NewLimiterService(mainStore, configManager, m)

	return &Bundle{
		Metrics:        m,
		Store:          mainStore,
		ConfigManager:  configManager,
		Limiter:        limiter,
		ClusterManager: cm,
		ClusterChecker: clusterChecker,
		HTTP:           httpserver.NewServer(limiter, m, cfg.Server.HTTPPort, cfg.Server.Debug),
		GRPC:           grpcserver.NewServer(limiter),
		Cluster:        grpcserver.NewClusterServer(limiter),
	}, nil
}

func buildStore(cfg config.AppConfig) (*metrics.Metrics, store.Store, *cluster.ClusterManager, *cluster.GRPCChecker, error) {
	m := metrics.NewMetrics()

	if cfg.Server.Cluster.Enabled {
		clusterChecker := cluster.NewGRPCChecker(500*time.Millisecond, m)

		clusterCfg := cluster.Config{
			NodeName:  cfg.Server.Cluster.NodeName,
			BindAddr:  cfg.Server.Cluster.BindAddr,
			BindPort:  cfg.Server.Cluster.BindPort,
			GRPCPort:  cfg.Server.Cluster.BindPort + 1000,
			JoinAddrs: cfg.Server.Cluster.JoinAddrs,
			Metrics:   m,
		}

		cm, err := cluster.NewClusterManager(clusterCfg, clusterChecker)
		if err != nil {
			return nil, nil, nil, nil, fmt.Errorf("create cluster: %w", err)
		}

		mainStore := store.NewDistributedStore(cm)
		return m, mainStore, cm, clusterChecker, nil
	}

	switch cfg.Server.Backend {
	case "redis":
		rs := store.NewRedisStore(cfg.Server.Redis.Addr, cfg.Server.Redis.Password, cfg.Server.Redis.DB)
		if err := rs.LoadScripts(context.Background()); err != nil {
			return nil, nil, nil, nil, fmt.Errorf("load redis scripts: %w", err)
		}
		return m, &store.DistributedStoreAdapter{Store: rs}, nil, nil, nil
	default:
		return m, store.NewMemoryStore(), nil, nil, nil
	}
}

func (b *Bundle) Shutdown(ctx context.Context) {
	b.HTTP.Shutdown(ctx)
	b.GRPC.GracefulStop()
	if b.Cluster != nil {
		b.Cluster.GracefulStop()
	}
	if b.ClusterManager != nil {
		b.ClusterManager.Leave()
	}
	if b.ClusterChecker != nil {
		b.ClusterChecker.Close()
	}
	b.Store.Close()
}

func MakeRules(cfgRules []config.RuleConfig) []domain.Rule {
	rules := make([]domain.Rule, len(cfgRules))
	for i, r := range cfgRules {
		rules[i] = domain.Rule{
			Name:      r.Name,
			Limit:     r.Limit,
			Window:    config.ParseDuration(r.Window),
			Algorithm: domain.AlgorithmType(r.Algorithm),
		}
	}
	return rules
}
