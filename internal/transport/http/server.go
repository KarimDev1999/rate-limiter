package http

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/pprof"
	"time"

	"rate-limiter/internal/app"
	"rate-limiter/internal/buffer"
	"rate-limiter/internal/domain"
	"rate-limiter/internal/metrics"
	"rate-limiter/internal/stats"

	"github.com/prometheus/client_golang/prometheus/promhttp"
)

const maxBodyBytes = 1 << 20 // 1 MiB

type Server struct {
	limiter *app.LimiterService
	metrics *metrics.Metrics
	mux     *http.ServeMux
}

func NewServer(limiter *app.LimiterService, m *metrics.Metrics, port int, debug bool) *http.Server {
	s := &Server{
		limiter: limiter,
		metrics: m,
		mux:     http.NewServeMux(),
	}

	s.mux.HandleFunc("/check", s.handleCheck)
	s.mux.HandleFunc("/check/batch", s.handleCheckBatch)
	s.mux.HandleFunc("/rules", s.handleListRules)
	s.mux.HandleFunc("/health", s.handleHealth)
	s.mux.HandleFunc("/stats", s.handleStats)
	s.mux.Handle("/metrics", promhttp.Handler())

	if debug {
		s.mux.HandleFunc("/debug/pprof/", pprof.Index)
		s.mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
		s.mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
		s.mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
		s.mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	}

	addr := fmt.Sprintf(":%d", port)
	return &http.Server{
		Addr:              addr,
		Handler:           s.mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
}

type checkRequest struct {
	Key  string `json:"key"`
	Rule string `json:"rule"`
	Cost int64  `json:"cost"`
}

type checkResponse struct {
	Allowed      bool  `json:"allowed"`
	Remaining    int64 `json:"remaining"`
	RetryAfterMs int64 `json:"retry_after_ms"`
	Limit        int64 `json:"limit"`
}

func (s *Server) handleCheck(w http.ResponseWriter, r *http.Request) {
	if s.metrics != nil {
		s.metrics.Enter()
		defer s.metrics.Exit()
	}
	stats.Global().Enter()
	defer stats.Global().Exit()

	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	var req checkRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	resp, err := s.limiter.Check(domain.CheckRequest{
		Key:  req.Key,
		Rule: req.Rule,
		Cost: req.Cost,
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	stats.Global().Record(resp.Allowed)

	buf := buffer.Get()
	defer buffer.Put(buf)

	*buf = append(*buf, '{')
	*buf = append(*buf, `"allowed":`...)
	if resp.Allowed {
		*buf = append(*buf, "true"...)
	} else {
		*buf = append(*buf, "false"...)
	}
	*buf = append(*buf, `,"remaining":`...)
	*buf = appendInt(*buf, resp.Remaining)
	*buf = append(*buf, `,"retry_after_ms":`...)
	*buf = appendInt(*buf, resp.RetryAfterMs)
	*buf = append(*buf, `,"limit":`...)
	*buf = appendInt(*buf, resp.Limit)
	*buf = append(*buf, '}')

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write(*buf)
}

func (s *Server) handleCheckBatch(w http.ResponseWriter, r *http.Request) {
	if s.metrics != nil {
		s.metrics.Enter()
		defer s.metrics.Exit()
	}
	stats.Global().Enter()
	defer stats.Global().Exit()

	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	var reqs []checkRequest
	if err := json.NewDecoder(r.Body).Decode(&reqs); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	domainReqs := make([]domain.CheckRequest, len(reqs))
	for i, rq := range reqs {
		domainReqs[i] = domain.CheckRequest{
			Key:  rq.Key,
			Rule: rq.Rule,
			Cost: rq.Cost,
		}
	}

	responses := s.limiter.CheckBatch(domainReqs)

	out := make([]checkResponse, len(responses))
	for i, resp := range responses {
		out[i] = checkResponse{
			Allowed:      resp.Allowed,
			Remaining:    resp.Remaining,
			RetryAfterMs: resp.RetryAfterMs,
			Limit:        resp.Limit,
		}
		stats.Global().Record(resp.Allowed)
	}

	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleListRules(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, http.StatusOK, s.limiter.ListRules())
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, stats.Global().Snapshot())
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

var digits = []byte("0123456789")

func appendInt(buf []byte, n int64) []byte {
	if n == 0 {
		return append(buf, '0')
	}
	if n < 0 {
		buf = append(buf, '-')
		n = -n
	}
	var tmp [20]byte
	i := len(tmp)
	for n > 0 {
		i--
		tmp[i] = digits[n%10]
		n /= 10
	}
	return append(buf, tmp[i:]...)
}
