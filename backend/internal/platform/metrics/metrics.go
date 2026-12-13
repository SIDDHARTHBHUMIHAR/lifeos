// Package metrics exposes Prometheus metrics for the API and the worker on a separate,
// internal-only listener (METRICS_ADDR), never through the public router.
package metrics

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/hibiken/asynq"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Registry holds every LifeOS metric (a private registry: no surprise globals from libraries).
var Registry = prometheus.NewRegistry()

var (
	httpRequests = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "lifeos_http_requests_total",
		Help: "HTTP requests by method, route template and status code.",
	}, []string{"method", "route", "status"})
	httpDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "lifeos_http_request_duration_seconds",
		Help:    "HTTP request latency by method and route template.",
		Buckets: []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10, 30},
	}, []string{"method", "route"})
	jobs = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "lifeos_jobs_total",
		Help: "Background jobs by type and result (ok/error).",
	}, []string{"type", "result"})
	jobDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "lifeos_job_duration_seconds",
		Help:    "Background job duration by type.",
		Buckets: []float64{.01, .05, .1, .5, 1, 5, 15, 30, 60, 120},
	}, []string{"type"})

	external = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "lifeos_external_requests_total",
		Help: "Calls to outside services (github, leetcode, ai, push) by result: ok, client_error, server_error, network_error.",
	}, []string{"service", "result"})
	syncRuns = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "lifeos_sync_runs_total",
		Help: "Integration synchronisations by provider and result (ok/error).",
	}, []string{"provider", "result"})
	notificationsSent = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "lifeos_notifications_delivered_total",
		Help: "Notification deliveries by channel (email/push) and result (ok/error).",
	}, []string{"channel", "result"})
	buildInfo = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "lifeos_build_info",
		Help: "Always 1; the version label is the running release or commit.",
	}, []string{"version"})
)

func init() {
	Registry.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		httpRequests, httpDuration, jobs, jobDuration, external, syncRuns, notificationsSent, buildInfo,
	)
}

// SetBuild publishes the running version (lifeos_build_info).
func SetBuild(version string) { buildInfo.WithLabelValues(version).Set(1) }

// SyncRun counts one integration sync.
func SyncRun(provider string, err error) { syncRuns.WithLabelValues(provider, result(err)).Inc() }

// Delivered counts one notification delivery attempt on a channel.
func Delivered(channel string, err error) {
	notificationsSent.WithLabelValues(channel, result(err)).Inc()
}

// External counts a call to an outside service that isn't made through Transport (e.g. SMTP).
func External(service string, err error) {
	r := "ok"
	if err != nil {
		r = "network_error"
	}
	external.WithLabelValues(service, r).Inc()
}

func result(err error) string {
	if err != nil {
		return "error"
	}
	return "ok"
}

// Transport wraps an HTTP transport so every call to an outside service is counted by result.
func Transport(service string, base http.RoundTripper) http.RoundTripper {
	if base == nil {
		base = http.DefaultTransport
	}
	return roundTripper{service, base}
}

type roundTripper struct {
	service string
	base    http.RoundTripper
}

func (t roundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	res, err := t.base.RoundTrip(req)
	r := "ok"
	switch {
	case err != nil:
		r = "network_error"
	case res.StatusCode >= 500:
		r = "server_error"
	case res.StatusCode >= 400 && res.StatusCode != http.StatusNotFound:
		r = "client_error"
	}
	external.WithLabelValues(t.service, r).Inc()
	return res, err
}

// Gauges registers a collector that, at every scrape, calls fn for the current values of a
// labelled gauge (for state that lives elsewhere: queue sizes, dependency health, …).
func Gauges(name, help string, labels []string, fn func(ctx context.Context) ([]Sample, error)) {
	Registry.MustRegister(&funcCollector{desc: prometheus.NewDesc(name, help, labels, nil), fn: fn})
}

// Sample is one labelled value for Gauges.
type Sample struct {
	Labels []string
	Value  float64
}

type funcCollector struct {
	desc *prometheus.Desc
	fn   func(ctx context.Context) ([]Sample, error)
}

func (f *funcCollector) Describe(ch chan<- *prometheus.Desc) { ch <- f.desc }

func (f *funcCollector) Collect(ch chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	samples, err := f.fn(ctx)
	if err != nil {
		ch <- prometheus.NewInvalidMetric(f.desc, err)
		return
	}
	for _, s := range samples {
		ch <- prometheus.MustNewConstMetric(f.desc, prometheus.GaugeValue, s.Value, s.Labels...)
	}
}

// RegisterDB exports connection pool statistics of a database handle.
func RegisterDB(db *sql.DB, name string) {
	Registry.MustRegister(collectors.NewDBStatsCollector(db, name))
}

// HTTP records each request under its route template (e.g. /api/v1/tasks/:id), which keeps
// the number of series bounded.
func HTTP() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		route := c.FullPath()
		if route == "" {
			route = "unmatched"
		}
		httpRequests.WithLabelValues(c.Request.Method, route, strconv.Itoa(c.Writer.Status())).Inc()
		httpDuration.WithLabelValues(c.Request.Method, route).Observe(time.Since(start).Seconds())
	}
}

// Jobs is asynq middleware recording each task's outcome and duration.
func Jobs(next asynq.Handler) asynq.Handler {
	return asynq.HandlerFunc(func(ctx context.Context, t *asynq.Task) error {
		start := time.Now()
		err := next.ProcessTask(ctx, t)
		result := "ok"
		if err != nil {
			result = "error"
		}
		jobs.WithLabelValues(t.Type(), result).Inc()
		jobDuration.WithLabelValues(t.Type()).Observe(time.Since(start).Seconds())
		return err
	})
}

// Serve starts the internal listener when addr is set and returns a function that stops it.
// It serves /metrics plus any extra internal handlers (e.g. the Alertmanager webhook); none of
// this is reachable through the public reverse proxy.
func Serve(addr string, log *slog.Logger, extra map[string]http.Handler) func(context.Context) {
	if addr == "" {
		return func(context.Context) {}
	}
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.HandlerFor(Registry, promhttp.HandlerOpts{}))
	for path, h := range extra {
		mux.Handle(path, h)
	}
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("metrics server failed", "error", err)
		}
	}()
	log.Info("metrics listening", "addr", addr)
	return func(ctx context.Context) { _ = srv.Shutdown(ctx) }
}
