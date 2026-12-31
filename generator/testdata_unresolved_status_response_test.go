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
	"maps"
	"slices"
	"strings"
	"testing"

	intspec "github.com/ehabterra/apispec/internal/spec"
	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_UnresolvedStatusResponse pins a status write whose value cannot
// be read (issue #828). A proxy's `WriteHeader(resp.StatusCode)`, `io.Copy(w,
// resp.Body)` writes no body a pattern sees, so the write was forgotten: /proxy
// documented its 502 alone, /bare "no response found", and /declared a 200 the
// handler never states.
func TestTestdata_UnresolvedStatusResponse(t *testing.T) {
	out := loadTestdata(t, "unresolved_status_response", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)

	checkUndetermined(t, out, map[string]map[string]string{
		"GET /proxy":       {"502": "application/json=ErrorResp", "default": ""},
		"GET /bare":        {"default": ""},
		"GET /status-only": {"default": ""},
		"GET /closure":     {"502": "", "default": ""},
		"GET /headed":      {"default": ""},
		// The declaration goes with the status written after it, and the one
		// it overrides is sent under none.
		"GET /declared":   {"default": "text/csv=binary"},
		"GET /overridden": {"default": "text/csv=binary"},
		// A body documents the write: one default, its schema alone.
		"GET /typed": {"default": "application/json=Item"},
		"GET /raw":   {"default": "application/json="},
		// Beside a status that is read too, though its schema is unknown: the
		// handler answers there.
		"GET /raw-beside-502":        {"502": "application/json=ErrorResp", "default": "application/json="},
		"GET /raw-beside-502-headed": {"502": "application/json=ErrorResp", "default": "application/json="},
		"GET /raw-helper-beside-502": {"502": "", "default": "application/json="},
		// Unchanged: a body already documented under a status that is read.
		"GET /same-beside-502": {"502": "application/json=ErrorResp"},
		// Negative: neither the status nor the bytes are the response's.
		"GET /raw-recorder-beside-502": {"204": "", "502": ""},
		// Nor does what a recorder was sent document the status the response was:
		// that one went out with no body, unless one was written to it too.
		"GET /status-beside-recorder":          {"502": "application/json=ErrorResp", "default": ""},
		"GET /status-beside-recorder-helper":   {"502": "", "default": ""},
		"GET /status-beside-recorder-declared": {"502": "", "default": "text/csv=binary"},
		"GET /raw-beside-recorder":             {"502": "", "default": "application/json="},
		"GET /typed-in-helper":                 {"default": "application/json=Item"},
		"GET /typed-arm":                       {"default": "application/json=Item"},
		// The write one call down, alone, beside another helper's 502, and
		// under a declaration made here.
		"GET /helper":          {"default": ""},
		"GET /helper-both":     {"502": "application/json=ErrorResp", "default": ""},
		"GET /declared-helper": {"default": "text/csv=binary"},
		// Exclusive arms: one default, under each arm's media type.
		"GET /arms":          {"default": ""},
		"GET /declared-arms": {"default": "application/pdf=binary,text/csv=binary"},
		"GET /const-arm":     {"204": "", "default": ""},
		// The media type two arms share keeps the typed body, and does not take
		// the third arm's with it.
		"GET /typed-declared-arms": {"default": "application/pdf=binary,text/csv=Item"},
		// Nor is an arm's header lost with the arm it is folded into (below).
		"GET /headed-arms":     {"default": "application/json=Item,text/csv=binary"},
		"GET /headed-bare-arm": {"default": "application/json=Item"},
		// A method split keeps the write on the verb that makes it.
		"GET /by-method":  {"default": ""},
		"POST /by-method": {"201": "application/json=Item"},

		// Unchanged: a status that is read, and a stream with neither a status
		// nor a media type, which nothing documents.
		"GET /const-status": {"202": ""},
		"GET /stream-only":  {"default": "application/json=object"},
		// Negative: the declaration's arm returns before the write, so its 200
		// is sent.
		"GET /early-declared": {"200": "text/csv=binary", "default": ""},
		// Negative: not the response's writer.
		"GET /recorder":        {"200": "application/json=Item"},
		"GET /recorder-helper": {"204": ""},
		// A renderer writes the status only when its io.Writer is a response.
		"GET /rendered": {"default": ""},
		"GET /buffered": {"204": ""},
		// A writer read off a field is not provably another's.
		"GET /held":       {"default": ""},
		"GET /held-local": {"default": ""},
		"GET /counted":    {"200": "application/json=Item"},
		// Nor is one wrapped, however the wrapper came by it.
		"GET /held-wrapped":     {"default": ""},
		"GET /held-built":       {"default": ""},
		"GET /wrapped-later":    {"default": ""},
		"GET /wrapped-var":      {"default": ""},
		"GET /wrapped-captured": {"default": ""},
		"GET /wrapped-alias":    {"default": ""},
		"GET /wrapped-inside":   {"default": ""},
		"GET /wrapped-stored":   {"default": ""},
		"GET /wrapped-replaced": {"default": ""},
		// A helper, or a method of its own, can hand it over.
		"GET /wrapped-attached":      {"default": ""},
		"GET /wrapped-attached-deep": {"default": ""},
		"GET /wrapped-through":       {"default": ""},
		"GET /wrapped-reset":         {"default": ""},
		"GET /wrapped-unseen":        {"default": ""},
		// So can one given the wrapper by value, or an interface it satisfies.
		"GET /wrapped-value":            {"default": ""},
		"GET /wrapped-value-reset":      {"default": ""},
		"GET /wrapped-embedded":         {"default": ""},
		"GET /wrapped-embedded-reset":   {"default": ""},
		"GET /wrapped-interface":        {"default": ""},
		"GET /wrapped-interface-var":    {"default": ""},
		"GET /wrapped-inline-interface": {"default": ""},
		// Negative: a wrapped recorder is still no response.
		"GET /recorder-value":     {"204": ""},
		"GET /recorder-interface": {"204": ""},
		"GET /recorder-replayed":  {"202": ""},
		"GET /recorder-through":   {"204": ""},
		"GET /recorder-attached":  {"204": ""},
		"GET /recorder-counted":   {"204": ""},
		"GET /recorder-wrapped":   {"204": ""},
		"GET /recorder-alias":     {"204": ""},
		"GET /recorder-stored":    {"204": ""},
		// What a recorder was sent does not answer for the response. The 200 of
		// the second is the recorder's: current behaviour, not the goal. Remove
		// it here once a body written to a recorder is recognised.
		"GET /recorder-first":         {"default": ""},
		"GET /recorder-written-first": {"200": "text/plain; charset=utf-8=binary", "default": ""},
		// Nor is it the handler's own response, which a write one call down is
		// measured against.
		"GET /recorder-then-helper": {"202": "", "default": ""},
		// Nor does it close the response's headers, as a status sent to the
		// response does. The first 202 is the recorder's, as the two above are.
		"GET /recorder-then-declared": {"202": "", "default": "text/csv=binary"},
		"GET /sent-then-declared":     {"202": ""},
		// How a responder was built says nothing of the writer it is handed.
		"GET /responded": {"default": ""},
		// Negative: the body already went out.
		"GET /late": {"200": "application/json=Item"},
		// Negative: deeper than the handler's own responses. The relay of
		// /inline-fail-helper really is sent, and is the price of the rule: the
		// same shape is every error path of a service whose handlers share a
		// responder.
		"GET /deeper":             {"200": "application/json=Item"},
		"GET /inline-fail-helper": {"502": ""},
		// A declaration the deeper write sends still leaves the 200.
		"GET /inline-fail-declared": {"502": "", "default": "text/csv=binary"},
	})

	// The headers of each default, and the example of each: none where two arms
	// set different values.
	for path, want := range map[string]map[string]any{
		"/headed":                 {"X-Proxied": "1"},
		"/raw-beside-502-headed":  {"X-Proxied": "1"},
		"/status-beside-recorder": {"X-Proxied": "1"},
		"/headed-arms":            {"X-Proxied": "1", "X-Source": nil},
		"/headed-bare-arm":        {"X-Proxied": "1"},
		"/recorder-then-declared": {"X-Proxied": "1"},
	} {
		got := map[string]any{}
		for name, h := range out.Paths[path].Get.Responses["default"].Headers {
			got[name] = h.Example
		}
		if !maps.Equal(got, want) {
			t.Errorf("%s: default headers = %v, want %v", path, got, want)
		}
	}
	if h := out.Paths["/sent-then-declared"].Get.Responses["202"].Headers; len(h) != 0 {
		t.Errorf("/sent-then-declared: headers set after the status are never sent, got %v", h)
	}
	if d := out.Paths["/proxy"].Get.Responses["default"].Description; d != "Status code could not be determined" {
		t.Errorf("/proxy: default description = %q", d)
	}
}

