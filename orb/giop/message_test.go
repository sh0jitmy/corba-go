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

package giop

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/sh0jitmy/corba-go/orb/cdr"
)

func TestReadWriteHeader(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		flags uint8
		order binary.ByteOrder
	}{
		{name: "LittleEndian", flags: 1, order: binary.LittleEndian},
		{name: "BigEndian", flags: 0, order: binary.BigEndian},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			enc := cdr.NewEncoder(tc.order)
			want := &Header{
				Magic:       [4]byte{'G', 'I', 'O', 'P'},
				Version:     Version{Major: 1, Minor: 2},
				Flags:       tc.flags,
				MessageType: RequestMsg,
				MessageSize: 1024,
			}
			WriteHeader(enc, want)

			got, err := ReadHeader(enc.Bytes())
			if err != nil {
				t.Fatalf("ReadHeader failed: %v", err)
			}
			if *got != *want {
				t.Errorf("Header mismatch: got %+v, want %+v", got, want)
			}
			if got.ByteOrder() != tc.order {
				t.Errorf("ByteOrder mismatch")
			}
		})
	}
}

func TestReadHeaderErrors(t *testing.T) {
	t.Parallel()

	if _, err := ReadHeader([]byte("GIOP")); err == nil {
		t.Error("expected error for short header")
	}
	if _, err := ReadHeader([]byte("HTTP12345678")); err == nil {
		t.Error("expected error for invalid magic")
	}
}

func TestRequestRoundTripAnd8ByteAlignment(t *testing.T) {
	t.Parallel()

	// Test multiple operation name lengths to exercise all padding cases (0..7 bytes)
	for _, op := range []string{"a", "ab", "Add", "Echo", "AddLongLong", "LongerOperationName"} {
		t.Run(op, func(t *testing.T) {
			t.Parallel()
			argEnc := cdr.NewEncoder(binary.LittleEndian)
			argEnc.EncodeLong(10)
			argEnc.EncodeLong(20)
			argEnc.EncodeLongLong(987654321012345)
			argEnc.EncodeDouble(2.718281828459)

			msg, err := EncodeRequest(42, op, []byte("TestObject"), argEnc.Bytes())
			if err != nil {
				t.Fatalf("EncodeRequest failed: %v", err)
			}

			hdr, err := ReadHeader(msg[:HeaderSize])
			if err != nil {
				t.Fatalf("ReadHeader failed: %v", err)
			}
			if hdr.MessageType != RequestMsg {
				t.Fatalf("expected RequestMsg, got %d", hdr.MessageType)
			}
			if int(hdr.MessageSize) != len(msg)-HeaderSize {
				t.Fatalf("MessageSize mismatch: header=%d actual=%d", hdr.MessageSize, len(msg)-HeaderSize)
			}

			reqHdr, payload, err := DecodeRequestHeader(msg[HeaderSize:], hdr.ByteOrder())
			if err != nil {
				t.Fatalf("DecodeRequestHeader failed: %v", err)
			}
			if reqHdr.RequestID != 42 {
				t.Errorf("RequestID: got %d, want 42", reqHdr.RequestID)
			}
			if reqHdr.Operation != op {
				t.Errorf("Operation: got %q, want %q", reqHdr.Operation, op)
			}
			if !bytes.Equal(reqHdr.TargetAddress, []byte("TestObject")) {
				t.Errorf("TargetAddress: got %q, want TestObject", reqHdr.TargetAddress)
			}

			dec := cdr.NewDecoder(payload, binary.LittleEndian)
			a, err := dec.DecodeLong()
			if err != nil || a != 10 {
				t.Fatalf("arg a failed: %d, %v", a, err)
			}
			b, err := dec.DecodeLong()
			if err != nil || b != 20 {
				t.Fatalf("arg b failed: %d, %v", b, err)
			}
			ll, err := dec.DecodeLongLong()
			if err != nil || ll != 987654321012345 {
				t.Fatalf("arg ll failed: %d, %v", ll, err)
			}
			d, err := dec.DecodeDouble()
			if err != nil || d != 2.718281828459 {
				t.Fatalf("arg double failed: %v, %v", d, err)
			}
		})
	}
}

func TestRequestEmptyArgs(t *testing.T) {
	t.Parallel()

	msg, err := EncodeRequest(7, "Ping", []byte("Obj"), nil)
	if err != nil {
		t.Fatalf("EncodeRequest failed: %v", err)
	}
	hdr, err := ReadHeader(msg[:HeaderSize])
	if err != nil {
		t.Fatalf("ReadHeader failed: %v", err)
	}
	reqHdr, payload, err := DecodeRequestHeader(msg[HeaderSize:], hdr.ByteOrder())
	if err != nil {
		t.Fatalf("DecodeRequestHeader failed: %v", err)
	}
	if reqHdr.Operation != "Ping" {
		t.Errorf("Operation: got %q, want Ping", reqHdr.Operation)
	}
	if len(payload) != 0 {
		t.Errorf("expected empty payload, got %d bytes", len(payload))
	}
}

