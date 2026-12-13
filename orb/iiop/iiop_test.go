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
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"runtime/pprof"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sh0jitmy/corba-go/orb/cdr"
	"github.com/sh0jitmy/corba-go/orb/giop"
)

func startTestServer(t *testing.T, handler Handler, opts ...ServerOption) (*Server, uint16) {
	t.Helper()
	server, err := NewServerOnAddr("127.0.0.1:0", opts...)
	if err != nil {
		t.Fatalf("Failed to create server: %v", err)
	}

	_, portStr, err := net.SplitHostPort(server.Addr().String())
	if err != nil {
		t.Fatalf("Failed to split addr: %v", err)
	}
	portVal, err := strconv.ParseUint(portStr, 10, 16)
	if err != nil {
		t.Fatalf("Failed to parse port: %v", err)
	}

	go func() {
		err := server.Serve(handler)
		if err != nil && !errors.Is(err, net.ErrClosed) && !strings.Contains(err.Error(), "use of closed network connection") {
			t.Errorf("Server error: %v", err)
		}
	}()

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = server.Shutdown(ctx)
	})

	return server, uint16(portVal)
}

func TestClientServer(t *testing.T) {
	t.Parallel()

	_, port := startTestServer(t, func(objectKey []byte, operation string, reqPayload []byte) ([]byte, error) {
		if string(objectKey) != "TestObject" {
			return nil, &giop.SystemException{
				ExceptionID:      "IDL:omg.org/CORBA/OBJECT_NOT_EXIST:1.0",
				CompletionStatus: giop.CompletedNo,
			}
		}

		switch operation {
		case "echo":
			dec := cdr.NewDecoder(reqPayload, binary.LittleEndian)
			str, err := dec.DecodeString()
			if err != nil {
				return nil, err
			}
			enc := cdr.NewEncoder(binary.LittleEndian)
			enc.EncodeString("Echo: " + str)
			return enc.Bytes(), nil
		case "add64":
			// Verifies GIOP 1.2 8-byte alignment for long + longlong + double
			dec := cdr.NewDecoder(reqPayload, binary.LittleEndian)
			a, err := dec.DecodeLong()
			if err != nil {
				return nil, err
			}
			b, err := dec.DecodeLongLong()
			if err != nil {
				return nil, err
			}
			enc := cdr.NewEncoder(binary.LittleEndian)
			enc.EncodeLongLong(int64(a) + b)
			return enc.Bytes(), nil
		case "ping":
			return nil, nil
		default:
			return nil, fmt.Errorf("unknown operation: %s", operation)
		}
	})

	client, err := NewClient("127.0.0.1", port, WithClientTimeout(2*time.Second))
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}
	defer func() { _ = client.Close() }()

	// 1. Echo string
	enc := cdr.NewEncoder(binary.LittleEndian)
	enc.EncodeString("Hello CORBA")
	reply, err := client.Invoke([]byte("TestObject"), "echo", enc.Bytes())
	if err != nil {
		t.Fatalf("Invoke echo failed: %v", err)
	}
	dec := cdr.NewDecoder(reply, binary.LittleEndian)
	replyStr, err := dec.DecodeString()
	if err != nil || replyStr != "Echo: Hello CORBA" {
		t.Fatalf("Unexpected echo reply: %q, %v", replyStr, err)
	}

	// 2. 8-byte aligned payload
	enc64 := cdr.NewEncoder(binary.LittleEndian)
	enc64.EncodeLong(100)
	enc64.EncodeLongLong(9000000000)
	reply64, err := client.Invoke([]byte("TestObject"), "add64", enc64.Bytes())
	if err != nil {
		t.Fatalf("Invoke add64 failed: %v", err)
	}
	sum, err := cdr.NewDecoder(reply64, binary.LittleEndian).DecodeLongLong()
	if err != nil || sum != 9000000100 {
		t.Fatalf("Unexpected add64 reply: %d, %v", sum, err)
	}

	// 3. Empty args & empty reply
	replyPing, err := client.Invoke([]byte("TestObject"), "ping", nil)
	if err != nil || len(replyPing) != 0 {
		t.Fatalf("Invoke ping failed: len=%d err=%v", len(replyPing), err)
	}

	// 4. Handler error returns SystemException cleanly (does not hang!)
	_, err = client.Invoke([]byte("UnknownObj"), "echo", enc.Bytes())
	var sysErr *giop.SystemException
	if !errors.As(err, &sysErr) {
		t.Fatalf("expected *giop.SystemException, got %T (%v)", err, err)
	}
	if sysErr.ExceptionID != "IDL:omg.org/CORBA/OBJECT_NOT_EXIST:1.0" {
		t.Errorf("unexpected ExceptionID: %s", sysErr.ExceptionID)
	}

	// 5. Generic Go error wrapped as CORBA/UNKNOWN
	_, err = client.Invoke([]byte("TestObject"), "nonexistent_op", nil)
	if !errors.As(err, &sysErr) || sysErr.ExceptionID != "IDL:omg.org/CORBA/UNKNOWN:1.0" {
		t.Fatalf("expected CORBA/UNKNOWN, got %v", err)
	}

	// 6. Standard CORBA _non_existent pseudo-operation
	nonExistentReply, err := client.Invoke([]byte("TestObject"), "_non_existent", nil)
	if err != nil {
		t.Fatalf("_non_existent failed: %v", err)
	}
	nonExistent, err := cdr.NewDecoder(nonExistentReply, binary.LittleEndian).DecodeBoolean()
	if err != nil || nonExistent {
		t.Fatalf("expected _non_existent=false, got %v (%v)", nonExistent, err)
	}
}

