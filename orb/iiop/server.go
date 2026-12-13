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
	"log/slog"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sh0jitmy/corba-go/orb/cdr"
	"github.com/sh0jitmy/corba-go/orb/giop"
)

type connState struct {
	idle atomic.Bool
}

// Server handles incoming IIOP connections.
type Server struct {
	listener     net.Listener
	cfg          serverConfig
	mu           sync.Mutex
	conns        map[net.Conn]*connState
	wg           sync.WaitGroup
	shuttingDown atomic.Bool
}

// Handler is a function that processes an IIOP request and returns a reply payload.
type Handler func(objectKey []byte, operation string, reqPayload []byte) (replyPayload []byte, err error)

// NewServer creates and starts a new IIOP server listening on :port.
func NewServer(port uint16, opts ...ServerOption) (*Server, error) {
	return NewServerOnAddr(fmt.Sprintf(":%d", port), opts...)
}

// NewServerOnAddr creates and starts a new IIOP server listening on the given TCP address.
func NewServerOnAddr(addr string, opts ...ServerOption) (*Server, error) {
	cfg := defaultServerConfig()
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	l, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	return &Server{
		listener: l,
		cfg:      cfg,
		conns:    make(map[net.Conn]*connState),
	}, nil
}

// Serve starts accepting connections and processing requests using the given handler.
func (s *Server) Serve(handler Handler) error {
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			if s.shuttingDown.Load() {
				return net.ErrClosed
			}
			return err
		}

		if !s.registerConn(conn) {
			s.cfg.logger.Warn("rejecting IIOP connection: max connections reached",
				slog.String("peer", conn.RemoteAddr().String()),
				slog.Int("max_connections", s.cfg.maxConnections),
			)
			_ = conn.Close()
			continue
		}

		s.wg.Add(1)
		go func(c net.Conn) {
			defer s.wg.Done()
			defer s.unregisterConn(c)
			s.handleConnection(c, handler)
		}(conn)
	}
}

func (s *Server) registerConn(conn net.Conn) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.shuttingDown.Load() {
		return false
	}
	if s.cfg.maxConnections > 0 && len(s.conns) >= s.cfg.maxConnections {
		return false
	}
	st := &connState{}
	st.idle.Store(true)
	s.conns[conn] = st
	if s.cfg.observer != nil {
		s.cfg.observer.OnConnectionOpened(conn.RemoteAddr().String())
	}
	return true
}

func (s *Server) unregisterConn(conn net.Conn) {
	s.mu.Lock()
	delete(s.conns, conn)
	s.mu.Unlock()
	if s.cfg.observer != nil {
		s.cfg.observer.OnConnectionClosed(conn.RemoteAddr().String())
	}
}

func (s *Server) setConnIdle(conn net.Conn, idle bool) {
	s.mu.Lock()
	if st, ok := s.conns[conn]; ok {
		st.idle.Store(idle)
	}
	s.mu.Unlock()
}

// Shutdown gracefully stops the server, closing idle connections immediately
// and waiting for in-flight requests until ctx is done.
func (s *Server) Shutdown(ctx context.Context) error {
	s.shuttingDown.Store(true)
	var closeErr error
	if s.listener != nil {
		if err := s.listener.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			closeErr = err
		}
	}

	// Close idle connections immediately so their read loops exit.
	s.mu.Lock()
	for c, st := range s.conns {
		if st.idle.Load() {
			_ = c.Close()
		}
	}
	s.mu.Unlock()

	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		return closeErr
	case <-ctx.Done():
		// Force-close any remaining active connections and return ctx.Err()
		// without blocking indefinitely on stuck user handlers.
		s.mu.Lock()
		for c := range s.conns {
			_ = c.Close()
		}
		s.mu.Unlock()
		if closeErr != nil {
			return closeErr
		}
		return ctx.Err()
	}
}

// Close immediately stops the server and closes all active connections.
func (s *Server) Close() error {
	s.shuttingDown.Store(true)
	var closeErr error
	if s.listener != nil {
		if err := s.listener.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			closeErr = err
		}
	}
	s.mu.Lock()
	for c := range s.conns {
		_ = c.Close()
	}
	s.mu.Unlock()
	s.wg.Wait()
	return closeErr
}

// Addr returns the address the server is listening on.
func (s *Server) Addr() net.Addr {
	return s.listener.Addr()
}

