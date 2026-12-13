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

package cdr

import (
	"encoding/binary"
	"math"
)

// Encoder handles the marshaling of Go types into CORBA CDR format.
type Encoder struct {
	buffer     []byte
	order      binary.ByteOrder
	baseOffset int
}

// NewEncoder creates a new CDR encoder.
// CORBA commonly defaults to LittleEndian for modern architectures, but it can be specified.
func NewEncoder(order binary.ByteOrder) *Encoder {
	if order == nil {
		order = binary.LittleEndian
	}
	return &Encoder{
		buffer: make([]byte, 0, 128),
		order:  order,
	}
}

// SetBaseOffset sets the absolute base offset (e.g. 12 for GIOP header) used for alignment calculation.
func (e *Encoder) SetBaseOffset(offset int) {
	e.baseOffset = offset
}

// Bytes returns the encoded CDR byte slice.
func (e *Encoder) Bytes() []byte {
	return e.buffer
}

// Align pads the buffer with zero octets to the given byte boundary (e.g., 2, 4, 8).
func (e *Encoder) Align(boundary int) {
	if boundary <= 1 {
		return
	}
	e.align(boundary)
}

func (e *Encoder) align(boundary int) {
	absOffset := len(e.buffer) + e.baseOffset
	padding := (boundary - (absOffset % boundary)) % boundary
	for range padding {
		e.buffer = append(e.buffer, 0)
	}
}

// WriteBytes appends raw bytes without alignment or length prefix.
func (e *Encoder) WriteBytes(b []byte) {
	e.buffer = append(e.buffer, b...)
}

// EncodeOctet encodes a single byte (uint8). No alignment required.
func (e *Encoder) EncodeOctet(v uint8) {
	e.buffer = append(e.buffer, v)
}

// EncodeShort encodes a 16-bit integer (int16). Aligned to 2 bytes.
func (e *Encoder) EncodeShort(v int16) {
	e.EncodeUShort(uint16(v)) //#nosec G115 -- CDR protocol: int16 to uint16 is intentional
}

// EncodeUShort encodes an unsigned 16-bit integer (uint16). Aligned to 2 bytes.
func (e *Encoder) EncodeUShort(v uint16) {
	e.align(2)
	if appender, ok := e.order.(binary.AppendByteOrder); ok {
		e.buffer = appender.AppendUint16(e.buffer, v)
		return
	}
	var b [2]byte
	e.order.PutUint16(b[:], v)
	e.buffer = append(e.buffer, b[:]...)
}

// EncodeLong encodes a 32-bit integer (int32). Aligned to 4 bytes.
func (e *Encoder) EncodeLong(v int32) {
	e.EncodeULong(uint32(v)) //#nosec G115 -- CDR protocol: int32 to uint32 is intentional
}

// EncodeULong encodes an unsigned 32-bit integer (uint32). Aligned to 4 bytes.
func (e *Encoder) EncodeULong(v uint32) {
	e.align(4)
	if appender, ok := e.order.(binary.AppendByteOrder); ok {
		e.buffer = appender.AppendUint32(e.buffer, v)
		return
	}
	var b [4]byte
	e.order.PutUint32(b[:], v)
	e.buffer = append(e.buffer, b[:]...)
}

// EncodeLongLong encodes a 64-bit integer (int64). Aligned to 8 bytes.
func (e *Encoder) EncodeLongLong(v int64) {
	e.EncodeULongLong(uint64(v)) //#nosec G115 -- CDR protocol: int64 to uint64 is intentional
}

// EncodeULongLong encodes an unsigned 64-bit integer (uint64). Aligned to 8 bytes.
func (e *Encoder) EncodeULongLong(v uint64) {
	e.align(8)
	if appender, ok := e.order.(binary.AppendByteOrder); ok {
		e.buffer = appender.AppendUint64(e.buffer, v)
		return
	}
	var b [8]byte
	e.order.PutUint64(b[:], v)
	e.buffer = append(e.buffer, b[:]...)
}

// EncodeFloat encodes a 32-bit float. Aligned to 4 bytes.
func (e *Encoder) EncodeFloat(v float32) {
	e.EncodeULong(math.Float32bits(v))
}

// EncodeDouble encodes a 64-bit float. Aligned to 8 bytes.
func (e *Encoder) EncodeDouble(v float64) {
	e.EncodeULongLong(math.Float64bits(v))
}

// EncodeBoolean encodes a boolean. Encoded as an octet (0 or 1).
func (e *Encoder) EncodeBoolean(v bool) {
	if v {
		e.EncodeOctet(1)
	} else {
		e.EncodeOctet(0)
	}
}

// EncodeString encodes a string.
// A string is encoded as an unsigned long indicating its length (including the null terminator),
// followed by the string characters and a null terminator.
func (e *Encoder) EncodeString(v string) {
	length := uint32(len(v) + 1) //#nosec G115 -- string length will not exceed uint32 max
	e.EncodeULong(length)
	e.buffer = append(e.buffer, v...)
	e.buffer = append(e.buffer, 0)
}
