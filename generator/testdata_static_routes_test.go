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
//
// The review cases: a catch-all whose name the prefix already uses takes the
// next free one; an unreadable prefix is reported at the root and kept under a
// known group; echo's File/FileFS route-local middleware sets the operation's
// security, also when it is given as a list (#797), and so does that of Static
// in echo v5.
func TestTestdata_StaticRoutes(t *testing.T) {
	cases := []struct {
		fixture string
		cfg     *spec.APISpecConfig
		want    map[string][]string
		dirs    []string
		files   []string
		// secured maps a route to the one scheme its route-local middleware
		// requires; every other route carries none.
		secured map[string]string
	}{
		{
			fixture: "static_routes_gin",
			cfg:     spec.DefaultGinConfig(),
			want: map[string][]string{
				"/ping":                        {"GET"},
				"/download":                    {"GET"},
				"/assets/{filepath}":           {"GET"},
				"/favicon.ico":                 {"GET"},
				"/docs/{filepath}":             {"GET"},
				"/media/{filepath}":            {"GET"},
				"/manifest.json":               {"GET"},
				"/uploads/{filepath}":          {"GET"},
				"/v1/assets/{filepath}":        {"GET"},
				"/v1/favicon.ico":              {"GET"},
				"/v1/docs/{filepath}":          {"GET"},
				"/v2/assets/{filepath}":        {"GET"},
				"/u/{filepath}/{filepath2}":    {"GET"},
				"/v1/{assetPrefix}/{filepath}": {"GET"},
			},
			dirs: []string{"/assets/{filepath}", "/docs/{filepath}", "/media/{filepath}",
				"/uploads/{filepath}", "/v1/assets/{filepath}", "/v1/docs/{filepath}", "/v2/assets/{filepath}"},
			files: []string{"/favicon.ico", "/manifest.json", "/v1/favicon.ico"},
		},
		{
			fixture: "static_routes_echo",
			cfg:     spec.DefaultEchoConfig(),
			want: map[string][]string{
				"/ping":                        {"GET"},
				"/download":                    {"GET"},
				"/static/{filepath}":           {"GET"},
				"/robots.txt":                  {"GET"},
				"/docs/{filepath}":             {"GET"},
				"/manifest.json":               {"GET"},
				"/uploads/{filepath}":          {"GET"},
				"/v1/static/{filepath}":        {"GET"},
				"/v1/robots.txt":               {"GET"},
				"/v2/robots.txt":               {"GET"},
				"/private.txt":                 {"GET"},
				"/private.json":                {"GET"},
				"/v1/keyed.json":               {"GET"},
				"/listed.txt":                  {"GET"},
				"/listed.json":                 {"GET"},
				"/v1/listed.json":              {"GET"},
				"/logged.txt":                  {"GET"},
				"/u/{filepath}/{filepath2}":    {"GET"},
				"/v1/{assetPrefix}/{filepath}": {"GET"},
			},
			dirs: []string{"/static/{filepath}", "/docs/{filepath}", "/uploads/{filepath}",
				"/v1/static/{filepath}"},
			files: []string{"/robots.txt", "/manifest.json", "/v1/robots.txt", "/v2/robots.txt",
				"/private.txt", "/private.json", "/v1/keyed.json",
				"/listed.txt", "/listed.json", "/v1/listed.json", "/logged.txt"},
			secured: map[string]string{
				"/private.txt":    "basicAuth",
				"/private.json":   "basicAuth",
				"/v1/keyed.json":  "apiKeyAuth",
				"/listed.txt":     "basicAuth",
				"/listed.json":    "basicAuth",
				"/v1/listed.json": "basicAuth",
			},
		},
		{
			fixture: "static_routes_echo5",
			cfg:     spec.DefaultEchoConfig(),
			want: map[string][]string{
				"/direct/{filepath}":   {"GET"},
				"/listed/{filepath}":   {"GET"},
				"/fs/{filepath}":       {"GET"},
				"/file.txt":            {"GET"},
				"/open/{filepath}":     {"GET"},
				"/g/listed/{filepath}": {"GET"},
				"/g/file.txt":          {"GET"},
				"/g/open.txt":          {"GET"},
			},
			dirs:  []string{"/direct/{filepath}", "/listed/{filepath}", "/fs/{filepath}", "/open/{filepath}", "/g/listed/{filepath}"},
			files: []string{"/file.txt", "/g/file.txt", "/g/open.txt"},
			secured: map[string]string{
				"/direct/{filepath}":   "basicAuth",
				"/listed/{filepath}":   "basicAuth",
				"/fs/{filepath}":       "basicAuth",
				"/file.txt":            "basicAuth",
				"/g/listed/{filepath}": "basicAuth",
				"/g/file.txt":          "basicAuth",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.fixture, func(t *testing.T) {
			dir := filepath.Join("..", "testdata", tc.fixture)
			gen := NewGenerator(tc.cfg)
			out, err := gen.GenerateFromDirectory(dir)
			if err != nil {
				t.Fatalf("GenerateFromDirectory(%s): %v", dir, err)
			}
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

			// A prefix that already names `filepath` pushes the catch-all to
			// the next free name: two path parameters of one name are invalid.
			if op := opFor(out.Paths["/u/{filepath}/{filepath2}"], "GET"); op != nil {
				for _, name := range []string{"filepath", "filepath2"} {
					if p := paramNamed(op, name, "path"); p == nil || !p.Required {
						t.Errorf("GET /u/{filepath}/{filepath2}: want required path parameter %s, got %+v", name, op.Parameters)
					}
				}
				if len(op.Parameters) != 2 {
					t.Errorf("GET /u/{filepath}/{filepath2}: want exactly two parameters, got %+v", op.Parameters)
				}
			}

			// An unreadable prefix at the root is reported, not documented: the
			// catch-all after it is the pattern's, so nothing about where the
			// route lives is known. Under the known /v1 prefix it is kept (in
			// want above).
			unread := "/{assetPrefix}/{filepath}"
			if tc.fixture == "static_routes_echo" {
				unread = "/{ASSET_PREFIX}/{wildcard}"
			}
			if _, ok := out.Paths[unread]; ok {
				t.Error("a root Static with an unreadable prefix must not be documented")
			}
			reports := gen.UnresolvedPaths()
			if tc.fixture == "static_routes_echo5" { // every prefix is known
				if len(reports) != 0 {
					t.Errorf("want no report, got %+v", reports)
				}
			} else if len(reports) != 1 || reports[0].Path != unread || reports[0].Method != "GET" {
				t.Errorf("want the root Static(assetPrefix(), ...) reported once, got %+v", reports)
			}

			// Route-local middleware on File/FileFS guards that route only.
			for path, item := range out.Paths {
				op := opFor(item, "GET")
				if op == nil {
					continue
				}
				var got []string
				if op.Security != nil {
					for _, req := range *op.Security {
						for name := range req {
							got = append(got, name)
						}
					}
				}
				want, ok := tc.secured[path]
				switch {
				case ok && (len(got) != 1 || got[0] != want):
					t.Errorf("GET %s: want security [%s], got %v", path, want, got)
				case !ok && len(got) != 0:
					t.Errorf("GET %s: want no security, got %v", path, got)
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
