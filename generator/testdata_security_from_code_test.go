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
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	intspec "github.com/ehabterra/apispec/internal/spec"
	"github.com/ehabterra/apispec/spec"
)

// requirementsOf is an operation's own security, nil when it says nothing.
func requirementsOf(op *intspec.Operation) []intspec.SecurityRequirement {
	if op == nil || op.Security == nil {
		return nil
	}
	return *op.Security
}

// securityText writes an operation's security as `a+b | c`: a and b together,
// or c. Each scheme is written as what a client sends, not by its name.
func securityText(t *testing.T, out *spec.OpenAPISpec, op *intspec.Operation) string {
	t.Helper()
	var ways []string
	for _, req := range requirementsOf(op) {
		var all []string
		for name := range req {
			var schemes map[string]spec.SecurityScheme
			if out.Components != nil {
				schemes = out.Components.SecuritySchemes
			}
			scheme, ok := schemes[name]
			switch {
			case !ok:
				t.Errorf("security names %q, which is not defined", name)
			case scheme.Type == "http":
				all = append(all, scheme.Scheme)
			default:
				all = append(all, fmt.Sprintf("%s:%s", scheme.In, scheme.Name))
			}
		}
		slices.Sort(all)
		ways = append(ways, strings.Join(all, "+"))
	}
	return strings.Join(ways, " | ")
}

