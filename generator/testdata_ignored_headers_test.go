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
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_IgnoredHeaders covers framework.ignoredHeaders (#1056): the
// headers a proxy sets are not documented as request parameters, whatever
// helper reads them, and the list is the config's to change. Four runs per
// framework: the defaults, a user's addition, a list the config replaces, and
// an empty list that documents everything.
func TestTestdata_IgnoredHeaders(t *testing.T) {
	proxy := []string{"Front-End-Https", "X-Forwarded-Proto", "X-Forwarded-Ssl", "X-Real-IP", "x-url-scheme"}
	own := []string{"X-Request-Id", "X-Tenant-Trace"}
	frameworks := []struct {
		name string
		cfg  func() *spec.APISpecConfig
	}{
		{"gin", spec.DefaultGinConfig}, {"echo", spec.DefaultEchoConfig}, {"fiber", spec.DefaultFiberConfig},
		{"chi", spec.DefaultChiConfig}, {"mux", spec.DefaultMuxConfig}, {"http", spec.DefaultHTTPConfig},
	}
	runs := []struct {
		name string
		file string // framework section of the config file; "" for none
		want []string
	}{
		{"defaults", "", own},
		// Added to the built-in list, not replacing it; case does not matter.
		{"user addition", "framework:\n  ignoredHeaders: [x-TENANT-trace]\n", []string{"X-Request-Id"}},
		{"replaced", "framework:\n  replaceDefaults: [ignoredHeaders]\n  ignoredHeaders: [X-Tenant-Trace]\n",
			append(slices.Clone(proxy), "X-Request-Id")},
		{"emptied", "framework:\n  ignoredHeaders: []\n", append(slices.Clone(proxy), own...)},
	}
	for _, fw := range frameworks {
		for _, run := range runs {
			t.Run(fw.name+"/"+run.name, func(t *testing.T) {
				// A run of the CLI adds net/http's readers to the framework's.
				cfg := spec.MergeFrameworkConfigs(fw.cfg(), spec.DefaultHTTPConfig())
				if run.file != "" {
					path := filepath.Join(t.TempDir(), "apispec.yaml")
					if err := os.WriteFile(path, []byte(run.file), 0o644); err != nil {
						t.Fatal(err)
					}
					var err error
					if cfg, err = spec.LoadAPISpecConfigOnto(path, cfg); err != nil {
						t.Fatalf("load: %v", err)
					}
				}
				out := loadTestdata(t, "ignored_headers_"+fw.name, cfg)
				noDanglingRefs(t, out)

				self := opFor(out.Paths["/self"], "GET")
				if self == nil {
					t.Fatalf("GET /self missing; have %v", mapPathKeys(out.Paths))
				}
				var got []string
				for _, p := range self.Parameters {
					if p.In == "header" {
						got = append(got, p.Name)
					}
				}
				slices.SortFunc(got, strings.Compare)
				want := slices.Clone(run.want)
				slices.SortFunc(want, strings.Compare)
				if !slices.Equal(got, want) {
					t.Errorf("GET /self header parameters = %v, want %v", got, want)
				}
				// A route that reads only the API's own header is untouched.
				plain := opFor(out.Paths["/plain"], "GET")
				if plain == nil || len(plain.Parameters) != 1 || plain.Parameters[0].Name != "X-Request-Id" {
					t.Errorf("GET /plain parameters = %+v, want X-Request-Id alone", plain)
				}
			})
		}
	}
}
