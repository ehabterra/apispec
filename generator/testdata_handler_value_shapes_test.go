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
	"reflect"
	"strings"
	"testing"

	intspec "github.com/ehabterra/apispec/internal/spec"
	"github.com/ehabterra/apispec/spec"
)

const (
	shapesOut  = "handler_value_shapes_Out"
	shapesPong = "handler_value_shapes_handlers_Pong"
	shapesRecv = "handler_value_shapes_RecvBody"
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
		"/aliasvar":    shapesOut,  // a := healthAlias{} (#794)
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
		"/maliasvar":    shapesOut,
		"/maliasptrlit": shapesOut,
		// Variables of an alias of an alias, of a pointer type, and of a type
		// in another package (#794).
		"/maliaschain":  shapesOut,
		"/maliasptrvar": shapesOut,
		"/maliaspkgvar": shapesPong,
		// A variable of an alias whose ServeHTTP is declared through the alias
		// receiver (`func (recvAlias) ServeHTTP`), filed under the alias.
		"/mrecvaliasvar": shapesRecv,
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

	// A variable of an alias is summarised from the target's ServeHTTP, the
	// method its body is walked from, as a variable of the target is (#794).
	for path, want := range map[string]string{
		"/mvar":          "ServeHTTP reports health through a value receiver.",
		"/maliasvar":     "ServeHTTP reports health through a value receiver.",
		"/maliaschain":   "ServeHTTP reports health through a value receiver.",
		"/maliasptrvar":  "ServeHTTP reports health through a pointer receiver.",
		"/maliaspkgvar":  "ServeHTTP answers a ping through a value receiver.",
		"/mdefvar":       "ServeHTTP answers through defHealth's own value receiver.",
		"/mrecvaliasvar": "ServeHTTP is declared through the alias receiver.",
	} {
		if op := opFor(out.Paths[path], "GET"); op == nil || op.Summary != want {
			got := "<missing>"
			if op != nil {
				got = op.Summary
			}
			t.Errorf("GET %s: summary %q, want %q", path, got, want)
		}
	}

	// A handler written as a composite literal is summarised from the type's
	// ServeHTTP doc comment, as its variable twin is (#792). The negatives
	// stay summary-less: a type with no handler method, an undocumented
	// ServeHTTP, and a func literal.
	const (
		valueDoc   = "ServeHTTP reports health through a value receiver."
		pointerDoc = "ServeHTTP reports health through a pointer receiver."
		pingDoc    = "ServeHTTP answers a ping through a value receiver."
	)
	for path, want := range map[string]string{
		"/mlit": valueDoc, "/mptrlit": pointerDoc, "/mpkglit": pingDoc,
		"/mpkgptrlit": "ServeHTTP answers a ping through a pointer receiver.",
		"/maliaslit":  valueDoc, "/maliasptrlit": pointerDoc,
		"/mserveonly": "", "/mquietlit": "", "/mfunclit": "",
	} {
		op := opFor(out.Paths[path], "GET")
		if op == nil {
			t.Errorf("GET %s missing; have %v", path, mapPathKeys(out.Paths))
			continue
		}
		if op.Summary != want {
			t.Errorf("GET %s: summary %q, want %q", path, op.Summary, want)
		}
	}

	// The httprouter twins, on the config that registers them.
	rout := loadTestdataWithFixtureConfig(t, "handler_value_shapes", spec.DefaultHttprouterConfig())
	for path, want := range map[string]string{
		"/lit": valueDoc, "/var": valueDoc, "/ptrlit": pointerDoc, "/ptrvar": pointerDoc,
		"/pkglit": pingDoc, "/pkgptrlit": "ServeHTTP answers a ping through a pointer receiver.",
		"/aliaslit": valueDoc, "/aliasvar": valueDoc, "/aliasptrlit": pointerDoc,
		"/serveonly": "",
	} {
		op := opFor(rout.Paths[path], "GET")
		if op == nil {
			t.Errorf("GET %s missing; have %v", path, mapPathKeys(rout.Paths))
			continue
		}
		if op.Summary != want {
			t.Errorf("GET %s: summary %q, want %q", path, op.Summary, want)
		}
	}

	// Change-detector: a method declared through an alias receiver is filed
	// under the alias alone, so reached through the target's name — a variable
	// of the target, or a literal, whose recorded type is the target — the
	// route finds no ServeHTTP. This flips when metadata files the method
	// under the type it belongs to.
	for _, path := range []string{"/mrecvtargetvar", "/mrecvaliaslit"} {
		op := opFor(out.Paths[path], "GET")
		if op == nil {
			t.Errorf("GET %s missing; have %v", path, mapPathKeys(out.Paths))
			continue
		}
		if responseRefsComponent(out, op.Responses, "200", shapesRecv) {
			t.Errorf("GET %s now documents RecvBody: update this change-detector to the positive shapes", path)
		}
	}

	checkInterfaceHandlerValues(t, out)
	t.Run("net/http config", func(t *testing.T) {
		checkInterfaceHandlerValues(t, loadTestdataWithFixtureConfig(t, "handler_value_shapes", spec.DefaultHTTPConfig()))
	})
}

