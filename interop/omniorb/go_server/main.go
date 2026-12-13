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
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"go.opentelemetry.io/otel/metric"

	corbago "github.com/sh0jitmy/corba-go"
	"github.com/sh0jitmy/corba-go/internal/servicehost"
	interopgen "github.com/sh0jitmy/corba-go/interop/omniorb/gen"
	"github.com/sh0jitmy/corba-go/orb/giop"
	"github.com/sh0jitmy/corba-go/orb/iiop"
)

const interopObjectKey = "InteropService"

type serviceImpl struct{}

func (s *serviceImpl) Add(a int32, b int32) (int32, error) {
	return a + b, nil
}

func (s *serviceImpl) Add64(a int64, b int64) (int64, error) {
	return a + b, nil
}

func (s *serviceImpl) Multiply(x float64, y float64) (float64, error) {
	return x * y, nil
}

func (s *serviceImpl) Echo(msg string) (string, error) {
	return "Echo: " + msg, nil
}

func (s *serviceImpl) EchoRecord(rec *interopgen.Interop_Record) (*interopgen.Interop_Record, error) {
	return &interopgen.Interop_Record{
		Id:     rec.Id,
		Score:  rec.Score,
		Name:   rec.Name,
		Status: rec.Status,
	}, nil
}

func (s *serviceImpl) ReverseSeq(nums interopgen.Interop_LongSeq) (interopgen.Interop_LongSeq, error) {
	out := make(interopgen.Interop_LongSeq, len(nums))
	for i := range nums {
		out[len(nums)-1-i] = nums[i]
	}
	return out, nil
}

func (s *serviceImpl) TriggerError(_ string) error {
	return &giop.SystemException{
		ExceptionID:      "IDL:omg.org/CORBA/BAD_PARAM:1.0",
		MinorCode:        0,
		CompletionStatus: giop.CompletedNo,
	}
}

func run(logger *slog.Logger) error {
	port := flag.Uint("port", 0, "IIOP listen port (0 for ephemeral)")
	hostAddr := flag.String("host", "127.0.0.1", "Host written into generated IOR")
	iorFile := flag.String("ior-file", "", "Optional path to write the stringified IOR")
	metricsAddr := flag.String("metrics-addr", "127.0.0.1:19090", "Admin HTTP address for /metrics and /healthz")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	host, err := servicehost.Start(ctx, servicehost.Config{
		ServiceName:    "corba-interop-server",
		ServiceVersion: corbago.Version,
		ListenAddr:     fmt.Sprintf("%s:%d", *hostAddr, *port),
		IORHost:        *hostAddr,
		IORTypeID:      "IDL:Interop/Service:1.0",
		IORObjectKey:   interopObjectKey,
		IORFile:        *iorFile,
		MetricsAddr:    *metricsAddr,
		Logger:         logger,
	}, func(_ metric.MeterProvider, _ *slog.Logger) (*iiop.Router, error) {
		r := iiop.NewRouter()
		r.Register(interopObjectKey, interopgen.Interop_Service_Skeleton(&serviceImpl{}))
		return r, nil
	})
	if err != nil {
		return err
	}

	if *iorFile == "" {
		fmt.Println(host.StringifyIOR("IDL:Interop/Service:1.0", interopObjectKey))
	}

	return host.Serve(ctx)
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	if err := run(logger); err != nil {
		logger.Error("interop go_server failed", slog.Any("error", err))
		os.Exit(1)
	}
}
