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

package event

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

	"github.com/sh0jitmy/corba-go/orb/cdr"
	"github.com/sh0jitmy/corba-go/orb/iiop"
	"github.com/sh0jitmy/corba-go/orb/telemetry"
)

func TestEventChannelUnit(t *testing.T) {
	t.Parallel()

	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	defer func() { _ = mp.Shutdown(context.Background()) }()

	metrics, err := telemetry.NewEventMetrics(mp)
	if err != nil {
		t.Fatalf("NewEventMetrics failed: %v", err)
	}
	discardLogger := slog.New(slog.NewJSONHandler(io.Discard, nil))

	ch := NewEventChannelImpl(
		WithLogger(discardLogger),
		WithMetrics(metrics),
		WithDeliveryTimeout(time.Second),
	)
	if key, err := ch.For_consumers(); err != nil || key != ConsumerAdminKey {
		t.Fatalf("For_consumers mismatch: %q, %v", key, err)
	}
	if key, err := ch.For_suppliers(); err != nil || key != SupplierAdminKey {
		t.Fatalf("For_suppliers mismatch: %q, %v", key, err)
	}
	if key, err := ch.Obtain_push_supplier(); err != nil || key != ProxyPushSupplierKey {
		t.Fatalf("Obtain_push_supplier mismatch: %q, %v", key, err)
	}
	if key, err := ch.Obtain_push_consumer(); err != nil || key != ProxyPushConsumerKey {
		t.Fatalf("Obtain_push_consumer mismatch: %q, %v", key, err)
	}
	if err := ch.Connect_push_consumer("consumer-1"); err != nil {
		t.Fatalf("Connect_push_consumer failed: %v", err)
	}
	if err := ch.Connect_push_consumer("consumer-1"); err == nil {
		t.Fatal("expected AlreadyConnected on duplicate consumer")
	}
	if ch.ConsumerCount() != 1 {
		t.Errorf("ConsumerCount: got %d, want 1", ch.ConsumerCount())
	}
	if err := ch.Connect_push_supplier("supplier-1"); err != nil {
		t.Fatalf("Connect_push_supplier failed: %v", err)
	}
	if err := ch.Push(cdr.Any{Type: cdr.TKString, Value: "hello"}); err != nil {
		t.Fatalf("Push failed: %v", err)
	}
	ch.DisconnectConsumer("consumer-1")
	if ch.ConsumerCount() != 0 {
		t.Errorf("ConsumerCount after disconnect: got %d, want 0", ch.ConsumerCount())
	}
	if err := ch.Disconnect_push_consumer(); err != nil {
		t.Fatalf("Disconnect_push_consumer failed: %v", err)
	}
	if err := ch.Disconnect_push_supplier(); err != nil {
		t.Fatalf("Disconnect_push_supplier failed: %v", err)
	}
	if err := ch.Destroy(); err != nil {
		t.Fatalf("Destroy failed: %v", err)
	}
}

func TestEventChannelIIOPEndToEnd(t *testing.T) {
	t.Parallel()

	discardLogger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	impl := NewEventChannelImpl(WithLogger(discardLogger))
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

	client, err := iiop.NewClient("127.0.0.1", uint16(portVal), iiop.WithClientTimeout(2*time.Second)) //#nosec G115 -- ParseUint bitSize is 16
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}
	defer func() { _ = client.Close() }()

	chStub := NewCosEvent_EventChannel_Stub(client, []byte(EventChannelKey))
	caKey, err := chStub.For_consumers()
	if err != nil {
		t.Fatalf("For_consumers failed: %v", err)
	}
	ppsKey, err := NewCosEvent_ConsumerAdmin_Stub(client, []byte(caKey)).Obtain_push_supplier()
	if err != nil {
		t.Fatalf("Obtain_push_supplier failed: %v", err)
	}
	if err := NewCosEvent_ProxyPushSupplier_Stub(client, []byte(ppsKey)).Connect_push_consumer("c1"); err != nil {
		t.Fatalf("Connect_push_consumer failed: %v", err)
	}

	saKey, err := chStub.For_suppliers()
	if err != nil {
		t.Fatalf("For_suppliers failed: %v", err)
	}
	ppcKey, err := NewCosEvent_SupplierAdmin_Stub(client, []byte(saKey)).Obtain_push_consumer()
	if err != nil {
		t.Fatalf("Obtain_push_consumer failed: %v", err)
	}
	ppcStub := NewCosEvent_ProxyPushConsumer_Stub(client, []byte(ppcKey))
	if err := ppcStub.Connect_push_supplier("s1"); err != nil {
		t.Fatalf("Connect_push_supplier failed: %v", err)
	}

	var wg sync.WaitGroup
	for i := int32(0); i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := ppcStub.Push(cdr.Any{Type: cdr.TKLong, Value: i}); err != nil {
				t.Errorf("Push failed: %v", err)
			}
		}()
	}
	wg.Wait()
}
