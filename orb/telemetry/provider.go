// Copyright 2026- The corba-go Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package telemetry

import (
	"context"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/pprof"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	otelprom "go.opentelemetry.io/otel/exporters/prometheus"
	"go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
	"go.opentelemetry.io/otel/trace"
)

// Config controls OpenTelemetry tracing, metrics, and the admin HTTP endpoint.
type Config struct {
	ServiceName      string
	ServiceVersion   string
	OTLPEndpoint     string // e.g. "localhost:4318" or "http://localhost:4318"; falls back to OTEL_EXPORTER_OTLP_ENDPOINT
	OTLPInsecure     bool
	EnablePrometheus bool
	MetricsAddr      string // e.g. "127.0.0.1:9090" (empty disables listening)
	EnablePprof      bool   // Exposes /debug/pprof/ (including Go 1.27 goroutineleak) on MetricsAddr
	SetGlobal        bool
	Logger           *slog.Logger
}

// Provider manages OpenTelemetry TracerProvider, MeterProvider, and the optional admin HTTP server.
type Provider struct {
	cfg            Config
	tracerProvider *sdktrace.TracerProvider
	meterProvider  *sdkmetric.MeterProvider
	promRegistry   *prometheus.Registry
	adminServer    *http.Server
	adminListener  net.Listener
	ready          atomic.Bool
	logger         *slog.Logger
}

// NewProvider initializes OpenTelemetry providers based on cfg.
func NewProvider(ctx context.Context, cfg Config) (*Provider, error) {
	if cfg.ServiceName == "" {
		cfg.ServiceName = "corba-go"
	}
	if cfg.OTLPEndpoint == "" {
		cfg.OTLPEndpoint = os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}

	res, err := resource.New(ctx,
		resource.WithAttributes(
			semconv.ServiceName(cfg.ServiceName),
			semconv.ServiceVersion(cfg.ServiceVersion),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("create otel resource: %w", err)
	}

	var traceOpts []sdktrace.TracerProviderOption
	traceOpts = append(traceOpts, sdktrace.WithResource(res))

	var metricOpts []sdkmetric.Option
	metricOpts = append(metricOpts, sdkmetric.WithResource(res))

	var promReg *prometheus.Registry
	if cfg.EnablePrometheus {
		promReg = prometheus.NewRegistry()
		promExporter, pErr := otelprom.New(otelprom.WithRegisterer(promReg))
		if pErr != nil {
			return nil, fmt.Errorf("create otel prometheus exporter: %w", pErr)
		}
		metricOpts = append(metricOpts, sdkmetric.WithReader(promExporter))
	}

	if cfg.OTLPEndpoint != "" {
		endpoint, insecure := normalizeOTLPEndpoint(cfg.OTLPEndpoint, cfg.OTLPInsecure)

		tOpts := []otlptracehttp.Option{otlptracehttp.WithEndpoint(endpoint)}
		mOpts := []otlpmetrichttp.Option{otlpmetrichttp.WithEndpoint(endpoint)}
		if insecure {
			tOpts = append(tOpts, otlptracehttp.WithInsecure())
			mOpts = append(mOpts, otlpmetrichttp.WithInsecure())
		}

		traceExp, tErr := otlptracehttp.New(ctx, tOpts...)
		if tErr != nil {
			return nil, fmt.Errorf("create OTLP trace exporter: %w", tErr)
		}
		traceOpts = append(traceOpts, sdktrace.WithBatcher(traceExp))

		metricExp, mErr := otlpmetrichttp.New(ctx, mOpts...)
		if mErr != nil {
			return nil, fmt.Errorf("create OTLP metric exporter: %w", mErr)
		}
		metricOpts = append(metricOpts, sdkmetric.WithReader(
			sdkmetric.NewPeriodicReader(metricExp, sdkmetric.WithInterval(15*time.Second)),
		))
	}

	tp := sdktrace.NewTracerProvider(traceOpts...)
	mp := sdkmetric.NewMeterProvider(metricOpts...)

	if cfg.SetGlobal {
		otel.SetTracerProvider(tp)
		otel.SetMeterProvider(mp)
	}

	p := &Provider{
		cfg:            cfg,
		tracerProvider: tp,
		meterProvider:  mp,
		promRegistry:   promReg,
		logger:         logger,
	}
	p.ready.Store(true)

	return p, nil
}

func normalizeOTLPEndpoint(raw string, insecure bool) (string, bool) {
	if strings.HasPrefix(raw, "http://") {
		return strings.TrimPrefix(raw, "http://"), true
	}
	if strings.HasPrefix(raw, "https://") {
		return strings.TrimPrefix(raw, "https://"), false
	}
	return raw, insecure
}

// TracerProvider returns the configured OpenTelemetry TracerProvider.
func (p *Provider) TracerProvider() trace.TracerProvider {
	return p.tracerProvider
}

// MeterProvider returns the configured OpenTelemetry MeterProvider.
func (p *Provider) MeterProvider() metric.MeterProvider {
	return p.meterProvider
}

// SetReady updates the readiness status reported by /readyz.
func (p *Provider) SetReady(ready bool) {
	p.ready.Store(ready)
}

type healthResponse struct {
	Status  string `json:"status"`
	Service string `json:"service"`
	Version string `json:"version,omitempty"`
}

// Handler returns the HTTP handler serving /healthz, /readyz, /metrics, and optional /debug/pprof/.
func (p *Provider) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, healthResponse{
			Status:  "ok",
			Service: p.cfg.ServiceName,
			Version: p.cfg.ServiceVersion,
		})
	})
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, _ *http.Request) {
		if !p.ready.Load() {
			writeJSON(w, http.StatusServiceUnavailable, healthResponse{
				Status:  "not_ready",
				Service: p.cfg.ServiceName,
				Version: p.cfg.ServiceVersion,
			})
			return
		}
		writeJSON(w, http.StatusOK, healthResponse{
			Status:  "ready",
			Service: p.cfg.ServiceName,
			Version: p.cfg.ServiceVersion,
		})
	})

	if p.promRegistry != nil {
		mux.Handle("/metrics", promhttp.HandlerFor(p.promRegistry, promhttp.HandlerOpts{}))
	}

	if p.cfg.EnablePprof {
		mux.HandleFunc("/debug/pprof/", pprof.Index)
		mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
		mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
		mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
		mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	}

	return mux
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	data, err := jsonv2.Marshal(payload)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_, _ = w.Write(data)
}

