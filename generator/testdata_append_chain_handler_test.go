// Copyright 2026 Ehab Terra
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package generator

import (
	"slices"
	"testing"

	intspec "github.com/ehabterra/apispec/internal/spec"
	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_AppendChainHandler covers issue #868: a helper that builds its
// handler chain in a slice and spreads it into a registrar that takes the
// handler last. The operation is the endpoint's, the last element's; a caller
// that passes no middleware keeps its route, and a chain nothing shows the end
// of claims no handler. The summary is what tells the endpoint from a
// middleware: the request and response follow the whole chain.
func TestTestdata_AppendChainHandler(t *testing.T) {
	const (
		create = "create makes an item."
		auth   = "auth is the middleware."
		last   = "last ends a chain in its caller's stead."
		ping   = "Ping answers with no body."
	)
	assertSummaries := func(t *testing.T, out *spec.OpenAPISpec, bodies helperRoutes, summaries map[string][]string) map[string]*intspec.Operation {
		t.Helper()
		ops := assertHelperRoutes(t, out, bodies)
		described := 0
		for want, routes := range summaries {
			for _, route := range routes {
				described++
				if want == "" && bodies[route] == ">" {
					assertUndescribed(t, ops, route)
				}
				if op := ops[route]; op != nil && op.Summary != want {
					t.Errorf("%s is described as %q, want %q", route, op.Summary, want)
				}
			}
		}
		if described != len(bodies) {
			t.Errorf("%d of %d routes have their summary pinned", described, len(bodies))
		}
		return ops
	}

	t.Run("gin", func(t *testing.T) {
		out := loadTestdata(t, "append_chain_handler_gin", spec.DefaultGinConfig())
		bodies := helperRoutes{}
		summaries := map[string][]string{
			create: {
				"POST /held/create",
				// The caller's handler goes last, with middleware or without.
				"POST /single", "POST /single/alone",
				"POST /both", "PUT /both", "POST /both/alone", "PUT /both/alone",
				"POST /inline", "POST /inline/alone", "POST /inline-both", "PUT /inline-both",
				"POST /declared", "POST /behind-auth", "POST /literal", "POST /steps",
				"POST /optional", "POST /self",
				// Both paths write the chain out and end it with the same handler.
				"POST /guarded", "POST /guarded/alone", "POST /either-way", "PUT /either-way",
				"POST /plain/guarded", "POST /plain/guarded/alone", "POST /plain/either-way",
				"POST /grown", // registered before the chain grew
				// Replaced after it is registered, or where it is not.
				"POST /afterwards", "POST /plain/afterwards", "POST /otherwise", "POST /plain/otherwise",
				// Passed to a function that only reads it.
				"POST /counting", "POST /plain/counting",
				// The caller's chain does.
				"POST /chain", "POST /chain-both", "PUT /chain-both",
				"POST /onward", "PUT /onward", "POST /adapted", "POST /closed",
				"POST /shifted/more", "POST /plain/shifted/more", "POST /every-verb",
				// So does one passed on, on both paths or as another type.
				"POST /guarded-on", "POST /plain/guarded-on", "POST /converted", "POST /plain/converted",
				"POST /behind-on", // read as a conversion of the chain, which a method's is
				// No middleware follows the handler.
				"POST /first/alone", "POST /first-apart/alone", "POST /plain/first/alone",
				"POST /shifted", "POST /plain/shifted", // the one passed is dropped
				// Nor does any where it is passed an empty slice.
				"POST /first/none", "POST /plain/first/none", "POST /first/cut", "POST /plain/first/cut",
				"POST /through/alone", "POST /plain/through/alone",
				"POST /led", "POST /plain/led",
				"POST /emptied/alone", "POST /plain/emptied/alone",
				"POST /emptied-after/alone", "POST /plain/emptied-after/alone",
				// From another package.
				"POST /kit/add", "POST /kit/add/alone", "POST /kit/add-both", "PUT /kit/add-both",
				"POST /kit/plain", "POST /kit/plain/alone",
				// Passed on as a plain slice, as gin's own handle takes it.
				"POST /sliced", "POST /sliced-chain", "POST /handled", "POST /sliced-guarded",
				"POST /sliced-appended", "POST /sliced-local", "POST /sliced-listed", "POST /sliced-direct",
				"POST /plain/sliced", "POST /plain/handled", "POST /plain/sliced-guarded",
				"POST /plain/sliced-appended", "POST /plain/sliced-local", "POST /plain/sliced-listed",
				"POST /plain/sliced-direct", "POST /listed", "POST /passed-slice", "POST /plain/passed-slice",
				// Plain functions, and main itself.
				"POST /plain/single", "POST /plain/single/alone", "POST /plain/inline",
				"POST /plain/literal", "POST /plain/steps", "POST /plain/chain", "POST /main",
			},
			// The middleware follows the handler, so it is what gin ends with.
			// So is the helper's own, for a caller that passes nothing after it.
			auth: {
				"POST /first", "POST /first-apart", "POST /plain/first",
				"POST /chain/alone", "POST /plain/chain/alone",
				"POST /through", "POST /plain/through", "POST /led/alone", "POST /plain/led/alone",
			},
			last: {
				"PUT /grown", "POST /over", "POST /plain/over", "POST /overwritten", "POST /plain/overwritten",
				"POST /instead", "POST /plain/instead", "POST /behind", "POST /plain/behind",
			},
			ping: {"POST /pinged"},
			"": {
				"POST /held/alone",
				"POST /branch", "POST /plain/branch", "POST /replaced", "POST /mapped",
				"POST /called", "POST /patched", "POST /shadowed",
				"POST /ordered", "POST /rewritten", "POST /capped", "POST /counted",
				"POST /aliased", "POST /plain/aliased", "POST /handed-on", "POST /plain/handed-on",
				// Changed by way of something else.
				"POST /reused", "POST /plain/reused", "POST /underneath", "POST /plain/underneath",
				"POST /pointed-at", "POST /plain/pointed-at", "POST /swapped", "POST /plain/swapped",
				"POST /enclosed", "PUT /afterwards", "PUT /plain/afterwards",
				"POST /extended", "POST /plain/extended", "POST /past-end", "POST /plain/past-end",
				"POST /cleared", "POST /plain/cleared", "POST /unsure", "POST /plain/unsure",
				"POST /altered", "POST /plain/altered", "POST /roomier", "POST /plain/roomier",
				"POST /refilled", "POST /plain/refilled", "POST /emptied", "POST /plain/emptied",
				// The caller's, in another order, or not up to the last.
				"POST /reversed", "POST /prepended",
				"POST /first-only", "POST /plain/first-only", "POST /cramped", "POST /plain/cramped",
				"POST /fewer", "POST /plain/fewer", "POST /midway", "POST /plain/midway",
				"POST /all-but", "POST /plain/all-but",
				"POST /plain/every-verb", // a plain function's conversion is not read
				// Ends with the middleware passed on, or with create.
				"POST /first/maybe", "POST /plain/first/maybe",
				// Passed on with an end that is not known: not the first one passed.
				"POST /closed-on", "POST /plain/closed-on", "POST /closed-on/first", "POST /plain/closed-on/first",
				"POST /converted-on", "POST /plain/converted-on", "POST /plain/behind-on",
				"POST /emptied-on", "POST /plain/emptied-on", "POST /emptied-after", "POST /plain/emptied-after",
				"POST /sliced-maybe", "POST /plain/sliced-maybe",
				// Stored in where the chain is passed on, or carried a turn late.
				"POST /sliced-patched", "POST /plain/sliced-patched", "POST /refilled-own", "POST /plain/refilled-own",
				"POST /handed-any", "POST /plain/handed-any", "POST /carried", "POST /plain/carried",
				// What makes the chain is not the handler.
				"POST /factory", "POST /plain/factory", "POST /factory-cut", "POST /plain/factory-cut",
				// Cut from what is not followed: the path must still be there.
				"POST /array", "POST /front", "POST /rest", "POST /passed-array",
				"POST /passed-pointer", "POST /grouped", "POST /pointed",
				"POST /plain/array", "POST /plain/front", "POST /plain/rest", "POST /plain/passed-array",
				"POST /plain/passed-pointer", "POST /plain/grouped", "POST /plain/pointed",
			},
		}
		for _, route := range summaries[create] {
			bodies[route] = "In>Item"
		}
		for _, route := range summaries[auth] {
			bodies[route] = ""
		}
		for _, summary := range []string{last, ping, ""} {
			for _, route := range summaries[summary] {
				bodies[route] = ">" // nothing of create's
			}
		}
		// These calls list create, which is in the chain whether it ends it or not.
		bodies["POST /first/maybe"] = "In>Item"
		bodies["POST /refilled"] = "In>Item"
		bodies["POST /refilled-own"] = "In>Item"
		bodies["POST /emptied-after"] = "In>Item"
		ops := assertSummaries(t, out, bodies, summaries)

		// guard answers 401, and only as the handler is that all a route
		// answers: one that lists it before create answers both, and one with
		// no known handler neither.
		for _, route := range slices.Concat(summaries[create], summaries[""]) {
			op := ops[route]
			if op == nil {
				continue
			}
			_, turnedAway := op.Responses["401"]
			_, created := op.Responses["200"]
			if turnedAway && !created {
				t.Errorf("%s answers guard's 401 without create's 200", route)
			}
		}
	})

	t.Run("fiber", func(t *testing.T) {
		out := loadTestdata(t, "append_chain_handler_fiber", spec.DefaultFiberConfig())
		assertSummaries(t, out, helperRoutes{
			"POST /single": "In>Item", "POST /single/alone": "In>Item",
			"POST /both": "In>Item", "PUT /both": "In>Item",
			"POST /plain": "In>Item",
		}, map[string][]string{create: {
			"POST /single", "POST /single/alone", "POST /both", "PUT /both", "POST /plain",
		}})
	})
}
