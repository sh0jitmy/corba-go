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
	"log/slog"
	"uuid"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/sh0jitmy/corba-go/orb/giop"
	"github.com/sh0jitmy/corba-go/orb/iiop"
)

const instrumentationName = "github.com/sh0jitmy/corba-go/orb/telemetry"

// IIOPObserver implements iiop.Observer using OpenTelemetry metrics, traces, and slog.
type IIOPObserver struct {
	role   string
	tracer trace.Tracer
	logger *slog.Logger

	// IIOP request count by role, service, operation, and reply_status.
	// PromQL: sum(rate(corba_iiop_requests_total[5m])) by (role, service, operation, reply_status)
	requestsTotal metric.Int64Counter

	// IIOP request latency histogram in seconds.
	// PromQL: histogram_quantile(0.99, sum(rate(corba_iiop_request_duration_seconds_bucket[5m])) by (le, role, operation))
	requestDuration metric.Float64Histogram

	// IIOP protocol and handler error count by role and reason.
	// PromQL: sum(rate(corba_iiop_errors_total[5m])) by (role, reason)
	errorsTotal metric.Int64Counter

	// Active IIOP TCP connections.
	// PromQL: corba_iiop_connections_active
	activeConns metric.Int64UpDownCounter

	// Total IIOP bytes received.
	// PromQL: sum(rate(corba_iiop_bytes_received_bytes_total[5m])) by (role)
	bytesReceived metric.Int64Counter

	// Total IIOP bytes sent.
	// PromQL: sum(rate(corba_iiop_bytes_sent_bytes_total[5m])) by (role)
	bytesSent metric.Int64Counter
}

// NewIIOPObserver creates an OpenTelemetry-backed iiop.Observer for role ("server" or "client").
func NewIIOPObserver(role string, tp trace.TracerProvider, mp metric.MeterProvider, logger *slog.Logger) (*IIOPObserver, error) {
	if role == "" {
		role = "server"
	}
	if tp == nil {
		tp = otel.GetTracerProvider()
	}
	if mp == nil {
		mp = otel.GetMeterProvider()
	}
	if logger == nil {
		logger = slog.Default()
	}

	meter := mp.Meter(instrumentationName)

	requestsTotal, err := meter.Int64Counter(
		"corba.iiop.requests",
		metric.WithDescription("Total number of CORBA IIOP requests processed."),
		metric.WithUnit("{request}"),
	)
	if err != nil {
		return nil, fmt.Errorf("create corba.iiop.requests counter: %w", err)
	}

	requestDuration, err := meter.Float64Histogram(
		"corba.iiop.request.duration",
		metric.WithDescription("Duration of CORBA IIOP requests in seconds."),
		metric.WithUnit("s"),
	)
	if err != nil {
		return nil, fmt.Errorf("create corba.iiop.request.duration histogram: %w", err)
	}

	errorsTotal, err := meter.Int64Counter(
		"corba.iiop.errors",
		metric.WithDescription("Total number of CORBA IIOP errors by reason."),
		metric.WithUnit("{error}"),
	)
	if err != nil {
		return nil, fmt.Errorf("create corba.iiop.errors counter: %w", err)
	}

	activeConns, err := meter.Int64UpDownCounter(
		"corba.iiop.connections.active",
		metric.WithDescription("Number of active CORBA IIOP TCP connections."),
		metric.WithUnit("{connection}"),
	)
	if err != nil {
		return nil, fmt.Errorf("create corba.iiop.connections.active gauge: %w", err)
	}

	bytesReceived, err := meter.Int64Counter(
		"corba.iiop.bytes.received",
		metric.WithDescription("Total GIOP bytes received."),
		metric.WithUnit("By"),
	)
	if err != nil {
		return nil, fmt.Errorf("create corba.iiop.bytes.received counter: %w", err)
	}

	bytesSent, err := meter.Int64Counter(
		"corba.iiop.bytes.sent",
		metric.WithDescription("Total GIOP bytes sent."),
		metric.WithUnit("By"),
	)
	if err != nil {
		return nil, fmt.Errorf("create corba.iiop.bytes.sent counter: %w", err)
	}

	return &IIOPObserver{
		role:            role,
		tracer:          tp.Tracer(instrumentationName),
		logger:          logger,
		requestsTotal:   requestsTotal,
		requestDuration: requestDuration,
		errorsTotal:     errorsTotal,
		activeConns:     activeConns,
		bytesReceived:   bytesReceived,
		bytesSent:       bytesSent,
	}, nil
}

// OnConnectionOpened records an opened IIOP TCP connection.
func (o *IIOPObserver) OnConnectionOpened(_ string) {
	o.activeConns.Add(context.Background(), 1, metric.WithAttributes(attribute.String("role", o.role)))
}