// StartAdminServer binds and starts the local observability HTTP server on cfg.MetricsAddr.
func (p *Provider) StartAdminServer() error {
	if p.cfg.MetricsAddr == "" {
		return nil
	}
	l, err := net.Listen("tcp", p.cfg.MetricsAddr)
	if err != nil {
		return fmt.Errorf("listen admin server on %s: %w", p.cfg.MetricsAddr, err)
	}
	p.adminListener = l
	p.adminServer = &http.Server{
		Handler:           p.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		if err := p.adminServer.Serve(l); err != nil && !errors.Is(err, http.ErrServerClosed) {
			p.logger.Error("observability admin server error", slog.Any("error", err))
		}
	}()

	p.logger.Info("observability admin server started", slog.String("addr", l.Addr().String()))
	return nil
}

// AdminAddr returns the bound admin server address, or empty if not started.
func (p *Provider) AdminAddr() string {
	if p.adminListener == nil {
		return ""
	}
	return p.adminListener.Addr().String()
}

// Shutdown flushes telemetry pipelines and shuts down the admin HTTP server.
func (p *Provider) Shutdown(ctx context.Context) error {
	p.SetReady(false)
	var errs []error
	if p.adminServer != nil {
		if err := p.adminServer.Shutdown(ctx); err != nil {
			errs = append(errs, err)
		}
	}
	if p.tracerProvider != nil {
		if err := p.tracerProvider.Shutdown(ctx); err != nil {
			errs = append(errs, err)
		}
	}
	if p.meterProvider != nil {
		if err := p.meterProvider.Shutdown(ctx); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