// TestTestdata_SecurityFromCode covers issue #373: a middleware of the project
// that answers 401 without a credential documents it, with no mapping. The /no
// routes are the ones that matter most: their middleware reads a credential and
// has a 401 too, but lets a request without one through, and a login there
// would be wrong. The fixtures print what each route really answers when they
// are run with an argument.
func TestTestdata_SecurityFromCode(t *testing.T) {
	const key = "header:X-API-Key"
	fixtures := []struct {
		name string
		want map[string]string
		open []string
		// reported is the middleware left to a mapping, by name.
		reported []string
	}{
		{"security_from_code_chi", map[string]string{
			"/yes/bearerPrefix":  "bearer",
			"/yes/bearerSplit":   "bearer",
			"/yes/bearerCut":     "bearer",
			"/yes/keyConst":      key,
			"/yes/keyPositive":   key,
			"/yes/keyElse":       key,
			"/yes/keyLoop":       key,
			"/yes/keyMap":        key,
			"/yes/cookieSwitch":  "cookie:session",
			"/yes/delegated":     key,
			"/yes/headerOrQuery": "header:X-Token | query:token",
			"/yes/twoKeys":       "header:X-App+header:X-Secret",
			"/yes/stacked":       "bearer+" + key,
			"/yes/yTokenOf":      "bearer",
			"/yes/yTokenErr":     "bearer",
			"/yes/yAnywhere":     "cookie:sid | header:X-Key",
			"/yes/yMethod":       "basic",
			"/yes/yFallback":     "header:X-Key | query:key",
			"/yes/yFallback3":    "bearer | cookie:sid",
			"/yes/yInlineAny":    "header:X-Key | query:key",
			// The header's name is an argument of the constructor, which is not
			// followed. It is reported instead (below).
			"/yes/paramKey": "",
		}, []string{
			"/no/optional", "/no/optionalAnd", "/no/guest", "/no/skipPath", "/no/disabled", "/no/disabledInside",
			"/no/defaulted", "/no/blockedOnly", "/no/tenant", "/no/logOnly", "/no/lang", "/no/closureWrite",
			"/no/options", "/no/echoBack", "/no/nLoose", "/no/nGuest", "/no/nGuestUser", "/no/nCtx",
			"/no/nFallbackConst", "/no/nEitherReq",
		}, []string{"paramKey", "optional", "guest", "disabledInside", "skipPath"}},
		{"security_from_code_gin", map[string]string{
			"/yes/bearer": "bearer", "/yes/cookie": "cookie:sid", "/yes/basic": "basic", "/yes/query": "query:key",
		}, []string{"/no/default", "/no/ctx", "/no/ownHeader"}, []string{"dflt", "ctxUser"}},
		{"security_from_code_echo", map[string]string{
			"/yes/bearer": "bearer", "/yes/cookie": "cookie:sid",
		}, []string{"/no/other"}, nil},
		{"security_from_code_fiber", map[string]string{
			"/yes/bearer": "bearer", "/yes/cookie": "cookie:sid", "/yes/k/key": "header:X-Key",
		}, []string{"/no/default"}, []string{"dflt"}},
		{"security_from_code_mux", map[string]string{
			"/yes/key": "header:X-Key", "/yes2/basic": "basic",
		}, []string{"/no/open"}, nil},
		{"security_from_code_http", map[string]string{
			"/yes/key": "header:X-Key", "/yes2/basic": "basic",
		}, []string{"/no/open"}, nil},
		{"security_from_code_edges", map[string]string{
			"/yes/blankRefuse":           "header:X-Key",
			"/yes/bothRefuse":            "header:X-Key",
			"/yes/concatCompare":         "header:X-Key",
			"/yes/containsWord":          "header:X-Key",
			"/yes/cookieErr":             "cookie:sid",
			"/yes/cut":                   "bearer",
			"/yes/fields":                "bearer",
			"/yes/foldReverse":           "header:X-Key",
			"/yes/helperRefuse":          "header:X-Key",
			"/yes/helperStatus":          "header:X-Key",
			"/yes/invalidRefuse":         "header:X-Key",
			"/yes/lenExact":              "header:X-Key",
			"/yes/lenOne":                "header:X-Key",
			"/yes/missingRefuse":         "header:X-Key",
			"/yes/presentGate":           "header:X-Key",
			"/yes/secondOfTwo":           "header:X-Key",
			"/yes/shortFirst":            "header:X-Key",
			"/yes/splitTwo":              "bearer",
			"/yes/twoDeep":               "header:X-Key",
			"/yes/validGate":             "header:X-Key",
			"/yes/setOther":              "header:X-Key",
			"/yes/setQueryName":          "query:key",
			"/yes/lookedUp":              "header:X-Key",
			"/yes/knownGate":             "header:X-Key",
			"/yes/check/plainCheck":      "header:X-Key",
			"/yes/check/breakRefuse":     "header:X-Key",
			"/yes/check/earlyHints":      "header:X-Key",
			"/yes/check/contextUsed":     "header:X-Key",
			"/yes/check/wrappedWriter":   "header:X-Key",
			"/yes/check/elseError":       "header:X-Key",
			"/yes/check/receiverAlways":  "header:X-Key",
			"/yes/check/emptyFirstCheck": "header:X-Key",
			"/yes/check/tagRefuse":       "header:X-Key",
			"/yes/check/listCheck":       "header:X-Key",
			"/yes/check/readyCheck":      "header:X-Key",
			"/yes/check/refuse":          "header:X-Key",
			"/yes/check/foundUser":       "header:X-Key",
			"/yes/check/anyOf":           "header:X-Key",
			"/yes/check/otherMap":        "header:X-Key",
		}, []string{
			"/no/check/answered",
			"/no/check/noCookieFirst",
			"/no/check/noCookiePass",
			"/no/check/ownSentinelPass",
			"/no/check/breakCheck",
			"/no/check/contextFills",
			"/no/check/joined",
			"/no/check/lateVarCheck",
			"/no/check/nilVarCheck",
			"/no/check/recorded",
			"/no/check/recordedVar",
			"/no/check/replacedStatus",
			"/no/check/tooLate",
			"/no/addOne",
			"/no/auditOnly",
			"/no/blankLongPass",
			"/no/blankPass",
			"/no/changedStatus",
			"/no/concat",
			"/no/containsEmpty",
			"/no/containsReverse",
			"/no/countUp",
			"/no/earlyRefuse",
			"/no/firstOfTwo",
			"/no/invalidPass",
			"/no/lenLong",
			"/no/lenNegative",
			"/no/loopPost",
			"/no/maybeRefuse",
			"/no/missingPass",
			"/no/noCookieIs",
			"/no/otherAnswer",
			"/no/ownHeader",
			"/no/ownHeaderVar",
			"/no/ranged",
			"/no/replaceEmpty",
			"/no/shortDeny",
			"/no/splitOne",
			"/no/splitZero",
			"/no/sprintf",
			"/no/loopGuest",
			"/no/fieldGuest",
			"/no/answerFills",
			"/no/setGuest",
			"/no/indexGuest",
			"/no/anonPass",
			"/no/countedStatus",
			"/no/shortRefuse",
			"/no/switchedOff",
			"/no/switchedOr",
			"/no/switchedErr",
			"/no/switchedUser",
			"/no/check/nestedCheck",
			"/no/check/countedKeys",
			"/no/check/filledLoop",
			"/no/check/deferred",
			"/no/check/elseNil",
			"/no/check/selected",
			"/no/check/allocated",
			"/no/check/receiverRefuse",
			"/no/check/switchCheck",
			"/no/check/tagCheck",
			"/no/check/anonCheck",
			"/no/check/flagCheck",
			"/no/check/elseCheck",
			"/no/check/anonUser",
			"/no/check/defaultCheck",
			"/no/check/throughCheck",
			"/no/check/pingCheck",
			"/no/check/converted",
			"/no/check/convertedVar",
		}, nil},
	}
	for _, f := range fixtures {
		t.Run(f.name, func(t *testing.T) {
			t.Parallel()
			g := NewGenerator(nil) // the framework is detected, as in a real run
			out, err := g.GenerateFromDirectory(filepath.Join("..", "testdata", f.name))
			if err != nil {
				t.Fatal(err)
			}
			noDanglingRefs(t, out)
			noUnresolvedPlaceholders(t, out)
			want := maps.Clone(f.want)
			for _, path := range f.open {
				want[path] = ""
			}
			for _, path := range slices.Sorted(maps.Keys(want)) {
				op := opFor(out.Paths[path], "GET")
				if op == nil {
					t.Errorf("GET %s is missing", path)
					continue
				}
				if got := securityText(t, out, op); got != want[path] {
					t.Errorf("GET %s: security %q, want %q", path, got, want[path])
				}
			}
			var reported []string
			for _, ref := range g.engine.GetUnresolvedSecurity() {
				reported = append(reported, ref.FunctionName)
			}
			for _, name := range f.reported {
				if !slices.Contains(reported, name) {
					t.Errorf("%s documents nothing and is not reported either: %v", name, reported)
				}
			}
		})
	}
}

