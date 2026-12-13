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
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel/metric"

	"github.com/sh0jitmy/corba-go/orb/iiop"
	"github.com/sh0jitmy/corba-go/orb/iop"
)

func TestHostLifecycleAndIORFile(t *testing.T) {
	t.Parallel()

	iorPath := filepath.Join(t.TempDir(), "svc.ior")
	discardLogger := slog.New(slog.NewJSONHandler(io.Discard, nil))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	host, err := Start(ctx, Config{
		ServiceName:  "test-service",
		ListenAddr:   "127.0.0.1:0",
		IORHost:      "127.0.0.1",
		IORTypeID:    "IDL:Test/Obj:1.0",
		IORObjectKey: "TestObj",
		IORFile:      iorPath,
		MetricsAddr:  "127.0.0.1:0",
		Logger:       discardLogger,
	}, func(_ metric.MeterProvider, _ *slog.Logger) (*iiop.Router, error) {
		r := iiop.NewRouter()
		r.Register("TestObj", func(_ []byte, _ string, payload []byte) ([]byte, error) {
			return payload, nil
		})
		return r, nil
	})
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}

	serveErrCh := make(chan error, 1)
	go func() {
		serveErrCh <- host.Serve(ctx)
	}()

	// Verify IOR file was written and parses to the bound port
	rawIOR, err := os.ReadFile(filepath.Clean(iorPath))
	if err != nil {
		t.Fatalf("ReadFile(IOR) failed: %v", err)
	}
	parsed, err := iop.ParseIOR(strings.TrimSpace(string(rawIOR)))
	if err != nil {
		t.Fatalf("ParseIOR failed: %v", err)
	}
	prof, err := iop.ParseIIOPProfile(parsed.Profiles[0].ProfileData)
	if err != nil {
		t.Fatalf("ParseIIOPProfile failed: %v", err)
	}
	if prof.Port != host.Port() || string(prof.ObjectKey) != "TestObj" {
		t.Fatalf("unexpected profile: %+v (want port %d)", prof, host.Port())
	}

	// Verify admin /healthz endpoint responds
	httpClient := &http.Client{Timeout: 2 * time.Second}
	resp, err := httpClient.Get("http://" + host.AdminAddr() + "/healthz")
	if err != nil {
		t.Fatalf("GET /healthz failed: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /healthz, got %d", resp.StatusCode)
	}

	// Verify graceful shutdown on context cancel
	cancel()
	select {
	case err := <-serveErrCh:
		if err != nil {
			t.Fatalf("Serve returned unexpected error: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for Host.Serve to shut down")
	}
}
