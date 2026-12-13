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
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sh0jitmy/corba-go/idlc"
)

func run() error {
	pkgName := flag.String("pkg", "", "Go package name for generated code (default: lowercase IDL module name)")
	outDir := flag.String("out", ".", "Output directory for generated files")
	flag.Parse()

	if flag.NArg() < 1 {
		return errors.New("usage: idlc [-pkg <pkgname>] [-out <dir>] <file.idl>")
	}

	idlFile := filepath.Clean(flag.Arg(0))
	data, err := os.ReadFile(idlFile)
	if err != nil {
		return fmt.Errorf("read IDL file %s: %w", idlFile, err)
	}

	mod, err := idlc.NewParser(idlc.NewLexer(string(data))).Parse()
	if err != nil {
		return fmt.Errorf("parse IDL %s: %w", idlFile, err)
	}

	pkg := *pkgName
	if pkg == "" {
		pkg = strings.ToLower(mod.Name)
	}

	cleanOut := filepath.Clean(*outDir)
	if err := os.MkdirAll(cleanOut, 0o750); err != nil {
		return fmt.Errorf("create output directory %s: %w", cleanOut, err)
	}

	base := filepath.Base(idlFile)
	name := strings.TrimSuffix(base, filepath.Ext(base))

	files := []struct {
		suffix  string
		content string
	}{
		{"_types.go", idlc.GenerateTypes(mod, pkg)},
		{"_stub.go", idlc.GenerateStub(mod, pkg)},
		{"_skel.go", idlc.GenerateSkel(mod, pkg)},
	}

	for _, f := range files {
		outFile := filepath.Clean(filepath.Join(cleanOut, name+f.suffix))
		if err := os.WriteFile(outFile, []byte(f.content), 0o600); err != nil {
			return fmt.Errorf("write %s: %w", outFile, err)
		}
		fmt.Printf("Generated %s\n", outFile)
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
