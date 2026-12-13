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
	"fmt"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sh0jitmy/corba-go/orb/cdr"
	"github.com/sh0jitmy/corba-go/orb/giop"
)

// Client represents an IIOP connection to a specific host:port.
type Client struct {
	addr  string
	conn  net.Conn
	cfg   clientConfig
	mu    sync.Mutex
	reqID atomic.Uint32
}

// NewClient creates a new IIOP client connected to the given address.
func NewClient(host string, port uint16, opts ...ClientOption) (*Client, error) {
	cfg := defaultClientConfig()
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	addr := net.JoinHostPort(host, fmt.Sprintf("%d", port))
	var (
		conn net.Conn
		err  error
	)
	if cfg.timeout > 0 {
		conn, err = net.DialTimeout("tcp", addr, cfg.timeout)
	} else {
		conn, err = net.Dial("tcp", addr)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to connect to %s: %w", addr, err)
	}

	if cfg.observer != nil {
		cfg.observer.OnConnectionOpened(addr)
	}

	return &Client{
		addr: addr,
		conn: conn,
		cfg:  cfg,
	}, nil
}

// Close closes the connection.
func (c *Client) Close() error {
	if c.conn != nil {
		err := c.conn.Close()
		if c.cfg.observer != nil {
			c.cfg.observer.OnConnectionClosed(c.addr)
		}
		return err
	}
	return nil
}

// Invoke sends a GIOP request and waits for a reply.
func (c *Client) Invoke(objectKey []byte, operation string, args []byte) ([]byte, error) {
	return c.InvokeContext(context.Background(), objectKey, operation, args)
}

// InvokeContext sends a GIOP request with context deadline support and waits for a reply.
func (c *Client) InvokeContext(ctx context.Context, objectKey []byte, operation string, args []byte) ([]byte, error) {
	start := time.Now()
	reqID := c.reqID.Add(1)

	msgData, err := giop.EncodeRequest(reqID, operation, objectKey, args)
	if err != nil {
		return nil, fmt.Errorf("failed to encode request: %w", err)
	}

	info := RequestInfo{
		ObjectKey: string(objectKey),
		Operation: operation,
		PeerAddr:  c.addr,
		RequestID: reqID,
		ReqBytes:  len(msgData),
	}
	if c.cfg.observer != nil {
		ctx = c.cfg.observer.OnRequestStart(ctx, info)
	}

	recordEnd := func(status giop.ReplyStatus, replyBytes int, callErr error, reason string) {
		if c.cfg.observer != nil {
			c.cfg.observer.OnRequestEnd(ctx, info, ReplyInfo{
				ReplyStatus: status,
				ReplyBytes:  replyBytes,
				Duration:    time.Since(start),
				Err:         callErr,
				ErrorReason: reason,
			})
		}
	}

	if err := ctx.Err(); err != nil {
		recordEnd(giop.SystemExceptionCode, 0, err, "context")
		return nil, err
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	deadline := time.Time{}
	if d, ok := ctx.Deadline(); ok {
		deadline = d
	} else if c.cfg.timeout > 0 {
		deadline = time.Now().Add(c.cfg.timeout)
	}
	if !deadline.IsZero() {
		if err := c.conn.SetDeadline(deadline); err != nil {
			recordEnd(giop.SystemExceptionCode, 0, err, "deadline")
			return nil, fmt.Errorf("failed to set deadline: %w", err)
		}
		defer func() { _ = c.conn.SetDeadline(time.Time{}) }()
	}

	if _, err := c.conn.Write(msgData); err != nil {
		recordEnd(giop.SystemExceptionCode, 0, err, "write")
		return nil, fmt.Errorf("failed to write to connection: %w", err)
	}

	headerBuf := make([]byte, giop.HeaderSize)
	if _, err := io.ReadFull(c.conn, headerBuf); err != nil {
		recordEnd(giop.SystemExceptionCode, 0, err, "read_header")
		return nil, fmt.Errorf("failed to read reply header: %w", err)
	}

	header, err := giop.ReadHeader(headerBuf)
	if err != nil {
		recordEnd(giop.SystemExceptionCode, 0, err, "parse_header")
		return nil, fmt.Errorf("failed to parse reply header: %w", err)
	}

	if header.MessageType != giop.ReplyMsg {
		err = fmt.Errorf("expected ReplyMsg, got %v", header.MessageType)
		recordEnd(giop.SystemExceptionCode, 0, err, "unexpected_msg_type")
		return nil, err
	}

	if header.MessageSize > c.cfg.maxMessageSize {
		err = fmt.Errorf("GIOP reply size %d exceeds limit %d", header.MessageSize, c.cfg.maxMessageSize)
		recordEnd(giop.SystemExceptionCode, 0, err, "size_limit")
		return nil, err
	}

	bodyBuf := make([]byte, header.MessageSize)
	if header.MessageSize > 0 {
		if _, err := io.ReadFull(c.conn, bodyBuf); err != nil {
			recordEnd(giop.SystemExceptionCode, 0, err, "read_body")
			return nil, fmt.Errorf("failed to read reply body: %w", err)
		}
	}

	replyBytes := giop.HeaderSize + len(bodyBuf)
	replyHeader, replyPayload, err := giop.DecodeReplyHeader(bodyBuf, header.ByteOrder())
	if err != nil {
		recordEnd(giop.SystemExceptionCode, replyBytes, err, "decode_reply")
		return nil, err
	}

	if replyHeader.RequestID != reqID {
		err = fmt.Errorf("request ID mismatch: sent %d, received %d", reqID, replyHeader.RequestID)
		recordEnd(replyHeader.ReplyStatus, replyBytes, err, "req_id_mismatch")
		return nil, err
	}

	if replyHeader.ReplyStatus != giop.NoException {
		if replyHeader.ReplyStatus == giop.SystemExceptionCode && len(replyPayload) > 0 {
			sysErr := &giop.SystemException{}
			dec := cdr.NewDecoder(replyPayload, header.ByteOrder())
			if decErr := sysErr.Decode(dec); decErr == nil {
				recordEnd(replyHeader.ReplyStatus, replyBytes, sysErr, "system_exception")
				return nil, sysErr
			}
		}
		err = fmt.Errorf("CORBA Exception occurred, ReplyStatus: %d", replyHeader.ReplyStatus)
		recordEnd(replyHeader.ReplyStatus, replyBytes, err, "corba_exception")
		return nil, err
	}

	recordEnd(giop.NoException, replyBytes, nil, "")
	return replyPayload, nil
}
