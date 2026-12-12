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

	"github.com/ehabterra/apispec/internal/spec"
)

// A responder whose body argument is BUILT from a parameter must not be read as
// forwarding that parameter (issue #659):
//
//	func (rt *R) normalize(w http.ResponseWriter, req *http.Request) {
//		p := req.URL.Path
//		http.Error(w, "bad "+p, http.StatusBadRequest)
//	}
//
// The body mentions `req`, through `p`, but it is a string the method made.
// Mapping the body role back to `req` documented *http.Request as a response
// body of every caller. Only a value the caller passes — the parameter itself,
// an alias of it, its address — is a body the call site can supply.
func TestTestdata_DerivedBodyArg(t *testing.T) {
	out := loadTestdata(t, "derived_body_arg", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)

	opOf := func(method, path string) *spec.Operation {
		t.Helper()
		item, ok := out.Paths[path]
		if !ok {
			t.Fatalf("%s missing; have %v", path, mapPathKeys(out.Paths))
		}
		op := opFor(item, method)
		if op == nil {
			t.Fatalf("%s: no %s operation", path, method)
		}
		return op
	}
	opAt := func(path string) *spec.Operation { t.Helper(); return opOf("GET", path) }
	// No response anywhere may carry the request type the message was built from.
	noRequestBody := func(path string, op *spec.Operation) {
		t.Helper()
		raw, err := json.Marshal(op.Responses)
		if err != nil {
			t.Fatalf("%s: marshal responses: %v", path, err)
		}
		if strings.Contains(string(raw), "net_http_Request") {
			t.Errorf("%s documents *http.Request as a response body — the body is a message "+
				"built from the request, not the request: %s", path, raw)
		}
	}

	// The message built with `+` is a string, so the status it rides on carries
	// text/plain string (issue #661) — not the request, and not nothing.
	wantTextBody := func(path string, op *spec.Operation, status string) {
		t.Helper()
		resp, ok := op.Responses[status]
		if !ok {
			t.Errorf("%s lost its %s; have %v", path, status, sortedStatusKeys(op))
			return
		}
		mt, ok := resp.Content["text/plain; charset=utf-8"]
		if !ok || mt.Schema == nil || mt.Schema.Type != "string" || len(resp.Content) != 1 {
			t.Errorf("%s %s content = %v, want only text/plain string", path, status, resp.Content)
		}
	}

	// The issue's shape, a method: 400 survives, the request does not appear,
	// and the pass-through responder beside it keeps the caller's type.
	normalized := opAt("/normalized")
	noRequestBody("/normalized", normalized)
	wantTextBody("/normalized", normalized, "400")
	if ref := schemaRefAt(normalized, "200"); !strings.HasSuffix(ref, "_Item") {
		t.Errorf("/normalized 200 = %q, want the Item the caller hands send(w, v)", ref)
	}

	// The function-shaped helper: no receiver, the selector written inline.
	rejected := opAt("/rejected")
	noRequestBody("/rejected", rejected)
	wantTextBody("/rejected", rejected, "400")

	// Value-preserving forwarding still maps: `out := v; Encode(&out)` is the
	// caller's Widget, and a status parameter forwarded unchanged is still the
	// caller's status.
	widgets := opAt("/widgets")
	noRequestBody("/widgets", widgets)
	if ref := schemaRefAt(widgets, "200"); !strings.HasSuffix(ref, "_Widget") {
		t.Errorf("/widgets 200 = %q, want the Widget forwarded through a local and its address", ref)
	}
	if _, ok := widgets.Responses["404"]; !ok {
		t.Errorf("/widgets lost the 404 fail(w, msg, code) forwards; have %v", sortedStatusKeys(widgets))
	}

	// `http.StatusText(code)` as the body is derived from the status parameter:
	// the status maps, the body is not the integer it was computed from.
	resp, ok := widgets.Responses["409"]
	if !ok {
		t.Fatalf("/widgets lost the 409 failCode(w, code) forwards; have %v", sortedStatusKeys(widgets))
	}
	for ct, mt := range resp.Content {
		if ct == "application/json" {
			t.Errorf("409 documents an %s body — http.Error writes text/plain", ct)
		}
		if mt.Schema != nil && mt.Schema.Type == "integer" {
			t.Errorf("409 documents an integer body (%s) — that is the status code itself", ct)
		}
	}

	// A decode destination is a value role too. `Decode(dst)` fills the
	// caller's value; `Decode(&Envelope{Data: dst})` fills an envelope the
	// method builds, and reading the caller's bare Order as the request body put
	// an Order component in the document that the envelope then displaced.
	if ref := requestRefOf(opOf("POST", "/widgets")); !strings.HasSuffix(ref, "_Widget") {
		t.Errorf("POST /widgets request = %q, want the Widget handed to bind(r, dst)", ref)
	}
	if ref := requestRefOf(opOf("POST", "/orders")); !strings.HasSuffix(ref, "_Envelope") {
		t.Errorf("POST /orders request = %q, want the Envelope bindEnvelope decodes into", ref)
	}
	for name := range out.Components.Schemas {
		if strings.HasSuffix(name, "_Order") {
			t.Errorf("component %s registered — the caller's bare value was read as the request "+
				"body of a decoder that wraps it in its own envelope", name)
		}
	}

	// A decoder method that also rejects with a message built from the request:
	// the rejection's body is declined and it has no status parameter, so it
	// adds nothing — but the decoder role it shares the method with must still
	// apply, whichever of the two calls the derivation meets first.
	for path, want := range map[string]string{"/gadgets": "_Gadget", "/parts": "_Part"} {
		op := opOf("POST", path)
		noRequestBody(path, op)
		if ref := requestRefOf(op); !strings.HasSuffix(ref, want) {
			t.Errorf("POST %s request = %q, want the %s handed to the decoder method", path, ref, want[1:])
		}
	}

	// Two layers: deny forwards to reject, which builds its message from the
	// request and forwards its status. The 403 is the caller's and nothing the
	// caller passes is the body, at either layer. The derived deny pattern
	// applies only since its declined body carries over from reject
	// (TestDeclinedBodyCarriesAcrossWrapperLayers); the walk into deny already
	// found the 403, so this guards the output while the unit test guards the
	// derivation.
	denied := opAt("/denied")
	noRequestBody("/denied", denied)
	wantTextBody("/denied", denied, "403")
	if ref := schemaRefAt(denied, "200"); !strings.HasSuffix(ref, "_Item") {
		t.Errorf("/denied 200 = %q, want the Item the caller hands send(w, v)", ref)
	}

	// A parameter the method reassigns before encoding it is not the caller's
	// value: `v = map[string]any{"data": v}` sends the map, never a bare Receipt
	// (issue #662). The derived sendWrapped pattern declines (the unit cases in
	// TestParamIndexValueIndexOf pin that), and so does the walk from Encode's
	// v to the caller's argument; v is then resolved in the method's own scope.
	// A general object is the honest answer there, a Receipt is not.
	jsonSchemaAt := func(path string, op *spec.Operation, status string) *spec.Schema {
		t.Helper()
		resp, ok := op.Responses[status]
		if !ok {
			t.Fatalf("%s lost its %s; have %v", path, status, sortedStatusKeys(op))
		}
		mt, ok := resp.Content["application/json"]
		if !ok || mt.Schema == nil {
			t.Fatalf("%s %s has no JSON schema; content = %v", path, status, resp.Content)
		}
		return mt.Schema
	}
	wantObject := func(what string, sc *spec.Schema, notType string) {
		t.Helper()
		if sc.Ref != "" || sc.Type != "object" {
			t.Errorf("%s = {$ref: %q, type: %q}, want an object — not the caller's %s handed to a "+
				"parameter the method overwrites", what, sc.Ref, sc.Type, notType)
		}
	}
	noComponent := func(suffix, why string) {
		t.Helper()
		for name := range out.Components.Schemas {
			if strings.HasSuffix(name, suffix) {
				t.Errorf("component %s registered — %s", name, why)
			}
		}
	}
	wantObject("/receipts 200", jsonSchemaAt("/receipts", opAt("/receipts"), "200"), "Receipt")
	noComponent("_Receipt", "the caller's bare value was read as the body of a helper that wraps it")

	// The same hole on the request side: `dst = &Envelope{Data: dst};
	// Decode(dst)` fills the envelope, not the caller's Shipment.
	shipments := opOf("POST", "/shipments")
	if shipments.RequestBody == nil {
		t.Fatalf("POST /shipments lost its request body")
	}
	if mt, ok := shipments.RequestBody.Content["application/json"]; !ok || mt.Schema == nil {
		t.Errorf("POST /shipments request has no JSON schema: %v", shipments.RequestBody.Content)
	} else {
		wantObject("POST /shipments request", mt.Schema, "Shipment")
	}
	noComponent("_Shipment", "the caller's bare value was read as the request body of a decoder "+
		"that reassigns its destination")

	// A conditional default (`if v == nil { v = []Coupon{} }`) leaves the
	// caller's Ticket as one of two candidates. Claiming it alone is a guess,
	// and the default alone is no better: the parameter's own general type is
	// what is left.
	defaulted := jsonSchemaAt("/defaulted", opAt("/defaulted"), "200")
	wantObject("/defaulted 200", defaulted, "Ticket")
	if defaulted.Items != nil {
		t.Errorf("/defaulted 200 documents the default's array as if certain: %+v", defaulted)
	}

	// Handing the parameter back to itself through a local (`out := v; v =
	// out`) is no overwrite: the body is still the caller's Ticket.
	if ref := schemaRefAt(opAt("/aliased"), "200"); !strings.HasSuffix(ref, "_Ticket") {
		t.Errorf("/aliased 200 = %q, want the Ticket sendAliased hands back to its own parameter", ref)
	}

	// Only a write to the parameter that can reach the call counts. A local
	// declared under v's name in an inner block is another variable, and a
	// write below the Encode never runs before it: both bodies are still the
	// caller's. Below the call inside the loop the call is in, the write runs
	// before every pass but the first, so the caller's Token is no longer
	// certain.
	for path, want := range map[string]string{"/ledgers": "_Ledger", "/badges": "_Badge"} {
		if ref := schemaRefAt(opAt(path), "200"); !strings.HasSuffix(ref, want) {
			t.Errorf("%s 200 = %q, want the %s the caller hands a helper that never overwrites it "+
				"before encoding", path, ref, want[1:])
		}
	}
	wantObject("/tokens 200", jsonSchemaAt("/tokens", opAt("/tokens"), "200"), "Token")
	noComponent("_Token", "a write the loop carries back to the call was read as unreachable")

	// The other way round: the Encode reads the shadow, `v := map{"data": v}`,
	// so the caller's binding of the parameter v says nothing about it. The
	// body is the map, never the caller's bare Beta.
	betas := jsonSchemaAt("/betas", opAt("/betas"), "200")
	wantObject("/betas 200", betas, "Beta")
	noComponent("_Beta", "the caller's argument was bound to a local that only shares the parameter's name")

	// A detour through a local counts only for what reaches it. `out` set from
	// a shadow of v (`{ v := map{"data": v}; out = v }; v = out`) hands on the
	// map, not the caller's Pass; a write to `out` below the Encode never
	// reaches `v = out`, so the caller's Stamp is still the body.
	wantObject("/passes 200", jsonSchemaAt("/passes", opAt("/passes"), "200"), "Pass")
	noComponent("_Pass", "a local set from a shadow of the parameter was read as the parameter")
	if ref := schemaRefAt(opAt("/stamps"), "200"); !strings.HasSuffix(ref, "_Stamp") {
		t.Errorf("/stamps 200 = %q, want the Stamp a later write to the alias does not change", ref)
	}

	// An interface-typed parameter wrapped on one branch is the caller's Parcel
	// OR the Wrapper. Neither the assignment in the helper nor the caller's
	// binding may narrow it alone; the declared Payload is what is left. On
	// every path, the Wrapper is the body.
	for _, path := range []string{"/parcels", "/boxes"} {
		if ref := schemaRefAt(opAt(path), "200"); !strings.HasSuffix(ref, "_Payload") {
			t.Errorf("%s 200 = %q, want the declared Payload — the parameter is wrapped on one "+
				"branch only", path, ref)
		}
	}
	if ref := schemaRefAt(opAt("/wrappers"), "200"); !strings.HasSuffix(ref, "_Wrapper") {
		t.Errorf("/wrappers 200 = %q, want the Wrapper alwaysWrap assigns on every path", ref)
	}

	// The incoming value still reaches the use when a saved copy may be put
	// back after the wrap, when the wrap is a loop's post statement (it runs
	// after the first pass), or when it is a select receive (it runs on its arm
	// only). Restored before an unconditional wrap, or wrapped before the loop,
	// the Wrapper stays the body.
	for _, path := range []string{"/crates", "/pallets", "/bins"} {
		if ref := schemaRefAt(opAt(path), "200"); !strings.HasSuffix(ref, "_Payload") {
			t.Errorf("%s 200 = %q, want the declared Payload — the caller's Parcel can still "+
				"reach the encode", path, ref)
		}
	}
	for _, path := range []string{"/lids", "/coils"} {
		if ref := schemaRefAt(opAt(path), "200"); !strings.HasSuffix(ref, "_Wrapper") {
			t.Errorf("%s 200 = %q, want the Wrapper written on every path to the encode", path, ref)
		}
	}

	// A local of the alias's name declared in a block the hand-back is not in
	// is another variable: the body is still the caller's Tag. A write to the
	// alias itself in that block, or a hand-back from the block's own local,
	// is not the caller's value.
	if ref := schemaRefAt(opAt("/tags"), "200"); !strings.HasSuffix(ref, "_Tag") {
		t.Errorf("/tags 200 = %q, want the Tag a sibling block's same-named local does not change", ref)
	}
	wantObject("/seals 200", jsonSchemaAt("/seals", opAt("/seals"), "200"), "Seal")
	noComponent("_Seal", "an alias rewritten in a block was read as the parameter")
	wantObject("/chips 200", jsonSchemaAt("/chips", opAt("/chips"), "200"), "Chip")
	noComponent("_Chip", "a block's own local was read as the outer alias")

	// Only the callee's assignments decide: the caller's own `v := Voucher{}`
	// shares send's parameter name, and send never overwrites its v.
	if ref := schemaRefAt(opAt("/vouchers"), "200"); !strings.HasSuffix(ref, "_Voucher") {
		t.Errorf("/vouchers 200 = %q, want the Voucher the caller's same-named local holds", ref)
	}
}
