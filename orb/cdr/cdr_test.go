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
	"testing"
)

func TestEncodeDecode(t *testing.T) {
	t.Parallel()

	orders := []struct {
		name  string
		order binary.ByteOrder
	}{
		{name: "LittleEndian", order: binary.LittleEndian},
		{name: "BigEndian", order: binary.BigEndian},
		{name: "DefaultNil", order: nil},
	}

	for _, tc := range orders {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			enc := NewEncoder(tc.order)
			enc.EncodeOctet(42)
			enc.EncodeShort(-1234)
			enc.EncodeUShort(5678)
			enc.EncodeLong(-12345678)
			enc.EncodeULong(87654321)
			enc.EncodeLongLong(-123456789012345)
			enc.EncodeULongLong(987654321098765)
			enc.EncodeFloat(3.14159)
			enc.EncodeDouble(2.718281828459)
			enc.EncodeBoolean(true)
			enc.EncodeBoolean(false)
			enc.EncodeString("Hello CORBA!")
			enc.EncodeString("")

			dec := NewDecoder(enc.Bytes(), tc.order)

			if v, err := dec.DecodeOctet(); err != nil || v != 42 {
				t.Errorf("Octet failed: %v, %v", v, err)
			}
			if v, err := dec.DecodeShort(); err != nil || v != -1234 {
				t.Errorf("Short failed: %v, %v", v, err)
			}
			if v, err := dec.DecodeUShort(); err != nil || v != 5678 {
				t.Errorf("UShort failed: %v, %v", v, err)
			}
			if v, err := dec.DecodeLong(); err != nil || v != -12345678 {
				t.Errorf("Long failed: %v, %v", v, err)
			}
			if v, err := dec.DecodeULong(); err != nil || v != 87654321 {
				t.Errorf("ULong failed: %v, %v", v, err)
			}
			if v, err := dec.DecodeLongLong(); err != nil || v != -123456789012345 {
				t.Errorf("LongLong failed: %v, %v", v, err)
			}
			if v, err := dec.DecodeULongLong(); err != nil || v != 987654321098765 {
				t.Errorf("ULongLong failed: %v, %v", v, err)
			}
			if v, err := dec.DecodeFloat(); err != nil || math.Abs(float64(v-3.14159)) > 0.00001 {
				t.Errorf("Float failed: %v, %v", v, err)
			}
			if v, err := dec.DecodeDouble(); err != nil || math.Abs(v-2.718281828459) > 0.00000000001 {
				t.Errorf("Double failed: %v, %v", v, err)
			}
			if v, err := dec.DecodeBoolean(); err != nil || !v {
				t.Errorf("Boolean(true) failed: %v, %v", v, err)
			}
			if v, err := dec.DecodeBoolean(); err != nil || v {
				t.Errorf("Boolean(false) failed: %v, %v", v, err)
			}
			if v, err := dec.DecodeString(); err != nil || v != "Hello CORBA!" {
				t.Errorf("String failed: '%v', %v", v, err)
			}
			if v, err := dec.DecodeString(); err != nil || v != "" {
				t.Errorf("Empty string failed: '%v', %v", v, err)
			}
			if dec.Remaining() != 0 {
				t.Errorf("Expected 0 remaining bytes, got %d", dec.Remaining())
			}
		})
	}
}

func TestBaseOffsetAlignment(t *testing.T) {
	t.Parallel()

	enc := NewEncoder(binary.LittleEndian)
	enc.SetBaseOffset(3)

	enc.EncodeOctet(1)
	enc.EncodeLong(12345)
	enc.Align(8)
	enc.EncodeLongLong(9999999999)

	data := enc.Bytes()
	if len(data) != 13 { // 1 octet + 4 long (abs 8) + 0 pad + 8 longlong
		t.Errorf("Expected length 13, got %d", len(data))
	}

	dec := NewDecoder(data, binary.LittleEndian)
	dec.SetBaseOffset(3)

	vOctet, err := dec.DecodeOctet()
	if err != nil || vOctet != 1 {
		t.Fatalf("Expected octet 1, got %d (%v)", vOctet, err)
	}
	vLong, err := dec.DecodeLong()
	if err != nil || vLong != 12345 {
		t.Fatalf("Long failed: %v, %v", vLong, err)
	}
	if err := dec.Align(8); err != nil {
		t.Fatalf("Align(8) failed: %v", err)
	}
	vLL, err := dec.DecodeLongLong()
	if err != nil || vLL != 9999999999 {
		t.Fatalf("LongLong failed: %v, %v", vLL, err)
	}
}

