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
	"testing"

	intspec "github.com/ehabterra/apispec/internal/spec"
)

func nullableBodyConfig(base *intspec.APISpecConfig, on bool) *intspec.APISpecConfig {
	base.Schema.RequiredFromJSONTags = true
	base.Schema.NullableWhenNil = on
	return base
}

// nullBodyCase is one route of a nullable_nil_body fixture: whether its body
// can be nil on the wire, and what the non-null branch (or the whole schema,
// when plain) must look like.
type nullBodyCase struct {
	path    string
	widened bool
	inner   string // "array", "object" or "ref"
}

func checkNullBody(t *testing.T, s *intspec.Schema, c nullBodyCase) {
	t.Helper()
	inner, ok := admitsNull(s)
	if ok != c.widened {
		t.Fatalf("GET %s: admits null = %v, want %v; schema = %+v", c.path, ok, c.widened, s)
	}
	if !ok {
		inner = s
	}
	switch c.inner {
	case "ref":
		if inner.Ref == "" {
			t.Errorf("GET %s: body = %+v, want a $ref", c.path, inner)
		}
	default:
		if inner.Type != c.inner {
			t.Errorf("GET %s: body type = %q, want %q", c.path, inner.Type, c.inner)
		}
	}
}

// TestTestdata_NullableNilBody pins that nullableWhenNil reaches a top-level
// response body (issue #914): encoding/json writes a nil slice, map or pointer
// body as `null`, so a body whose value can be one is documented as admitting
// null. Whether it can be is the VALUE's origin, not its type — a literal,
// make, &T{} or a call result keeps the plain schema (golden rule #7).
func TestTestdata_NullableNilBody(t *testing.T) {
	out := loadTestdata(t, "nullable_nil_body", nullableBodyConfig(intspec.DefaultHTTPConfig(), true))
	noDanglingRefs(t, out)

	for _, c := range []nullBodyCase{
		{"/list-nil", true, "array"},
		{"/list-append", true, "array"},
		{"/map-nil", true, "object"},
		{"/ptr-nil", true, "ref"},
		{"/explicit-nil", true, "array"},
		{"/list-helper", true, "array"},
		{"/list-method", true, "array"},
		{"/list-closure", true, "array"},
		{"/list-paren", true, "array"},
		{"/list-nil-init", true, "array"},
		{"/show-func", true, "array"},
		{"/merge-same-type", true, "array"},
		{"/show-method", false, "array"},
		{"/list-range-shadow", false, "array"},
		{"/list-nil-init-addressed", false, "array"},
		{"/method-closure-fetched", false, "array"},
		{"/method-closure-nil", false, "array"},
		{"/list-literal", false, "array"},
		{"/list-make", false, "array"},
		{"/list-make-append", false, "array"},
		{"/list-fetched", false, "array"},
		{"/ptr-literal", false, "ref"},
		{"/struct", false, "ref"},
		{"/list-reassigned", false, "array"},
		{"/list-addressed", false, "array"},
		// Issue #949: only a nil write that can reach the encode widens it.
		{"/list-written-after", false, "array"},
		{"/list-len-zero", false, "array"},
		{"/list-nil-or-other", false, "array"},
		{"/list-nil-next-iteration", true, "array"},
		{"/list-nil-then-return", false, "array"},
		{"/list-maybe-fetched", true, "array"},
	} {
		t.Run(c.path, func(t *testing.T) {
			checkNullBody(t, responseSchemaOf(t, out, c.path, "GET", "200"), c)
		})
	}

	// The union wraps the body; the elements it holds are not nullable.
	inner, _ := admitsNull(responseSchemaOf(t, out, "/list-nil", "GET", "200"))
	if inner != nil {
		if _, itemsNull := admitsNull(inner.Items); itemsNull {
			t.Error("GET /list-nil: the array's items admit null; only the body does")
		}
	}
}

// TestTestdata_NullableNilBodyGin pins the same decision on gin's c.JSON, so
// the widening is not tied to the encoder call (golden rule #5).
func TestTestdata_NullableNilBodyGin(t *testing.T) {
	out := loadTestdata(t, "nullable_nil_body_gin", nullableBodyConfig(intspec.DefaultGinConfig(), true))
	noDanglingRefs(t, out)

	for _, c := range []nullBodyCase{
		{"/list-nil", true, "array"},
		{"/map-nil", true, "object"},
		{"/list-make", false, "array"},
		{"/list-fetched", false, "array"},
		// Two closures in one setup function each declare a value-less
		// items; one is settled by a call, the other set to nil. The record
		// cannot tell which declaration a write belongs to, so neither is
		// widened — the call-fed one must never pick up the other's nil.
		{"/closure-fetched", false, "array"},
		{"/closure-nil", false, "array"},
	} {
		t.Run(c.path, func(t *testing.T) {
			checkNullBody(t, responseSchemaOf(t, out, c.path, "GET", "200"), c)
		})
	}
}

// TestTestdata_NullableNilBodyIsOptIn pins zero drift with the option off: no
// body admits null.
func TestTestdata_NullableNilBodyIsOptIn(t *testing.T) {
	for _, fx := range []struct {
		name string
		cfg  *intspec.APISpecConfig
	}{
		{"nullable_nil_body", intspec.DefaultHTTPConfig()},
		{"nullable_nil_body_gin", intspec.DefaultGinConfig()},
	} {
		out := loadTestdata(t, fx.name, nullableBodyConfig(fx.cfg, false))
		for path, item := range out.Paths {
			op := opFor(item, "GET")
			if op == nil {
				continue
			}
			for status, resp := range op.Responses {
				for _, media := range resp.Content {
					if _, ok := admitsNull(media.Schema); ok {
						t.Errorf("%s GET %s %s admits null with the option off", fx.name, path, status)
					}
				}
			}
		}
	}
}