func (s *Server) readFullWithTimeout(conn net.Conn, buf []byte) error {
	if s.cfg.readTimeout > 0 {
		if err := conn.SetReadDeadline(time.Now().Add(s.cfg.readTimeout)); err != nil {
			return err
		}
	}
	_, err := io.ReadFull(conn, buf)
	return err
}

func (s *Server) writeWithTimeout(conn net.Conn, data []byte) error {
	if s.cfg.writeTimeout > 0 {
		if err := conn.SetWriteDeadline(time.Now().Add(s.cfg.writeTimeout)); err != nil {
			return err
		}
	}
	_, err := conn.Write(data)
	return err
}

func (s *Server) handleConnection(conn net.Conn, handler Handler) {
	defer func() { _ = conn.Close() }()
	peerAddr := conn.RemoteAddr().String()

	for {
		if s.shuttingDown.Load() {
			return
		}
		s.setConnIdle(conn, true)

		headerBuf := make([]byte, giop.HeaderSize)
		if err := s.readFullWithTimeout(conn, headerBuf); err != nil {
			if !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) && !s.shuttingDown.Load() {
				s.cfg.logger.Error("failed to read GIOP header",
					slog.String("peer", peerAddr),
					slog.Any("error", err),
				)
				s.recordProtocolError(peerAddr, "header", err)
			}
			return
		}

		s.setConnIdle(conn, false)

		header, err := giop.ReadHeader(headerBuf)
		if err != nil {
			s.cfg.logger.Warn("failed to parse GIOP header",
				slog.String("peer", peerAddr),
				slog.Any("error", err),
			)
			s.recordProtocolError(peerAddr, "header", err)
			return
		}

		if header.MessageSize > s.cfg.maxMessageSize {
			sizeErr := fmt.Errorf("GIOP message size %d exceeds limit %d", header.MessageSize, s.cfg.maxMessageSize)
			s.cfg.logger.Warn("rejecting oversized GIOP message",
				slog.String("peer", peerAddr),
				slog.Uint64("message_size", uint64(header.MessageSize)),
				slog.Uint64("limit", uint64(s.cfg.maxMessageSize)),
			)
			s.recordProtocolError(peerAddr, "size_limit", sizeErr)
			return
		}

		bodyBuf := make([]byte, header.MessageSize)
		if header.MessageSize > 0 {
			if err := s.readFullWithTimeout(conn, bodyBuf); err != nil {
				s.cfg.logger.Error("failed to read GIOP body",
					slog.String("peer", peerAddr),
					slog.Any("error", err),
				)
				s.recordProtocolError(peerAddr, "read_body", err)
				return
			}
		}

		switch header.MessageType {
		case giop.CloseConnection:
			return
		case giop.CancelRequestMsg:
			continue
		case giop.LocateRequestMsg:
			if err := s.handleLocateRequest(conn, header, bodyBuf); err != nil {
				s.cfg.logger.Error("failed to handle LocateRequest",
					slog.String("peer", peerAddr),
					slog.Any("error", err),
				)
				return
			}
			continue
		case giop.RequestMsg:
			if !s.handleRequest(conn, peerAddr, header, bodyBuf, handler) {
				return
			}
		default:
			s.cfg.logger.Warn("unsupported GIOP message type",
				slog.String("peer", peerAddr),
				slog.Uint64("message_type", uint64(header.MessageType)),
			)
			return
		}
	}
}

func (s *Server) handleLocateRequest(conn net.Conn, header *giop.Header, bodyBuf []byte) error {
	dec := cdr.NewDecoder(bodyBuf, header.ByteOrder())
	dec.SetBaseOffset(giop.HeaderSize)
	reqID, err := dec.DecodeULong()
	if err != nil {
		return err
	}

	status := giop.ObjectHere
	if s.cfg.locator != nil {
		var objKey []byte
		if header.Version.Major == 1 && header.Version.Minor >= 2 {
			disp, dErr := dec.DecodeShort()
			if dErr == nil && disp == giop.KeyAddr {
				if keyLen, kErr := dec.DecodeULong(); kErr == nil {
					objKey, _ = dec.ReadBytes(keyLen)
				}
			}
		} else {
			if keyLen, kErr := dec.DecodeULong(); kErr == nil {
				objKey, _ = dec.ReadBytes(keyLen)
			}
		}
		if !s.cfg.locator(objKey) {
			status = giop.UnknownObject
		}
	}

	replyMsg := giop.EncodeLocateReply(header.Version, reqID, status)
	return s.writeWithTimeout(conn, replyMsg)
}

