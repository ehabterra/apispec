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
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_ChainedRegistration guards issue #871: where a registration
// returns the router, each call chained on it is a route of its own, with its
// own handler's bodies.
func TestTestdata_ChainedRegistration(t *testing.T) {
	const (
		get    = "200 Item"
		del    = "204"
		create = "In: 201 Item, 400"
		orders = "202 Order"
		file   = "200, 404"
	)
	for _, tc := range []struct {
		fixture string
		config  *spec.APISpecConfig
		want    map[string]string
	}{
		{"fiber_chained_registration", spec.DefaultFiberConfig(), map[string]string{
			"GET /two/x": get, "DELETE /two/y": del,
			"GET /same": get, "DELETE /same": del,
			"GET /three/a": get, "POST /three/b": create, "PUT /three/c": orders,
			"GET /plain":  get,
			"GET /used/x": get, "DELETE /used/y": del,
			"PATCH /add/x": orders, "GET /add/y": get,
			"GET /group/x": get, "DELETE /group/y": del,
			"GET /var/x": get, "DELETE /var/y": del,
			"GET /helper/x": get, "DELETE /helper/y": del,
			"GET /held/a": get, "POST /held/b": create,
			"GET /v1/a": get, "POST /v1/b": create,
			"GET /one/two/x": get, "GET /one/two/y": get, "GET /one/two/z": get,
			"GET /passed/on/x": get, "DELETE /passed/on/y": del,
		}},
		{"gin_chained_registration", spec.DefaultGinConfig(), map[string]string{
			"GET /two/x": get, "DELETE /two/y": del,
			"GET /same": get, "POST /same": create, "DELETE /same": del,
			"GET /used/x": get, "DELETE /used/y": del,
			"GET /group/x": get, "DELETE /group/y": del,
			"GET /empty": get, "POST /empty": create,
			"GET /auth/x": get + " guarded", "DELETE /auth/y": del,
			"GET /open/x": get, "DELETE /open/y": del + " guarded",
			"GET /interface/x": get, "POST /interface/y": create, "DELETE /interface/y": del,
			"GET /outer/inner/x": get + " guarded", "POST /outer/inner/y": create + " guarded",
			"DELETE /outer/inner/y": del + " guarded",

			// A Use in the statement guards what is chained after it alone.
			"GET /scoped/x": get, "DELETE /scoped/y": del + " guarded", "POST /scoped/z": create + " guarded",
			"GET /after/scoped": get,
			// A Use chained on a Use is not read for its group yet, so /twice/x
			// stays open here. It must not reach the engine's other routes.
			"GET /twice/x": get, "GET /after/twice": get,
			"GET /plain/x": get, "DELETE /plain/y": del,
			"GET /secured/x": get, "DELETE /secured/y": del + " guarded",

			// gin.IRoutes is what a chained call returns and a router's type too.
			"GET /routes/param/items": get + " guarded", "GET /routes/open/items": get,
			"GET /routes/var/items": get + " guarded", "GET /after/routes": get,

			"GET /v1/a": get, "POST /v1/b": create,

			"GET /st": get, "GET /asset": file,
			"GET /st/dir": get, "GET /files/{filepath}": file, "DELETE /st/gone": del,
			"GET /st/fs": get, "GET /tree/{filepath}": file,
		}},
	} {
		t.Run(tc.fixture, func(t *testing.T) {
			out := loadTestdataWithFixtureConfig(t, tc.fixture, tc.config)
			noDanglingRefs(t, out)
			noUnresolvedPlaceholders(t, out)

			model := func(ref string) string { return ref[strings.LastIndexAny(ref, "_/")+1:] }
			got := map[string]string{}
			for path, item := range out.Paths {
				for _, verb := range []string{"GET", "POST", "PUT", "PATCH", "DELETE"} {
					op := opFor(item, verb)
					if op == nil {
						continue
					}
					var statuses []string
					for _, status := range slices.Sorted(maps.Keys(op.Responses)) {
						for _, media := range op.Responses[status].Content {
							if media.Schema != nil && media.Schema.Ref != "" {
								status += " " + model(media.Schema.Ref)
							}
						}
						statuses = append(statuses, status)
					}
					body := ""
					if op.RequestBody != nil {
						for _, media := range op.RequestBody.Content {
							body = model(media.Schema.Ref) + ": "
						}
					}
					got[verb+" "+path] = body + strings.Join(statuses, ", ")
					if op.Security != nil && len(*op.Security) > 0 {
						got[verb+" "+path] += " guarded"
					}
				}
			}
			for route, want := range tc.want {
				if got[route] != want {
					t.Errorf("%s = %q, want %q", route, got[route], want)
				}
			}
			for route := range got {
				if _, ok := tc.want[route]; !ok {
					t.Errorf("unexpected route %s = %q", route, got[route])
				}
			}
		})
	}
}

// TestTestdata_RouterWrapperChainedChi guards the other side of issue #871: a
// chain inside a project's own router type registers the route being read, not
// the next one, so the paths main registers are the only ones.
func TestTestdata_RouterWrapperChainedChi(t *testing.T) {
	out := loadTestdata(t, "router_wrapper_chained_chi", spec.DefaultChiConfig())
	noDanglingRefs(t, out)

	var got []string
	for path, item := range out.Paths {
		for _, verb := range []string{"GET", "POST", "PUT", "PATCH", "DELETE"} {
			if opFor(item, verb) != nil {
				got = append(got, verb+" "+path)
			}
		}
	}
	slices.Sort(got)
	want := []string{"GET /items/both", "GET /items/list", "GET /top", "POST /items/both"}
	if !slices.Equal(got, want) {
		t.Errorf("routes = %v, want %v", got, want)
	}
}
