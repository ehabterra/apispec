// Copyright 2027 Ehab Terra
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
	"path/filepath"
	"slices"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_PlacedHandler: a route whose registration the walk does not come
// to is reported, and never gets the responses of another handler that goes
// through the same helper.
func TestTestdata_PlacedHandler(t *testing.T) {
	g := NewGenerator(spec.DefaultHTTPConfig())
	out, err := g.GenerateFromDirectory(filepath.Join("..", "testdata", "placed_handler_nethttp"))
	if err != nil {
		t.Fatal(err)
	}
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)
	if got, want := operationSet(out), []string{"GET /literal", "GET /users", "POST /create"}; !slices.Equal(got, want) {
		t.Errorf("operations %v, want %v", got, want)
	}
	for path, status := range map[string]string{"/literal": "202", "/users": "200"} {
		if op := out.Paths[path].Get; !slices.Equal(responseCodes(op), []string{status}) {
			t.Errorf("GET %s answers %v, want %s", path, responseCodes(op), status)
		}
	}
	var missing []string
	for _, r := range g.UnresolvedPaths() {
		missing = append(missing, r.Method+" "+r.Path)
	}
	slices.Sort(missing)
	if want := []string{" /create", "DELETE /early", "GET /early/literal", "GET /early/orders"}; !slices.Equal(missing, want) {
		t.Errorf("reported as missing %v, want %v", missing, want)
	}
}

// TestTestdata_PlacedGuard: two middlewares that ask for two scopes of one
// scheme are both documented, also when one is held by a variable. A verb that
// is not read is reported though the path is documented with another.
func TestTestdata_PlacedGuard(t *testing.T) {
	cfg := spec.DefaultChiConfig()
	cfg.SecuritySchemes = map[string]spec.SecurityScheme{"oauth": {Type: "oauth2"}}
	for name, scope := range map[string]string{"readScope": "read", "writeScope": "write"} {
		cfg.SecurityMappings = append(cfg.SecurityMappings, spec.SecurityMapping{
			FunctionNameRegex: "^" + name + "$", Schemes: []spec.SecurityRequirement{{"oauth": {scope}}},
		})
	}
	// Where the key travels is in the call that made the middleware.
	cfg.SecurityMappings = append(cfg.SecurityMappings, spec.SecurityMapping{
		FunctionNameRegex: "^configured$", Schemes: []spec.SecurityRequirement{{"oauth": {}}}, LookupField: "Key",
	})
	g := NewGenerator(cfg)
	out, err := g.GenerateFromDirectory(filepath.Join("..", "testdata", "placed_guard_chi"))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := operationSet(out), []string{"GET /both", "GET /configured", "GET /gated/status", "GET /maybe-two", "GET /one", "GET /second", "GET /three", "GET /two-keys", "GET /verbs"}; !slices.Equal(got, want) {
		t.Fatalf("operations %v, want %v", got, want)
	}
	for path, want := range map[string][]string{"/both": {"read", "write"}, "/second": {"read", "write"}, "/three": {"read", "write"}, "/one": {"read"}} {
		sec := out.Paths[path].Get.Security
		if sec == nil || len(*sec) != 1 {
			t.Errorf("GET %s: security %v, want one requirement", path, sec)
			continue
		}
		got := slices.Sorted(slices.Values((*sec)[0]["oauth"]))
		if !slices.Equal(got, want) {
			t.Errorf("GET %s asks for the scopes %v, want %v", path, got, want)
		}
	}
	if sec := out.Paths["/configured"].Get.Security; sec != nil {
		t.Errorf("GET /configured asks for %v, and where the key travels was not read", *sec)
	}
	var left []string
	for _, ref := range slices.Concat(g.engine.GetUnreadMiddleware(), g.engine.GetUnresolvedSecurity()) {
		if ref.FunctionName != "gate" && ref.FunctionName != "keyed" { // no mapping here names these
			left = append(left, ref.FunctionName)
		}
	}
	slices.Sort(left)
	if want := []string{"held", "held", "maybe"}; !slices.Equal(left, want) {
		t.Errorf("reported as not read %v, want the variables of /configured, /two-keys and /maybe-two %v", left, want)
	}
	missing := g.UnresolvedPaths()
	if len(missing) != 1 || missing[0].Method != "POST" || missing[0].Path != "/verbs" {
		t.Errorf("reported as missing %v, want POST /verbs", missing)
	}
}

// TestTestdata_PlacedGuardInBranch: a wrapper that asks for a key in the second
// of its branches guards the route behind it.
func TestTestdata_PlacedGuardInBranch(t *testing.T) {
	out, err := NewGenerator(nil).GenerateFromDirectory(filepath.Join("..", "testdata", "placed_guard_chi"))
	if err != nil {
		t.Fatal(err)
	}
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)
	if got := securityText(t, out, out.Paths["/gated/status"].Get); got != "header:X-Key" {
		t.Errorf("GET /gated/status asks for %q, want the key of the wrapper", got)
	}
}