// TestTestdata_UnresolvedStatusResponseGin is the same on gin, whose c.Status
// records the status and leaves the headers open.
func TestTestdata_UnresolvedStatusResponseGin(t *testing.T) {
	out := loadTestdata(t, "unresolved_status_response_gin", spec.DefaultGinConfig())
	noDanglingRefs(t, out)

	checkUndetermined(t, out, map[string]map[string]string{
		"GET /proxy":          {"502": "application/json=ErrorResp", "default": ""},
		"GET /writer":         {"default": ""},
		"GET /raw-beside-502": {"502": "application/json=ErrorResp", "default": "application/json="},
		"GET /status-only":    {"default": ""},
		"GET /declared":       {"default": "text/csv=binary"},
		"GET /helper":         {"default": ""},
		"GET /typed":          {"default": "application/json=Item"},
		// An application's context, and its own writer around gin's.
		"GET /wrapped-literal": {"502": "application/json=ErrorResp", "default": ""},
		"GET /wrapped-built":   {"default": ""},
		"GET /wrapped-passed":  {"default": ""},
		"GET /writer-literal":  {"default": ""},
		"GET /writer-built":    {"default": ""},
		"GET /writer-passed":   {"default": ""},
		"GET /writer-used":     {"default": ""},
		// Negative: not the response's writer.
		"GET /recorder": {"204": ""},
		// Nor does a status sent to one replace the context's. The 202 is the
		// recorder's: current behaviour, as on net/http.
		"GET /recorder-after": {"202": "", "default": ""},
		// Unchanged.
		"GET /const-status": {"202": ""},
		// Negative: the call that passes the unreadable status sends a body too,
		// so it is no bare status.
		"GET /spread": {"200": "application/json=Item"},
		// Negative: the renderer after it replaces the recorded status.
		"GET /replaced": {"200": "application/json=Item"},
	})
}

