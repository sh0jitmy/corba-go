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
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/sh0jitmy/corba-go/orb/cdr"
)

// HeaderSize is the fixed length of a GIOP message header in bytes.
const HeaderSize = 12

// MsgType represents the GIOP message type.
type MsgType uint8

const (
	RequestMsg       MsgType = 0
	ReplyMsg         MsgType = 1
	CancelRequestMsg MsgType = 2
	LocateRequestMsg MsgType = 3
	LocateReplyMsg   MsgType = 4
	CloseConnection  MsgType = 5
	MessageError     MsgType = 6
	Fragment         MsgType = 7
)

// ReplyStatus represents the GIOP ReplyStatusType_1_2 enum.
type ReplyStatus uint32

const (
	NoException         ReplyStatus = 0
	UserException       ReplyStatus = 1
	SystemExceptionCode ReplyStatus = 2
	LocationForward     ReplyStatus = 3
	LocationForwardPerm ReplyStatus = 4
	NeedsAddressingMode ReplyStatus = 5
)

// LocateStatus represents the GIOP LocateStatusType_1_2 enum.
type LocateStatus uint32

const (
	UnknownObject       LocateStatus = 0
	ObjectHere          LocateStatus = 1
	ObjectForward       LocateStatus = 2
	ObjectForwardPerm   LocateStatus = 3
	LocSystemException  LocateStatus = 4
	LocNeedsAddressMode LocateStatus = 5
)

// TargetAddress disposition constants (GIOP 1.2).
const (
	KeyAddr       int16 = 0
	ProfileAddr   int16 = 1
	ReferenceAddr int16 = 2
)

// CompletionStatus represents CORBA::CompletionStatus.
const (
	CompletedYes   uint32 = 0
	CompletedNo    uint32 = 1
	CompletedMaybe uint32 = 2
)

// SystemException represents a CORBA SystemExceptionReplyBody.
type SystemException struct {
	ExceptionID      string
	MinorCode        uint32
	CompletionStatus uint32
}

// Error implements the error interface.
func (e *SystemException) Error() string {
	return fmt.Sprintf("CORBA SystemException %s (minor=%d, status=%d)", e.ExceptionID, e.MinorCode, e.CompletionStatus)
}

// Encode serializes a SystemExceptionReplyBody to CDR.
func (e *SystemException) Encode(enc *cdr.Encoder) {
	id := e.ExceptionID
	if id == "" {
		id = "IDL:omg.org/CORBA/UNKNOWN:1.0"
	}
	enc.EncodeString(id)
	enc.EncodeULong(e.MinorCode)
	enc.EncodeULong(e.CompletionStatus)
}

// Decode deserializes a SystemExceptionReplyBody from CDR.
func (e *SystemException) Decode(dec *cdr.Decoder) error {
	id, err := dec.DecodeString()
	if err != nil {
		return err
	}
	minor, err := dec.DecodeULong()
	if err != nil {
		return err
	}
	status, err := dec.DecodeULong()
	if err != nil {
		return err
	}
	e.ExceptionID = id
	e.MinorCode = minor
	e.CompletionStatus = status
	return nil
}

// Header is the standard 12-byte GIOP header (GIOP 1.0, 1.1, 1.2).
type Header struct {
	Magic       [4]byte
	Version     Version
	Flags       uint8
	MessageType MsgType
	MessageSize uint32
}

// ByteOrder returns the binary.ByteOrder indicated by the header flags.
func (h *Header) ByteOrder() binary.ByteOrder {
	if h.Flags&0x01 == 1 {
		return binary.LittleEndian
	}
	return binary.BigEndian
}

// Version represents the GIOP version.
type Version struct {
	Major uint8
	Minor uint8
}

// RequestHeader represents a GIOP 1.2 Request Header.
type RequestHeader struct {
	RequestID       uint32
	ResponseFlags   uint8
	Reserved        [3]byte
	TargetAddress   []byte // ObjectKey extracted from TargetAddress
	Operation       string
	ServiceContexts []ServiceContext
}

// ReplyHeader represents a GIOP 1.2 Reply Header.
type ReplyHeader struct {
	RequestID       uint32
	ReplyStatus     ReplyStatus
	ServiceContexts []ServiceContext
}

// ServiceContext represents a service context element.
type ServiceContext struct {
	ContextID   uint32
	ContextData []byte
}

// ReadHeader reads a GIOP header from a buffer.
func ReadHeader(data []byte) (*Header, error) {
	if len(data) < HeaderSize {
		return nil, errors.New("giop header too short")
	}

	h := &Header{}
	copy(h.Magic[:], data[0:4])
	if string(h.Magic[:]) != "GIOP" {
		return nil, errors.New("invalid magic number, expected GIOP")
	}

	h.Version.Major = data[4]
	h.Version.Minor = data[5]
	h.Flags = data[6]
	h.MessageType = MsgType(data[7])
	h.MessageSize = h.ByteOrder().Uint32(data[8:12])

	return h, nil
}

