package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"rate-limiter/internal/bootstrap"
	"rate-limiter/internal/config"
)

func main() {
	cfgPath := "config/config.yaml"
	cfg, err := config.Load(cfgPath)
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	bundle, err := bootstrap.Build(cfg)
	if err != nil {
		log.Fatalf("failed to build application: %v", err)
	}

	startServers(cfg, bundle)

	go watchConfig(cfgPath, bundle)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	fmt.Println("\nshutting down...")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	bundle.Shutdown(ctx)

	fmt.Println("shutdown complete")
}

func startServers(cfg config.AppConfig, b *bootstrap.Bundle) {
	grpcAddr := fmt.Sprintf(":%d", cfg.Server.GRPCPort)
	grpcLn, err := net.Listen("tcp", grpcAddr)
	if err != nil {
		log.Fatalf("failed to listen on gRPC port: %v", err)
	}

	go func() {
		log.Printf("gRPC server starting on %s", grpcAddr)
		if err := b.GRPC.Serve(grpcLn); err != nil {
			log.Fatalf("gRPC server failed: %v", err)
		}
	}()

	if cfg.Server.Cluster.Enabled && b.Cluster != nil {
		clusterAddr := fmt.Sprintf(":%d", cfg.Server.Cluster.BindPort+1000)
		ln, err := net.Listen("tcp", clusterAddr)
		if err != nil {
			log.Printf("warning: failed to listen on cluster port: %v", err)
		} else {
			go func() {
				log.Printf("cluster gRPC server starting on %s", clusterAddr)
				if err := b.Cluster.Serve(ln); err != nil {
					log.Printf("cluster gRPC server failed: %v", err)
				}
			}()
		}
	}

	go func() {
		log.Printf("HTTP server starting on %s", b.HTTP.Addr)
		if err := b.HTTP.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("HTTP server failed: %v", err)
		}
	}()
}

func watchConfig(cfgPath string, b *bootstrap.Bundle) {
	log.Printf("watching %s for config changes", cfgPath)
	if err := config.Watch(cfgPath, func(newCfg config.AppConfig) {
		newRules := bootstrap.MakeRules(newCfg.Rules)
		if err := b.ConfigManager.LoadRules(newRules); err != nil {
			log.Printf("failed to reload config: %v", err)
			return
		}
		b.Metrics.SetRulesLoaded(len(newRules))
		log.Printf("config reloaded: %d rules", len(newRules))
	}); err != nil {
		log.Printf("config watch failed: %v", err)
	}
}