func TestAnyEncodeDecode(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		val  Any
	}{
		{name: "null", val: Any{Type: TKNull}},
		{name: "void", val: Any{Type: TKVoid}},
		{name: "short", val: Any{Type: TKShort, Value: int16(-42)}},
		{name: "long", val: Any{Type: TKLong, Value: int32(-100000)}},
		{name: "ushort", val: Any{Type: TKUShort, Value: uint16(65000)}},
		{name: "ulong", val: Any{Type: TKULong, Value: uint32(123456)}},
		{name: "float", val: Any{Type: TKFloat, Value: float32(1.5)}},
		{name: "double", val: Any{Type: TKDouble, Value: float64(3.14159265358979)}},
		{name: "boolean", val: Any{Type: TKBoolean, Value: true}},
		{name: "char", val: Any{Type: TKChar, Value: byte('A')}},
		{name: "octet", val: Any{Type: TKOctet, Value: byte(0xFE)}},
		{name: "string", val: Any{Type: TKString, Value: "CORBA Any"}},
		{name: "longlong", val: Any{Type: TKLongLong, Value: int64(-9876543210)}},
		{name: "ulonglong", val: Any{Type: TKULongLong, Value: uint64(9876543210)}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			enc := NewEncoder(binary.LittleEndian)
			if err := enc.EncodeAnyE(tc.val); err != nil {
				t.Fatalf("EncodeAnyE failed: %v", err)
			}
			dec := NewDecoder(enc.Bytes(), binary.LittleEndian)
			got, err := dec.DecodeAny()
			if err != nil {
				t.Fatalf("DecodeAny failed: %v", err)
			}
			if got.Type != tc.val.Type {
				t.Errorf("Type mismatch: got %v, want %v", got.Type, tc.val.Type)
			}
			if got.Value != tc.val.Value {
				t.Errorf("Value mismatch: got %#v, want %#v", got.Value, tc.val.Value)
			}
		})
	}
}

func TestAnyErrors(t *testing.T) {
	t.Parallel()

	enc := NewEncoder(binary.LittleEndian)
	if err := enc.EncodeAnyE(Any{Type: TKLong, Value: "wrong"}); err == nil {
		t.Error("expected error for mismatched type")
	}
	if err := enc.EncodeAnyE(Any{Type: TCKind(999), Value: 1}); err == nil {
		t.Error("expected error for unsupported TCKind")
	}

	// Decode unsupported kind
	badEnc := NewEncoder(binary.LittleEndian)
	badEnc.EncodeULong(999)
	dec := NewDecoder(badEnc.Bytes(), binary.LittleEndian)
	if _, err := dec.DecodeAny(); err == nil {
		t.Error("expected error decoding unsupported TCKind")
	}
}

func TestDecoderBoundsAndMalformed(t *testing.T) {
	t.Parallel()

	// Empty buffer errors
	empty := NewDecoder(nil, binary.LittleEndian)
	if _, err := empty.DecodeOctet(); err == nil {
		t.Error("expected error on empty DecodeOctet")
	}
	if _, err := empty.DecodeShort(); err == nil {
		t.Error("expected error on empty DecodeShort")
	}
	if _, err := empty.DecodeLong(); err == nil {
		t.Error("expected error on empty DecodeLong")
	}
	if _, err := empty.DecodeLongLong(); err == nil {
		t.Error("expected error on empty DecodeLongLong")
	}
	if _, err := empty.DecodeString(); err == nil {
		t.Error("expected error on empty DecodeString")
	}
	if _, err := empty.ReadBytes(1); err == nil {
		t.Error("expected error on empty ReadBytes")
	}

	// Huge string length (uint32 max) must fail cleanly without overflow or panic
	hugeStr := []byte{0xff, 0xff, 0xff, 0xff}
	dec := NewDecoder(hugeStr, binary.LittleEndian)
	if _, err := dec.DecodeString(); err == nil {
		t.Error("expected error for oversized string length")
	}
}

func FuzzCDRDecoder(f *testing.F) {
	enc := NewEncoder(binary.LittleEndian)
	enc.EncodeOctet(1)
	enc.EncodeLong(42)
	enc.EncodeString("fuzz")
	enc.EncodeDouble(2.5)
	f.Add(enc.Bytes())
	f.Add([]byte{})
	f.Add([]byte{0xff, 0xff, 0xff, 0xff, 0x01})

	f.Fuzz(func(t *testing.T, data []byte) {
		for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
			dec := NewDecoder(data, order)
			_, _ = dec.DecodeOctet()
			_, _ = dec.DecodeShort()
			_, _ = dec.DecodeLong()
			_, _ = dec.DecodeLongLong()
			_, _ = dec.DecodeString()
			_, _ = dec.DecodeAny()
		}
	})
}

func BenchmarkEncodeDecode(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		enc := NewEncoder(binary.LittleEndian)
		enc.EncodeLong(10)
		enc.EncodeLong(20)
		enc.EncodeString("Hello CORBA Benchmark")
		enc.EncodeDouble(3.14159265358979)
		dec := NewDecoder(enc.Bytes(), binary.LittleEndian)
		_, _ = dec.DecodeLong()
		_, _ = dec.DecodeLong()
		_, _ = dec.DecodeString()
		_, _ = dec.DecodeDouble()
	}
}
