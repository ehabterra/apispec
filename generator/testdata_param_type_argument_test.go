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

package generator

import (
	"fmt"
	"testing"

	intspec "github.com/ehabterra/apispec/internal/spec"
)

// A generic accessor is documented with the type it is asked for, and its
// default is a value of that type (#1119).
func TestTestdata_ParamTypeArgument(t *testing.T) {
	shape := func(s *intspec.Schema) string {
		if s == nil {
			return "none"
		}
		out := s.Type + " " + s.Format
		if s.Items != nil {
			out += " of " + s.Items.Type + " " + s.Items.Format
		}
		if s.Default != nil {
			out += fmt.Sprintf(" = %v", s.Default)
		}
		return out
	}
	check := func(name string, got *intspec.Schema, want string) {
		t.Helper()
		if have := shape(got); have != want {
			t.Errorf("%s = %q, want %q", name, have, want)
		}
	}

	echo := loadTestdata(t, "echo_v5", intspec.DefaultEchoConfig())
	typed := opFor(echo.Paths["/typed"], "GET")
	if typed == nil {
		t.Fatal("GET /typed missing")
	}
	for name, want := range map[string]string{
		"level": "integer int32",
		"open":  "boolean ",
		"name":  "string ",
		"ids":   "array  of integer int64",
		"limit": "integer int64 = 20",
		"ratio": "number double = 0.5",
		"lang":  "string  = en",
		"wait":  "string ",
		"mask":  "integer int64 = 16",
		"mixed": "string ",
	} {
		p := findParam(typed, name)
		if p == nil {
			t.Errorf("GET /typed lacks %q", name)
			continue
		}
		check(name, p.Schema, want)
	}
	if op := opFor(echo.Paths["/typed"], "POST"); op == nil || op.RequestBody == nil {
		t.Error("POST /typed has no form")
	} else {
		form := op.RequestBody.Content["application/x-www-form-urlencoded"].Schema
		check("count", form.Properties["count"], "integer int64 = 3")
	}

	fiber := loadTestdata(t, "fiber_v3", intspec.DefaultFiberConfig())
	item := opFor(fiber.Paths["/api/items/{id}"], "GET")
	if item == nil {
		t.Fatal("GET /api/items/{id} missing")
	}
	for name, want := range map[string]string{"id": "integer int64", "all": "boolean ", "X-Request-Id": "string "} {
		p := findParam(item, name)
		if p == nil {
			t.Errorf("GET /api/items/{id} lacks %q", name)
			continue
		}
		check(name, p.Schema, want)
	}
}