// checkInterfaceHandlerValues pins issues #793 and #814: an INTERFACE-typed
// handler value fanned out to every recorded http.Handler implementer, the
// ones the code never assigns to it included. The route documents exactly the
// implementers the value may hold — one, or all of several, never one of
// several — and no implementer at all when that set is not known.
func checkInterfaceHandlerValues(t *testing.T, out *spec.OpenAPISpec) {
	t.Helper()
	const (
		out200   = "handler_value_shapes_Out"
		alt200   = "handler_value_shapes_Alt"
		pang200  = "handler_value_shapes_handlers_Pang"
		both200  = "handler_value_shapes_Both"
		extra200 = "handler_value_shapes_Extra"
		xml200   = "handler_value_shapes_XMLDoc"
	)
	// A route no implementer is known to serve documents what any handler that
	// cannot be read does: /mserveonly's is one, whatever its value.
	unread := opFor(out.Paths["/mserveonly"], "GET")
	if unread == nil {
		t.Fatal("GET /mserveonly missing")
	}
	outOnly, altOnly, either := []string{out200}, []string{alt200}, []string{alt200, out200}
	for _, tc := range []struct {
		path string
		want []string // every body of the 200, or nil: general
	}{
		// One value: an assignment or a binding pins it.
		{"/miface", outOnly},
		{"/mifaceparam", outOnly},
		{"/mifaceparam2", altOnly},
		// The helper overwrites its parameter before registering it: other
		// serves, not the health its caller passed.
		{"/mifacewrite", altOnly},
		// One local registered twice: each route has what it held then.
		{"/mifacereuse", outOnly},
		{"/mifacereuse2", altOnly},
		// A closure's parameter of the same name leaves the local its own.
		{"/mifaceshadowed", outOnly},
		// Two types that send the same body.
		{"/mifacemethodpick", outOnly},
		{"/mifacewrappedlit", outOnly},
		// An alias of http.Handler is the interface itself (#794).
		{"/maliasiface", outOnly},
		// A DEFINED type over health has none of health's methods: it serves
		// through its own ServeHTTP, never health's.
		{"/mdefvar", altOnly},

		// A complete set: one implementer per branch, however it gets there.
		{"/miface2", either},
		{"/maliasiface2", either},
		{"/mifacepick", either},
		{"/mifacepickdirect", either},
		{"/mifacepicklocal", either},
		{"/mifacesame", either},
		{"/mifacewrapped", either},
		{"/mifaceclosure", either},
		{"/mifacecopy", either},
		{"/mifacedefault", either},
		{"/mifacemethodvar", either},
		{"/mifaceask", either},
		{"/mifaceloop/a", either},
		{"/mifaceloop/b", either},
		{"/mifacecross", []string{pang200, shapesPong}},
		{"/mifacecrossvar", []string{pang200, shapesPong}},
		{"/mifacemany", []string{alt200, both200, extra200, out200, xml200, shapesPong}},

		// Unbounded: the address is handed out, to a call, in a literal, on a
		// channel or by a return.
		{"/mifacealias", nil},
		{"/mifaceptr", nil},
		{"/mifaceparamaddr", nil},
		{"/mifaceviaaddr", nil},
		{"/mifaceretaddr", nil},
		{"/mifacelitaddr", nil},
		{"/mifacechanaddr", nil},
		// A field, an element, a package variable, a result a deferred closure
		// replaces, a callee only an interface or a func value names, and a
		// set one member of which is a func.
		{"/mifacefield", nil},
		{"/mifacerange", nil},
		{"/mifacepkgvar", nil},
		{"/mifacepicknamed", nil},
		{"/mifacedispatch", nil},
		{"/mifacefunc", nil},
		{"/mifacehalf", nil},
		// A closure's parameter, whatever the local it shadows holds.
		{"/mifaceshadow", nil},
		{"/mifaceshadowwith", nil},
	} {
		op := opFor(out.Paths[tc.path], "GET")
		if op == nil {
			t.Errorf("GET %s missing; have %v", tc.path, mapPathKeys(out.Paths))
			continue
		}
		if tc.want == nil {
			if !reflect.DeepEqual(op.Responses, unread.Responses) {
				t.Errorf("GET %s: nothing is known to serve, want the responses of a handler that cannot be read, got %v", tc.path, op.Responses)
			}
		}
		refs := responseRefTargets(out, op.Responses["200"])
		for _, ref := range refs {
			if out.Components == nil || out.Components.Schemas[ref] == nil {
				t.Errorf("GET %s: 200 references %s, which is not a defined component", tc.path, ref)
			}
		}
		if len(refs) != len(tc.want) {
			t.Errorf("GET %s: 200 documents %v, want exactly %v", tc.path, refs, tc.want)
		}
		for _, want := range tc.want {
			if !hasSuffixIn(refs, want) {
				t.Errorf("GET %s: 200 must document %s, got %v", tc.path, want, refs)
			}
		}

		// What an implementer READS belongs to the routes it serves, as its
		// responses do: never's query, header and body to none, asker's and
		// both's queries to the routes that may hold them.
		if op.RequestBody != nil {
			t.Errorf("GET %s: a request body no handler of this route decodes", tc.path)
		}
		params := map[string]bool{}
		for _, p := range op.Parameters {
			params[p.Name] = true
		}
		for name, path := range map[string]string{"neverq": "", "X-Never": "", "askq": "/mifaceask", "full": "/mifacemany"} {
			if params[name] != (tc.path == path) {
				t.Errorf("GET %s: parameter %s documented = %v, want %v", tc.path, name, params[name], tc.path == path)
			}
		}
	}
	// A wrapped handler's request body is the route's own (#814): it used to
	// arrive with the fan-out, beside every other implementer's.
	for _, path := range []string{"/mpostlit", "/mpostwrapped", "/mpostwrappedvar"} {
		op := opFor(out.Paths[path], "POST")
		if op == nil || op.RequestBody == nil {
			t.Errorf("POST %s: want poster's request body, got %+v", path, op)
			continue
		}
		if media := op.RequestBody.Content["application/json"]; media.Schema == nil || !strings.HasSuffix(media.Schema.Ref, "_PostIn") {
			t.Errorf("POST %s: request body %+v, want PostIn", path, op.RequestBody.Content)
		}
		if !responseRefsComponent(out, op.Responses, "200", out200) {
			t.Errorf("POST %s: want 200 -> Out, got %v", path, keysOf(op.Responses))
		}
	}

	checkWrappedHandlerValues(t, out)

	// never serves nothing, so nothing else is left of it either.
	if out.Components != nil {
		for name := range out.Components.Schemas {
			if strings.HasSuffix(name, "_Never") || strings.HasSuffix(name, "_NeverIn") {
				t.Errorf("component %s registered for a handler no value holds", name)
			}
		}
	}

	// The alternatives compose member by member: both's and extra's anyOf
	// each hold Out (checked above); XML stays under its own media type; every
	// header either sets is documented, and X-Mode, which they set to
	// different values, carries no one handler's example.
	if op := opFor(out.Paths["/mifacemany"], "GET"); op != nil {
		resp := op.Responses["200"]
		if media, ok := resp.Content["application/xml"]; !ok || media.Schema == nil || !strings.HasSuffix(media.Schema.Ref, xml200) {
			t.Errorf("GET /mifacemany: 200 must document %s under application/xml, got %v", xml200, resp.Content)
		}
		if media, ok := resp.Content["application/json"]; ok && media.Schema != nil {
			for _, m := range append([]*intspec.Schema{media.Schema}, media.Schema.AnyOf...) {
				if strings.HasSuffix(m.Ref, xml200) {
					t.Errorf("GET /mifacemany: the XML body is documented as JSON")
				}
			}
		}
		mode, ok := resp.Headers["X-Mode"]
		if !ok {
			t.Errorf("GET /mifacemany: 200 must document X-Mode, got %v", keysOf(resp.Headers))
		} else if mode.Example != nil {
			t.Errorf("GET /mifacemany: X-Mode example %v describes one handler of several", mode.Example)
		}
		if _, ok := resp.Headers["X-Extra"]; !ok {
			t.Errorf("GET /mifacemany: 200 must document extra's X-Extra, got %v", keysOf(resp.Headers))
		}
	}
	// jsonText and xmlText both answer 202 with a bare string: each media
	// type stays, a scalar body being as resolved as a named one.
	if op := opFor(out.Paths["/mifacemany"], "GET"); op != nil {
		resp, ok := op.Responses["202"]
		if !ok {
			t.Errorf("GET /mifacemany: 202 missing; have %v", keysOf(op.Responses))
		}
		for _, ct := range []string{"application/json", "application/xml"} {
			if media, ok := resp.Content[ct]; !ok || media.Schema == nil || media.Schema.Type != "string" {
				t.Errorf("GET /mifacemany: 202 must document a string under %s, got %v", ct, resp.Content)
			}
		}
	}
	// jsonLabels answers 203 with a map[string]string and jsonNote with a
	// string, both as JSON: the typed map is a resolved body, so both stay.
	if op := opFor(out.Paths["/mifacemany"], "GET"); op != nil {
		var hasMap, hasString bool
		if resp, ok := op.Responses["203"]; ok {
			if media, ok := resp.Content["application/json"]; ok && media.Schema != nil {
				for _, m := range append([]*intspec.Schema{media.Schema}, media.Schema.AnyOf...) {
					hasMap = hasMap || (m.Type == "object" && m.AdditionalProperties != nil && m.AdditionalProperties.Type == "string")
					hasString = hasString || m.Type == "string"
				}
			}
			if !hasMap || !hasString {
				t.Errorf("GET /mifacemany: 203 must document both the string-valued map and the string, got %v", resp.Content)
			}
		} else {
			t.Errorf("GET /mifacemany: 203 missing; have %v", keysOf(op.Responses))
		}
	}
	// health sets no header: a narrowed route documents none of the others'.
	if op := opFor(out.Paths["/miface"], "GET"); op != nil {
		if h := op.Responses["200"].Headers; len(h) > 0 {
			t.Errorf("GET /miface: health sets no header, got %v", keysOf(h))
		}
	}

	// The interface-typed locals render as `net/http.Handler`, which names no
	// operation: the id falls back to method and path.
	for _, path := range []string{"/miface", "/miface2", "/mifacemany"} {
		op := opFor(out.Paths[path], "GET")
		if op == nil {
			continue
		}
		if id := op.OperationID; strings.Contains(id, "net/http") || strings.Contains(id, "Handler") || strings.Contains(id, ".") {
			t.Errorf("GET %s: operationId %q is the rendered interface type", path, id)
		}
	}
}

