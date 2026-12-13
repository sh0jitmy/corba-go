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

package idlc

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sampleIDL = `
// Line comment
/* Multi-line
   comment */
module Demo {
	typedef string Label;
	typedef sequence<long> LongSeq;

	enum Color { RED, GREEN, BLUE };

	struct Point {
		long x;
		long y;
		longlong ts;
		double weight;
		Label name;
	};

	union Value switch (long) {
		case 1: long i;
		case 2: string s;
		default: octet b;
	};

	exception InvalidInput {
		string reason;
		long code;
	};

	interface Service {
		Point EchoPoint(in Point p) raises (InvalidInput);
		LongSeq EchoSeq(in LongSeq nums);
		longlong Add64(in longlong a, in longlong b);
		ulonglong AddU64(in ulonglong a, in ulonglong b);
		any EchoAny(in any v);
		void Notify(in string msg);
	};
};
`

func TestLexerCommentsAndTokens(t *testing.T) {
	t.Parallel()

	l := NewLexer("// comment\n/* block */ module Foo { 123 @ };")
	want := []TokenType{
		TokenModule, TokenIdent, TokenLBrace, TokenNumber, TokenIllegal, TokenRBrace, TokenSemi, TokenEOF,
	}
	for i, w := range want {
		got := l.NextToken()
		if got.Type != w {
			t.Fatalf("token[%d]: got type %v (%q), want %v", i, got.Type, got.Value, w)
		}
	}
}

func TestParseAndGenerateValidGo(t *testing.T) {
	t.Parallel()

	p := NewParser(NewLexer(sampleIDL))
	mod, err := p.Parse()
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if mod.Name != "Demo" {
		t.Fatalf("expected module Demo, got %q", mod.Name)
	}
	if len(mod.Typedefs) != 2 || len(mod.Enums) != 1 || len(mod.Structs) != 1 ||
		len(mod.Unions) != 1 || len(mod.Exceptions) != 1 || len(mod.Interfaces) != 1 {
		t.Fatalf("unexpected AST counts: %+v", mod)
	}

	files := map[string]string{
		"demo_types.go": GenerateTypes(mod, "demo"),
		"demo_stub.go":  GenerateStub(mod, "demo"),
		"demo_skel.go":  GenerateSkel(mod, "demo"),
	}

	fset := token.NewFileSet()
	for name, src := range files {
		if _, err := parser.ParseFile(fset, name, src, parser.AllErrors); err != nil {
			t.Errorf("generated %s is not valid Go: %v\n%s", name, err, src)
		}
	}

	if !strings.Contains(files["demo_stub.go"], "EncodeLongLong") || !strings.Contains(files["demo_skel.go"], "DecodeULongLong") {
		t.Error("expected generated stub/skel to handle longlong and ulonglong")
	}
}

func TestParseStandardServiceIDLs(t *testing.T) {
	t.Parallel()

	idlPaths := []string{
		filepath.Join("..", "services", "naming", "CosNaming.idl"),
		filepath.Join("..", "services", "event", "CosEvent.idl"),
	}

	fset := token.NewFileSet()
	for _, path := range idlPaths {
		t.Run(filepath.Base(path), func(t *testing.T) {
			t.Parallel()
			raw, err := os.ReadFile(filepath.Clean(path)) //#nosec G304 -- static relative test fixture path
			if err != nil {
				t.Fatalf("ReadFile(%s) failed: %v", path, err)
			}
			mod, err := NewParser(NewLexer(string(raw))).Parse()
			if err != nil {
				t.Fatalf("Parse(%s) failed: %v", path, err)
			}
			for _, src := range []string{
				GenerateTypes(mod, "gen"),
				GenerateStub(mod, "gen"),
				GenerateSkel(mod, "gen"),
			} {
				if _, err := parser.ParseFile(fset, "gen.go", src, parser.AllErrors); err != nil {
					t.Errorf("generated Go for %s failed to parse: %v", path, err)
				}
			}
		})
	}
}

func TestParseErrors(t *testing.T) {
	t.Parallel()

	badInputs := []string{
		"",
		"interface Foo {};",
		"module M { unknown x; };",
		"module M { struct S { long a } };",
		"module M { interface I { void Op(bad long x); }; };",
	}
	for _, in := range badInputs {
		if _, err := NewParser(NewLexer(in)).Parse(); err == nil {
			t.Errorf("expected parse error for %q", in)
		}
	}
}

func FuzzParseIDL(f *testing.F) {
	f.Add(sampleIDL)
	f.Add("module A { interface B { long C(in long x); }; };")
	f.Add("module { ??? }")

	f.Fuzz(func(t *testing.T, input string) {
		mod, err := NewParser(NewLexer(input)).Parse()
		if err != nil || mod == nil {
			return
		}
		_ = GenerateTypes(mod, "fuzz")
		_ = GenerateStub(mod, "fuzz")
		_ = GenerateSkel(mod, "fuzz")
	})
}
