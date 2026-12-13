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
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sh0jitmy/corba-go/orb/cdr"
	"github.com/sh0jitmy/corba-go/orb/iiop"
	"github.com/sh0jitmy/corba-go/orb/iop"
	"github.com/sh0jitmy/corba-go/orb/telemetry"
)

// Standard object keys exposed by the EventService IIOP router.
const (
	EventChannelKey      = "EventChannel"
	ConsumerAdminKey     = "consumer_admin"
	SupplierAdminKey     = "supplier_admin"
	ProxyPushConsumerKey = "proxy_push_consumer"
	ProxyPushSupplierKey = "proxy_push_supplier"

	defaultDeliveryTimeout = 5 * time.Second
)

// Option configures an EventChannelImpl.
type Option func(*EventChannelImpl)

// WithLogger sets the structured logger used by EventChannelImpl.
func WithLogger(l *slog.Logger) Option {
	return func(e *EventChannelImpl) {
		if l != nil {
			e.logger = l
		}
	}
}

// WithMetrics attaches OpenTelemetry EventMetrics to EventChannelImpl.
func WithMetrics(m *telemetry.EventMetrics) Option {
	return func(e *EventChannelImpl) {
		e.metrics = m
	}
}

// WithDeliveryTimeout configures the per-consumer IIOP Push delivery timeout.
func WithDeliveryTimeout(d time.Duration) Option {
	return func(e *EventChannelImpl) {
		if d > 0 {
			e.deliveryTimeout = d
		}
	}
}

// EventChannelImpl implements a CosEvent Push-model event channel.
type EventChannelImpl struct {
	consumers       []string
	mu              sync.RWMutex
	logger          *slog.Logger
	metrics         *telemetry.EventMetrics
	deliveryTimeout time.Duration
}

// NewEventChannelImpl creates a new EventChannel implementation.
func NewEventChannelImpl(opts ...Option) *EventChannelImpl {
	e := &EventChannelImpl{
		consumers:       make([]string, 0),
		logger:          slog.Default(),
		deliveryTimeout: defaultDeliveryTimeout,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(e)
		}
	}
	return e
}

// NewRouter returns an IIOP Router wired with all CosEvent service object keys.
func NewRouter(impl *EventChannelImpl) *iiop.Router {
	r := iiop.NewRouter()
	r.Register(EventChannelKey, CosEvent_EventChannel_Skeleton(impl))
	r.Register(ConsumerAdminKey, CosEvent_ConsumerAdmin_Skeleton(impl))
	r.Register(SupplierAdminKey, CosEvent_SupplierAdmin_Skeleton(impl))
	r.Register(ProxyPushConsumerKey, CosEvent_ProxyPushConsumer_Skeleton(impl))
	r.Register(ProxyPushSupplierKey, CosEvent_ProxyPushSupplier_Skeleton(impl))
	return r
}

// ConsumerCount returns the number of currently registered push consumers.
func (e *EventChannelImpl) ConsumerCount() int {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return len(e.consumers)
}

// EventChannel methods
func (e *EventChannelImpl) For_consumers() (string, error) {
	return ConsumerAdminKey, nil
}

func (e *EventChannelImpl) For_suppliers() (string, error) {
	return SupplierAdminKey, nil
}

func (e *EventChannelImpl) Destroy() error {
	e.mu.Lock()
	removed := len(e.consumers)
	e.consumers = nil
	e.mu.Unlock()
	if removed > 0 {
		e.metrics.AddConsumers(context.Background(), -int64(removed))
	}
	return nil
}

// ProxyPushSupplier methods
func (e *EventChannelImpl) Connect_push_consumer(pushConsumer string) error {
	e.mu.Lock()
	if slices.Contains(e.consumers, pushConsumer) {
		e.mu.Unlock()
		return &CosEvent_AlreadyConnected{}
	}
	e.consumers = append(e.consumers, pushConsumer)
	e.mu.Unlock()

	e.metrics.AddConsumers(context.Background(), 1)
	e.logger.Info("connected push consumer", slog.String("consumer", pushConsumer))
	return nil
}

// DisconnectConsumer removes a specific consumer reference from the channel.
func (e *EventChannelImpl) DisconnectConsumer(pushConsumer string) {
	e.mu.Lock()
	idx := slices.Index(e.consumers, pushConsumer)
	if idx >= 0 {
		e.consumers = slices.Delete(e.consumers, idx, idx+1)
	}
	e.mu.Unlock()
	if idx >= 0 {
		e.metrics.AddConsumers(context.Background(), -1)
	}
}

func (e *EventChannelImpl) Disconnect_push_supplier() error {
	return nil
}

// ProxyPushConsumer methods
func (e *EventChannelImpl) Connect_push_supplier(pushSupplier string) error {
	e.logger.Info("connected push supplier", slog.String("supplier", pushSupplier))
	return nil
}

// Push broadcasts data to all connected push consumers.
// Consumers registered as stringified IORs ("IOR:...") receive real IIOP PushConsumer.push calls;
// non-IOR logical names are logged for backwards compatibility with simplified examples.
func (e *EventChannelImpl) Push(data cdr.Any) error {
	e.mu.RLock()
	subs := make([]string, len(e.consumers))
	copy(subs, e.consumers)
	e.mu.RUnlock()

	ctx := context.Background()
	e.metrics.RecordPublished(ctx)
	e.logger.Debug("broadcasting event",
		slog.Uint64("type_kind", uint64(data.Type)),
		slog.Int("consumer_count", len(subs)),
	)

	for _, sub := range subs {
		if strings.HasPrefix(sub, "IOR:") {
			if err := e.deliverToIOR(sub, data); err != nil {
				e.metrics.RecordDeliveryFailure(ctx)
				e.logger.Warn("failed to deliver event to push consumer",
					slog.String("consumer", sub),
					slog.Any("error", err),
				)
			}
			continue
		}
		e.logger.Debug("event logged for non-IOR consumer", slog.String("consumer", sub))
	}
	return nil
}

func (e *EventChannelImpl) deliverToIOR(iorStr string, data cdr.Any) error {
	parsed, err := iop.ParseIOR(iorStr)
	if err != nil {
		return fmt.Errorf("parse consumer IOR: %w", err)
	}
	if len(parsed.Profiles) == 0 {
		return fmt.Errorf("consumer IOR has no profiles")
	}
	prof, err := iop.ParseIIOPProfile(parsed.Profiles[0].ProfileData)
	if err != nil {
		return fmt.Errorf("parse consumer IIOP profile: %w", err)
	}

	client, err := iiop.NewClient(prof.Host, prof.Port, iiop.WithClientTimeout(e.deliveryTimeout))
	if err != nil {
		return fmt.Errorf("dial consumer %s:%d: %w", prof.Host, prof.Port, err)
	}
	defer func() { _ = client.Close() }()

	consumer := NewCosEvent_PushConsumer_Stub(client, prof.ObjectKey)
	if err := consumer.Push(data); err != nil {
		return fmt.Errorf("invoke PushConsumer.push: %w", err)
	}
	return nil
}

func (e *EventChannelImpl) Disconnect_push_consumer() error {
	return nil
}

// SupplierAdmin methods
func (e *EventChannelImpl) Obtain_push_consumer() (string, error) {
	return ProxyPushConsumerKey, nil
}

// ConsumerAdmin methods
func (e *EventChannelImpl) Obtain_push_supplier() (string, error) {
	return ProxyPushSupplierKey, nil
}
