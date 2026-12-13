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

package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"go.opentelemetry.io/otel/metric"

	"github.com/sh0jitmy/corba-go/internal/servicehost"
	"github.com/sh0jitmy/corba-go/orb/iiop"
	"github.com/sh0jitmy/corba-go/orb/telemetry"
	"github.com/sh0jitmy/corba-go/services/naming"
)

func run(logger *slog.Logger) error {
	cfg := servicehost.ParseFlags(
		"corba-naming-service",
		2809,
		"127.0.0.1:9090",
		"IDL:omg.org/CosNaming/NamingContext:1.0",
		naming.DefaultObjectKey,
	)
	cfg.Logger = logger

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	host, err := servicehost.Start(ctx, cfg, func(mp metric.MeterProvider, l *slog.Logger) (*iiop.Router, error) {
		metrics, err := telemetry.NewNamingMetrics(mp)
		if err != nil {
			return nil, err
		}
		impl := naming.NewNamingContextImpl(
			naming.WithLogger(l),
			naming.WithMetrics(metrics),
		)
		return naming.NewRouter(impl), nil
	})
	if err != nil {
		return err
	}

	return host.Serve(ctx)
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	if err := run(logger); err != nil {
		logger.Error("naming-service exited with error", slog.Any("error", err))
		os.Exit(1)
	}
}
