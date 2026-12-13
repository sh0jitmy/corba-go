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

package e2e_test

import (
	"context"
	"io"
	"log/slog"
	"math"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"go.opentelemetry.io/otel/metric"

	"github.com/sh0jitmy/corba-go/internal/servicehost"
	interopgen "github.com/sh0jitmy/corba-go/interop/omniorb/gen"
	"github.com/sh0jitmy/corba-go/orb/cdr"
	"github.com/sh0jitmy/corba-go/orb/iiop"
	"github.com/sh0jitmy/corba-go/orb/iop"
	"github.com/sh0jitmy/corba-go/orb/telemetry"
	"github.com/sh0jitmy/corba-go/services/event"
	"github.com/sh0jitmy/corba-go/services/naming"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(io.Discard, nil))
}

func startHost(t *testing.T, serviceName string, builder servicehost.RouterBuilder) (*servicehost.Host, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())

	host, err := servicehost.Start(ctx, servicehost.Config{
		ServiceName:     serviceName,
		ListenAddr:      "127.0.0.1:0",
		IORHost:         "127.0.0.1",
		MetricsAddr:     "127.0.0.1:0",
		ReadTimeout:     5 * time.Second,
		WriteTimeout:    5 * time.Second,
		ShutdownTimeout: 3 * time.Second,
		Logger:          discardLogger(),
	}, builder)
	if err != nil {
		cancel()
		t.Fatalf("servicehost.Start(%s) failed: %v", serviceName, err)
	}

	done := make(chan error, 1)
	go func() {
		done <- host.Serve(ctx)
	}()

	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("%s Serve returned error: %v", serviceName, err)
			}
		case <-time.After(4 * time.Second):
			t.Errorf("%s timed out during graceful shutdown", serviceName)
		}
	})

	return host, cancel
}

func fetchHTTPText(t *testing.T, url string) (int, string) {
	t.Helper()
	c := &http.Client{Timeout: 2 * time.Second}
	resp, err := c.Get(url)
	if err != nil {
		t.Fatalf("GET %s failed: %v", url, err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body %s failed: %v", url, err)
	}
	return resp.StatusCode, string(body)
}

type sampleCalcService struct{}

func (s *sampleCalcService) Add(a, b int32) (int32, error)          { return a + b, nil }
func (s *sampleCalcService) Add64(a, b int64) (int64, error)        { return a + b, nil }
func (s *sampleCalcService) Multiply(x, y float64) (float64, error) { return x * y, nil }
func (s *sampleCalcService) Echo(msg string) (string, error)        { return "Echo: " + msg, nil }
func (s *sampleCalcService) TriggerError(_ string) error            { return nil }
func (s *sampleCalcService) ReverseSeq(n interopgen.Interop_LongSeq) (interopgen.Interop_LongSeq, error) {
	return n, nil
}
func (s *sampleCalcService) EchoRecord(r *interopgen.Interop_Record) (*interopgen.Interop_Record, error) {
	return r, nil
}

type recordingPushConsumer struct {
	mu       sync.Mutex
	received []cdr.Any
}

func (c *recordingPushConsumer) Push(data cdr.Any) error {
	c.mu.Lock()
	c.received = append(c.received, data)
	c.mu.Unlock()
	return nil
}

func (c *recordingPushConsumer) Disconnect_push_consumer() error {
	return nil
}

func (c *recordingPushConsumer) Snapshot() []cdr.Any {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]cdr.Any, len(c.received))
	copy(out, c.received)
	return out
}

func startPushConsumerServer(t *testing.T, key string) (*recordingPushConsumer, string, context.CancelFunc) {
	t.Helper()
	consumer := &recordingPushConsumer{}
	host, cancel := startHost(t, "e2e-push-consumer-"+key, func(_ metric.MeterProvider, _ *slog.Logger) (*iiop.Router, error) {
		r := iiop.NewRouter()
		r.Register(key, event.CosEvent_PushConsumer_Skeleton(consumer))
		return r, nil
	})
	ior := host.StringifyIOR("IDL:omg.org/CosEventComm/PushConsumer:1.0", key)
	return consumer, ior, cancel
}

