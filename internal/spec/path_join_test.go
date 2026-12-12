// Copyright 2026 Ehab Terra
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
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
)

// joinCall builds `<pkg>.<name>(args...)`, with the selector's .Sel carrying
// the declaring package the way metadata records it for a resolved function.
func joinCall(meta *metadata.Metadata, pkg, name string, args ...*metadata.CallArgument) *metadata.CallArgument {
	fun := concatSelector(meta, "path", name)
	fun.Sel.SetPkg(pkg)
	call := metadata.NewCallArgument(meta)
	call.SetKind(metadata.KindCall)
	call.Fun = fun
	call.Args = args
	return call
}

// TestJoinedPath covers the ladder rung for a path written as path.Join
// (issue #708): resolved and cleaned the way path.Join cleans, or declined as a
// whole when any argument cannot be read.
func TestJoinedPath(t *testing.T) {
	meta := newTestMeta()
	b := &BasePatternMatcher{contextProvider: NewContextProvider(meta)}
	lit := func(v string) *metadata.CallArgument { return concatLit(meta, v) }

	resolved := []struct {
		name string
		args []*metadata.CallArgument
		want string
	}{
		{"two literals", []*metadata.CallArgument{lit("/fixed"), lit("/users")}, "/fixed/users"},
		{"a trailing slash is dropped", []*metadata.CallArgument{lit("/fixed"), lit("/a/")}, "/fixed/a"},
		{"a parent step is collapsed", []*metadata.CallArgument{lit("/fixed"), lit("/b/../c")}, "/fixed/c"},
		{"a doubled slash is collapsed", []*metadata.CallArgument{lit("/fixed/"), lit("/d")}, "/fixed/d"},
		{"a concatenated argument folds first", []*metadata.CallArgument{lit("/api"), concatOf(meta, lit("/v"), lit("2"))}, "/api/v2"},
	}
	for _, tc := range resolved {
		t.Run(tc.name, func(t *testing.T) {
			call := joinCall(meta, "path", "Join", tc.args...)
			if path, dyn := b.resolvePathArg(call, nil); path != tc.want || len(dyn) != 0 {
				t.Errorf("got (%q, %v), want (%q, none)", path, dyn, tc.want)
			}
		})
	}

	t.Run("a parameter resolves to the caller's literal", func(t *testing.T) {
		node := nodeWithCallerArg(meta, "p", lit("/users/"))
		call := joinCall(meta, "path", "Join", lit("/fixed"), concatIdent(meta, "p"))
		if path, dyn := b.resolvePathArg(call, node); path != "/fixed/users" || len(dyn) != 0 {
			t.Errorf("got (%q, %v), want (\"/fixed/users\", none)", path, dyn)
		}
		// Frame-free, the same parameter has nothing to be read from.
		if v, ok := b.joinedPath(call, nil, codePos{}, 0); ok {
			t.Errorf("frame-free: want no value for a parameter, got %q", v)
		}
	})

	t.Run("an unresolved argument declines the whole join", func(t *testing.T) {
		// Joining only what resolved would document /fixed for a route served
		// at /fixed/<runtime>.
		env := joinCall(meta, "os", "Getenv", lit("ROUTE"))
		call := joinCall(meta, "path", "Join", lit("/fixed"), env)
		if v, ok := b.joinedPath(call, &pathNode{}, codePos{}, 0); ok {
			t.Errorf("want no value, got %q", v)
		}
		if path, dyn := b.resolvePathArg(call, nil); path != "{path}" || len(dyn) != 1 {
			t.Errorf("got (%q, %v), want the whole call as one placeholder", path, dyn)
		}
	})

	t.Run("a spread argument declines", func(t *testing.T) {
		call := joinCall(meta, "path", "Join", concatIdent(meta, "parts"))
		call.Spread = true
		if v, ok := b.joinedPath(call, nil, codePos{}, 0); ok {
			t.Errorf("want no value, got %q", v)
		}
	})

	t.Run("only the standard library's path.Join is evaluated", func(t *testing.T) {
		for _, c := range []struct{ pkg, name string }{
			{"strings", "Join"},       // inserts no separator
			{"app", "Join"},           // the module's own function
			{"path/filepath", "Join"}, // separator is the OS's
			{"path", "Clean"},
		} {
			call := joinCall(meta, c.pkg, c.name, lit("/a"), lit("/b"))
			if isPathJoin(call) {
				t.Errorf("%s.%s taken for path.Join", c.pkg, c.name)
			}
			if v, ok := b.joinedPath(call, nil, codePos{}, 0); ok {
				t.Errorf("%s.%s evaluated as path.Join: %q", c.pkg, c.name, v)
			}
		}
		// A dot-import or same-package spelling has an ident Fun; the package
		// fact still decides.
		ident := metadata.NewCallArgument(meta)
		ident.SetKind(metadata.KindCall)
		ident.Fun = concatIdent(meta, "Join")
		ident.Fun.SetPkg("path")
		if !isPathJoin(ident) {
			t.Error("a dot-imported path.Join must be recognised")
		}
		ident.Fun.SetPkg("app")
		if isPathJoin(ident) {
			t.Error("a same-package Join must not be taken for path.Join")
		}
	})

	t.Run("guards", func(t *testing.T) {
		if isPathJoin(nil) || isPathJoin(lit("/a")) {
			t.Error("nil and non-call arguments are not path.Join")
		}
		call := joinCall(meta, "path", "Join", lit("/a"))
		if _, ok := b.joinedPath(call, nil, codePos{}, maxPathVarDepth); ok {
			t.Error("the depth bound must stop the walk")
		}
		call.Args = append(call.Args, nil)
		if _, ok := b.joinedPath(call, nil, codePos{}, 0); ok {
			t.Error("a missing argument must not resolve")
		}
	})
}
