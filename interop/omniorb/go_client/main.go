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

package main

import (
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"time"

	interopgen "github.com/sh0jitmy/corba-go/interop/omniorb/gen"
	"github.com/sh0jitmy/corba-go/orb/cdr"
	"github.com/sh0jitmy/corba-go/orb/giop"
	"github.com/sh0jitmy/corba-go/orb/iiop"
	"github.com/sh0jitmy/corba-go/orb/iop"
)

func run() error {
	iorStr := flag.String("ior", "", "Target object IOR string")
	parseOnly := flag.Bool("parse-ior-only", false, "Only verify IOR parsing and exit")
	checkNonExistent := flag.Bool("check-non-existent", false, "Connect to target IOR and invoke CORBA _non_existent")
	flag.Parse()

	trimmed := strings.TrimSpace(*iorStr)
	if trimmed == "" {
		return errors.New("-ior is required")
	}

	parsed, err := iop.ParseIOR(trimmed)
	if err != nil {
		return fmt.Errorf("ParseIOR failed: %w", err)
	}
	if len(parsed.Profiles) == 0 {
		return errors.New("IOR contains no profiles")
	}
	prof, err := iop.ParseIIOPProfile(parsed.Profiles[0].ProfileData)
	if err != nil {
		return fmt.Errorf("ParseIIOPProfile failed: %w", err)
	}
	fmt.Printf("Parsed IOR: typeID=%s host=%s port=%d keyLen=%d\n",
		parsed.TypeID, prof.Host, prof.Port, len(prof.ObjectKey))

	if *parseOnly {
		fmt.Println("PASS: IOR parsing verified")
		return nil
	}

	client, err := iiop.NewClient(prof.Host, prof.Port, iiop.WithClientTimeout(5*time.Second))
	if err != nil {
		return fmt.Errorf("NewClient failed: %w", err)
	}
	defer func() { _ = client.Close() }()

	if *checkNonExistent {
		reply, err := client.Invoke(prof.ObjectKey, "_non_existent", nil)
		if err != nil {
			return fmt.Errorf("_non_existent invocation failed: %w", err)
		}
		nonExistent, err := cdr.NewDecoder(reply, binary.LittleEndian).DecodeBoolean()
		if err != nil {
			return fmt.Errorf("decode _non_existent reply failed: %w", err)
		}
		if nonExistent {
			return errors.New("target reported _non_existent=true")
		}
		fmt.Printf("PASS: live GIOP _non_existent connectivity verified (%s:%d)\n", prof.Host, prof.Port)
		return nil
	}

	svc := interopgen.NewInterop_Service_Stub(client, prof.ObjectKey)

	if sum, err := svc.Add(10, 20); err != nil || sum != 30 {
		return fmt.Errorf("Add(10, 20) = %d, err=%w", sum, err)
	}

	if sum64, err := svc.Add64(1_000_000_000_000, 2_345_678_901_234); err != nil || sum64 != 3_345_678_901_234 {
		return fmt.Errorf("Add64 = %d, err=%w", sum64, err)
	}

	if prod, err := svc.Multiply(3.5, 4.0); err != nil || math.Abs(prod-14.0) > 1e-9 {
		return fmt.Errorf("rpc Multiply = %v, err=%w", prod, err)
	}

	if echoed, err := svc.Echo("Hello from corba-go"); err != nil || echoed != "Echo: Hello from corba-go" {
		return fmt.Errorf("rpc Echo = %q, err=%w", echoed, err)
	}

	recIn := &interopgen.Interop_Record{
		Id:     77,
		Score:  99.25,
		Name:   "omniORB",
		Status: interopgen.Interop_Status_WARN,
	}
	recOut, err := svc.EchoRecord(recIn)
	if err != nil || recOut.Id != 77 || math.Abs(recOut.Score-99.25) > 1e-9 ||
		recOut.Name != "omniORB" || recOut.Status != interopgen.Interop_Status_WARN {
		return fmt.Errorf("EchoRecord = %+v, err=%w", recOut, err)
	}

	rev, err := svc.ReverseSeq(interopgen.Interop_LongSeq{1, 2, 3, 4, 5})
	if err != nil || !slices.Equal(rev, interopgen.Interop_LongSeq{5, 4, 3, 2, 1}) {
		return fmt.Errorf("ReverseSeq = %v, err=%w", rev, err)
	}

	err = svc.TriggerError("intentional")
	var sysErr *giop.SystemException
	if !errors.As(err, &sysErr) {
		return fmt.Errorf("expected *giop.SystemException, got %T (%v)", err, err)
	}
	fmt.Printf("Verified CORBA SystemException from omniORB: %s\n", sysErr.Error())
	fmt.Println("PASS: corba-go Client -> omniORB Server interop succeeded")
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: %v\n", err)
		os.Exit(1)
	}
}