// OnConnectionClosed records a closed IIOP TCP connection.
func (o *IIOPObserver) OnConnectionClosed(_ string) {
	o.activeConns.Add(context.Background(), -1, metric.WithAttributes(attribute.String("role", o.role)))
}

// OnRequestStart starts an OpenTelemetry span for an IIOP request.
func (o *IIOPObserver) OnRequestStart(ctx context.Context, info iiop.RequestInfo) context.Context {
	spanKind := trace.SpanKindServer
	if o.role == "client" {
		spanKind = trace.SpanKindClient
	}

	spanName := "corba.iiop.protocol_error"
	if info.Operation != "" {
		spanName = "corba.iiop." + info.Operation
	}

	ctx, _ = o.tracer.Start(ctx, spanName,
		trace.WithSpanKind(spanKind),
		trace.WithAttributes(
			attribute.String("rpc.system", "corba"),
			attribute.String("rpc.service", info.ObjectKey),
			attribute.String("rpc.method", info.Operation),
			attribute.String("network.peer.address", info.PeerAddr),
			attribute.Int64("corba.request_id", int64(info.RequestID)),
		),
	)
	return ctx
}

// OnRequestEnd records metrics, span status, and structured logs for a completed IIOP request.
func (o *IIOPObserver) OnRequestEnd(ctx context.Context, info iiop.RequestInfo, reply iiop.ReplyInfo) {
	span := trace.SpanFromContext(ctx)
	statusLabel := replyStatusLabel(reply.ReplyStatus)
	span.SetAttributes(attribute.String("corba.reply_status", statusLabel))

	roleAttr := attribute.String("role", o.role)
	// Keep metric labels strictly low-cardinality (no peer address or request ID).
	reqAttrs := metric.WithAttributes(
		roleAttr,
		attribute.String("service", normalizeLabel(info.ObjectKey)),
		attribute.String("operation", normalizeLabel(info.Operation)),
		attribute.String("reply_status", statusLabel),
	)

	o.requestsTotal.Add(ctx, 1, reqAttrs)
	o.requestDuration.Record(ctx, reply.Duration.Seconds(), reqAttrs)

	if o.role == "server" {
		if info.ReqBytes > 0 {
			o.bytesReceived.Add(ctx, int64(info.ReqBytes), metric.WithAttributes(roleAttr))
		}
		if reply.ReplyBytes > 0 {
			o.bytesSent.Add(ctx, int64(reply.ReplyBytes), metric.WithAttributes(roleAttr))
		}
	} else {
		if info.ReqBytes > 0 {
			o.bytesSent.Add(ctx, int64(info.ReqBytes), metric.WithAttributes(roleAttr))
		}
		if reply.ReplyBytes > 0 {
			o.bytesReceived.Add(ctx, int64(reply.ReplyBytes), metric.WithAttributes(roleAttr))
		}
	}

	if reply.Err != nil {
		reason := reply.ErrorReason
		if reason == "" {
			reason = "unknown"
		}
		o.errorsTotal.Add(ctx, 1, metric.WithAttributes(
			roleAttr,
			attribute.String("reason", reason),
		))
		span.RecordError(reply.Err)
		span.SetStatus(codes.Error, reply.Err.Error())

		o.logger.ErrorContext(ctx, "IIOP request failed",
			slog.String("role", o.role),
			slog.String("service", info.ObjectKey),
			slog.String("operation", info.Operation),
			slog.String("reason", reason),
			slog.String("correlation_id", correlationID(ctx)),
			slog.Float64("duration_ms", float64(reply.Duration.Microseconds())/1000.0),
			slog.Any("error", reply.Err),
		)
	} else {
		span.SetStatus(codes.Ok, "")
	}

	span.End()
}

func correlationID(ctx context.Context) string {
	sc := trace.SpanContextFromContext(ctx)
	if sc.HasTraceID() {
		return sc.TraceID().String()
	}
	return uuid.NewV7().String()
}

func normalizeLabel(s string) string {
	if s == "" {
		return "unknown"
	}
	return s
}

func replyStatusLabel(status giop.ReplyStatus) string {
	switch status {
	case giop.NoException:
		return "NO_EXCEPTION"
	case giop.UserException:
		return "USER_EXCEPTION"
	case giop.SystemExceptionCode:
		return "SYSTEM_EXCEPTION"
	case giop.LocationForward:
		return "LOCATION_FORWARD"
	case giop.LocationForwardPerm:
		return "LOCATION_FORWARD_PERM"
	case giop.NeedsAddressingMode:
		return "NEEDS_ADDRESSING_MODE"
	default:
		return "UNKNOWN"
	}
}