// WriteHeader writes a GIOP header to an encoder.
func WriteHeader(enc *cdr.Encoder, h *Header) {
	enc.EncodeOctet(h.Magic[0])
	enc.EncodeOctet(h.Magic[1])
	enc.EncodeOctet(h.Magic[2])
	enc.EncodeOctet(h.Magic[3])
	enc.EncodeOctet(h.Version.Major)
	enc.EncodeOctet(h.Version.Minor)
	enc.EncodeOctet(h.Flags)
	enc.EncodeOctet(uint8(h.MessageType))
	enc.EncodeULong(h.MessageSize)
}

// DecodeRequestHeader parses a GIOP 1.2 RequestHeader from bodyBuf and returns
// the parsed header plus the aligned request payload bytes.
func DecodeRequestHeader(bodyBuf []byte, order binary.ByteOrder) (*RequestHeader, []byte, error) {
	dec := cdr.NewDecoder(bodyBuf, order)
	dec.SetBaseOffset(HeaderSize)

	reqID, err := dec.DecodeULong()
	if err != nil {
		return nil, nil, fmt.Errorf("decode request ID: %w", err)
	}
	respFlags, err := dec.DecodeOctet()
	if err != nil {
		return nil, nil, fmt.Errorf("decode response flags: %w", err)
	}
	var reserved [3]byte
	for i := range reserved {
		b, err := dec.DecodeOctet()
		if err != nil {
			return nil, nil, fmt.Errorf("decode reserved[%d]: %w", i, err)
		}
		reserved[i] = b
	}

	disposition, err := dec.DecodeShort()
	if err != nil {
		return nil, nil, fmt.Errorf("decode target disposition: %w", err)
	}
	if disposition != KeyAddr {
		return nil, nil, fmt.Errorf("unsupported TargetAddress disposition: %d", disposition)
	}

	objKeyLen, err := dec.DecodeULong()
	if err != nil {
		return nil, nil, fmt.Errorf("decode object key length: %w", err)
	}
	objKey, err := dec.ReadBytes(objKeyLen)
	if err != nil {
		return nil, nil, fmt.Errorf("decode object key: %w", err)
	}

	operation, err := dec.DecodeString()
	if err != nil {
		return nil, nil, fmt.Errorf("decode operation: %w", err)
	}

	contexts, err := decodeServiceContexts(dec)
	if err != nil {
		return nil, nil, err
	}

	// GIOP 1.2: If a request body is present, it is aligned on an 8-octet boundary
	// relative to the beginning of the GIOP message header.
	if dec.Remaining() > 0 {
		if err := dec.Align(8); err != nil {
			return nil, nil, fmt.Errorf("align request body: %w", err)
		}
	}

	return &RequestHeader{
		RequestID:       reqID,
		ResponseFlags:   respFlags,
		Reserved:        reserved,
		TargetAddress:   objKey,
		Operation:       operation,
		ServiceContexts: contexts,
	}, dec.Rest(), nil
}

// DecodeReplyHeader parses a GIOP 1.2 ReplyHeader from bodyBuf and returns
// the parsed header plus the aligned reply payload bytes.
func DecodeReplyHeader(bodyBuf []byte, order binary.ByteOrder) (*ReplyHeader, []byte, error) {
	dec := cdr.NewDecoder(bodyBuf, order)
	dec.SetBaseOffset(HeaderSize)

	reqID, err := dec.DecodeULong()
	if err != nil {
		return nil, nil, fmt.Errorf("decode reply request ID: %w", err)
	}
	status, err := dec.DecodeULong()
	if err != nil {
		return nil, nil, fmt.Errorf("decode reply status: %w", err)
	}
	contexts, err := decodeServiceContexts(dec)
	if err != nil {
		return nil, nil, err
	}

	// GIOP 1.2: If a reply body is present, it is aligned on an 8-octet boundary
	// relative to the beginning of the GIOP message header.
	if dec.Remaining() > 0 {
		if err := dec.Align(8); err != nil {
			return nil, nil, fmt.Errorf("align reply body: %w", err)
		}
	}

	return &ReplyHeader{
		RequestID:       reqID,
		ReplyStatus:     ReplyStatus(status),
		ServiceContexts: contexts,
	}, dec.Rest(), nil
}

