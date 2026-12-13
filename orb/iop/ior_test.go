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

package iop

import (
	"encoding/binary"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/sh0jitmy/corba-go/orb/cdr"
)

func buildMockIOR(order binary.ByteOrder, flag byte) string {
	profEnc := cdr.NewEncoder(order)
	profEnc.EncodeOctet(flag) // CDR encapsulation byte-order flag at offset 0
	profEnc.EncodeOctet(1)    // Major version
	profEnc.EncodeOctet(2)    // Minor version
	profEnc.EncodeString("127.0.0.1")
	profEnc.EncodeUShort(2809)
	profEnc.EncodeULong(4) // object key length
	profEnc.WriteBytes([]byte("test"))
	profEnc.EncodeULong(0) // 0 TaggedComponents

	profData := profEnc.Bytes()

	iorEnc := cdr.NewEncoder(order)
	iorEnc.EncodeOctet(flag) // CDR encapsulation byte-order flag at offset 0
	iorEnc.EncodeString("IDL:test/Object:1.0")
	iorEnc.EncodeULong(1) // 1 profile
	iorEnc.EncodeULong(TAG_INTERNET_IOP)
	iorEnc.EncodeULong(uint32(len(profData))) //#nosec G115 -- test data is always small
	iorEnc.WriteBytes(profData)

	return "IOR:" + hex.EncodeToString(iorEnc.Bytes())
}

func TestParseIOR(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		order binary.ByteOrder
		flag  byte
	}{
		{name: "LittleEndian", order: binary.LittleEndian, flag: 1},
		{name: "BigEndian", order: binary.BigEndian, flag: 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			mockIORStr := buildMockIOR(tc.order, tc.flag)

			ior, err := ParseIOR(mockIORStr)
			if err != nil {
				t.Fatalf("ParseIOR failed: %v", err)
			}
			if ior.TypeID != "IDL:test/Object:1.0" {
				t.Errorf("Expected TypeID 'IDL:test/Object:1.0', got '%s'", ior.TypeID)
			}
			if len(ior.Profiles) != 1 {
				t.Fatalf("Expected 1 profile, got %d", len(ior.Profiles))
			}

			prof := ior.Profiles[0]
			if prof.Tag != TAG_INTERNET_IOP {
				t.Errorf("Expected tag %d, got %d", TAG_INTERNET_IOP, prof.Tag)
			}

			iiopProf, err := ParseIIOPProfile(prof.ProfileData)
			if err != nil {
				t.Fatalf("ParseIIOPProfile failed: %v", err)
			}
			if iiopProf.VersionMajor != 1 || iiopProf.VersionMinor != 2 {
				t.Errorf("Expected IIOP version 1.2, got %d.%d", iiopProf.VersionMajor, iiopProf.VersionMinor)
			}
			if iiopProf.Host != "127.0.0.1" {
				t.Errorf("Expected host '127.0.0.1', got '%s'", iiopProf.Host)
			}
			if iiopProf.Port != 2809 {
				t.Errorf("Expected port 2809, got %d", iiopProf.Port)
			}
			if string(iiopProf.ObjectKey) != "test" {
				t.Errorf("Expected ObjectKey 'test', got '%s'", string(iiopProf.ObjectKey))
			}
		})
	}
}

func TestStringifyIORAndOmniORBWireCompat(t *testing.T) {
	t.Parallel()

	// Exact OMG CDR encapsulation wire format validated by omniORB / catior
	const wantOmniORBIOR = "IOR:010000001800000049444c3a43616c63756c61746f722f4d6174683a312e300001000000000000002c0000000101020015000000686f73742e646f636b65722e696e7465726e616c0000f90a040000005465737400000000"

	ior := NewIOR("IDL:Calculator/Math:1.0", "host.docker.internal", 2809, []byte("Test"))
	iorStr := ior.StringifyIOR()

	if !strings.HasPrefix(iorStr, "IOR:") {
		t.Fatalf("Expected IOR string to start with 'IOR:', got '%s'", iorStr)
	}
	if iorStr != wantOmniORBIOR {
		t.Errorf("IOR wire mismatch:\n got: %s\nwant: %s", iorStr, wantOmniORBIOR)
	}

	parsed, err := ParseIOR(iorStr)
	if err != nil {
		t.Fatalf("ParseIOR failed on StringifyIOR output: %v", err)
	}
	if parsed.TypeID != "IDL:Calculator/Math:1.0" {
		t.Errorf("Expected TypeID 'IDL:Calculator/Math:1.0', got '%s'", parsed.TypeID)
	}
	iiopProf, err := ParseIIOPProfile(parsed.Profiles[0].ProfileData)
	if err != nil {
		t.Fatalf("ParseIIOPProfile failed: %v", err)
	}
	if iiopProf.Host != "host.docker.internal" || iiopProf.Port != 2809 || string(iiopProf.ObjectKey) != "Test" {
		t.Errorf("unexpected parsed profile: %+v", iiopProf)
	}
}

func TestParseIORErrors(t *testing.T) {
	t.Parallel()

	invalid := []string{
		"",
		"NOTIOR:0100",
		"IOR:zzzz",
		"IOR:",
		"IOR:01000000ffffffff", // absurd string length
	}
	for _, s := range invalid {
		if _, err := ParseIOR(s); err == nil {
			t.Errorf("expected ParseIOR(%q) to fail", s)
		}
	}
	if _, err := ParseIIOPProfile(nil); err == nil {
		t.Error("expected ParseIIOPProfile(nil) to fail")
	}
}

func FuzzParseIOR(f *testing.F) {
	f.Add(NewIOR("IDL:Calculator/Math:1.0", "127.0.0.1", 2809, []byte("Test")).StringifyIOR())
	f.Add("IOR:01000000")
	f.Add("IOR:00")

	f.Fuzz(func(t *testing.T, input string) {
		ior, err := ParseIOR(input)
		if err != nil {
			return
		}
		for _, p := range ior.Profiles {
			_, _ = ParseIIOPProfile(p.ProfileData)
		}
	})
}
