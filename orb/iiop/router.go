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
	"sync"

	"github.com/sh0jitmy/corba-go/orb/giop"
)

// Router dispatches incoming IIOP requests to handlers registered by ObjectKey
// and provides a matching ObjectLocator for GIOP LocateRequest handling.
type Router struct {
	mu       sync.RWMutex
	handlers map[string]Handler
}

// NewRouter creates an empty IIOP object-key router.
func NewRouter() *Router {
	return &Router{
		handlers: make(map[string]Handler),
	}
}

// Register binds an ObjectKey to its IIOP handler.
func (r *Router) Register(objectKey string, handler Handler) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.handlers[objectKey] = handler
}

// Unregister removes an ObjectKey from the router.
func (r *Router) Unregister(objectKey string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.handlers, objectKey)
}

// Has reports whether objectKey is registered in the router.
func (r *Router) Has(objectKey []byte) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, ok := r.handlers[string(objectKey)]
	return ok
}

// Locator returns an ObjectLocator backed by this router's registered object keys.
func (r *Router) Locator() ObjectLocator {
	return r.Has
}

// Handler returns an iiop.Handler that dispatches by ObjectKey and returns a
// CORBA OBJECT_NOT_EXIST system exception for unregistered keys.
func (r *Router) Handler() Handler {
	return func(objectKey []byte, operation string, reqPayload []byte) ([]byte, error) {
		r.mu.RLock()
		h, ok := r.handlers[string(objectKey)]
		r.mu.RUnlock()
		if !ok {
			return nil, &giop.SystemException{
				ExceptionID:      "IDL:omg.org/CORBA/OBJECT_NOT_EXIST:1.0",
				CompletionStatus: giop.CompletedNo,
			}
		}
		return h(objectKey, operation, reqPayload)
	}
}