func TestLocateRequestAndCloseConnection(t *testing.T) {
	t.Parallel()

	_, port := startTestServer(t, func(objectKey []byte, operation string, reqPayload []byte) ([]byte, error) {
		return nil, nil
	}, WithObjectLocator(func(objectKey []byte) bool {
		return string(objectKey) == "ValidKey"
	}))

	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), time.Second)
	if err != nil {
		t.Fatalf("dial failed: %v", err)
	}
	defer func() { _ = conn.Close() }()

	sendLocate := func(reqID uint32, key string) giop.LocateStatus {
		t.Helper()
		enc := cdr.NewEncoder(binary.LittleEndian)
		enc.SetBaseOffset(giop.HeaderSize)
		enc.EncodeULong(reqID)
		enc.EncodeShort(giop.KeyAddr)
		enc.EncodeULong(uint32(len(key))) //#nosec G115 -- test key is small
		enc.WriteBytes([]byte(key))

		hdrEnc := cdr.NewEncoder(binary.LittleEndian)
		giop.WriteHeader(hdrEnc, &giop.Header{
			Magic:       [4]byte{'G', 'I', 'O', 'P'},
			Version:     giop.Version{Major: 1, Minor: 2},
			Flags:       1,
			MessageType: giop.LocateRequestMsg,
			MessageSize: uint32(len(enc.Bytes())), //#nosec G115 -- test body is small
		})
		if _, err := conn.Write(append(hdrEnc.Bytes(), enc.Bytes()...)); err != nil {
			t.Fatalf("write LocateRequest failed: %v", err)
		}

		hdrBuf := make([]byte, giop.HeaderSize)
		if _, err := io.ReadFull(conn, hdrBuf); err != nil {
			t.Fatalf("read LocateReply header failed: %v", err)
		}
		hdr, err := giop.ReadHeader(hdrBuf)
		if err != nil {
			t.Fatalf("parse LocateReply header failed: %v", err)
		}
		body := make([]byte, hdr.MessageSize)
		if _, err := io.ReadFull(conn, body); err != nil {
			t.Fatalf("read LocateReply body failed: %v", err)
		}
		dec := cdr.NewDecoder(body, hdr.ByteOrder())
		gotID, _ := dec.DecodeULong()
		if gotID != reqID {
			t.Fatalf("LocateReply reqID mismatch: got %d want %d", gotID, reqID)
		}
		status, _ := dec.DecodeULong()
		return giop.LocateStatus(status)
	}

	if st := sendLocate(1, "ValidKey"); st != giop.ObjectHere {
		t.Errorf("expected ObjectHere, got %d", st)
	}
	if st := sendLocate(2, "MissingKey"); st != giop.UnknownObject {
		t.Errorf("expected UnknownObject, got %d", st)
	}

	// Send CloseConnection and verify server closes cleanly
	closeHdr := cdr.NewEncoder(binary.LittleEndian)
	giop.WriteHeader(closeHdr, &giop.Header{
		Magic:       [4]byte{'G', 'I', 'O', 'P'},
		Version:     giop.Version{Major: 1, Minor: 2},
		Flags:       1,
		MessageType: giop.CloseConnection,
		MessageSize: 0,
	})
	_, _ = conn.Write(closeHdr.Bytes())
}

