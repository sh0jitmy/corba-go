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
	"fmt"
)

// TCKind represents the CORBA TypeCode kind.
type TCKind uint32

const (
	TKNull      TCKind = 0
	TKVoid      TCKind = 1
	TKShort     TCKind = 2
	TKLong      TCKind = 3
	TKUShort    TCKind = 4
	TKULong     TCKind = 5
	TKFloat     TCKind = 6
	TKDouble    TCKind = 7
	TKBoolean   TCKind = 8
	TKChar      TCKind = 9
	TKOctet     TCKind = 10
	TKAny       TCKind = 11
	TKString    TCKind = 18
	TKLongLong  TCKind = 23
	TKULongLong TCKind = 24
)

// Any represents the CORBA Any type.
type Any struct {
	Type  TCKind
	Value any
}

// EncodeAnyE encodes an Any value into the encoder, returning an error on unsupported kind or type mismatch.
func (e *Encoder) EncodeAnyE(a Any) error {
	switch a.Type {
	case TKNull, TKVoid:
		e.EncodeULong(uint32(a.Type))
		return nil
	case TKShort:
		v, ok := a.Value.(int16)
		if !ok {
			return fmt.Errorf("EncodeAny: expected int16 for TKShort, got %T", a.Value)
		}
		e.EncodeULong(uint32(a.Type))
		e.EncodeShort(v)
	case TKLong:
		v, ok := a.Value.(int32)
		if !ok {
			return fmt.Errorf("EncodeAny: expected int32 for TKLong, got %T", a.Value)
		}
		e.EncodeULong(uint32(a.Type))
		e.EncodeLong(v)
	case TKUShort:
		v, ok := a.Value.(uint16)
		if !ok {
			return fmt.Errorf("EncodeAny: expected uint16 for TKUShort, got %T", a.Value)
		}
		e.EncodeULong(uint32(a.Type))
		e.EncodeUShort(v)
	case TKULong:
		v, ok := a.Value.(uint32)
		if !ok {
			return fmt.Errorf("EncodeAny: expected uint32 for TKULong, got %T", a.Value)
		}
		e.EncodeULong(uint32(a.Type))
		e.EncodeULong(v)
	case TKFloat:
		v, ok := a.Value.(float32)
		if !ok {
			return fmt.Errorf("EncodeAny: expected float32 for TKFloat, got %T", a.Value)
		}
		e.EncodeULong(uint32(a.Type))
		e.EncodeFloat(v)
	case TKDouble:
		v, ok := a.Value.(float64)
		if !ok {
			return fmt.Errorf("EncodeAny: expected float64 for TKDouble, got %T", a.Value)
		}
		e.EncodeULong(uint32(a.Type))
		e.EncodeDouble(v)
	case TKBoolean:
		v, ok := a.Value.(bool)
		if !ok {
			return fmt.Errorf("EncodeAny: expected bool for TKBoolean, got %T", a.Value)
		}
		e.EncodeULong(uint32(a.Type))
		e.EncodeBoolean(v)
	case TKChar, TKOctet:
		v, ok := a.Value.(byte)
		if !ok {
			return fmt.Errorf("EncodeAny: expected byte for TCKind %d, got %T", a.Type, a.Value)
		}
		e.EncodeULong(uint32(a.Type))
		e.EncodeOctet(v)
	case TKString:
		v, ok := a.Value.(string)
		if !ok {
			return fmt.Errorf("EncodeAny: expected string for TKString, got %T", a.Value)
		}
		e.EncodeULong(uint32(a.Type))
		e.EncodeULong(0) // max length (0 = unbounded)
		e.EncodeString(v)
	case TKLongLong:
		v, ok := a.Value.(int64)
		if !ok {
			return fmt.Errorf("EncodeAny: expected int64 for TKLongLong, got %T", a.Value)
		}
		e.EncodeULong(uint32(a.Type))
		e.EncodeLongLong(v)
	case TKULongLong:
		v, ok := a.Value.(uint64)
		if !ok {
			return fmt.Errorf("EncodeAny: expected uint64 for TKULongLong, got %T", a.Value)
		}
		e.EncodeULong(uint32(a.Type))
		e.EncodeULongLong(v)
	default:
		return fmt.Errorf("EncodeAny: unsupported TCKind %d", a.Type)
	}
	return nil
}

// EncodeAny encodes an Any type into the encoder.
func (e *Encoder) EncodeAny(a Any) {
	if err := e.EncodeAnyE(a); err != nil {
		panic(err.Error())
	}
}

// DecodeAny decodes an Any type from the decoder.
func (d *Decoder) DecodeAny() (Any, error) {
	var a Any
	kind, err := d.DecodeULong()
	if err != nil {
		return a, err
	}
	a.Type = TCKind(kind)

	switch a.Type {
	case TKNull, TKVoid:
		return a, nil
	case TKShort:
		val, err := d.DecodeShort()
		a.Value = val
		return a, err
	case TKLong:
		val, err := d.DecodeLong()
		a.Value = val
		return a, err
	case TKUShort:
		val, err := d.DecodeUShort()
		a.Value = val
		return a, err
	case TKULong:
		val, err := d.DecodeULong()
		a.Value = val
		return a, err
	case TKFloat:
		val, err := d.DecodeFloat()
		a.Value = val
		return a, err
	case TKDouble:
		val, err := d.DecodeDouble()
		a.Value = val
		return a, err
	case TKBoolean:
		val, err := d.DecodeBoolean()
		a.Value = val
		return a, err
	case TKChar, TKOctet:
		val, err := d.DecodeOctet()
		a.Value = val
		return a, err
	case TKString:
		if _, err := d.DecodeULong(); err != nil { // max length
			return a, err
		}
		val, err := d.DecodeString()
		a.Value = val
		return a, err
	case TKLongLong:
		val, err := d.DecodeLongLong()
		a.Value = val
		return a, err
	case TKULongLong:
		val, err := d.DecodeULongLong()
		a.Value = val
		return a, err
	default:
		return a, fmt.Errorf("DecodeAny: unsupported TCKind %d", a.Type)
	}
}
