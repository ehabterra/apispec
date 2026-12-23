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

// TestTestdata_NullableNamedNil pins issue #948: with schema.nullableWhenNil
// on, a named type whose underlying type is nilable (`type Reactions
// []Reaction`) admits null just as its unnamed form does — for a response body
// and for a struct field. A named type with its own MarshalJSON stays out, and
// so does a named basic type.
func TestTestdata_NullableNamedNil(t *testing.T) {
	out := loadTestdata(t, "nullable_named_nil", nullableBodyConfig(intspec.DefaultHTTPConfig(), true))
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	t.Run("response bodies", func(t *testing.T) {
		// The generic helper's T shadows the package's named slice.
		generic := responseSchemaOf(t, out, "/generic", "GET", "200")
		if generic == nil || generic.Ref == "" || len(generic.AnyOf) != 0 {
			t.Errorf("generic response = %+v, want a plain $ref to Reaction", generic)
		}
		// A non-generic helper using the same package name still admits null.
		if _, ok := admitsNull(responseSchemaOf(t, out, "/named", "GET", "200")); !ok {
			t.Error("ordinary named response should admit null")
		}

		// The unnamed control: []string encodes nil as null.
		checkNullBody(t, responseSchemaOf(t, out, "/tags", "GET", "200"), nullBodyCase{"tags", true, "array"})

		rs := responseSchemaOf(t, out, "/reactions", "GET", "200")
		if inner, ok := admitsNull(rs); !ok {
			t.Errorf("GET /reactions: schema = %+v, want a union admitting null", rs)
		} else if inner.Ref == "" {
			t.Errorf("GET /reactions: non-null branch = %+v, want a $ref to Reactions", inner)
		}

		m := responseSchemaOf(t, out, "/by-name", "GET", "200")
		if _, ok := admitsNull(m); !ok {
			t.Errorf("GET /by-name: schema = %+v, want a union admitting null", m)
		}

		// Negative: a named basic type's zero value is 0, never null.
		count := responseSchemaOf(t, out, "/count", "GET", "200")
		if _, ok := admitsNull(count); ok {
			t.Errorf("GET /count: schema = %+v, want it left alone — a Count zero value is 0", count)
		}
		if count != nil && count.Ref == "" && count.Type != "integer" {
			t.Errorf("GET /count: body = %+v, want an integer schema", count)
		}
		// Negative: a named slice with its own MarshalJSON decides its encoding.
		if c := responseSchemaOf(t, out, "/custom", "GET", "200"); c != nil {
			if _, ok := admitsNull(c); ok {
				t.Errorf("GET /custom: schema = %+v, want it left alone — CustomReactions marshals itself", c)
			}
		}
	})

	t.Run("selector aliases", func(t *testing.T) {
		// A true alias of another package's self-marshaling type keeps the
		// target's methods, so a nil value is [] and it stays a plain $ref.
		if c := responseSchemaOf(t, out, "/custom-alias", "GET", "200"); c != nil {
			if _, ok := admitsNull(c); ok {
				t.Errorf("GET /custom-alias: schema = %+v, want it left alone — the alias keeps another package's MarshalJSON", c)
			}
		}
		// A defined type over that target inherits no methods: nil is null.
		if d := responseSchemaOf(t, out, "/custom-defined", "GET", "200"); d == nil {
			t.Error("GET /custom-defined: no schema")
		} else if _, ok := admitsNull(d); !ok {
			t.Errorf("GET /custom-defined: schema = %+v, want a union admitting null", d)
		}
		// A true alias of an ordinary named slice still admits null.
		if p := responseSchemaOf(t, out, "/plain-alias", "GET", "200"); p == nil {
			t.Error("GET /plain-alias: no schema")
		} else if _, ok := admitsNull(p); !ok {
			t.Errorf("GET /plain-alias: schema = %+v, want a union admitting null", p)
		}
	})

	t.Run("generic fields", func(t *testing.T) {
		body := responseSchemaOf(t, out, "/page", "GET", "200")
		page := schemaBySuffix(out.Components.Schemas, "_Page_Reaction")
		reaction := schemaBySuffix(out.Components.Schemas, "_Reaction")
		if body == nil || body.Ref == "" || page == nil || reaction == nil {
			t.Fatalf("expected a Page[Reaction] body and both components; got %v", mapSchemaKeys(out.Components.Schemas))
		}
		if prop := page.Properties["data"]; prop == nil || prop.Ref == "" || len(prop.AnyOf) != 0 {
			t.Errorf("Page[Reaction].data = %+v, want a plain $ref to Reaction", prop)
		}
	})

	t.Run("struct fields", func(t *testing.T) {
		post := schemaBySuffix(out.Components.Schemas, "_Post")
		if post == nil {
			t.Fatalf("Post component missing; have %v", mapSchemaKeys(out.Components.Schemas))
		}
		prop := func(name string) *intspec.Schema {
			t.Helper()
			p := post.Properties[name]
			if p == nil {
				t.Fatalf("Post.%s missing", name)
			}
			return p
		}

		if _, ok := admitsNull(prop("reactions")); !ok {
			t.Errorf("Post.reactions = %+v, want a union admitting null", prop("reactions"))
		}
		if _, ok := admitsNull(prop("byName")); !ok {
			t.Errorf("Post.byName = %+v, want a union admitting null", prop("byName"))
		}
		// Negative: named basic and named self-marshaling stay plain.
		if p := prop("count"); len(p.AnyOf) != 0 {
			t.Errorf("Post.count = %+v, want it left alone", p)
		}
		if p := prop("custom"); len(p.AnyOf) != 0 {
			t.Errorf("Post.custom = %+v, want it left alone", p)
		}
		// A true alias of another package's self-marshaling type stays plain,
		// while a defined type over it and an alias of an ordinary slice admit
		// null.
		if p := prop("customAlias"); len(p.AnyOf) != 0 {
			t.Errorf("Post.customAlias = %+v, want it left alone — the alias keeps another package's MarshalJSON", p)
		}
		for _, name := range []string{"customDefined", "plainAlias"} {
			if _, ok := admitsNull(prop(name)); !ok {
				t.Errorf("Post.%s = %+v, want a union admitting null", name, prop(name))
			}
		}
	})
}
