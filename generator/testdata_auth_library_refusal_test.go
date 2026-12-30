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
	"path/filepath"
	"slices"
	"testing"

	intspec "github.com/ehabterra/apispec/internal/spec"
	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_AuthLibraryRefusalReported guards #1234: a middleware whose only
// sign of authentication is a call that hands the response writer and a 401 or
// 403 CONSTANT to a function of a library (whose body is not analysed) has to
// be named as looking like authentication, on every framework. Before, such a
// guard (navidrome's Authenticator, answering through rest.RespondWithError)
// documented its routes as public with nothing reported.
//
// It is a report, never a scheme: the operations stay without `security`.
//
// The middleware that must stay quiet: a status that is not a refusal, a
// status held in a variable (no constant to read), a constant that merely has
// the name of net/http's but another value, a call with no writer, a log, and a
// handler (not a middleware) that answers 401 the same way.
func TestTestdata_AuthLibraryRefusalReported(t *testing.T) {
	want := []string{"libArith", "libAuth", "libConv", "libHex", "libNumber", "libOwnConst"}
	// Every middleware of the fixtures has one route, and so does the handler: a route a dropped extraction would
	// lose without the report changing. Their paths differ by framework: chi serves /<name>, the rest
	// /<name>/x.
	routeNames := []string{"libArith", "libAuth", "libConv", "libDiff", "libEncoder", "libFprint", "libFprintf",
		"libForbidden", "libHex", "libInt64", "libLog", "libNested", "libNote", "libNumber", "libOctal", "libOwnConst",
		"libServerError", "libSameName", "libSprint", "libSprintNum", "libSum", "libTimes", "libVariable"}
	cfgs := map[string]func() *spec.APISpecConfig{
		"chi":   spec.DefaultChiConfig,
		"mux":   spec.DefaultMuxConfig,
		"gin":   spec.DefaultGinConfig,
		"echo":  spec.DefaultEchoConfig,
		"fiber": spec.DefaultFiberConfig,
	}
	for fw, mk := range cfgs {
		t.Run(fw, func(t *testing.T) {
			g := NewGenerator(mk())
			out, err := g.GenerateFromDirectory(filepath.Join("..", "testdata", "auth_library_refusal_"+fw))
			if err != nil || out == nil || out.Paths == nil {
				t.Fatalf("GenerateFromDirectory: %v", err)
			}
			noDanglingRefs(t, out)
			noUnresolvedPlaceholders(t, out)
			wantOps := []string{"GET /handler"}
			for _, n := range routeNames {
				if fw == "chi" {
					wantOps = append(wantOps, "GET /"+n)
				} else {
					wantOps = append(wantOps, "GET /"+n+"/x")
				}
			}
			slices.Sort(wantOps)
			if gotOps := operationSet(out); !slices.Equal(gotOps, wantOps) {
				t.Errorf("operations differ\n got  %v\n want %v", gotOps, wantOps)
			}
			var got []string
			for _, r := range g.engine.GetUnresolvedSecurity() {
				got = append(got, r.FunctionName)
			}
			slices.Sort(got)
			if !slices.Equal(got, want) {
				t.Errorf("reported as auth without a mapping:\n got %v\nwant %v", got, want)
			}
			for path, item := range out.Paths {
				for _, op := range []*intspec.Operation{item.Get, item.Post} {
					if op != nil && op.Security != nil && len(*op.Security) > 0 {
						t.Errorf("%s: a security requirement was invented: %v", path, op.Security)
					}
				}
			}
		})
	}
}
