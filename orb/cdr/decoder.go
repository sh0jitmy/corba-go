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
	"errors"
	"math"
)

// Decoder handles the unmarshaling of CORBA CDR format into Go types.
type Decoder struct {
	buffer     []byte
	offset     int
	order      binary.ByteOrder
	baseOffset int
}

// NewDecoder creates a new CDR decoder from a byte slice.
func NewDecoder(data []byte, order binary.ByteOrder) *Decoder {
	if order == nil {
		order = binary.LittleEndian
	}
	return &Decoder{
		buffer: data,
		offset: 0,
		order:  order,
	}
}

// SetBaseOffset sets the absolute base offset used for alignment.
func (d *Decoder) SetBaseOffset(offset int) {
	d.baseOffset = offset
}

// Offset returns the current read offset within the buffer.
func (d *Decoder) Offset() int {
	return d.offset
}

// Remaining returns the number of unread bytes remaining in the buffer.
func (d *Decoder) Remaining() int {
	if d.offset >= len(d.buffer) {
		return 0
	}
	return len(d.buffer) - d.offset
}

// Align advances the offset to meet the required boundary (e.g., 2, 4, 8).
func (d *Decoder) Align(boundary int) error {
	if boundary <= 1 {
		return nil
	}
	return d.align(boundary)
}

// align advances the offset to meet the required boundary.
func (d *Decoder) align(boundary int) error {
	absOffset := d.offset + d.baseOffset
	padding := (boundary - (absOffset % boundary)) % boundary
	if d.offset+padding > len(d.buffer) {
		return errors.New("cdr decoder: out of bounds during alignment")
	}
	d.offset += padding
	return nil
}

// ReadBytes reads exactly n raw octets from the buffer, verifying bounds before allocating.
func (d *Decoder) ReadBytes(n uint32) ([]byte, error) {
	if uint64(n) > uint64(d.Remaining()) { //#nosec G115 -- Remaining is always non-negative
		return nil, errors.New("cdr decoder: out of bounds")
	}
	out := make([]byte, n)
	copy(out, d.buffer[d.offset:d.offset+int(n)])
	d.offset += int(n)
	return out, nil
}

// DecodeOctet decodes a single byte (uint8).
func (d *Decoder) DecodeOctet() (uint8, error) {
	if d.offset+1 > len(d.buffer) {
		return 0, errors.New("cdr decoder: out of bounds")
	}
	v := d.buffer[d.offset]
	d.offset++
	return v, nil
}

// DecodeShort decodes a 16-bit integer (int16).
func (d *Decoder) DecodeShort() (int16, error) {
	if err := d.align(2); err != nil {
		return 0, err
	}
	if d.offset+2 > len(d.buffer) {
		return 0, errors.New("cdr decoder: out of bounds")
	}
	v := d.order.Uint16(d.buffer[d.offset : d.offset+2])
	d.offset += 2
	return int16(v), nil //#nosec G115 -- CDR protocol: uint16 to int16 is intentional
}

// DecodeUShort decodes an unsigned 16-bit integer (uint16).
func (d *Decoder) DecodeUShort() (uint16, error) {
	if err := d.align(2); err != nil {
		return 0, err
	}
	if d.offset+2 > len(d.buffer) {
		return 0, errors.New("cdr decoder: out of bounds")
	}
	v := d.order.Uint16(d.buffer[d.offset : d.offset+2])
	d.offset += 2
	return v, nil
}

// DecodeLong decodes a 32-bit integer (int32).
func (d *Decoder) DecodeLong() (int32, error) {
	if err := d.align(4); err != nil {
		return 0, err
	}
	if d.offset+4 > len(d.buffer) {
		return 0, errors.New("cdr decoder: out of bounds")
	}
	v := d.order.Uint32(d.buffer[d.offset : d.offset+4])
	d.offset += 4
	return int32(v), nil //#nosec G115 -- CDR protocol: uint32 to int32 is intentional
}

// DecodeULong decodes an unsigned 32-bit integer (uint32).
func (d *Decoder) DecodeULong() (uint32, error) {
	if err := d.align(4); err != nil {
		return 0, err
	}
	if d.offset+4 > len(d.buffer) {
		return 0, errors.New("cdr decoder: out of bounds")
	}
	v := d.order.Uint32(d.buffer[d.offset : d.offset+4])
	d.offset += 4
	return v, nil
}

// DecodeLongLong decodes a 64-bit integer (int64).
func (d *Decoder) DecodeLongLong() (int64, error) {
	if err := d.align(8); err != nil {
		return 0, err
	}
	if d.offset+8 > len(d.buffer) {
		return 0, errors.New("cdr decoder: out of bounds")
	}
	v := d.order.Uint64(d.buffer[d.offset : d.offset+8])
	d.offset += 8
	return int64(v), nil //#nosec G115 -- CDR protocol: uint64 to int64 is intentional
}

// DecodeULongLong decodes an unsigned 64-bit integer (uint64).
func (d *Decoder) DecodeULongLong() (uint64, error) {
	if err := d.align(8); err != nil {
		return 0, err
	}
	if d.offset+8 > len(d.buffer) {
		return 0, errors.New("cdr decoder: out of bounds")
	}
	v := d.order.Uint64(d.buffer[d.offset : d.offset+8])
	d.offset += 8
	return v, nil
}

// DecodeFloat decodes a 32-bit float.
func (d *Decoder) DecodeFloat() (float32, error) {
	v, err := d.DecodeULong()
	if err != nil {
		return 0, err
	}
	return math.Float32frombits(v), nil
}

// DecodeDouble decodes a 64-bit float.
func (d *Decoder) DecodeDouble() (float64, error) {
	v, err := d.DecodeULongLong()
	if err != nil {
		return 0, err
	}
	return math.Float64frombits(v), nil
}

// DecodeBoolean decodes a boolean.
func (d *Decoder) DecodeBoolean() (bool, error) {
	v, err := d.DecodeOctet()
	if err != nil {
		return false, err
	}
	return v != 0, nil
}

// DecodeString decodes a string.
func (d *Decoder) DecodeString() (string, error) {
	length, err := d.DecodeULong()
	if err != nil {
		return "", err
	}
	if length == 0 {
		return "", nil // should at least have null terminator, but handle gracefully
	}

	if uint64(length) > uint64(d.Remaining()) { //#nosec G115 -- Remaining is always non-negative
		return "", errors.New("cdr decoder: out of bounds for string")
	}

	// length includes the null terminator
	strData := d.buffer[d.offset : d.offset+int(length)-1]
	d.offset += int(length)

	return string(strData), nil
}

// Rest returns the unread portion of the buffer.
func (d *Decoder) Rest() []byte {
	if d.offset >= len(d.buffer) {
		return nil
	}
	return d.buffer[d.offset:]
}