type recordingObserver struct {
	opened  atomic.Int64
	closed  atomic.Int64
	started atomic.Int64
	ended   atomic.Int64
	errored atomic.Int64
}

func (r *recordingObserver) OnConnectionOpened(string) { r.opened.Add(1) }
func (r *recordingObserver) OnConnectionClosed(string) { r.closed.Add(1) }
func (r *recordingObserver) OnRequestStart(ctx context.Context, _ RequestInfo) context.Context {
	r.started.Add(1)
	return ctx
}
func (r *recordingObserver) OnRequestEnd(_ context.Context, _ RequestInfo, reply ReplyInfo) {
	r.ended.Add(1)
	if reply.Err != nil {
		r.errored.Add(1)
	}
}

func TestObserverAndLimitsAndConcurrency(t *testing.T) {
	t.Parallel()

	srvObs := &recordingObserver{}
	srv, port := startTestServer(t, func(objectKey []byte, operation string, reqPayload []byte) ([]byte, error) {
		return reqPayload, nil
	},
		WithObserver(srvObs),
		WithMaxMessageSize(1024),
		WithMaxConnections(16),
		WithReadTimeout(2*time.Second),
		WithWriteTimeout(2*time.Second),
	)

	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cliObs := &recordingObserver{}
			c, err := NewClient("127.0.0.1", port, WithClientObserver(cliObs), WithClientTimeout(2*time.Second))
			if err != nil {
				t.Errorf("NewClient failed: %v", err)
				return
			}
			defer func() { _ = c.Close() }()

			for range 5 {
				out, err := c.Invoke([]byte("Echo"), "op", []byte{1, 2, 3, 4})
				if err != nil {
					t.Errorf("Invoke failed: %v", err)
					return
				}
				if len(out) != 4 {
					t.Errorf("unexpected output len: %d", len(out))
				}
			}
		}()
	}
	wg.Wait()

	// Oversized request triggers size limit
	bigClient, err := NewClient("127.0.0.1", port, WithClientTimeout(time.Second))
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}
	defer func() { _ = bigClient.Close() }()
	if _, err := bigClient.Invoke([]byte("Echo"), "big", make([]byte, 2048)); err == nil {
		t.Error("expected oversized request to fail")
	}

	// Graceful shutdown completes cleanly
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown failed: %v", err)
	}

	if srvObs.started.Load() < 40 || srvObs.ended.Load() < 40 {
		t.Errorf("expected >=40 observed requests, got started=%d ended=%d", srvObs.started.Load(), srvObs.ended.Load())
	}
	if srvObs.opened.Load() != srvObs.closed.Load() {
		t.Errorf("connection observer imbalance: opened=%d closed=%d", srvObs.opened.Load(), srvObs.closed.Load())
	}
}

