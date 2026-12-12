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
	"strings"
	"testing"

	intspec "github.com/ehabterra/apispec/internal/spec"
	"github.com/ehabterra/apispec/spec"
)

const (
	shapesOut  = "handler_value_shapes_Out"
	shapesPong = "handler_value_shapes_handlers_Pong"
)

// Every way a handler value is written, per registration path, with the body
// its ServeHTTP encodes. The httprouter routes and the net/http ServeMux
// routes ("/m…") are the same shapes on two frameworks.
var (
	httprouterValueShapes = map[string]string{
		"/lit":         shapesOut,  // health{}
		"/var":         shapesOut,  // h := health{}
		"/ptrlit":      shapesOut,  // &phealth{}
		"/ptrvar":      shapesOut,  // p := &phealth{}
		"/pkglit":      shapesPong, // handlers.Ping{}
		"/pkgptrlit":   shapesPong, // &handlers.PPing{}
		"/aliaslit":    shapesOut,  // healthAlias{} (type healthAlias = health)
		"/aliasptrlit": shapesOut,  // &phealthAlias{}
	}
	serveMuxValueShapes = map[string]string{
		"/mlit":         shapesOut,
		"/mvar":         shapesOut,
		"/mptrlit":      shapesOut,
		"/mptrvar":      shapesOut,
		"/mpkglit":      shapesPong,
		"/mpkgptrlit":   shapesPong,
		"/maliaslit":    shapesOut,
		"/maliasptrlit": shapesOut,
	}
)

// TestTestdata_HandlerValueShapes pins issue #783: a handler *value* reaches its
// ServeHTTP body whatever shape it is written in — a composite literal, a value
// variable, the address of a literal, a pointer variable, or a literal of a
// type from another package. Before the fix only the pointer variable did; the
// rest documented `default` alone. The shapes must resolve on every
// http.Handler-based framework through its own config, not through a
// framework special case (golden rule #5), so each config runs on its own as
// well as auto-detected together.
func TestTestdata_HandlerValueShapes(t *testing.T) {
	for _, tc := range []struct {
		name string
		cfg  *spec.APISpecConfig
		want []map[string]string
		neg  []string
	}{
		{"auto-detected", nil, []map[string]string{httprouterValueShapes, serveMuxValueShapes}, []string{"/serveonly", "/mserveonly"}},
		{"httprouter", spec.DefaultHttprouterConfig(), []map[string]string{httprouterValueShapes}, []string{"/serveonly"}},
		{"net/http", spec.DefaultHTTPConfig(), []map[string]string{serveMuxValueShapes}, []string{"/mserveonly"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := loadTestdataWithFixtureConfig(t, "handler_value_shapes", tc.cfg)
			noDanglingRefs(t, out)
			noUnresolvedPlaceholders(t, out)

			for _, shapes := range tc.want {
				for path, body := range shapes {
					op := opFor(out.Paths[path], "GET")
					if op == nil {
						t.Errorf("GET %s missing; have %v", path, mapPathKeys(out.Paths))
						continue
					}
					if !responseRefsComponent(out, op.Responses, "200", body) {
						t.Errorf("GET %s: want 200 -> %s from the handler's ServeHTTP (#783), got %v", path, body, keysOf(op.Responses))
					}
				}
			}

			// serveOnly is an http.Handler only through an embedded interface and
			// declares Serve, not ServeHTTP: nothing it declares serves the
			// route, so neither a 200 nor Serve's Decoy body may be documented.
			for _, path := range tc.neg {
				op := opFor(out.Paths[path], "GET")
				if op == nil {
					t.Errorf("GET %s missing; have %v", path, mapPathKeys(out.Paths))
					continue
				}
				if _, ok := op.Responses["200"]; ok {
					t.Errorf("GET %s: a type declaring no ServeHTTP must not document a 200, got %v", path, keysOf(op.Responses))
				}
				if responseRefsType(op.Responses, "Decoy") {
					t.Errorf("GET %s: Serve's body leaked in as the handler", path)
				}
			}
			if out.Components != nil {
				for name := range out.Components.Schemas {
					if strings.HasSuffix(name, "_Decoy") {
						t.Errorf("component %s registered: Serve was walked as a handler", name)
					}
				}
			}
		})
	}

	out := loadTestdataWithFixtureConfig(t, "handler_value_shapes", nil)

	// Change-detector: a VARIABLE of an alias type (`a := healthAlias{}`) still
	// documents `default` alone. Its type is recorded as the alias name, and the
	// alias's Type record cannot say whether it is `type A = health` (which has
	// health's methods) or `type A health` (which has none), so following it to
	// health would be a guess. Flip this when metadata records that fact.
	for _, path := range []string{"/aliasvar", "/maliasvar"} {
		op := opFor(out.Paths[path], "GET")
		if op == nil {
			t.Errorf("GET %s missing; have %v", path, mapPathKeys(out.Paths))
			continue
		}
		if _, ok := op.Responses["200"]; ok {
			t.Errorf("GET %s now documents a 200: alias-typed variables resolve, update this change-detector", path)
		}
	}

	// An INTERFACE-typed value keeps the #204 behaviour: it fans out to the
	// recorded implementers rather than being narrowed to the one assigned.
	if op := opFor(out.Paths["/miface"], "GET"); op == nil || !responseRefsComponent(out, op.Responses, "200", shapesOut) {
		t.Errorf("GET /miface: interface-typed value lost its implementers' bodies")
	}
}

// responseRefsComponent reports whether the response at status has a content
// schema whose $ref names a component ending in name AND that component is
// defined. noDanglingRefs only walks component schemas, so without the second
// check a route could pass while pointing at a component that was never
// registered.
func responseRefsComponent(out *spec.OpenAPISpec, responses map[string]intspec.Response, status, name string) bool {
	const prefix = "#/components/schemas/"
	resp, ok := responses[status]
	if !ok || out.Components == nil {
		return false
	}
	for _, media := range resp.Content {
		if media.Schema == nil || !strings.HasPrefix(media.Schema.Ref, prefix) {
			continue
		}
		target := strings.TrimPrefix(media.Schema.Ref, prefix)
		if !strings.HasSuffix(target, name) {
			continue
		}
		if _, ok := out.Components.Schemas[target]; ok {
			return true
		}
	}
	return false
}
