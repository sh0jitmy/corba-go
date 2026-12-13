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

//go:build omniorb_e2e

package e2e_test

import (
	"os/exec"
	"path/filepath"
	"testing"
)

// TestE2E_OmniORBConnectivity runs the full Docker-based omniORB bidirectional
// interoperability suite (go_server, go_client, naming-service, event-service, omniNames).
// Execute with: go test -tags=omniorb_e2e -v ./e2e/...
func TestE2E_OmniORBConnectivity(t *testing.T) {
	repoRoot, err := filepath.Abs("..")
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}

	cmd := exec.Command("make", "interop")
	cmd.Dir = repoRoot
	output, err := cmd.CombinedOutput()
	t.Log(string(output))
	if err != nil {
		t.Fatalf("omniORB E2E interop suite failed: %v", err)
	}
}
