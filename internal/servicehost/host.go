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

package servicehost

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"os"
	"strconv"
	"time"

	"go.opentelemetry.io/otel/metric"

	corbago "github.com/sh0jitmy/corba-go"
	"github.com/sh0jitmy/corba-go/orb/iiop"
	"github.com/sh0jitmy/corba-go/orb/iop"
	"github.com/sh0jitmy/corba-go/orb/telemetry"
)

// Config controls the shared lifecycle of a CORBA IIOP service binary.
type Config struct {
	ServiceName     string
	ServiceVersion  string
	ListenAddr      string // e.g. ":2809" or "127.0.0.1:0"
	IORHost         string // Host written into IOR when IORFile is set (default: "127.0.0.1")
	IORTypeID       string // TypeID written into IOR when IORFile is set
	IORObjectKey    string // ObjectKey written into IOR when IORFile is set
	IORFile         string // Optional file path to write stringified IOR on startup
	MetricsAddr     string // Admin HTTP address for /metrics, /healthz, /readyz
	OTLPEndpoint    string
	OTLPInsecure    bool
	EnablePprof     bool
	SetGlobalOTel   bool
	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	ShutdownTimeout time.Duration
	Logger          *slog.Logger
}

// ParseFlags parses common CORBA service CLI flags into a Config.
func ParseFlags(serviceName string, defaultPort uint, defaultMetricsAddr string, iorTypeID, iorObjectKey string) Config {
	port := flag.Uint("port", defaultPort, "IIOP listen port (0 for ephemeral)")
	host := flag.String("host", "", "Listen host (empty binds all interfaces)")
	iorHost := flag.String("ior-host", "127.0.0.1", "Host advertised in generated IOR file")
	iorFile := flag.String("ior-file", "", "Optional path to write stringified service IOR")
	metricsAddr := flag.String("metrics-addr", defaultMetricsAddr, "Admin HTTP address for /metrics, /healthz, /readyz (empty to disable)")
	otlpEndpoint := flag.String("otlp-endpoint", "", "OTLP HTTP endpoint (falls back to OTEL_EXPORTER_OTLP_ENDPOINT)")
	otlpInsecure := flag.Bool("otlp-insecure", true, "Use insecure HTTP for OTLP export")
	enablePprof := flag.Bool("enable-pprof", false, "Enable /debug/pprof/ on admin server")
	flag.Parse()

	listenAddr := fmt.Sprintf("%s:%d", *host, *port)
	return Config{
		ServiceName:     serviceName,
		ServiceVersion:  corbago.Version,
		ListenAddr:      listenAddr,
		IORHost:         *iorHost,
		IORTypeID:       iorTypeID,
		IORObjectKey:    iorObjectKey,
		IORFile:         *iorFile,
		MetricsAddr:     *metricsAddr,
		OTLPEndpoint:    *otlpEndpoint,
		OTLPInsecure:    *otlpInsecure,
		EnablePprof:     *enablePprof,
		SetGlobalOTel:   true,
		ReadTimeout:     30 * time.Second,
		WriteTimeout:    30 * time.Second,
		ShutdownTimeout: 5 * time.Second,
	}
}

// RouterBuilder constructs the service's IIOP router using the initialized MeterProvider and logger.
type RouterBuilder func(mp metric.MeterProvider, logger *slog.Logger) (*iiop.Router, error)

// Host encapsulates a bound IIOP server, its router, and its OpenTelemetry provider.
type Host struct {
	cfg      Config
	logger   *slog.Logger
	provider *telemetry.Provider
	server   *iiop.Server
	router   *iiop.Router
	port     uint16
}