// TestGinStatusReplacedInBranches checks which paths can still send the
// status recorded before a conditional (#848).
func TestGinStatusReplacedInBranches(t *testing.T) {
	const record = `c.Status(len(c.Request.URL.Path)); `
	const item = "application/json=Item"
	both := map[string]string{"200": item, "201": item}
	withDefault := map[string]string{"200": item, "201": item, "default": ""}
	partial := map[string]string{"200": item, "default": ""}
	var src, routes strings.Builder
	src.WriteString(`package main
import (
	"net/http"
	"net/http/httptest"
	"github.com/gin-gonic/gin"
)
type Item struct{ ID string }
`)
	want := map[string]map[string]string{}
	for i, tc := range []struct {
		path string
		body string
		want map[string]string
	}{
		{"/both", record + `if a { c.JSON(200, Item{}) } else { c.JSON(201, Item{}) }`, both},
		{"/chain", record + `if a { c.JSON(200, Item{}) } else if b { c.JSON(201, Item{}) } else { c.JSON(202, Item{}) }`, map[string]string{"200": item, "201": item, "202": item}},
		{"/switch", record + `switch { case a: c.JSON(200, Item{}); default: c.JSON(201, Item{}) }`, both},
		{"/nested", record + `if a { if b { c.JSON(200, Item{}) } else { c.JSON(201, Item{}) } } else { c.JSON(200, Item{}) }`, both},
		{"/answered", record + `if a { c.JSON(200, Item{}); return } else { c.JSON(201, Item{}) }`, both},
		{"/inside", `if b { c.Status(len(c.Request.URL.Path)) }; if a { c.JSON(200, Item{}) } else { c.JSON(201, Item{}) }`, both},
		{"/inside-return", `if b { c.Status(len(c.Request.URL.Path)); return }; if a { c.JSON(200, Item{}) } else { c.JSON(201, Item{}) }`, withDefault},
		{"/inside-exit", `if b { c.Status(len(c.Request.URL.Path)); if a { return } }; c.JSON(200, Item{})`, partial},
		{"/fallthrough", record + `switch { case a: fallthrough; case b: c.JSON(200, Item{}); default: c.JSON(201, Item{}) }`, both},
		{"/no-else", record + `if a { c.JSON(200, Item{}) }`, partial},
		{"/no-default", record + `switch { case a: c.JSON(200, Item{}) }`, partial},
		{"/return", record + `if a { c.JSON(200, Item{}) } else { return }`, partial},
		{"/early", record + `if a { if b { return }; c.JSON(200, Item{}) } else { c.JSON(201, Item{}) }`, withDefault},
		{"/branch", record + `if a { if b { c.JSON(200, Item{}) } } else { c.JSON(201, Item{}) }`, withDefault},
		{"/silent", record + `if a { c.JSON(200, Item{}) } else if b {} else { c.JSON(201, Item{}) }`, withDefault},
		{"/skipped", record + `if a { if b { c.JSON(200, Item{}) } else { c.JSON(201, Item{}) } }`, withDefault},
		{"/exit", record + `if b { return }; if a { c.JSON(200, Item{}) } else { c.JSON(201, Item{}) }`, withDefault},
		{"/jump", record + `if b { goto end }; if a { c.JSON(200, Item{}) } else { c.JSON(201, Item{}) }; end: return`, withDefault},
		{"/recorder", record + `var w http.ResponseWriter = httptest.NewRecorder(); if a { w.WriteHeader(202) } else { c.JSON(200, Item{}) }`, map[string]string{"200": item, "202": "", "default": ""}},
		{"/literal", record + `if a { _ = func() { c.JSON(201, Item{}) } } else { c.JSON(200, Item{}) }`, partial},
		{"/defer", record + `if a { defer c.JSON(201, Item{}) } else { c.JSON(200, Item{}) }`, both},
		{"/early-defer", record + `if b { return }; defer c.JSON(200, Item{})`, partial},
		{"/only-defer", record + `defer c.JSON(200, Item{})`, map[string]string{"200": item}},
		{"/loop", record + `if a { for b { c.JSON(201, Item{}); break } } else { c.JSON(200, Item{}) }`, withDefault},
	} {
		fmt.Fprintf(&src, `func handle%d(c *gin.Context) {
	a, b := c.Query("a") != "", c.Query("b") != ""
	_, _ = a, b
	%s
}
`, i, tc.body)
		fmt.Fprintf(&routes, "r.GET(%q, handle%d)\n", tc.path, i)
		want["GET "+tc.path] = tc.want
	}
	// A handler written where it is registered.
	fmt.Fprintf(&routes, "r.GET(\"/closure\", func(c *gin.Context) { %sif c.Query(\"a\") != \"\" { c.JSON(200, Item{}) } else { c.JSON(201, Item{}) } })\n", record)
	want["GET /closure"] = both
	fmt.Fprintf(&src, "func main() { r := gin.New()\n%s_ = r.Run()\n}", routes.String())
	out := generateSource(t, "unresolved_status_response_gin", src.String(), spec.DefaultGinConfig())
	noDanglingRefs(t, out)
	checkUndetermined(t, out, want)
}

