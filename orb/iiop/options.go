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

package iiop

import (
	"context"
	"log/slog"
	"time"

	"github.com/sh0jitmy/corba-go/orb/giop"
)

// DefaultMaxMessageSize is the default maximum GIOP message body size (16 MiB).
const DefaultMaxMessageSize uint32 = 16 * 1024 * 1024

// RequestInfo describes an incoming or outgoing IIOP request for observability hooks.
type RequestInfo struct {
	ObjectKey string
	Operation string
	PeerAddr  string
	RequestID uint32
	ReqBytes  int
}

// ReplyInfo describes the outcome of an IIOP request for observability hooks.
type ReplyInfo struct {
	ReplyStatus giop.ReplyStatus
	ReplyBytes  int
	Duration    time.Duration
	Err         error
	ErrorReason string
}

// Observer receives lifecycle events from an IIOP Server or Client.
// Implementations can record OpenTelemetry metrics, traces, and logs without
// coupling orb/iiop directly to a specific telemetry backend.
type Observer interface {
	OnConnectionOpened(peerAddr string)
	OnConnectionClosed(peerAddr string)
	OnRequestStart(ctx context.Context, info RequestInfo) context.Context
	OnRequestEnd(ctx context.Context, info RequestInfo, reply ReplyInfo)
}

// ObjectLocator checks whether an object key is served by this IIOP server
// when answering GIOP LocateRequest messages.
type ObjectLocator func(objectKey []byte) bool

// ServerOption configures an IIOP Server.
type ServerOption func(*serverConfig)

type serverConfig struct {
	maxMessageSize uint32
	readTimeout    time.Duration
	writeTimeout   time.Duration
	maxConnections int
	logger         *slog.Logger
	observer       Observer
	locator        ObjectLocator
}

func defaultServerConfig() serverConfig {
	return serverConfig{
		maxMessageSize: DefaultMaxMessageSize,
		logger:         slog.Default(),
	}
}

// WithMaxMessageSize sets the maximum accepted GIOP message body size in bytes.
func WithMaxMessageSize(size uint32) ServerOption {
	return func(c *serverConfig) {
		if size > 0 {
			c.maxMessageSize = size
		}
	}
}

// WithReadTimeout sets the per-read timeout on server connections.
func WithReadTimeout(d time.Duration) ServerOption {
	return func(c *serverConfig) {
		c.readTimeout = d
	}
}

// WithWriteTimeout sets the per-write timeout on server connections.
func WithWriteTimeout(d time.Duration) ServerOption {
	return func(c *serverConfig) {
		c.writeTimeout = d
	}
}

// WithMaxConnections limits the maximum number of concurrent client connections.
// Zero or negative means unlimited.
func WithMaxConnections(n int) ServerOption {
	return func(c *serverConfig) {
		c.maxConnections = n
	}
}

// WithLogger sets the structured logger used by the server.
func WithLogger(l *slog.Logger) ServerOption {
	return func(c *serverConfig) {
		if l != nil {
			c.logger = l
		}
	}
}

// WithObserver registers an Observer for metrics and distributed tracing.
func WithObserver(obs Observer) ServerOption {
	return func(c *serverConfig) {
		c.observer = obs
	}
}

// WithObjectLocator sets a callback used to answer GIOP LocateRequest messages.
func WithObjectLocator(fn ObjectLocator) ServerOption {
	return func(c *serverConfig) {
		c.locator = fn
	}
}

// ClientOption configures an IIOP Client.
type ClientOption func(*clientConfig)

type clientConfig struct {
	maxMessageSize uint32
	timeout        time.Duration
	observer       Observer
}

func defaultClientConfig() clientConfig {
	return clientConfig{
		maxMessageSize: DefaultMaxMessageSize,
	}
}

// WithClientMaxMessageSize sets the maximum accepted GIOP reply body size in bytes.
func WithClientMaxMessageSize(size uint32) ClientOption {
	return func(c *clientConfig) {
		if size > 0 {
			c.maxMessageSize = size
		}
	}
}

// WithClientTimeout sets the default per-invocation I/O timeout for the client.
func WithClientTimeout(d time.Duration) ClientOption {
	return func(c *clientConfig) {
		c.timeout = d
	}
}

// WithClientObserver registers an Observer for client-side telemetry.
func WithClientObserver(obs Observer) ClientOption {
	return func(c *clientConfig) {
		c.observer = obs
	}
}