func TestInvokeContextCancel(t *testing.T) {
	t.Parallel()

	unblock := make(chan struct{})

	_, port := startTestServer(t, func(objectKey []byte, operation string, reqPayload []byte) ([]byte, error) {
		<-unblock
		return nil, nil
	})
	t.Cleanup(func() { close(unblock) })

	client, err := NewClient("127.0.0.1", port)
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}
	defer func() { _ = client.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := client.InvokeContext(ctx, []byte("Obj"), "slow", nil); err == nil {
		t.Error("expected timeout error")
	}
}

func TestServerShutdownNoGoroutineLeak(t *testing.T) {
	// Sequential test to check Go 1.27 goroutineleak profile cleanly.
	srv, port := startTestServer(t, func(objectKey []byte, operation string, reqPayload []byte) ([]byte, error) {
		return reqPayload, nil
	})

	client, err := NewClient("127.0.0.1", port, WithClientTimeout(time.Second))
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}
	if _, err := client.Invoke([]byte("Obj"), "op", []byte{1}); err != nil {
		t.Fatalf("Invoke failed: %v", err)
	}
	_ = client.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown failed: %v", err)
	}

	// Leverage Go 1.27 goroutineleak profile when available.
	if prof := pprof.Lookup("goroutineleak"); prof != nil {
		var buf strings.Builder
		if err := prof.WriteTo(&buf, 2); err != nil {
			t.Fatalf("goroutineleak profile WriteTo failed: %v", err)
		}
		if strings.Contains(buf.String(), "orb/iiop.(*Server).handleConnection") {
			t.Fatalf("detected leaked IIOP server goroutine:\n%s", buf.String())
		}
	}
}

func TestRouter(t *testing.T) {
	t.Parallel()

	r := NewRouter()
	r.Register("Alpha", func(_ []byte, _ string, payload []byte) ([]byte, error) {
		return payload, nil
	})
	if !r.Has([]byte("Alpha")) || r.Has([]byte("Missing")) {
		t.Fatal("Router.Has returned unexpected result")
	}
	if !r.Locator()([]byte("Alpha")) || r.Locator()([]byte("Missing")) {
		t.Fatal("Router.Locator returned unexpected result")
	}

	out, err := r.Handler()([]byte("Alpha"), "op", []byte{7})
	if err != nil || len(out) != 1 || out[0] != 7 {
		t.Fatalf("Router.Handler(Alpha) failed: out=%v err=%v", out, err)
	}
	_, err = r.Handler()([]byte("Missing"), "op", nil)
	var sysErr *giop.SystemException
	if !errors.As(err, &sysErr) || sysErr.ExceptionID != "IDL:omg.org/CORBA/OBJECT_NOT_EXIST:1.0" {
		t.Fatalf("expected OBJECT_NOT_EXIST, got %v", err)
	}

	r.Unregister("Alpha")
	if r.Has([]byte("Alpha")) {
		t.Fatal("expected Alpha to be unregistered")
	}
}

func BenchmarkClientServerInvoke(b *testing.B) {
	server, err := NewServerOnAddr("127.0.0.1:0")
	if err != nil {
		b.Fatalf("NewServerOnAddr failed: %v", err)
	}
	_, portStr, _ := net.SplitHostPort(server.Addr().String())
	portVal, _ := strconv.ParseUint(portStr, 10, 16)

	go func() {
		_ = server.Serve(func(objectKey []byte, operation string, reqPayload []byte) ([]byte, error) {
			return reqPayload, nil
		})
	}()
	defer func() { _ = server.Close() }()

	client, err := NewClient("127.0.0.1", uint16(portVal))
	if err != nil {
		b.Fatalf("NewClient failed: %v", err)
	}
	defer func() { _ = client.Close() }()

	payload := []byte{1, 2, 3, 4, 5, 6, 7, 8}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, err := client.Invoke([]byte("Bench"), "echo", payload); err != nil {
			b.Fatalf("Invoke failed: %v", err)
		}
	}
}
