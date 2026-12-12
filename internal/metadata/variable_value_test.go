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

import (
	"go/constant"
	"go/token"
	"testing"
)

// TestVarComputedValue covers the value recorded for a package var: one a
// constant expression initialises carries what go/types evaluated, escapes
// decoded, as a const does (issue #363); one a call or another var
// initialises carries none, since no value is known before the program runs.
func TestVarComputedValue(t *testing.T) {
	file, info := typeCheckWithSelections(t, `package p
func lookup(string) string { return "" }
const prefix = "X-"
var escaped = "X-\x54est"
var quoted = "W/\"1\""
var joined = prefix + "Joined"
var env = lookup("H")
var other = escaped
`)
	meta := &Metadata{StringPool: NewStringPool()}
	f := &File{Variables: map[string]*Variable{}}
	processVariables(file, info, "p", token.NewFileSet(), f, meta)

	want := map[string]string{"escaped": "X-Test", "quoted": `W/"1"`, "joined": "X-Joined"}
	for name, v := range f.Variables {
		if meta.StringPool.GetString(v.Tok) != "var" {
			continue
		}
		cv, ok := v.ComputedValue.(constant.Value)
		w, wantValue := want[name]
		switch {
		case !wantValue && v.ComputedValue != nil:
			t.Errorf("%s: computed value %v, want none", name, v.ComputedValue)
		case wantValue && (!ok || cv.Kind() != constant.String || constant.StringVal(cv) != w):
			t.Errorf("%s: computed value %v, want %q", name, v.ComputedValue, w)
		}
	}
	for _, name := range []string{"escaped", "quoted", "joined", "env", "other"} {
		if f.Variables[name] == nil {
			t.Errorf("%s not recorded", name)
		}
	}
}
