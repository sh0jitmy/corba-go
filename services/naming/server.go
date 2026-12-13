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
	"log/slog"
	"strings"
	"sync"

	"github.com/sh0jitmy/corba-go/orb/iiop"
	"github.com/sh0jitmy/corba-go/orb/telemetry"
)

// DefaultObjectKey is the standard CORBA NamingService object key.
const DefaultObjectKey = "NameService"

// Option configures a NamingContextImpl.
type Option func(*NamingContextImpl)

// WithLogger sets the structured logger used by NamingContextImpl.
func WithLogger(l *slog.Logger) Option {
	return func(n *NamingContextImpl) {
		if l != nil {
			n.logger = l
		}
	}
}

// WithMetrics attaches OpenTelemetry NamingMetrics to NamingContextImpl.
func WithMetrics(m *telemetry.NamingMetrics) Option {
	return func(n *NamingContextImpl) {
		n.metrics = m
	}
}

// NamingContextImpl implements CosNaming_NamingContext in memory.
type NamingContextImpl struct {
	bindings map[string]string
	mu       sync.RWMutex
	logger   *slog.Logger
	metrics  *telemetry.NamingMetrics
}

// NewNamingContextImpl creates a new in-memory NamingContext implementation.
func NewNamingContextImpl(opts ...Option) *NamingContextImpl {
	n := &NamingContextImpl{
		bindings: make(map[string]string),
		logger:   slog.Default(),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(n)
		}
	}
	return n
}

// NewRouter returns an IIOP Router wired with DefaultObjectKey ("NameService").
func NewRouter(impl *NamingContextImpl) *iiop.Router {
	r := iiop.NewRouter()
	r.Register(DefaultObjectKey, CosNaming_NamingContext_Skeleton(impl))
	return r
}

// BindingCount returns the current number of stored name bindings.
func (n *NamingContextImpl) BindingCount() int {
	n.mu.RLock()
	defer n.mu.RUnlock()
	return len(n.bindings)
}

func nameToKey(name CosNaming_Name) (string, error) {
	if len(name) == 0 {
		return "", &CosNaming_InvalidName{}
	}
	parts := make([]string, 0, len(name))
	for _, c := range name {
		if c == nil || (c.Id == "" && c.Kind == "") {
			return "", &CosNaming_InvalidName{}
		}
		if c.Kind == "" {
			parts = append(parts, string(c.Id))
		} else {
			parts = append(parts, string(c.Id)+"."+string(c.Kind))
		}
	}
	return strings.Join(parts, "/"), nil
}

func (n *NamingContextImpl) Bind(name CosNaming_Name, obj string) error {
	key, err := nameToKey(name)
	if err != nil {
		n.metrics.RecordOperation(context.Background(), "bind", err)
		return err
	}

	n.mu.Lock()
	if _, exists := n.bindings[key]; exists {
		n.mu.Unlock()
		err := &CosNaming_AlreadyBound{}
		n.metrics.RecordOperation(context.Background(), "bind", err)
		return err
	}
	n.bindings[key] = obj
	n.mu.Unlock()

	n.metrics.AddBindings(context.Background(), 1)
	n.metrics.RecordOperation(context.Background(), "bind", nil)
	n.logger.Info("bound object in NamingService", slog.String("name", key))
	return nil
}

func (n *NamingContextImpl) Rebind(name CosNaming_Name, obj string) error {
	key, err := nameToKey(name)
	if err != nil {
		n.metrics.RecordOperation(context.Background(), "rebind", err)
		return err
	}

	n.mu.Lock()
	_, existed := n.bindings[key]
	n.bindings[key] = obj
	n.mu.Unlock()

	if !existed {
		n.metrics.AddBindings(context.Background(), 1)
	}
	n.metrics.RecordOperation(context.Background(), "rebind", nil)
	n.logger.Info("rebound object in NamingService", slog.String("name", key))
	return nil
}

func (n *NamingContextImpl) Bind_context(name CosNaming_Name, nc string) error {
	return n.Bind(name, nc)
}

func (n *NamingContextImpl) Rebind_context(name CosNaming_Name, nc string) error {
	return n.Rebind(name, nc)
}

func (n *NamingContextImpl) Resolve(name CosNaming_Name) (string, error) {
	key, err := nameToKey(name)
	if err != nil {
		n.metrics.RecordOperation(context.Background(), "resolve", err)
		return "", err
	}

	n.mu.RLock()
	ior, ok := n.bindings[key]
	n.mu.RUnlock()

	if !ok {
		notFound := &CosNaming_NotFound{Why: 0, Rest_of_name: name}
		n.metrics.RecordOperation(context.Background(), "resolve", notFound)
		return "", notFound
	}
	n.metrics.RecordOperation(context.Background(), "resolve", nil)
	n.logger.Debug("resolved object in NamingService", slog.String("name", key))
	return ior, nil
}

func (n *NamingContextImpl) Unbind(name CosNaming_Name) error {
	key, err := nameToKey(name)
	if err != nil {
		n.metrics.RecordOperation(context.Background(), "unbind", err)
		return err
	}

	n.mu.Lock()
	if _, ok := n.bindings[key]; !ok {
		n.mu.Unlock()
		notFound := &CosNaming_NotFound{Why: 0, Rest_of_name: name}
		n.metrics.RecordOperation(context.Background(), "unbind", notFound)
		return notFound
	}
	delete(n.bindings, key)
	n.mu.Unlock()

	n.metrics.AddBindings(context.Background(), -1)
	n.metrics.RecordOperation(context.Background(), "unbind", nil)
	n.logger.Info("unbound object in NamingService", slog.String("name", key))
	return nil
}

func (n *NamingContextImpl) New_context() (string, error) {
	n.metrics.RecordOperation(context.Background(), "new_context", nil)
	return "", nil
}

func (n *NamingContextImpl) Bind_new_context(name CosNaming_Name) (string, error) {
	n.metrics.RecordOperation(context.Background(), "bind_new_context", nil)
	return "", nil
}

func (n *NamingContextImpl) Destroy() error {
	n.metrics.RecordOperation(context.Background(), "destroy", nil)
	return nil
}