func TestE2E_NamingServiceConnectivity(t *testing.T) {
	t.Parallel()

	// 1. Start real NamingService host with OTel metrics
	namingHost, _ := startHost(t, "e2e-naming-service", func(mp metric.MeterProvider, l *slog.Logger) (*iiop.Router, error) {
		nm, err := telemetry.NewNamingMetrics(mp)
		if err != nil {
			return nil, err
		}
		impl := naming.NewNamingContextImpl(naming.WithLogger(l), naming.WithMetrics(nm))
		return naming.NewRouter(impl), nil
	})

	// 2. Start a target CORBA service and obtain its IOR
	targetHost, _ := startHost(t, "e2e-calc-target", func(_ metric.MeterProvider, _ *slog.Logger) (*iiop.Router, error) {
		r := iiop.NewRouter()
		r.Register("CalcObj", interopgen.Interop_Service_Skeleton(&sampleCalcService{}))
		return r, nil
	})
	targetIOR := targetHost.StringifyIOR("IDL:Interop/Service:1.0", "CalcObj")

	// 3. Connect client to NamingService and Bind target IOR
	nsClient, err := iiop.NewClient("127.0.0.1", namingHost.Port(), iiop.WithClientTimeout(3*time.Second))
	if err != nil {
		t.Fatalf("dial NamingService failed: %v", err)
	}
	defer func() { _ = nsClient.Close() }()

	nsStub := naming.NewCosNaming_NamingContext_Stub(nsClient, []byte(naming.DefaultObjectKey))
	serviceName := naming.CosNaming_Name{
		{Id: "prod", Kind: "env"},
		{Id: "Calculator", Kind: "v1"},
	}

	if err := nsStub.Bind(serviceName, targetIOR); err != nil {
		t.Fatalf("NamingService Bind failed: %v", err)
	}
	if err := nsStub.Bind(serviceName, targetIOR); err == nil {
		t.Fatal("expected AlreadyBound error on duplicate Bind")
	}

	// 4. Separate client resolves IOR from NamingService and invokes target RPC
	resolverClient, err := iiop.NewClient("127.0.0.1", namingHost.Port(), iiop.WithClientTimeout(3*time.Second))
	if err != nil {
		t.Fatalf("dial NamingService (resolver) failed: %v", err)
	}
	defer func() { _ = resolverClient.Close() }()

	resolvedIORStr, err := naming.NewCosNaming_NamingContext_Stub(resolverClient, []byte(naming.DefaultObjectKey)).Resolve(serviceName)
	if err != nil {
		t.Fatalf("NamingService Resolve failed: %v", err)
	}

	parsedIOR, err := iop.ParseIOR(resolvedIORStr)
	if err != nil {
		t.Fatalf("ParseIOR failed: %v", err)
	}
	prof, err := iop.ParseIIOPProfile(parsedIOR.Profiles[0].ProfileData)
	if err != nil {
		t.Fatalf("ParseIIOPProfile failed: %v", err)
	}

	calcClient, err := iiop.NewClient(prof.Host, prof.Port, iiop.WithClientTimeout(3*time.Second))
	if err != nil {
		t.Fatalf("dial resolved target failed: %v", err)
	}
	defer func() { _ = calcClient.Close() }()

	calc := interopgen.NewInterop_Service_Stub(calcClient, prof.ObjectKey)
	if sum, err := calc.Add(17, 25); err != nil || sum != 42 {
		t.Fatalf("resolved target Add(17, 25) = %d, err=%v", sum, err)
	}
	if msg, err := calc.Echo("via-naming"); err != nil || msg != "Echo: via-naming" {
		t.Fatalf("resolved target Echo = %q, err=%v", msg, err)
	}

	// 5. Verify Rebind, Unbind, and NotFound
	if err := nsStub.Rebind(serviceName, targetIOR); err != nil {
		t.Fatalf("Rebind failed: %v", err)
	}
	if err := nsStub.Unbind(serviceName); err != nil {
		t.Fatalf("Unbind failed: %v", err)
	}
	if _, err := nsStub.Resolve(serviceName); err == nil {
		t.Fatal("expected NotFound error after Unbind")
	}

	// 6. Verify NamingService OTel /metrics and /healthz
	code, health := fetchHTTPText(t, "http://"+namingHost.AdminAddr()+"/healthz")
	if code != http.StatusOK || !strings.Contains(health, `"status":"ok"`) {
		t.Fatalf("unexpected /healthz: code=%d body=%s", code, health)
	}
	code, metrics := fetchHTTPText(t, "http://"+namingHost.AdminAddr()+"/metrics")
	if code != http.StatusOK {
		t.Fatalf("expected 200 on /metrics, got %d", code)
	}
	for _, want := range []string{"corba_iiop_requests", "corba_naming_bindings", "corba_naming_operations"} {
		if !strings.Contains(metrics, want) {
			t.Errorf("expected /metrics to contain %q", want)
		}
	}
}

