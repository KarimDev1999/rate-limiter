package metrics

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

type Metrics struct {
	RequestsTotal    *prometheus.CounterVec
	RequestsDuration *prometheus.HistogramVec
	ActiveRequests   prometheus.Gauge
	RulesLoaded      prometheus.Gauge

	ClusterNodes        prometheus.Gauge
	ClusterIsLeader     prometheus.Gauge
	RemoteChecksTotal   *prometheus.CounterVec
	RemoteCheckDuration prometheus.Histogram
}

func NewMetrics() *Metrics {
	return &Metrics{
		RequestsTotal: promauto.NewCounterVec(prometheus.CounterOpts{
			Namespace: "ratelimiter",
			Name:      "requests_total",
			Help:      "Total number of rate limit checks",
		}, []string{"rule", "allowed"}),
		RequestsDuration: promauto.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: "ratelimiter",
			Name:      "request_duration_seconds",
			Help:      "Latency of rate limit checks",
			Buckets:   prometheus.ExponentialBuckets(0.00001, 2, 20),
		}, []string{"rule"}),
		ActiveRequests: promauto.NewGauge(prometheus.GaugeOpts{
			Namespace: "ratelimiter",
			Name:      "active_requests",
			Help:      "Number of in-flight rate limit checks",
		}),
		RulesLoaded: promauto.NewGauge(prometheus.GaugeOpts{
			Namespace: "ratelimiter",
			Name:      "rules_loaded",
			Help:      "Number of active rate limit rules",
		}),
		ClusterNodes: promauto.NewGauge(prometheus.GaugeOpts{
			Namespace: "ratelimiter",
			Name:      "cluster_nodes",
			Help:      "Number of cluster nodes known to this instance",
		}),
		ClusterIsLeader: promauto.NewGauge(prometheus.GaugeOpts{
			Namespace: "ratelimiter",
			Name:      "cluster_is_leader",
			Help:      "1 if this node is the cluster leader, 0 otherwise",
		}),
		RemoteChecksTotal: promauto.NewCounterVec(prometheus.CounterOpts{
			Namespace: "ratelimiter",
			Name:      "cluster_remote_checks_total",
			Help:      "Rate-limit checks forwarded to a remote cluster node",
		}, []string{"result"}),
		RemoteCheckDuration: promauto.NewHistogram(prometheus.HistogramOpts{
			Namespace: "ratelimiter",
			Name:      "cluster_remote_check_duration_seconds",
			Help:      "Latency of successful remote node checks",
			Buckets:   prometheus.ExponentialBuckets(0.0001, 2, 14),
		}),
	}
}

func (m *Metrics) Record(ruleName string, allowed bool, duration time.Duration) {
	m.RequestsTotal.WithLabelValues(ruleName, boolStr(allowed)).Inc()
	m.RequestsDuration.WithLabelValues(ruleName).Observe(duration.Seconds())
}

func (m *Metrics) Enter() { m.ActiveRequests.Inc() }
func (m *Metrics) Exit()  { m.ActiveRequests.Dec() }

func (m *Metrics) SetRulesLoaded(n int)  { m.RulesLoaded.Set(float64(n)) }
func (m *Metrics) SetClusterNodes(n int) { m.ClusterNodes.Set(float64(n)) }
func (m *Metrics) SetIsLeader(v float64) { m.ClusterIsLeader.Set(v) }

func (m *Metrics) RecordRemoteCheck(success bool, dur time.Duration) {
	result := "ok"
	if !success {
		result = "error"
	}
	m.RemoteChecksTotal.WithLabelValues(result).Inc()
	if success {
		m.RemoteCheckDuration.Observe(dur.Seconds())
	}
}

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}
