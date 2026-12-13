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
	"errors"
	"fmt"
	"strings"

	"github.com/sh0jitmy/corba-go/orb/cdr"
)

const (
	TAG_INTERNET_IOP uint32 = 0
)

// IOR represents an Interoperable Object Reference.
type IOR struct {
	TypeID   string
	Profiles []TaggedProfile
}

// TaggedProfile represents a generic profile in an IOR.
type TaggedProfile struct {
	Tag         uint32
	ProfileData []byte
}

// IIOPProfile represents the unpacked profile data for TAG_INTERNET_IOP.
type IIOPProfile struct {
	VersionMajor uint8
	VersionMinor uint8
	Host         string
	Port         uint16
	ObjectKey    []byte
}

// ParseIOR parses a stringified IOR (starting with "IOR:").
// Per CORBA CDR encapsulation rules, alignment within the encapsulation is relative
// to offset 0 (the leading byte-order flag octet).
func ParseIOR(iorStr string) (*IOR, error) {
	if !strings.HasPrefix(iorStr, "IOR:") {
		return nil, errors.New("invalid IOR prefix")
	}

	hexData := iorStr[4:]
	data, err := hex.DecodeString(hexData)
	if err != nil {
		return nil, fmt.Errorf("failed to decode IOR hex: %w", err)
	}

	if len(data) < 1 {
		return nil, errors.New("ior data too short")
	}

	var order binary.ByteOrder
	if data[0] == 0 {
		order = binary.BigEndian
	} else {
		order = binary.LittleEndian
	}

	// Keep the leading byte-order octet in the buffer so alignment is relative to offset 0.
	dec := cdr.NewDecoder(data, order)
	if _, err := dec.DecodeOctet(); err != nil {
		return nil, fmt.Errorf("failed to decode byte order: %w", err)
	}

	typeID, err := dec.DecodeString()
	if err != nil {
		return nil, fmt.Errorf("failed to decode TypeID: %w", err)
	}

	profileCount, err := dec.DecodeULong()
	if err != nil {
		return nil, fmt.Errorf("failed to decode profile count: %w", err)
	}

	// Guard against absurd counts from malformed inputs.
	if uint64(profileCount) > uint64(dec.Remaining()/8+1) { //#nosec G115 -- Remaining is non-negative
		return nil, fmt.Errorf("profile count %d exceeds remaining IOR data", profileCount)
	}

	profiles := make([]TaggedProfile, 0, profileCount)
	for range profileCount {
		tag, err := dec.DecodeULong()
		if err != nil {
			return nil, fmt.Errorf("failed to decode profile tag: %w", err)
		}

		length, err := dec.DecodeULong()
		if err != nil {
			return nil, fmt.Errorf("failed to decode profile length: %w", err)
		}

		profileData, err := dec.ReadBytes(length)
		if err != nil {
			return nil, fmt.Errorf("failed to decode profile data: %w", err)
		}

		profiles = append(profiles, TaggedProfile{
			Tag:         tag,
			ProfileData: profileData,
		})
	}

	return &IOR{
		TypeID:   typeID,
		Profiles: profiles,
	}, nil
}

// ParseIIOPProfile parses the ProfileData of a TAG_INTERNET_IOP profile.
func ParseIIOPProfile(data []byte) (*IIOPProfile, error) {
	if len(data) < 1 {
		return nil, errors.New("profile data too short")
	}

	// Profile data is a CDR encapsulation: byte 0 is the byte-order flag and alignment base.
	var order binary.ByteOrder
	if data[0] == 0 {
		order = binary.BigEndian
	} else {
		order = binary.LittleEndian
	}

	dec := cdr.NewDecoder(data, order)
	if _, err := dec.DecodeOctet(); err != nil {
		return nil, err
	}

	major, err := dec.DecodeOctet()
	if err != nil {
		return nil, err
	}

	minor, err := dec.DecodeOctet()
	if err != nil {
		return nil, err
	}

	host, err := dec.DecodeString()
	if err != nil {
		return nil, err
	}

	port, err := dec.DecodeUShort()
	if err != nil {
		return nil, err
	}

	objKeyLen, err := dec.DecodeULong()
	if err != nil {
		return nil, err
	}

	objKey, err := dec.ReadBytes(objKeyLen)
	if err != nil {
		return nil, err
	}

	return &IIOPProfile{
		VersionMajor: major,
		VersionMinor: minor,
		Host:         host,
		Port:         port,
		ObjectKey:    objKey,
	}, nil
}

// NewIIOPProfile creates a new IIOPProfile with the given parameters.
func NewIIOPProfile(host string, port uint16, objectKey []byte) *IIOPProfile {
	return &IIOPProfile{
		VersionMajor: 1,
		VersionMinor: 2,
		Host:         host,
		Port:         port,
		ObjectKey:    objectKey,
	}
}

// Encode serializes the IIOP profile into a CDR encapsulation byte slice
// (including the leading byte-order flag at offset 0 for proper CDR alignment).
func (p *IIOPProfile) Encode() []byte {
	enc := cdr.NewEncoder(binary.LittleEndian)
	enc.EncodeOctet(1) // CDR encapsulation byte-order flag (1 = LittleEndian)
	enc.EncodeOctet(p.VersionMajor)
	enc.EncodeOctet(p.VersionMinor)
	enc.EncodeString(p.Host)
	enc.EncodeUShort(p.Port)
	enc.EncodeULong(uint32(len(p.ObjectKey))) //#nosec G115 -- object key length is always small
	enc.WriteBytes(p.ObjectKey)
	if p.VersionMajor > 1 || (p.VersionMajor == 1 && p.VersionMinor >= 1) {
		enc.EncodeULong(0) // 0 TaggedComponents (required for IIOP 1.1+)
	}
	return enc.Bytes()
}

// NewIOR creates a new IOR with a single IIOP profile.
func NewIOR(typeID string, host string, port uint16, objectKey []byte) *IOR {
	prof := NewIIOPProfile(host, port, objectKey)
	return &IOR{
		TypeID: typeID,
		Profiles: []TaggedProfile{
			{
				Tag:         TAG_INTERNET_IOP,
				ProfileData: prof.Encode(),
			},
		},
	}
}

// StringifyIOR encodes the IOR into the standard "IOR:..." stringified format.
func (ior *IOR) StringifyIOR() string {
	enc := cdr.NewEncoder(binary.LittleEndian)
	enc.EncodeOctet(1) // CDR encapsulation byte-order flag (1 = LittleEndian) at offset 0
	enc.EncodeString(ior.TypeID)
	enc.EncodeULong(uint32(len(ior.Profiles))) //#nosec G115 -- profile count is always small
	for _, p := range ior.Profiles {
		enc.EncodeULong(p.Tag)
		enc.EncodeULong(uint32(len(p.ProfileData))) //#nosec G115 -- profile data is bounded
		enc.WriteBytes(p.ProfileData)
	}

	return "IOR:" + hex.EncodeToString(enc.Bytes())
}
