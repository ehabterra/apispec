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

package metadata

import "testing"

func TestPassesItself(t *testing.T) {
	meta := &Metadata{StringPool: NewStringPool()}
	ident := func(name string) *CallArgument {
		a := NewCallArgument(meta)
		a.SetKind(KindIdent)
		a.SetName(name)
		return a
	}
	call := func(recv *CallArgument, args ...*CallArgument) *CallArgument {
		fun := NewCallArgument(meta)
		fun.SetKind(KindSelector)
		fun.X, fun.Sel = recv, ident("Do")
		c := NewCallArgument(meta)
		c.SetKind(KindCall)
		c.Fun, c.Args = fun, args
		return c
	}
	for _, tc := range []struct {
		name string
		v    *CallArgument
		want bool
	}{
		{"g = r.Do()", call(ident("r")), false},
		{"g = g.Do()", call(ident("g")), false}, // made from it, not handed to it
		{"g = r.Do(g)", call(ident("r"), ident("g")), true},
		{"g = r.Do(x.Do(g))", call(ident("r"), call(ident("x"), ident("g"))), true},
		{"g = r.Do(g).Do()", call(call(ident("r"), ident("g"))), true},
		{"g = r.Do(other)", call(ident("r"), ident("other")), false},
		{"g = g", ident("g"), false},
		{"no value", nil, false},
	} {
		if got := passesItself(tc.v, "g"); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}
