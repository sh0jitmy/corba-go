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
	"fmt"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// NamingMetrics records OpenTelemetry metrics for CosNaming services.
type NamingMetrics struct {
	// Current number of bound names in NamingService.
	// PromQL: corba_naming_bindings
	bindings metric.Int64UpDownCounter

	// Total NamingService operations by operation name and result ("ok" or "error").
	// PromQL: sum(rate(corba_naming_operations_total[5m])) by (operation, result)
	operations metric.Int64Counter
}

// NewNamingMetrics creates NamingMetrics instruments on the provided MeterProvider.
func NewNamingMetrics(mp metric.MeterProvider) (*NamingMetrics, error) {
	if mp == nil {
		mp = otel.GetMeterProvider()
	}
	meter := mp.Meter(instrumentationName)

	bindings, err := meter.Int64UpDownCounter(
		"corba.naming.bindings",
		metric.WithDescription("Current number of active bindings in CosNaming."),
		metric.WithUnit("{binding}"),
	)
	if err != nil {
		return nil, fmt.Errorf("create corba.naming.bindings: %w", err)
	}

	operations, err := meter.Int64Counter(
		"corba.naming.operations",
		metric.WithDescription("Total number of CosNaming operations."),
		metric.WithUnit("{operation}"),
	)
	if err != nil {
		return nil, fmt.Errorf("create corba.naming.operations: %w", err)
	}

	return &NamingMetrics{bindings: bindings, operations: operations}, nil
}

// AddBindings adjusts the active binding count by delta.
func (m *NamingMetrics) AddBindings(ctx context.Context, delta int64) {
	if m == nil {
		return
	}
	m.bindings.Add(ctx, delta)
}

// RecordOperation increments the operation counter with result ("ok" or "error").
func (m *NamingMetrics) RecordOperation(ctx context.Context, operation string, err error) {
	if m == nil {
		return
	}
	result := "ok"
	if err != nil {
		result = "error"
	}
	m.operations.Add(ctx, 1, metric.WithAttributes(
		attribute.String("operation", operation),
		attribute.String("result", result),
	))
}

// EventMetrics records OpenTelemetry metrics for CosEvent services.
type EventMetrics struct {
	// Current number of connected push consumers in EventChannel.
	// PromQL: corba_event_consumers
	consumers metric.Int64UpDownCounter

	// Total events pushed through EventChannel.
	// PromQL: sum(rate(corba_event_published_total[5m]))
	published metric.Int64Counter

	// Total event delivery failures in EventChannel.
	// PromQL: sum(rate(corba_event_delivery_failures_total[5m]))
	deliveryFailures metric.Int64Counter
}

// NewEventMetrics creates EventMetrics instruments on the provided MeterProvider.
func NewEventMetrics(mp metric.MeterProvider) (*EventMetrics, error) {
	if mp == nil {
		mp = otel.GetMeterProvider()
	}
	meter := mp.Meter(instrumentationName)

	consumers, err := meter.Int64UpDownCounter(
		"corba.event.consumers",
		metric.WithDescription("Current number of connected push consumers."),
		metric.WithUnit("{consumer}"),
	)
	if err != nil {
		return nil, fmt.Errorf("create corba.event.consumers: %w", err)
	}

	published, err := meter.Int64Counter(
		"corba.event.published",
		metric.WithDescription("Total events published to CosEvent channel."),
		metric.WithUnit("{event}"),
	)
	if err != nil {
		return nil, fmt.Errorf("create corba.event.published: %w", err)
	}

	deliveryFailures, err := meter.Int64Counter(
		"corba.event.delivery.failures",
		metric.WithDescription("Total failed event deliveries in CosEvent channel."),
		metric.WithUnit("{failure}"),
	)
	if err != nil {
		return nil, fmt.Errorf("create corba.event.delivery.failures: %w", err)
	}

	return &EventMetrics{
		consumers:        consumers,
		published:        published,
		deliveryFailures: deliveryFailures,
	}, nil
}

// AddConsumers adjusts the connected consumer gauge by delta.
func (m *EventMetrics) AddConsumers(ctx context.Context, delta int64) {
	if m == nil {
		return
	}
	m.consumers.Add(ctx, delta)
}

// RecordPublished increments the published events counter.
func (m *EventMetrics) RecordPublished(ctx context.Context) {
	if m == nil {
		return
	}
	m.published.Add(ctx, 1)
}

// RecordDeliveryFailure increments the delivery failure counter.
func (m *EventMetrics) RecordDeliveryFailure(ctx context.Context) {
	if m == nil {
		return
	}
	m.deliveryFailures.Add(ctx, 1)
}