// TestFiberStatusReplacedInBranches checks that a body with no status of its
// own does not replace the recorded one: fiber's c.JSON sends it (#848).
func TestFiberStatusReplacedInBranches(t *testing.T) {
	out := generateSource(t, "unresolved_status_response_fiber", `package main
import "github.com/gofiber/fiber/v2"
type Item struct{ ID string }
func own(c *fiber.Ctx) error {
	c.Status(len(c.Path()))
	if c.Query("a") != "" { return c.Status(200).JSON(Item{}) } else { return c.Status(201).JSON(Item{}) }
}
func inherited(c *fiber.Ctx) error {
	c.Status(202)
	if c.Query("b") != "" { c.Status(len(c.Path())) }
	if c.Query("a") != "" { return c.JSON(Item{}) } else { return c.Status(201).JSON(Item{}) }
}
func main() { r := fiber.New(); r.Get("/own", own); r.Get("/inherited", inherited); _ = r.Listen(":1") }`, spec.DefaultFiberConfig())
	for path, want := range map[string]bool{"/own": false, "/inherited": true} {
		if _, got := out.Paths[path].Get.Responses["default"]; got != want {
			t.Errorf("%s: default listed = %v, want %v", path, got, want)
		}
	}
}

// TestTestdata_UnresolvedStatusResponseEcho covers echo, where c.NoContent
// commits the status at once and c.Response() is the writer.
func TestTestdata_UnresolvedStatusResponseEcho(t *testing.T) {
	out := loadTestdata(t, "unresolved_status_response_echo", spec.DefaultEchoConfig())
	noDanglingRefs(t, out)

	checkUndetermined(t, out, map[string]map[string]string{
		"GET /proxy":    {"502": "application/json=ErrorResp", "default": ""},
		"GET /declared": {"default": "text/csv=binary"},
		// An application's context, and a writer wrapped around echo's.
		"GET /wrapped-literal": {"502": "application/json=ErrorResp", "default": ""},
		"GET /wrapped-built":   {"default": ""},
		"GET /wrapped-passed":  {"default": ""},
		"GET /writer-wrapped":  {"default": ""},
		// Unchanged.
		"GET /wrapped-const": {"202": ""},
		// Negative: not the response's writer.
		"GET /recorder": {"204": ""},
	})
}