// checkWrappedHandlerValues pins that a wrapped handler held in a variable, or
// wrapped where it is a parameter, documents what the wrapping call written in
// the registration does: the body of the handler it was given, with the
// wrapper's own responses and parameters, and no other implementer's.
func checkWrappedHandlerValues(t *testing.T, out *spec.OpenAPISpec) {
	t.Helper()
	const (
		out200 = "handler_value_shapes_Out"
		alt200 = "handler_value_shapes_Alt"
	)
	type shape struct {
		method, path string
		body         string // the one body of the 200, or "" for no 200
		status       string // the wrapper's own answer, or "" for none
		params       []string
	}
	auth, gate := []string{"X-Auth"}, []string{"X-Gate"}
	for _, want := range []shape{
		{"GET", "/mguardhealth", out200, "401", auth},
		{"GET", "/mguardother", alt200, "401", auth},
		{"GET", "/mguardheld", alt200, "401", auth},
		{"GET", "/mguardagain", out200, "401", auth},
		{"GET", "/mguardparam", out200, "401", auth},
		{"GET", "/mguardparam2", alt200, "401", auth},
		{"GET", "/mguardmaybe", alt200, "401", auth},
		{"GET", "/mguardloop", alt200, "401", auth},
		{"GET", "/mguardmethod", alt200, "401", auth},
		{"GET", "/mguardmethodheld", alt200, "401", auth},
		{"GET", "/mgate", alt200, "403", gate},
		{"GET", "/mgateheld", alt200, "403", gate},
		{"GET", "/mstrip", alt200, "", nil},
		{"GET", "/mstripheld", alt200, "", nil},
		{"POST", "/mguardpost", out200, "401", auth},
		{"GET", "/mguardunsure", "", "401", auth},
	} {
		op := opFor(out.Paths[want.path], want.method)
		if op == nil {
			t.Errorf("%s %s missing; have %v", want.method, want.path, mapPathKeys(out.Paths))
			continue
		}
		refs := responseRefTargets(out, op.Responses["200"])
		switch {
		case want.body == "" && len(refs) > 0:
			t.Errorf("%s %s: 200 documents %v, want none: what serves is not known", want.method, want.path, refs)
		case want.body != "" && (len(refs) != 1 || !strings.HasSuffix(refs[0], want.body)):
			t.Errorf("%s %s: 200 documents %v, want exactly %s", want.method, want.path, refs, want.body)
		}
		statuses := map[string]bool{}
		if want.body != "" {
			statuses["200"] = true
		}
		if want.status != "" {
			statuses[want.status] = true
		}
		if want.path == "/mguardpost" {
			statuses["400"] = true // poster's
		}
		for status := range op.Responses {
			if !statuses[status] {
				t.Errorf("%s %s: documents %s, which neither the wrapper nor its handler sends", want.method, want.path, status)
			}
			delete(statuses, status)
		}
		for status := range statuses {
			t.Errorf("%s %s: %s missing; have %v", want.method, want.path, status, keysOf(op.Responses))
		}
		var params []string
		for _, p := range op.Parameters {
			params = append(params, p.Name)
		}
		// A header the wrapper answers 401 without is the operation's
		// credential when the wrapper is written at the registration, and is
		// then documented as its security and not as a parameter (issue #373).
		for _, req := range requirementsOf(op) {
			for name := range req {
				params = append(params, out.Components.SecuritySchemes[name].Name)
			}
		}
		if !reflect.DeepEqual(params, want.params) {
			t.Errorf("%s %s: parameters %v, want %v", want.method, want.path, params, want.params)
		}
		if got := op.RequestBody != nil; got != (want.path == "/mguardpost") {
			t.Errorf("%s %s: request body documented = %v", want.method, want.path, got)
		}
	}
}

// responseRefTargets returns the components a response's content references,
// directly or as anyOf/oneOf members — defined or not, so a caller can fail on
// a member that dangles.
func responseRefTargets(out *spec.OpenAPISpec, resp intspec.Response) []string {
	const prefix = "#/components/schemas/"
	var refs []string
	add := func(s *intspec.Schema) {
		if s == nil || !strings.HasPrefix(s.Ref, prefix) {
			return
		}
		refs = append(refs, strings.TrimPrefix(s.Ref, prefix))
	}
	for _, media := range resp.Content {
		if media.Schema == nil {
			continue
		}
		add(media.Schema)
		for _, m := range media.Schema.AnyOf {
			add(m)
		}
		for _, m := range media.Schema.OneOf {
			add(m)
		}
	}
	return refs
}

func hasSuffixIn(refs []string, suffix string) bool {
	for _, r := range refs {
		if strings.HasSuffix(r, suffix) {
			return true
		}
	}
	return false
}

// responseRefsComponent reports whether the response at status has a content
// schema whose $ref names a component ending in name AND that component is
// defined.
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