func TestE2E_EventServiceConnectivity(t *testing.T) {
	t.Parallel()

	// 1. Start real EventService host with OTel metrics
	eventHost, _ := startHost(t, "e2e-event-service", func(mp metric.MeterProvider, l *slog.Logger) (*iiop.Router, error) {
		em, err := telemetry.NewEventMetrics(mp)
		if err != nil {
			return nil, err
		}
		impl := event.NewEventChannelImpl(
			event.WithLogger(l),
			event.WithMetrics(em),
			event.WithDeliveryTimeout(2*time.Second),
		)
		return event.NewRouter(impl), nil
	})

	// 2. Start two real PushConsumer IIOP servers
	consumer1, ior1, _ := startPushConsumerServer(t, "Consumer1")
	consumer2, ior2, cancelConsumer2 := startPushConsumerServer(t, "Consumer2")

	// 3. Register both consumers via CosEvent handshake
	evClient, err := iiop.NewClient("127.0.0.1", eventHost.Port(), iiop.WithClientTimeout(3*time.Second))
	if err != nil {
		t.Fatalf("dial EventService failed: %v", err)
	}
	defer func() { _ = evClient.Close() }()

	chStub := event.NewCosEvent_EventChannel_Stub(evClient, []byte(event.EventChannelKey))
	caKey, err := chStub.For_consumers()
	if err != nil {
		t.Fatalf("For_consumers failed: %v", err)
	}
	ppsKey, err := event.NewCosEvent_ConsumerAdmin_Stub(evClient, []byte(caKey)).Obtain_push_supplier()
	if err != nil {
		t.Fatalf("Obtain_push_supplier failed: %v", err)
	}
	ppsStub := event.NewCosEvent_ProxyPushSupplier_Stub(evClient, []byte(ppsKey))
	if err := ppsStub.Connect_push_consumer(ior1); err != nil {
		t.Fatalf("Connect_push_consumer(1) failed: %v", err)
	}
	if err := ppsStub.Connect_push_consumer(ior2); err != nil {
		t.Fatalf("Connect_push_consumer(2) failed: %v", err)
	}

	// 4. Connect PushSupplier and push multiple typed events
	saKey, err := chStub.For_suppliers()
	if err != nil {
		t.Fatalf("For_suppliers failed: %v", err)
	}
	ppcKey, err := event.NewCosEvent_SupplierAdmin_Stub(evClient, []byte(saKey)).Obtain_push_consumer()
	if err != nil {
		t.Fatalf("Obtain_push_consumer failed: %v", err)
	}
	ppcStub := event.NewCosEvent_ProxyPushConsumer_Stub(evClient, []byte(ppcKey))
	if err := ppcStub.Connect_push_supplier("e2e-supplier"); err != nil {
		t.Fatalf("Connect_push_supplier failed: %v", err)
	}

	events := []cdr.Any{
		{Type: cdr.TKString, Value: "hello-consumers"},
		{Type: cdr.TKLong, Value: int32(2026)},
		{Type: cdr.TKDouble, Value: 3.14159},
	}
	for _, ev := range events {
		if err := ppcStub.Push(ev); err != nil {
			t.Fatalf("Push(%+v) failed: %v", ev, err)
		}
	}

	// 5. Verify both real PushConsumer IIOP servers received all 3 events
	for name, rec := range map[string]*recordingPushConsumer{"consumer1": consumer1, "consumer2": consumer2} {
		got := rec.Snapshot()
		if len(got) != 3 {
			t.Fatalf("%s received %d events, want 3", name, len(got))
		}
		if got[0].Value != "hello-consumers" {
			t.Errorf("%s event[0] = %#v, want hello-consumers", name, got[0].Value)
		}
		if got[1].Value != int32(2026) {
			t.Errorf("%s event[1] = %#v, want int32(2026)", name, got[1].Value)
		}
		if v, ok := got[2].Value.(float64); !ok || math.Abs(v-3.14159) > 1e-9 {
			t.Errorf("%s event[2] = %#v, want 3.14159", name, got[2].Value)
		}
	}

	// 6. Stop consumer2, push another event -> consumer1 still succeeds & delivery failure is metered
	cancelConsumer2()
	// Give listener a moment to close cleanly before pushing
	time.Sleep(50 * time.Millisecond)

	if err := ppcStub.Push(cdr.Any{Type: cdr.TKString, Value: "after-consumer2-down"}); err != nil {
		t.Fatalf("Push after consumer2 shutdown failed: %v", err)
	}
	if got := consumer1.Snapshot(); len(got) != 4 || got[3].Value != "after-consumer2-down" {
		t.Fatalf("consumer1 missed event after consumer2 went down: %+v", got)
	}

	// 7. Verify EventService OTel /metrics
	code, metrics := fetchHTTPText(t, "http://"+eventHost.AdminAddr()+"/metrics")
	if code != http.StatusOK {
		t.Fatalf("expected 200 on /metrics, got %d", code)
	}
	for _, want := range []string{
		"corba_iiop_requests",
		"corba_event_consumers",
		"corba_event_published",
		"corba_event_delivery_failures",
	} {
		if !strings.Contains(metrics, want) {
			t.Errorf("expected EventService /metrics to contain %q", want)
		}
	}
}