// TestTestdata_UnresolvedStatusResponseFiber covers fiber, whose c.Status heads
// the body rendered in the same expression.
func TestTestdata_UnresolvedStatusResponseFiber(t *testing.T) {
	out := loadTestdata(t, "unresolved_status_response_fiber", spec.DefaultFiberConfig())
	noDanglingRefs(t, out)

	checkUndetermined(t, out, map[string]map[string]string{
		"GET /proxy":    {"502": "application/json=ErrorResp", "default": ""},
		"GET /declared": {"default": "text/csv=binary"},
		// Unchanged: the body documents the write.
		"GET /send-status": {"default": "text/plain; charset=utf-8=string"},
		"GET /chained":     {"default": "application/json=Item"},
		"GET /typed":       {"default": "application/json=Item"},
	})
}

// checkUndetermined compares every operation's responses with want: status ->
// its media types and what each schema names, "" for a response with no content.
func checkUndetermined(t *testing.T, out *spec.OpenAPISpec, want map[string]map[string]string) {
	t.Helper()
	ops := map[string]*intspec.Operation{}
	for path, item := range out.Paths {
		if item.Get != nil {
			ops["GET "+path] = item.Get
		}
		if item.Post != nil {
			ops["POST "+path] = item.Post
		}
	}
	for _, name := range slices.Sorted(maps.Keys(ops)) {
		if _, ok := want[name]; !ok {
			t.Errorf("%s is documented and not expected", name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(want)) {
		op := ops[name]
		if op == nil {
			t.Errorf("%s is not documented", name)
			continue
		}
		got := map[string]string{}
		for status, resp := range op.Responses {
			var media []string
			for _, ct := range slices.Sorted(maps.Keys(resp.Content)) {
				media = append(media, ct+"="+schemaLabel(resp.Content[ct].Schema))
			}
			got[status] = strings.Join(media, ",")
		}
		if !maps.Equal(got, want[name]) {
			t.Errorf("%s: responses = %v, want %v", name, got, want[name])
		}
	}
}

// schemaLabel names a schema: its component, else its format or type.
func schemaLabel(s *intspec.Schema) string {
	switch {
	case s == nil:
		return "nil"
	case s.Ref != "":
		ref := s.Ref[strings.LastIndexAny(s.Ref, "/.")+1:]
		return ref[strings.LastIndex(ref, "_")+1:]
	case s.Format != "":
		return s.Format
	}
	return s.Type
}