// Start initializes OpenTelemetry, binds the admin server and IIOP listener,
// and optionally writes the service's stringified IOR to cfg.IORFile.
func Start(ctx context.Context, cfg Config, buildRouter RouterBuilder) (*Host, error) {
	if cfg.ServiceVersion == "" {
		cfg.ServiceVersion = corbago.Version
	}
	if cfg.ShutdownTimeout <= 0 {
		cfg.ShutdownTimeout = 5 * time.Second
	}
	if cfg.IORHost == "" {
		cfg.IORHost = "127.0.0.1"
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}

	provider, err := telemetry.NewProvider(ctx, telemetry.Config{
		ServiceName:      cfg.ServiceName,
		ServiceVersion:   cfg.ServiceVersion,
		OTLPEndpoint:     cfg.OTLPEndpoint,
		OTLPInsecure:     cfg.OTLPInsecure,
		EnablePrometheus: true,
		MetricsAddr:      cfg.MetricsAddr,
		EnablePprof:      cfg.EnablePprof,
		SetGlobal:        cfg.SetGlobalOTel,
		Logger:           logger,
	})
	if err != nil {
		return nil, fmt.Errorf("initialize OpenTelemetry provider: %w", err)
	}
	if err := provider.StartAdminServer(); err != nil {
		_ = provider.Shutdown(context.Background())
		return nil, fmt.Errorf("start admin server: %w", err)
	}

	obs, err := telemetry.NewIIOPObserver("server", provider.TracerProvider(), provider.MeterProvider(), logger)
	if err != nil {
		_ = provider.Shutdown(context.Background())
		return nil, fmt.Errorf("create IIOP observer: %w", err)
	}

	router, err := buildRouter(provider.MeterProvider(), logger)
	if err != nil {
		_ = provider.Shutdown(context.Background())
		return nil, fmt.Errorf("build service router: %w", err)
	}

	server, err := iiop.NewServerOnAddr(cfg.ListenAddr,
		iiop.WithLogger(logger),
		iiop.WithObserver(obs),
		iiop.WithReadTimeout(cfg.ReadTimeout),
		iiop.WithWriteTimeout(cfg.WriteTimeout),
		iiop.WithObjectLocator(router.Locator()),
	)
	if err != nil {
		_ = provider.Shutdown(context.Background())
		return nil, fmt.Errorf("start IIOP server on %s: %w", cfg.ListenAddr, err)
	}

	_, portStr, err := net.SplitHostPort(server.Addr().String())
	if err != nil {
		_ = server.Close()
		_ = provider.Shutdown(context.Background())
		return nil, fmt.Errorf("parse bound address: %w", err)
	}
	portVal, err := strconv.ParseUint(portStr, 10, 16)
	if err != nil {
		_ = server.Close()
		_ = provider.Shutdown(context.Background())
		return nil, fmt.Errorf("parse bound port: %w", err)
	}

	h := &Host{
		cfg:      cfg,
		logger:   logger,
		provider: provider,
		server:   server,
		router:   router,
		port:     uint16(portVal), //#nosec G115 -- ParseUint bitSize is 16
	}

	if cfg.IORFile != "" && cfg.IORObjectKey != "" {
		iorStr := h.StringifyIOR(cfg.IORTypeID, cfg.IORObjectKey)
		if err := os.WriteFile(cfg.IORFile, []byte(iorStr+"\n"), 0o600); err != nil {
			_ = server.Close()
			_ = provider.Shutdown(context.Background())
			return nil, fmt.Errorf("write IOR file %s: %w", cfg.IORFile, err)
		}
	}

	return h, nil
}

// Addr returns the bound IIOP TCP address.
func (h *Host) Addr() net.Addr {
	return h.server.Addr()
}

// Port returns the bound IIOP TCP port.
func (h *Host) Port() uint16 {
	return h.port
}

// AdminAddr returns the bound admin HTTP address (empty if disabled).
func (h *Host) AdminAddr() string {
	return h.provider.AdminAddr()
}

// Provider returns the initialized OpenTelemetry Provider.
func (h *Host) Provider() *telemetry.Provider {
	return h.provider
}

// StringifyIOR generates a standard "IOR:..." string pointing to this host.
func (h *Host) StringifyIOR(typeID, objectKey string) string {
	return iop.NewIOR(typeID, h.cfg.IORHost, h.port, []byte(objectKey)).StringifyIOR()
}

// Serve serves IIOP requests until ctx is canceled or an unexpected accept error occurs,
// then performs graceful shutdown of both the IIOP server and OpenTelemetry provider.
func (h *Host) Serve(ctx context.Context) error {
	h.logger.Info("CORBA service started",
		slog.String("service", h.cfg.ServiceName),
		slog.String("addr", h.server.Addr().String()),
		slog.String("admin_addr", h.provider.AdminAddr()),
	)

	stopDone := make(chan struct{})
	go func() {
		defer close(stopDone)
		<-ctx.Done()
		h.logger.Info("shutting down CORBA service", slog.String("service", h.cfg.ServiceName))
		shutCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), h.cfg.ShutdownTimeout)
		defer cancel()
		_ = h.server.Shutdown(shutCtx)
		_ = h.provider.Shutdown(shutCtx)
	}()

	err := h.server.Serve(h.router.Handler())
	if ctx.Err() != nil {
		<-stopDone
		return nil
	}
	if err != nil && !errors.Is(err, net.ErrClosed) {
		return fmt.Errorf("serve %s: %w", h.cfg.ServiceName, err)
	}
	return nil
}