func decodeServiceContexts(dec *cdr.Decoder) ([]ServiceContext, error) {
	ctxCount, err := dec.DecodeULong()
	if err != nil {
		return nil, fmt.Errorf("decode service context count: %w", err)
	}
	if ctxCount == 0 {
		return nil, nil
	}
	// Each service context takes at least 8 bytes (context_id + length).
	if uint64(ctxCount) > uint64(dec.Remaining()/8+1) { //#nosec G115 -- Remaining is non-negative
		return nil, fmt.Errorf("service context count %d exceeds remaining buffer", ctxCount)
	}
	contexts := make([]ServiceContext, 0, ctxCount)
	for range ctxCount {
		id, err := dec.DecodeULong()
		if err != nil {
			return nil, fmt.Errorf("decode service context id: %w", err)
		}
		ctxLen, err := dec.DecodeULong()
		if err != nil {
			return nil, fmt.Errorf("decode service context length: %w", err)
		}
		data, err := dec.ReadBytes(ctxLen)
		if err != nil {
			return nil, fmt.Errorf("decode service context data: %w", err)
		}
		contexts = append(contexts, ServiceContext{
			ContextID:   id,
			ContextData: data,
		})
	}
	return contexts, nil
}

// EncodeRequest creates a full GIOP 1.2 Request message (LittleEndian).
func EncodeRequest(reqID uint32, operation string, targetObjKey []byte, args []byte) ([]byte, error) {
	enc := cdr.NewEncoder(binary.LittleEndian)
	enc.SetBaseOffset(HeaderSize)

	enc.EncodeULong(reqID)
	enc.EncodeOctet(3) // ResponseFlags: 0x03 = expecting reply
	enc.EncodeOctet(0) // Reserved
	enc.EncodeOctet(0)
	enc.EncodeOctet(0)

	// TargetAddress (Disposition: 0 = KeyAddr)
	enc.EncodeShort(KeyAddr)
	enc.EncodeULong(uint32(len(targetObjKey))) //#nosec G115 -- object key length will not exceed uint32 max
	enc.WriteBytes(targetObjKey)

	enc.EncodeString(operation)
	enc.EncodeULong(0) // 0 Service Contexts

	// GIOP 1.2: Align to 8-octet boundary relative to start of GIOP header only if body is present.
	if len(args) > 0 {
		enc.Align(8)
		enc.WriteBytes(args)
	}

	return wrapGIOPMessage(Version{Major: 1, Minor: 2}, RequestMsg, enc.Bytes()), nil
}

// EncodeReply creates a full GIOP 1.2 Reply message (LittleEndian).
func EncodeReply(reqID uint32, status ReplyStatus, body []byte) []byte {
	enc := cdr.NewEncoder(binary.LittleEndian)
	enc.SetBaseOffset(HeaderSize)

	enc.EncodeULong(reqID)
	enc.EncodeULong(uint32(status))
	enc.EncodeULong(0) // 0 Service Contexts

	if len(body) > 0 {
		enc.Align(8)
		enc.WriteBytes(body)
	}

	return wrapGIOPMessage(Version{Major: 1, Minor: 2}, ReplyMsg, enc.Bytes())
}

// EncodeSystemExceptionReply creates a GIOP 1.2 Reply message carrying a CORBA SystemException.
func EncodeSystemExceptionReply(reqID uint32, sysErr *SystemException) []byte {
	bodyEnc := cdr.NewEncoder(binary.LittleEndian)
	if sysErr == nil {
		sysErr = &SystemException{
			ExceptionID:      "IDL:omg.org/CORBA/UNKNOWN:1.0",
			MinorCode:        0,
			CompletionStatus: CompletedMaybe,
		}
	}
	sysErr.Encode(bodyEnc)
	return EncodeReply(reqID, SystemExceptionCode, bodyEnc.Bytes())
}

// EncodeLocateReply creates a GIOP LocateReply message.
func EncodeLocateReply(version Version, reqID uint32, status LocateStatus) []byte {
	enc := cdr.NewEncoder(binary.LittleEndian)
	enc.EncodeULong(reqID)
	enc.EncodeULong(uint32(status))
	return wrapGIOPMessage(version, LocateReplyMsg, enc.Bytes())
}

func wrapGIOPMessage(version Version, msgType MsgType, payload []byte) []byte {
	headerEnc := cdr.NewEncoder(binary.LittleEndian)
	WriteHeader(headerEnc, &Header{
		Magic:       [4]byte{'G', 'I', 'O', 'P'},
		Version:     version,
		Flags:       1, // Little Endian
		MessageType: msgType,
		MessageSize: uint32(len(payload)), //#nosec G115 -- payload length is bounded by MaxMessageSize
	})
	msg := make([]byte, 0, HeaderSize+len(payload))
	msg = append(msg, headerEnc.Bytes()...)
	msg = append(msg, payload...)
	return msg
}
