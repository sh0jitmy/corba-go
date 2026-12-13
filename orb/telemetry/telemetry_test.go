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
	"encoding/binary"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.opentelemetry.io/otel/codes"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/sh0jitmy/corba-go/orb/cdr"
	"github.com/sh0jitmy/corba-go/orb/iiop"
)

func TestIIOPObserverMetricsAndTraces(t *testing.T) {
	t.Parallel()

	spanExporter := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(spanExporter))
	defer func() { _ = tp.Shutdown(context.Background()) }()

	metricReader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(metricReader))
	defer func() { _ = mp.Shutdown(context.Background()) }()

	discardLogger := slog.New(slog.NewJSONHandler(io.Discard, nil))

	srvObs, err := NewIIOPObserver("server", tp, mp, discardLogger)
	if err != nil {
		t.Fatalf("NewIIOPObserver(server) failed: %v", err)
	}
	cliObs, err := NewIIOPObserver("client", tp, mp, discardLogger)
	if err != nil {
		t.Fatalf("NewIIOPObserver(client) failed: %v", err)
	}

	server, err := iiop.NewServerOnAddr("127.0.0.1:0", iiop.WithObserver(srvObs), iiop.WithLogger(discardLogger))
	if err != nil {
		t.Fatalf("NewServerOnAddr failed: %v", err)
	}
	_, portStr, _ := net.SplitHostPort(server.Addr().String())
	portVal, _ := strconv.ParseUint(portStr, 10, 16)

	go func() {
		if err := server.Serve(func(objectKey []byte, operation string, reqPayload []byte) ([]byte, error) {
			if operation == "fail" {
				return nil, errors.New("boom")
			}
			enc := cdr.NewEncoder(binary.LittleEndian)
			enc.EncodeString("ok")
			return enc.Bytes(), nil
		}); err != nil && !errors.Is(err, net.ErrClosed) {
			t.Errorf("Serve error: %v", err)
		}
	}()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = server.Shutdown(ctx)
	})

	client, err := iiop.NewClient("127.0.0.1", uint16(portVal),
		iiop.WithClientObserver(cliObs),
		iiop.WithClientTimeout(2*time.Second),
	)
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}

	if _, err := client.Invoke([]byte("Math"), "Add", nil); err != nil {
		t.Fatalf("Invoke(Add) failed: %v", err)
	}
	if _, err := client.Invoke([]byte("Math"), "fail", nil); err == nil {
		t.Fatal("expected Invoke(fail) to return error")
	}
	_ = client.Close()

	// Shut down server cleanly before reading spans/metrics so all server-side
	// OnRequestEnd callbacks have completed deterministically.
	shutCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := server.Shutdown(shutCtx); err != nil {
		t.Fatalf("server.Shutdown failed: %v", err)
	}

	// Verify recorded spans
	spans := spanExporter.GetSpans()
	if len(spans) < 4 {
		t.Fatalf("expected at least 4 spans (2 client + 2 server), got %d", len(spans))
	}
	var sawOk, sawErr bool
	for _, s := range spans {
		switch s.Status.Code {
		case codes.Ok:
			sawOk = true
		case codes.Error:
			sawErr = true
		}
	}
	if !sawOk || !sawErr {
		t.Errorf("expected both Ok and Error spans, got sawOk=%v sawErr=%v", sawOk, sawErr)
	}

	// Verify recorded OTel metrics
	var rm metricdata.ResourceMetrics
	if err := metricReader.Collect(context.Background(), &rm); err != nil {
		t.Fatalf("metricReader.Collect failed: %v", err)
	}
	found := make(map[string]bool)
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			found[m.Name] = true
		}
	}
	for _, want := range []string{
		"corba.iiop.requests",
		"corba.iiop.request.duration",
		"corba.iiop.errors",
		"corba.iiop.connections.active",
		"corba.iiop.bytes.received",
		"corba.iiop.bytes.sent",
	} {
		if !found[want] {
			t.Errorf("missing expected OTel metric %q", want)
		}
	}
}

func TestServiceMetrics(t *testing.T) {
	t.Parallel()

	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	defer func() { _ = mp.Shutdown(context.Background()) }()

	nm, err := NewNamingMetrics(mp)
	if err != nil {
		t.Fatalf("NewNamingMetrics failed: %v", err)
	}
	nm.AddBindings(context.Background(), 1)
	nm.RecordOperation(context.Background(), "bind", nil)
	nm.RecordOperation(context.Background(), "resolve", errors.New("not found"))

	em, err := NewEventMetrics(mp)
	if err != nil {
		t.Fatalf("NewEventMetrics failed: %v", err)
	}
	em.AddConsumers(context.Background(), 2)
	em.RecordPublished(context.Background())
	em.RecordDeliveryFailure(context.Background())

	var rm metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &rm); err != nil {
		t.Fatalf("Collect failed: %v", err)
	}
	found := make(map[string]bool)
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			found[m.Name] = true
		}
	}
	for _, want := range []string{
		"corba.naming.bindings",
		"corba.naming.operations",
		"corba.event.consumers",
		"corba.event.published",
		"corba.event.delivery.failures",
	} {
		if !found[want] {
			t.Errorf("missing expected service metric %q", want)
		}
	}
}

func TestProviderAdminEndpointsAndOTLPExport(t *testing.T) {
	t.Parallel()

	var otlpTraces, otlpMetrics atomic.Int64
	mockOTLP := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/traces":
			otlpTraces.Add(1)
		case "/v1/metrics":
			otlpMetrics.Add(1)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer mockOTLP.Close()

	discardLogger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	provider, err := NewProvider(context.Background(), Config{
		ServiceName:      "corba-test",
		ServiceVersion:   "0.1.0",
		OTLPEndpoint:     mockOTLP.URL,
		OTLPInsecure:     true,
		EnablePrometheus: true,
		EnablePprof:      true,
		Logger:           discardLogger,
	})
	if err != nil {
		t.Fatalf("NewProvider failed: %v", err)
	}

	obs, err := NewIIOPObserver("server", provider.TracerProvider(), provider.MeterProvider(), discardLogger)
	if err != nil {
		t.Fatalf("NewIIOPObserver failed: %v", err)
	}
	ctx := obs.OnRequestStart(context.Background(), iiop.RequestInfo{ObjectKey: "NameService", Operation: "resolve"})
	obs.OnRequestEnd(ctx, iiop.RequestInfo{ObjectKey: "NameService", Operation: "resolve", ReqBytes: 32}, iiop.ReplyInfo{ReplyBytes: 64, Duration: 5 * time.Millisecond})

	handler := provider.Handler()

	// Check /healthz
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"ok"`) {
		t.Errorf("unexpected /healthz response: code=%d body=%s", rec.Code, rec.Body.String())
	}

	// Check /readyz (ready -> not_ready)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("expected 200 on /readyz, got %d", rec.Code)
	}
	provider.SetReady(false)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("expected 503 on /readyz when not ready, got %d", rec.Code)
	}

	// Check /metrics exposes OTel metrics in Prometheus format
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "corba_iiop_requests") {
		t.Errorf("unexpected /metrics output: code=%d body=%s", rec.Code, rec.Body.String())
	}

	// Shutdown flushes OTLP traces and metrics to mock collector
	shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := provider.Shutdown(shutCtx); err != nil {
		t.Fatalf("Provider.Shutdown failed: %v", err)
	}
	if otlpTraces.Load() == 0 {
		t.Error("expected mock OTLP collector to receive traces on shutdown")
	}
	if otlpMetrics.Load() == 0 {
		t.Error("expected mock OTLP collector to receive metrics on shutdown")
	}
}
