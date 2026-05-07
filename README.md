# Rate Limiter

A distributed, high-performance rate-limiting service written in Go. Supports three rate-limiting algorithms, two storage backends (in-memory and Redis), optional multi-node clustering via gossip protocol, and exposes both HTTP and gRPC APIs.

## Table of Contents

- [What It Does](#what-it-does)
- [Architecture](#architecture)
- [Algorithms](#algorithms)
- [Storage Backends](#storage-backends)
- [Configuration](#configuration)
- [Running the Service](#running-the-service)
- [API Reference](#api-reference)

---

## What It Does

The service acts as a centralized rate-limit decision engine. Clients send a `CheckRequest` containing a rule name and a key (e.g. user ID, IP address). The service evaluates the request against a named rule and responds with `allowed: true/false`, the remaining quota, and a `retry_after` duration when the request is denied.

Rules are loaded from a YAML config file and **hot-reloaded** without restart when the file changes.

---

## Architecture

```
cmd/server/main.go          ← entry point, signal handling, graceful shutdown
internal/
  config/                   ← YAML loading + fsnotify file watcher (500ms debounce)
  app/                      ← LimiterService (check/batch) + ConfigManager (rules)
  domain/                   ← algorithm implementations (pure, no I/O)
  infrastructure/store/     ← Memory store (256 shards), Redis store (Lua scripts),
                               Distributed store (consistent hashing)
  transport/
    http/                   ← REST endpoints, buffer pooling, Prometheus metrics
    grpc/                   ← gRPC service + cluster node-to-node gRPC
  cluster/                  ← memberlist gossip, consistent hash ring, leader election
  metrics/                  ← Prometheus counters, histograms, gauges
  ring/                     ← consistent hash ring (150 virtual nodes, FNV32a)
proto/                      ← protobuf definitions + generated Go code
benchmarks/                 ← store-level parallel benchmarks
config/                     ← service config files (cluster.yaml)
deploy/                     ← all deployment infrastructure
  docker-compose.yml
  prometheus/
    prometheus.yml
  grafana/
    provisioning/           ← auto-provisioned datasource + dashboard paths
    dashboards/             ← overview.json, per-rule.json
k8s/                        ← Kubernetes manifests (Deployment, Service, HPA)
scripts/                    ← load testing (k6)
```

**Request flow (single node):**

```
Client → HTTP/gRPC → LimiterService → ConfigManager (resolve rule)
       → Store (memory | redis) → Algorithm.Check() → response
```

**Request flow (cluster mode):**

```
Client → Node A → consistent hash ring → key belongs to Node B?
       → gRPC forward to Node B → Node B checks locally → response
```

---

## Algorithms

All three algorithms share the same interface: given current state, return `(allowed, remaining, retryAfter, newState)`.

### Token Bucket

- Tokens accumulate at a fixed rate.
- Each request consumes `cost` tokens (default `1`).
- Best for: smoothing bursts while allowing short spikes.

```yaml
- name: api
  limit: 100
  window: 1s
  algorithm: token_bucket
```

### Fixed Window

- Divides time into fixed slots of `window` duration.
- Counter resets at the start of each window.
- Simple and predictable; can allow 2× burst at window boundaries.

```yaml
- name: strict
  limit: 10
  window: 1m
  algorithm: fixed_window
```

### Sliding Window

- Blends current-window count with previous-window count weighted by elapsed time.
- `effective = current + prev × (1 − elapsed/window)`
- Smoother than fixed window; uses constant memory per key.

```yaml
- name: burst
  limit: 1000
  window: 1m
  algorithm: sliding_window
```

---

## Storage Backends

### Memory (default)

- 256 shards keyed by FNV32a hash — minimizes lock contention.
- No persistence. Fast; suitable for single-node deployments.

### Redis

- All operations executed as atomic **Lua scripts** (`EVAL`/`EVALSHA`).
- Key TTL = 2× window duration — automatic cleanup.
- Script SHA cached to avoid re-sending script bytes on every call.
- On Redis error the request is **denied** (fail-safe).

### Distributed (cluster mode)

- Wraps the memory store with cluster awareness.
- Uses the consistent hash ring to decide which node owns a key.
- Forwards misses to the owning node via gRPC (500ms timeout, fallback to local).

---

## Configuration

```yaml
server:
  grpc_port: 50051
  http_port: 8081
  backend: memory          # memory | redis
  redis:
    addr: "localhost:6379"
    password: ""
    db: 0
  cluster:
    enabled: false
    node_name: ""          # unique name per node
    bind_addr: "0.0.0.0"
    bind_port: 7946        # gossip port; gRPC cluster port = bind_port + 1000
    join_addrs: []         # addresses of existing cluster nodes

rules:
  - name: default
    limit: 100
    window: 1s
    algorithm: token_bucket

  - name: strict
    limit: 10
    window: 1m
    algorithm: fixed_window

  - name: burst
    limit: 1000
    window: 1m
    algorithm: sliding_window

  - name: api_analytics
    limit: 5000
    window: 1m
    algorithm: token_bucket
```

The config file is watched with `fsnotify`. Saving the file triggers a live rule reload — no restart needed.

---

## Running the Service

### Prerequisites

- Go 1.24+
- Docker & Docker Compose (optional, for Redis / cluster)
- `protoc` + `protoc-gen-go` + `protoc-gen-go-grpc` (only to regenerate proto files)

### Quick start (in-memory, single node)

```bash
go run cmd/server/main.go
# gRPC → :50051
# HTTP → :8081
```

### With Redis backend

```bash
docker run -d -p 6379:6379 redis:7-alpine

# edit config.yaml → backend: redis
go run cmd/server/main.go
```

### Docker

```bash
docker build -t rate-limiter .
docker run -p 8081:8081 -p 50051:50051 rate-limiter
```

### Full cluster (3 nodes + Redis + Prometheus + Grafana)

```bash
docker compose -f deploy/docker-compose.yml up -d
```

| Service    | Address                  |
|------------|--------------------------|
| Node 1     | `http://localhost:8081`  |
| Node 2     | `http://localhost:8082`  |
| Node 3     | `http://localhost:8083`  |
| Prometheus | `http://localhost:9090`  |
| Grafana    | `http://localhost:3000` (admin / admin) |

Grafana starts with two pre-provisioned dashboards under the **Rate Limiter** folder:
- **Overview** — traffic, latency percentiles, allow ratio, per-rule breakdown
- **Per Rule** — drilldown with a `$rule` variable, summary table, bar-gauge comparisons

### Makefile targets

| Target       | Description                               |
|--------------|-------------------------------------------|
| `make build` | Compile binary to `bin/rate-limiter`      |
| `make run`   | `go run cmd/server/main.go`               |
| `make test`  | Tests with `-race` and coverage           |
| `make bench` | Benchmarks (`-benchmem -count=3`)         |
| `make proto` | Regenerate protobuf/gRPC Go code          |
| `make clean` | Remove binary and build cache             |

---

## API Reference

### HTTP

| Method | Path           | Description                        |
|--------|----------------|------------------------------------|
| POST   | `/check`       | Check a single key against a rule  |
| POST   | `/check/batch` | Check multiple keys in one request |
| GET    | `/rules`       | List all loaded rules              |
| GET    | `/health`      | Health check                       |
| GET    | `/stats`       | Request counters (atomic)          |
| GET    | `/metrics`     | Prometheus metrics                 |

**Single check request:**

```bash
curl -X POST http://localhost:8081/check \
  -H 'Content-Type: application/json' \
  -d '{"rule": "default", "key": "user:42", "cost": 1}'
```

```json
{
  "allowed": true,
  "remaining": 99,
  "retry_after": 0
}
```

**Batch check:**

```bash
curl -X POST http://localhost:8081/check/batch \
  -H 'Content-Type: application/json' \
  -d '{
    "requests": [
      {"rule": "default", "key": "user:1"},
      {"rule": "strict",  "key": "user:2"}
    ]
  }'
```

### gRPC

Service: `ratelimiter.v1.RateLimiterService`

| Method       | Request             | Response             |
|--------------|---------------------|----------------------|
| `Check`      | `CheckRequest`      | `CheckResponse`      |
| `CheckBatch` | `CheckBatchRequest` | `CheckBatchResponse` |