func (s *Server) handleRequest(conn net.Conn, peerAddr string, header *giop.Header, bodyBuf []byte, handler Handler) bool {
	start := time.Now()
	reqHeader, reqPayload, err := giop.DecodeRequestHeader(bodyBuf, header.ByteOrder())
	if err != nil {
		s.cfg.logger.Warn("failed to decode GIOP RequestHeader",
			slog.String("peer", peerAddr),
			slog.Any("error", err),
		)
		s.recordProtocolError(peerAddr, "decode", err)
		return false
	}

	info := RequestInfo{
		ObjectKey: string(reqHeader.TargetAddress),
		Operation: reqHeader.Operation,
		PeerAddr:  peerAddr,
		RequestID: reqHeader.RequestID,
		ReqBytes:  giop.HeaderSize + len(bodyBuf),
	}

	ctx := context.Background()
	if s.cfg.observer != nil {
		ctx = s.cfg.observer.OnRequestStart(ctx, info)
	}

	var (
		replyPayload []byte
		handlerErr   error
	)

	// Handle standard CORBA::Object pseudo-operation _non_existent automatically.
	if reqHeader.Operation == "_non_existent" {
		enc := cdr.NewEncoder(binary.LittleEndian)
		enc.EncodeBoolean(false)
		replyPayload = enc.Bytes()
	} else {
		replyPayload, handlerErr = handler(reqHeader.TargetAddress, reqHeader.Operation, reqPayload)
	}

	// One-way request (ResponseFlags == 0): do not send a reply.
	if reqHeader.ResponseFlags == 0 {
		if s.cfg.observer != nil {
			s.cfg.observer.OnRequestEnd(ctx, info, ReplyInfo{
				ReplyStatus: giop.NoException,
				Duration:    time.Since(start),
				Err:         handlerErr,
			})
		}
		return true
	}

	var (
		replyMsg    []byte
		replyStatus giop.ReplyStatus
		errReason   string
	)
	if handlerErr != nil {
		replyStatus = giop.SystemExceptionCode
		errReason = "handler"
		var sysErr *giop.SystemException
		if !errors.As(handlerErr, &sysErr) {
			sysErr = &giop.SystemException{
				ExceptionID:      "IDL:omg.org/CORBA/UNKNOWN:1.0",
				MinorCode:        0,
				CompletionStatus: giop.CompletedMaybe,
			}
		}
		replyMsg = giop.EncodeSystemExceptionReply(reqHeader.RequestID, sysErr)
	} else {
		replyStatus = giop.NoException
		replyMsg = giop.EncodeReply(reqHeader.RequestID, giop.NoException, replyPayload)
	}

	writeErr := s.writeWithTimeout(conn, replyMsg)
	if writeErr != nil {
		s.cfg.logger.ErrorContext(ctx, "failed to write GIOP reply",
			slog.String("peer", peerAddr),
			slog.String("operation", reqHeader.Operation),
			slog.Any("error", writeErr),
		)
		if s.cfg.observer != nil {
			s.cfg.observer.OnRequestEnd(ctx, info, ReplyInfo{
				ReplyStatus: replyStatus,
				ReplyBytes:  len(replyMsg),
				Duration:    time.Since(start),
				Err:         writeErr,
				ErrorReason: "write",
			})
		}
		return false
	}

	if s.cfg.observer != nil {
		s.cfg.observer.OnRequestEnd(ctx, info, ReplyInfo{
			ReplyStatus: replyStatus,
			ReplyBytes:  len(replyMsg),
			Duration:    time.Since(start),
			Err:         handlerErr,
			ErrorReason: errReason,
		})
	}
	return true
}

func (s *Server) recordProtocolError(peerAddr, reason string, err error) {
	if s.cfg.observer == nil {
		return
	}
	info := RequestInfo{PeerAddr: peerAddr}
	ctx := s.cfg.observer.OnRequestStart(context.Background(), info)
	s.cfg.observer.OnRequestEnd(ctx, info, ReplyInfo{
		ReplyStatus: giop.SystemExceptionCode,
		Err:         err,
		ErrorReason: reason,
	})
}
