// Copyright 2027 Ehab Terra
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package spec

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"strconv"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
)

// Each at("name verbs") call is a position asked about: `VERB+` runs, `VERB-`
// cannot, `VERB?` not known.
const verbReachSource = `package p

import (
	"net/http"
	"os"
)

var flag bool
var chosen string

type ctx struct{ Request *http.Request }

func at(string) {}

func returns(r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		at("in GET+ POST-")
		return
	}
	at("after return GET- POST+")
}

func breaksOut(r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if flag {
			break
		}
		return
	}
	at("after break GET+ POST+")
}

func ahead(r *http.Request) {
	if at("init GET+ POST+"); r.Method == http.MethodGet {
		at("body GET+ POST-")
		return
	}
	at("below GET- POST+")
}

func dynamic(r *http.Request) {
	switch r.Method {
	case http.MethodGet, chosen:
		at("mixed GET+ DELETE?")
	}
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		at("constants GET+ HEAD+ DELETE-")
	}
}

func unreadable(r *http.Request) {
	if r.Method == chosen {
		at("unreadable arm GET?")
		return
	}
	at("after unreadable GET?")
}

func labelled(r *http.Request) {
out:
	switch r.Method {
	case http.MethodGet:
		for {
			switch {
			case flag:
				break out
			}
			break
		}
		return
	case http.MethodPut:
		for {
			break
		}
		return
	}
	at("after labelled GET+ PUT- POST+")
}

func looped(r *http.Request) {
	for flag {
		switch r.Method {
		case http.MethodGet:
			continue
		}
		at("rest of the loop GET- POST+")
	}
	at("after the loop GET+ POST+")
}

func nested(r *http.Request) {
	switch r.Method {
	case http.MethodGet, http.MethodPost:
		switch r.Method {
		case http.MethodGet:
			return
		default:
			at("inner default GET- POST+")
		}
		at("outer rest GET- POST+")
	}
	at("outer after GET- POST+ PUT+")
}

func aliasTag(r *http.Request) {
	switch m := r.Method; m {
	case http.MethodGet:
		return
	}
	at("after alias tag GET?")
}

func elseGoesOn(r *http.Request) {
	if r.Method == http.MethodGet {
		return
	} else if flag {
		at("else GET- POST+")
	}
	at("after else GET- POST+")
}

func bothArms(r *http.Request) {
	if r.Method == http.MethodGet {
		panic("no")
	} else {
		os.Exit(1)
	}
	at("dead GET- POST-")
}

func otherCondition(r *http.Request) {
	defer at("deferred GET+")
	if flag && r.Method == http.MethodGet {
		return
	}
	at("flag decides GET+ POST+")
}

func falls(r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		fallthrough
	case http.MethodPost:
		at("fallen into GET+ POST+ PUT-")
		return
	}
	at("after fallthrough GET- POST- PUT+")
}

func jumps(r *http.Request) {
	if r.Method == http.MethodGet {
		goto end
	}
	at("jumped over GET?")
end:
}

func tagless(r *http.Request) {
	switch {
	case r.Method == http.MethodGet:
		return
	}
	at("after tagless GET?")
}

func field(c *ctx) {
	req := c.Request
	if req.Method != http.MethodPost {
		return
	}
	at("through a name GET- POST+")
}

func another(r *http.Request) {
	other, _ := http.Get("x")
	if other.Request.Method == http.MethodGet {
		at("another request GET?")
	}
}

func literal(r *http.Request) {
	if r.Method == http.MethodPost {
		func() { at("literal GET+") }()
		at("beside the literal GET-")
	}
}
`

func TestVerbReaches(t *testing.T) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "p.go", verbReachSource, 0)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	info := &types.Info{
		Types:      map[ast.Expr]types.TypeAndValue{},
		Defs:       map[*ast.Ident]types.Object{},
		Uses:       map[*ast.Ident]types.Object{},
		Selections: map[*ast.SelectorExpr]*types.Selection{},
	}
	conf := types.Config{Importer: importer.Default()}
	if _, err := conf.Check("p", fset, []*ast.File{file}, info); err != nil {
		t.Fatalf("typecheck: %v", err)
	}
	meta := metadata.GenerateMetadata(
		map[string]map[string]*ast.File{"p": {"p.go": file}},
		map[*ast.File]*types.Info{file: info},
		map[string]string{"p": "p"}, fset)

	answers := map[byte]verbReach{'+': reachYes, '-': reachNo, '?': reachUnknown}
	asked := 0
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if id, ok := call.Fun.(*ast.Ident); !ok || id.Name != "at" {
			return true
		}
		text, err := strconv.Unquote(call.Args[0].(*ast.BasicLit).Value)
		if err != nil {
			t.Fatal(err)
		}
		p := fset.Position(call.Pos())
		for _, word := range strings.Fields(text) {
			want, ok := answers[word[len(word)-1]]
			verb := word[:len(word)-1]
			if !ok || verb != strings.ToUpper(verb) {
				continue
			}
			asked++
			if got := verbReaches(meta, codePos{file: "p.go", line: p.Line, col: p.Column}, verb); got != want {
				t.Errorf("%q: %s = %d, want %d", text, verb, got, want)
			}
		}
		return true
	})
	if asked < 50 {
		t.Fatalf("asked only %d questions", asked)
	}
}
