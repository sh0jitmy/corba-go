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

package naming

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"strconv"
	"sync"
	"testing"
	"time"

	sdkmetric "go.opentelemetry.io/otel/sdk/metric"

	"github.com/sh0jitmy/corba-go/orb/iiop"
	"github.com/sh0jitmy/corba-go/orb/telemetry"
)

func TestNamingContextUnit(t *testing.T) {
	t.Parallel()

	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	defer func() { _ = mp.Shutdown(context.Background()) }()

	metrics, err := telemetry.NewNamingMetrics(mp)
	if err != nil {
		t.Fatalf("NewNamingMetrics failed: %v", err)
	}
	discardLogger := slog.New(slog.NewJSONHandler(io.Discard, nil))

	ctx := NewNamingContextImpl(WithLogger(discardLogger), WithMetrics(metrics))

	// Empty name should return InvalidName
	if err := ctx.Bind(nil, "IOR:0100"); err == nil {
		t.Fatal("expected InvalidName error for empty name")
	}

	nameV1 := CosNaming_Name{
		{Id: "services", Kind: "dir"},
		{Id: "math", Kind: "v1"},
	}
	nameV2 := CosNaming_Name{
		{Id: "services", Kind: "dir"},
		{Id: "math", Kind: "v2"},
	}

	if err := ctx.Bind(nameV1, "IOR:0100"); err != nil {
		t.Fatalf("Bind v1 failed: %v", err)
	}
	if err := ctx.Bind(nameV2, "IOR:0200"); err != nil {
		t.Fatalf("Bind v2 (distinct Kind) failed: %v", err)
	}
	if ctx.BindingCount() != 2 {
		t.Errorf("BindingCount: got %d, want 2", ctx.BindingCount())
	}
	if err := ctx.Bind(nameV1, "IOR:9999"); err == nil {
		t.Fatal("expected AlreadyBound error on duplicate Bind")
	}

	got, err := ctx.Resolve(nameV1)
	if err != nil || got != "IOR:0100" {
		t.Fatalf("Resolve v1 mismatch: got=%q err=%v", got, err)
	}
	gotV2, err := ctx.Resolve(nameV2)
	if err != nil || gotV2 != "IOR:0200" {
		t.Fatalf("Resolve v2 mismatch: got=%q err=%v", gotV2, err)
	}

	if err := ctx.Rebind(nameV1, "IOR:0300"); err != nil {
		t.Fatalf("Rebind failed: %v", err)
	}
	got, err = ctx.Resolve(nameV1)
	if err != nil || got != "IOR:0300" {
		t.Fatalf("Resolve after Rebind mismatch: got=%q err=%v", got, err)
	}

	if err := ctx.Unbind(nameV1); err != nil {
		t.Fatalf("Unbind failed: %v", err)
	}
	if ctx.BindingCount() != 1 {
		t.Errorf("BindingCount after Unbind: got %d, want 1", ctx.BindingCount())
	}
	if _, err := ctx.Resolve(nameV1); err == nil {
		t.Fatal("expected NotFound error after Unbind")
	}
	if err := ctx.Unbind(nameV1); err == nil {
		t.Fatal("expected NotFound error on second Unbind")
	}

	sub := CosNaming_Name{{Id: "sub", Kind: "ctx"}}
	if err := ctx.Bind_context(sub, "IOR:ctx1"); err != nil {
		t.Fatalf("Bind_context failed: %v", err)
	}
	if err := ctx.Rebind_context(sub, "IOR:ctx2"); err != nil {
		t.Fatalf("Rebind_context failed: %v", err)
	}
	if _, err := ctx.New_context(); err != nil {
		t.Fatalf("New_context failed: %v", err)
	}
	if _, err := ctx.Bind_new_context(sub); err != nil {
		t.Fatalf("Bind_new_context failed: %v", err)
	}
	if err := ctx.Destroy(); err != nil {
		t.Fatalf("Destroy failed: %v", err)
	}
}

func TestNamingContextIIOPEndToEndAndConcurrency(t *testing.T) {
	t.Parallel()

	discardLogger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	impl := NewNamingContextImpl(WithLogger(discardLogger))
	router := NewRouter(impl)

	server, err := iiop.NewServerOnAddr("127.0.0.1:0",
		iiop.WithLogger(discardLogger),
		iiop.WithObjectLocator(router.Locator()),
	)
	if err != nil {
		t.Fatalf("NewServerOnAddr failed: %v", err)
	}
	_, portStr, _ := net.SplitHostPort(server.Addr().String())
	portVal, _ := strconv.ParseUint(portStr, 10, 16)

	go func() {
		if err := server.Serve(router.Handler()); err != nil && !errors.Is(err, net.ErrClosed) {
			t.Errorf("Serve error: %v", err)
		}
	}()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = server.Shutdown(ctx)
	})

	var wg sync.WaitGroup
	for i := range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, err := iiop.NewClient("127.0.0.1", uint16(portVal), iiop.WithClientTimeout(2*time.Second)) //#nosec G115 -- ParseUint bitSize is 16
			if err != nil {
				t.Errorf("NewClient failed: %v", err)
				return
			}
			defer func() { _ = c.Close() }()

			stub := NewCosNaming_NamingContext_Stub(c, []byte(DefaultObjectKey))
			name := CosNaming_Name{{Id: CosNaming_Istring("svc-" + strconv.Itoa(i)), Kind: "test"}}
			wantIOR := "IOR:0000" + strconv.Itoa(i)
			if err := stub.Rebind(name, wantIOR); err != nil {
				t.Errorf("Rebind failed: %v", err)
				return
			}
			gotIOR, err := stub.Resolve(name)
			if err != nil || gotIOR != wantIOR {
				t.Errorf("Resolve mismatch: got=%q want=%q err=%v", gotIOR, wantIOR, err)
			}
		}()
	}
	wg.Wait()
}
