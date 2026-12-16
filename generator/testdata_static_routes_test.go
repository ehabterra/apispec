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

// TestTestdata_StaticRoutes pins gin's Static/StaticFS/StaticFile/StaticFileFS
// and echo's Static/StaticFS/File/FileFS registrations (issue #799), which
// documented nothing before. Each is a fixed GET with no handler to read: a
// directory form serves the tree under its prefix, so its path ends in a
// required `{filepath}` catch-all; a file form serves one path and takes no
// parameter. Group prefixes compose, inline and var-assigned, and a path held
// in a variable resolves. A handler sending a file through the context
// (`c.File`) is a response of its own route, never a second operation.
func TestTestdata_StaticRoutes(t *testing.T) {
	cases := []struct {
		fixture string
		cfg     *spec.APISpecConfig
		want    map[string][]string
		dirs    []string
		files   []string
	}{
		{
			fixture: "static_routes_gin",
			cfg:     spec.DefaultGinConfig(),
			want: map[string][]string{
				"/ping":                 {"GET"},
				"/download":             {"GET"},
				"/assets/{filepath}":    {"GET"},
				"/favicon.ico":          {"GET"},
				"/docs/{filepath}":      {"GET"},
				"/media/{filepath}":     {"GET"},
				"/manifest.json":        {"GET"},
				"/uploads/{filepath}":   {"GET"},
				"/v1/assets/{filepath}": {"GET"},
				"/v1/favicon.ico":       {"GET"},
				"/v1/docs/{filepath}":   {"GET"},
				"/v2/assets/{filepath}": {"GET"},
			},
			dirs: []string{"/assets/{filepath}", "/docs/{filepath}", "/media/{filepath}",
				"/uploads/{filepath}", "/v1/assets/{filepath}", "/v1/docs/{filepath}", "/v2/assets/{filepath}"},
			files: []string{"/favicon.ico", "/manifest.json", "/v1/favicon.ico"},
		},
		{
			fixture: "static_routes_echo",
			cfg:     spec.DefaultEchoConfig(),
			want: map[string][]string{
				"/ping":                 {"GET"},
				"/download":             {"GET"},
				"/static/{filepath}":    {"GET"},
				"/robots.txt":           {"GET"},
				"/docs/{filepath}":      {"GET"},
				"/manifest.json":        {"GET"},
				"/uploads/{filepath}":   {"GET"},
				"/v1/static/{filepath}": {"GET"},
				"/v1/robots.txt":        {"GET"},
				"/v2/robots.txt":        {"GET"},
			},
			dirs: []string{"/static/{filepath}", "/docs/{filepath}", "/uploads/{filepath}",
				"/v1/static/{filepath}"},
			files: []string{"/robots.txt", "/manifest.json", "/v1/robots.txt", "/v2/robots.txt"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.fixture, func(t *testing.T) {
			out := loadTestdataWithFixtureConfig(t, tc.fixture, tc.cfg)
			noDanglingRefs(t, out)
			// Exact: no POST anywhere, no prefix documented without its
			// wildcard, no doubled slash from a prefix's trailing one, and
			// nothing extra for the handler that calls c.File.
			assertExactOperations(t, out, tc.want)

			assertFileOp := func(path string) *intspec.Operation {
				t.Helper()
				op := opFor(out.Paths[path], "GET")
				if op == nil {
					t.Errorf("GET %s missing", path)
					return nil
				}
				if op.RequestBody != nil {
					t.Errorf("GET %s: a file route reads no request body", path)
				}
				if s := op.Responses["200"].Content["application/octet-stream"].Schema; s == nil || s.Format != "binary" {
					t.Errorf("GET %s: want a binary 200, got %+v", path, op.Responses["200"])
				}
				if _, ok := op.Responses["200"].Content["application/json"]; ok {
					t.Errorf("GET %s: must not invent a JSON body", path)
				}
				if _, ok := op.Responses["404"]; !ok {
					t.Errorf("GET %s: want a 404, got %v", path, keysOf(op.Responses))
				}
				if op.OperationID == "" || strings.ContainsAny(op.OperationID, "*/{}") {
					t.Errorf("GET %s: operationId %q must be a plain method-path id", path, op.OperationID)
				}
				return op
			}
			for _, path := range tc.dirs {
				op := assertFileOp(path)
				if op == nil {
					continue
				}
				p := paramNamed(op, "filepath", "path")
				if p == nil || !p.Required {
					t.Errorf("GET %s: want a required path parameter filepath, got %+v", path, op.Parameters)
				}
				if len(op.Parameters) != 1 {
					t.Errorf("GET %s: want filepath as the only parameter, got %+v", path, op.Parameters)
				}
			}
			for _, path := range tc.files {
				if op := assertFileOp(path); op != nil && len(op.Parameters) != 0 {
					t.Errorf("GET %s: a single-file route takes no parameter, got %+v", path, op.Parameters)
				}
			}

			// The handler routes are untouched: /ping keeps its own response,
			// and c.File stays the response of /download, not a file server.
			if ping := opFor(out.Paths["/ping"], "GET"); ping != nil {
				if _, ok := ping.Responses["404"]; ok {
					t.Errorf("GET /ping must not carry file-server responses")
				}
				if _, ok := ping.Responses["200"]; !ok {
					t.Errorf("GET /ping: want its 200, got %v", keysOf(ping.Responses))
				}
			}
			if dl := opFor(out.Paths["/download"], "GET"); dl != nil {
				if dl.OperationID == "" || !strings.Contains(dl.OperationID, "download") {
					t.Errorf("GET /download: want the handler's operationId, got %q", dl.OperationID)
				}
				if len(dl.Parameters) != 0 {
					t.Errorf("GET /download: want no parameters, got %+v", dl.Parameters)
				}
			}
		})
	}
}
