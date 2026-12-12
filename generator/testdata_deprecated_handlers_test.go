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
	"encoding/json"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/spec"
	"gopkg.in/yaml.v3"
)

// deprecatedOp is one operation of a deprecation fixture and whether its
// handler's doc comment marks it deprecated.
type deprecatedOp struct {
	method, path string
	deprecated   bool
	why          string
}

// assertDeprecatedOps checks every listed operation, and that the serialised
// document carries exactly `total` deprecated keys in both encodings — so a
// flag on anything the test does not name (a parameter, a response, another
// schema) fails too.
func assertDeprecatedOps(t *testing.T, out *spec.OpenAPISpec, ops []deprecatedOp, total int) {
	t.Helper()
	for _, tc := range ops {
		op := opAt(t, out, tc.method, tc.path)
		if op == nil {
			continue
		}
		if op.Deprecated != tc.deprecated {
			t.Errorf("%s %s deprecated = %v, want %v (%s)", tc.method, tc.path, op.Deprecated, tc.deprecated, tc.why)
		}
	}

	jsonDoc, err := json.Marshal(out)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	if got := strings.Count(string(jsonDoc), `"deprecated":true`); got != total {
		t.Errorf("JSON carries %d deprecated flags, want %d", got, total)
	}
	if strings.Contains(string(jsonDoc), `"deprecated":false`) {
		t.Error("JSON writes deprecated:false; the flag must be omitted when unset")
	}
	yamlDoc, err := yaml.Marshal(out)
	if err != nil {
		t.Fatalf("yaml.Marshal: %v", err)
	}
	if got := strings.Count(string(yamlDoc), "deprecated: true"); got != total {
		t.Errorf("YAML carries %d deprecated flags, want %d", got, total)
	}
}

// TestTestdata_DeprecatedHandlers covers issue #358 on net/http func handlers:
// a `Deprecated:` doc paragraph — Go's convention — marks the operation, a
// struct field's property, and a struct type's component deprecated; so does
// swaggo's `@Deprecated`. Prose that merely mentions deprecation does not.
func TestTestdata_DeprecatedHandlers(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "deprecated_handlers", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)

	// 3 operations + 4 properties (coupon, legacy, shipping, OrderRef) + 1
	// component (LegacyOrder).
	assertDeprecatedOps(t, out, []deprecatedOp{
		{"GET", "/v1/orders", true, "Deprecated: paragraph after the synopsis"},
		{"POST", "/v1/orders", true, "a comment that is only the Deprecated: paragraph"},
		{"DELETE", "/orders/{id}", true, "swaggo @Deprecated"},
		{"GET", "/orders", false, "the word in prose"},
		{"POST", "/orders", false, "lowercase deprecated:"},
		{"GET", "/orders/{id}", false, "Deprecated: mid-line"},
	}, 8)

	order := docComponentFor(t, out, "CreateOrder")
	if order.Deprecated {
		t.Error("CreateOrder component deprecated; only some of its fields are")
	}
	for prop, want := range map[string]bool{
		"item":    false,
		"coupon":  true,
		"notes":   false, // "replace the deprecated `comment` field": prose
		"legacy":  true,
		"current": false, // its TYPE is deprecated, the field is not
		// Embeds: a tagged one and a non-struct one are each one property and
		// take the embed's comment; a promoted one has no property to flag.
		"shipping":   true,
		"OrderRef":   true,
		"created_by": false,
	} {
		p, ok := order.Properties[prop]
		if !ok {
			t.Errorf("property %q missing", prop)
			continue
		}
		if p.Deprecated != want {
			t.Errorf("property %q deprecated = %v, want %v", prop, p.Deprecated, want)
		}
	}

	// A deprecated field typed by a component keeps its $ref, with the flag as
	// a sibling, as the description is.
	if ref := order.Properties["legacy"].Ref; !strings.HasSuffix(ref, "_LegacyOrder") {
		t.Errorf("deprecated $ref property lost its ref: %q", ref)
	}
	// The embed's comment documents the property, so it is described like a
	// named field — and stays off the shared Address component.
	if d := order.Properties["shipping"].Description; !strings.HasPrefix(d, "Shipping is a tagged embed") {
		t.Errorf("tagged embed property description = %q, want the embed's doc comment", d)
	}
	if docComponentFor(t, out, "Address").Deprecated {
		t.Error("Address component deprecated; only the embed that carries it is")
	}
	if !docComponentFor(t, out, "LegacyOrder").Deprecated {
		t.Error("LegacyOrder component not deprecated; its type comment says so")
	}
	if docComponentFor(t, out, "Order").Deprecated {
		t.Error("Order component deprecated; nothing says so")
	}
}

// TestTestdata_DeprecatedHandlersOptOut proves the flag does not depend on
// publishing comments: ExcludeTypeComments drops the prose, not the contract.
func TestTestdata_DeprecatedHandlersOptOut(t *testing.T) {
	cfg := spec.DefaultHTTPConfig()
	cfg.ExcludeTypeComments = true
	out := loadTestdata(t, "deprecated_handlers", cfg)

	order := docComponentFor(t, out, "CreateOrder")
	if p := order.Properties["coupon"]; p == nil || !p.Deprecated || p.Description != "" {
		t.Errorf("coupon = %+v, want deprecated with no description", p)
	}
	if legacy := docComponentFor(t, out, "LegacyOrder"); !legacy.Deprecated || legacy.Description != "" {
		t.Errorf("LegacyOrder deprecated=%v description=%q, want deprecated with no description",
			legacy.Deprecated, legacy.Description)
	}
}

// TestTestdata_DeprecatedHandlersGin covers the same convention on gin method
// handlers: the fact comes from the doc comment, never from the router, so the
// framework is irrelevant to it (golden rule #5).
func TestTestdata_DeprecatedHandlersGin(t *testing.T) {
	out := loadTestdata(t, "deprecated_handlers_gin", spec.DefaultGinConfig())
	noDanglingRefs(t, out)

	// 2 operations + 1 property (nick) + 1 component (LegacyProfile).
	assertDeprecatedOps(t, out, []deprecatedOp{
		{"GET", "/v1/profile", true, "Deprecated: paragraph on a method handler"},
		{"DELETE", "/profile", true, "swaggo @deprecated, matched case-insensitively as swag does"},
		{"GET", "/profile", false, "the word in prose"},
		{"PUT", "/profile", false, "undeprecated"},
	}, 4)

	profile := docComponentFor(t, out, "Profile")
	if profile.Deprecated || profile.Properties["name"].Deprecated || !profile.Properties["nick"].Deprecated {
		t.Errorf("Profile deprecated=%v name=%v nick=%v, want only nick",
			profile.Deprecated, profile.Properties["name"].Deprecated, profile.Properties["nick"].Deprecated)
	}
	if !docComponentFor(t, out, "LegacyProfile").Deprecated {
		t.Error("LegacyProfile component not deprecated")
	}
}