func TestE2E_NamingAndEventIntegration(t *testing.T) {
	t.Parallel()

	// Start both NamingService and EventService
	namingHost, _ := startHost(t, "e2e-int-naming", func(mp metric.MeterProvider, l *slog.Logger) (*iiop.Router, error) {
		nm, err := telemetry.NewNamingMetrics(mp)
		if err != nil {
			return nil, err
		}
		return naming.NewRouter(naming.NewNamingContextImpl(naming.WithLogger(l), naming.WithMetrics(nm))), nil
	})
	eventHost, _ := startHost(t, "e2e-int-event", func(mp metric.MeterProvider, l *slog.Logger) (*iiop.Router, error) {
		em, err := telemetry.NewEventMetrics(mp)
		if err != nil {
			return nil, err
		}
		return event.NewRouter(event.NewEventChannelImpl(event.WithLogger(l), event.WithMetrics(em))), nil
	})

	// Register EventChannel IOR in NamingService
	eventChannelIOR := eventHost.StringifyIOR("IDL:omg.org/CosEventChannelAdmin/EventChannel:1.0", event.EventChannelKey)
	nsClient, err := iiop.NewClient("127.0.0.1", namingHost.Port(), iiop.WithClientTimeout(3*time.Second))
	if err != nil {
		t.Fatalf("dial NamingService failed: %v", err)
	}
	defer func() { _ = nsClient.Close() }()

	nsStub := naming.NewCosNaming_NamingContext_Stub(nsClient, []byte(naming.DefaultObjectKey))
	chName := naming.CosNaming_Name{{Id: "DefaultEventChannel", Kind: "service"}}
	if err := nsStub.Bind(chName, eventChannelIOR); err != nil {
		t.Fatalf("Bind EventChannel failed: %v", err)
	}

	// Discover EventChannel via NamingService
	resolvedIOR, err := nsStub.Resolve(chName)
	if err != nil {
		t.Fatalf("Resolve EventChannel failed: %v", err)
	}
	parsed, err := iop.ParseIOR(resolvedIOR)
	if err != nil {
		t.Fatalf("ParseIOR failed: %v", err)
	}
	prof, err := iop.ParseIIOPProfile(parsed.Profiles[0].ProfileData)
	if err != nil {
		t.Fatalf("ParseIIOPProfile failed: %v", err)
	}

	// Connect PushConsumer and PushSupplier to the discovered EventChannel
	consumer, consumerIOR, _ := startPushConsumerServer(t, "DiscoveredConsumer")
	evClient, err := iiop.NewClient(prof.Host, prof.Port, iiop.WithClientTimeout(3*time.Second))
	if err != nil {
		t.Fatalf("dial discovered EventChannel failed: %v", err)
	}
	defer func() { _ = evClient.Close() }()

	chStub := event.NewCosEvent_EventChannel_Stub(evClient, prof.ObjectKey)
	caKey, err := chStub.For_consumers()
	if err != nil {
		t.Fatalf("For_consumers failed: %v", err)
	}
	ppsKey, err := event.NewCosEvent_ConsumerAdmin_Stub(evClient, []byte(caKey)).Obtain_push_supplier()
	if err != nil {
		t.Fatalf("Obtain_push_supplier failed: %v", err)
	}
	if err := event.NewCosEvent_ProxyPushSupplier_Stub(evClient, []byte(ppsKey)).Connect_push_consumer(consumerIOR); err != nil {
		t.Fatalf("Connect_push_consumer failed: %v", err)
	}

	saKey, err := chStub.For_suppliers()
	if err != nil {
		t.Fatalf("For_suppliers failed: %v", err)
	}
	ppcKey, err := event.NewCosEvent_SupplierAdmin_Stub(evClient, []byte(saKey)).Obtain_push_consumer()
	if err != nil {
		t.Fatalf("Obtain_push_consumer failed: %v", err)
	}
	if err := event.NewCosEvent_ProxyPushConsumer_Stub(evClient, []byte(ppcKey)).Push(cdr.Any{
		Type:  cdr.TKString,
		Value: "integrated-event",
	}); err != nil {
		t.Fatalf("Push failed: %v", err)
	}

	got := consumer.Snapshot()
	if len(got) != 1 || got[0].Value != "integrated-event" {
		t.Fatalf("unexpected consumer events: %+v", got)
	}
}