func TestReplyAndSystemExceptionRoundTrip(t *testing.T) {
	t.Parallel()

	// Normal reply with 8-byte aligned payload
	bodyEnc := cdr.NewEncoder(binary.LittleEndian)
	bodyEnc.EncodeString("ok")
	bodyEnc.EncodeDouble(42.5)
	msg := EncodeReply(99, NoException, bodyEnc.Bytes())

	hdr, err := ReadHeader(msg[:HeaderSize])
	if err != nil {
		t.Fatalf("ReadHeader failed: %v", err)
	}
	replyHdr, payload, err := DecodeReplyHeader(msg[HeaderSize:], hdr.ByteOrder())
	if err != nil {
		t.Fatalf("DecodeReplyHeader failed: %v", err)
	}
	if replyHdr.RequestID != 99 || replyHdr.ReplyStatus != NoException {
		t.Fatalf("unexpected reply header: %+v", replyHdr)
	}
	dec := cdr.NewDecoder(payload, binary.LittleEndian)
	s, err := dec.DecodeString()
	if err != nil || s != "ok" {
		t.Fatalf("DecodeString failed: %q, %v", s, err)
	}
	d, err := dec.DecodeDouble()
	if err != nil || d != 42.5 {
		t.Fatalf("DecodeDouble failed: %v, %v", d, err)
	}

	// SystemException reply
	wantErr := &SystemException{
		ExceptionID:      "IDL:omg.org/CORBA/BAD_OPERATION:1.0",
		MinorCode:        5,
		CompletionStatus: CompletedNo,
	}
	exMsg := EncodeSystemExceptionReply(100, wantErr)
	exHdr, err := ReadHeader(exMsg[:HeaderSize])
	if err != nil {
		t.Fatalf("ReadHeader failed: %v", err)
	}
	exReplyHdr, exPayload, err := DecodeReplyHeader(exMsg[HeaderSize:], exHdr.ByteOrder())
	if err != nil {
		t.Fatalf("DecodeReplyHeader failed: %v", err)
	}
	if exReplyHdr.ReplyStatus != SystemExceptionCode {
		t.Fatalf("expected SystemExceptionCode, got %d", exReplyHdr.ReplyStatus)
	}
	gotErr := &SystemException{}
	if err := gotErr.Decode(cdr.NewDecoder(exPayload, binary.LittleEndian)); err != nil {
		t.Fatalf("SystemException.Decode failed: %v", err)
	}
	if *gotErr != *wantErr {
		t.Errorf("SystemException mismatch: got %+v, want %+v", gotErr, wantErr)
	}
}

func TestLocateReply(t *testing.T) {
	t.Parallel()

	msg := EncodeLocateReply(Version{Major: 1, Minor: 2}, 15, ObjectHere)
	hdr, err := ReadHeader(msg[:HeaderSize])
	if err != nil {
		t.Fatalf("ReadHeader failed: %v", err)
	}
	if hdr.MessageType != LocateReplyMsg {
		t.Fatalf("expected LocateReplyMsg, got %d", hdr.MessageType)
	}
	dec := cdr.NewDecoder(msg[HeaderSize:], hdr.ByteOrder())
	reqID, err := dec.DecodeULong()
	if err != nil || reqID != 15 {
		t.Fatalf("reqID mismatch: %d, %v", reqID, err)
	}
	status, err := dec.DecodeULong()
	if err != nil || LocateStatus(status) != ObjectHere {
		t.Fatalf("status mismatch: %d, %v", status, err)
	}
}

func FuzzGIOPDecode(f *testing.F) {
	req, _ := EncodeRequest(1, "Add", []byte("Test"), []byte{1, 0, 0, 0})
	f.Add(req)
	f.Add(EncodeReply(1, NoException, []byte{2, 0, 0, 0}))
	f.Add([]byte("GIOP\x01\x02\x01\x00\x00\x00\x00\x00"))

	f.Fuzz(func(t *testing.T, data []byte) {
		hdr, err := ReadHeader(data)
		if err != nil || len(data) < HeaderSize {
			return
		}
		body := data[HeaderSize:]
		_, _, _ = DecodeRequestHeader(body, hdr.ByteOrder())
		_, _, _ = DecodeReplyHeader(body, hdr.ByteOrder())
	})
}