// TestSecurityFromCodeNames pins the names: a project's own scheme for the same
// credential is used, `skip` and a mapping win over the code, and the names do
// not depend on the order of the routes.
func TestSecurityFromCodeNames(t *testing.T) {
	run := func(t *testing.T, change func(*spec.APISpecConfig)) *spec.OpenAPISpec {
		t.Helper()
		cfg := spec.DefaultGinConfig()
		change(cfg)
		out, err := NewGenerator(cfg).GenerateFromDirectory(filepath.Join("..", "testdata", "security_from_code_gin"))
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	names := func(out *spec.OpenAPISpec, path string) []string {
		var found []string
		for _, req := range requirementsOf(opFor(out.Paths[path], "GET")) {
			found = append(found, slices.Sorted(maps.Keys(req))...)
		}
		return found
	}
	t.Run("own scheme", func(t *testing.T) {
		t.Parallel()
		out := run(t, func(cfg *spec.APISpecConfig) {
			cfg.SecuritySchemes = map[string]spec.SecurityScheme{
				"session": {Type: "apiKey", In: "cookie", Name: "sid", Description: "Set by /login"},
				// Another credential under the name the code would take.
				"apiKeyAuth": {Type: "apiKey", In: "header", Name: "X-Other"},
			}
		})
		if got := names(out, "/yes/cookie"); !slices.Equal(got, []string{"session"}) {
			t.Errorf("cookie: %v, want the project's own scheme", got)
		}
		if got := names(out, "/yes/query"); !slices.Equal(got, []string{"apiKeyAuthQueryKey"}) {
			t.Errorf("query: %v, want a name of its own", got)
		}
		if own := out.Components.SecuritySchemes["apiKeyAuth"]; own.Name != "X-Other" {
			t.Errorf("the project's scheme was overwritten: %+v", own)
		}
	})
	t.Run("mapping wins", func(t *testing.T) {
		t.Parallel()
		out := run(t, func(cfg *spec.APISpecConfig) {
			cfg.SecuritySchemes = map[string]spec.SecurityScheme{"house": {Type: "http", Scheme: "digest"}}
			cfg.SecurityMappings = append(cfg.SecurityMappings,
				spec.SecurityMapping{FunctionNameRegex: `^query$`, Skip: true},
				spec.SecurityMapping{FunctionNameRegex: `^cookie$`, Schemes: []spec.SecurityRequirement{{"house": {}}}})
		})
		if opFor(out.Paths["/yes/query"], "GET") == nil {
			t.Error("a skipped middleware removes its route")
		}
		if got := names(out, "/yes/query"); len(got) > 0 {
			t.Errorf("a skipped middleware documents %v", got)
		}
		if got := names(out, "/yes/cookie"); !slices.Equal(got, []string{"house"}) {
			t.Errorf("mapped: %v", got)
		}
	})
}
