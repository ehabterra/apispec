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

	intspec "github.com/ehabterra/apispec/internal/spec"
)

const textPlain = "text/plain; charset=utf-8"

// A text helper that falls back to text/plain only when no Content-Type is set
// yet — fiber's c.SendString, gin's and echo's c.String — goes out under the
// media type the handler declared first. Documented as text/plain regardless,
// a CSV export told clients to parse a JSON or CSV document as prose, and a
// declared text/csv came out as both (issue #956).
func TestTestdata_TextHelperDeclaredContentType(t *testing.T) {
	type route struct {
		path string
		want []string
	}
	frameworks := []struct {
		name    string
		fixture string
		cfg     *intspec.APISpecConfig
		routes  []route
	}{
		{"gin", "text_declared_content_type_gin", intspec.DefaultGinConfig(), []route{
			{"/undeclared", []string{textPlain}},
			{"/json", []string{"application/json"}},
			{"/csv", []string{"text/csv"}},
			{"/writer-csv", []string{"text/csv"}},
			{"/runtime", nil},
			{"/xml", []string{"application/xml"}},
			{"/xml-declared", []string{"application/atom+xml"}},
			{"/xml-json", []string{"application/json"}},
			{"/yaml", []string{"application/yaml"}},
			{"/yaml-declared", []string{"text/yaml"}},
			{"/html", []string{"text/html; charset=utf-8"}},
			{"/html-declared", []string{"application/xhtml+xml"}},
			{"/protobuf", []string{"application/x-protobuf"}},
			{"/protobuf-declared", []string{"application/vnd.google.protobuf"}},
		}},
		{"echo", "text_declared_content_type_echo", intspec.DefaultEchoConfig(), []route{
			{"/undeclared", []string{textPlain}},
			{"/json", []string{"application/json"}},
			{"/csv", []string{"text/csv"}},
			{"/runtime", nil},
			{"/xml", []string{"application/xml"}},
			{"/xml-declared", []string{"application/atom+xml"}},
			{"/xml-json", []string{"application/json"}},
			{"/html", []string{"text/html; charset=utf-8"}},
			{"/html-declared", []string{"application/xhtml+xml"}},
		}},
		{"fiber", "text_declared_content_type_fiber", intspec.DefaultFiberConfig(), []route{
			{"/undeclared", []string{textPlain}},
			{"/json", []string{"application/json"}},
			{"/csv", []string{"text/csv"}},
			// fasthttp's own setters, which name Content-Type by themselves.
			{"/set-content-type", []string{"text/csv"}},
			{"/response-header", []string{"application/json"}},
			// c.Type takes an extension, read through a fixed table.
			{"/type-json", []string{"application/json"}},
			{"/type-csv", []string{"text/csv"}},
			// An extension the table lacks, or one decided at runtime, is a
			// declaration all the same: no text/plain, and no guessed type.
			{"/type-unknown", nil},
			{"/type-runtime", nil},
			{"/type-unknown-bytes", nil},
			{"/type-runtime-bytes", nil},
			// Negative: a serializer body must not adopt an unknown declaration.
			{"/type-runtime-json", []string{"application/json"}},
		}},
	}

	for _, fw := range frameworks {
		t.Run(fw.name, func(t *testing.T) {
			out := loadTestdata(t, fw.fixture, fw.cfg)
			noDanglingRefs(t, out)
			for _, rt := range fw.routes {
				op := opFor(out.Paths[rt.path], "GET")
				if op == nil {
					t.Fatalf("GET %s missing; have %v", rt.path, mapPathKeys(out.Paths))
				}
				resp, ok := op.Responses["200"]
				if !ok {
					t.Errorf("GET %s documents no 200; have %v", rt.path, statusKeys(op))
					continue
				}
				got := contentTypesOf(op, "200")
				if !slices.Equal(got, rt.want) && (len(got) > 0 || len(rt.want) > 0) {
					t.Errorf("GET %s 200 content = %v, want %v", rt.path, got, rt.want)
				}
				if rt.path == "/type-runtime-json" && resp.Content["application/json"].Schema == nil {
					t.Errorf("GET %s lost its body schema", rt.path)
				}
				if strings.HasPrefix(rt.path, "/xml") || strings.HasPrefix(rt.path, "/yaml") || strings.HasPrefix(rt.path, "/protobuf") {
					for mediaType, media := range resp.Content {
						if media.Schema == nil || !strings.HasSuffix(media.Schema.Ref, "_Item") {
							t.Errorf("GET %s %s schema = %+v, want a $ref to Item", rt.path, mediaType, media.Schema)
						}
					}
				}
				// The negative case spelled out: a declared type never leaves
				// the fallback behind it.
				if rt.path != "/undeclared" {
					if _, bad := resp.Content[textPlain]; bad {
						t.Errorf("GET %s documents the text/plain fallback beside a declared Content-Type", rt.path)
					}
				}
			}
		})
	}
}

func TestTestdata_RuntimeContentType(t *testing.T) {
	common := map[string]string{
		"/branch-without-return":        "200=text/csv",
		"/conditional-const-200":        "200=text/csv,text/plain",
		"/conditional-const-201":        "200=text/csv; 201=text/plain",
		"/conditional-runtime-200":      "200=text/csv",
		"/conditional-runtime-201":      "201=text/csv",
		"/const-runtime-200":            "200=text/csv",
		"/const-runtime-201":            "201=text/csv",
		"/const-runtime-bytes-200":      "200=text/csv",
		"/const-runtime-bytes-201":      "201=text/csv",
		"/declared-before-error-branch": "200=text/csv; 404=application/json",
		"/early-return-200":             "200=application/octet-stream; 500=",
		"/early-return-201":             "201=application/octet-stream; 500=",
		"/helper-error-branch":          "200=; 404=application/json",
		"/inline-error-branch":          "200=; 404=application/json",
		"/helper-argument-after-const":  "200=text/csv",
		"/helper-const-argument":        "200=application/json",
		"/helper-runtime-argument":      "200=application/json",
		"/runtime-before-error-branch":  "200=; 404=application/json",
		"/runtime-bytes":                "200=",
		"/runtime-const-200":            "200=text/csv",
		"/runtime-const-201":            "201=text/csv",
		"/runtime-json":                 "200=application/json",
		"/runtime-local":                "200=",
		"/runtime-text":                 "200=",
		"/two-const-200":                "200=text/csv,text/xml",
		"/two-const-201":                "200=text/csv; 201=text/xml",
		"/undeclared-bytes":             "200=text/plain",
	}
	frameworks := []struct {
		name      string
		cfg       *intspec.APISpecConfig
		overrides map[string]string
	}{
		{"gin", intspec.DefaultGinConfig(), nil},
		{"echo", intspec.DefaultEchoConfig(), nil},
		{"fiber", intspec.DefaultFiberConfig(), map[string]string{
			"/helper-const-argument":   "200=text/plain",
			"/helper-runtime-argument": "200=text/plain",
			"/two-const-200":           "200=text/xml",
			"/two-const-201":           "201=text/xml",
		}},
		{"http", intspec.DefaultHTTPConfig(), map[string]string{
			"/conditional-const-200": "200=text/csv",
			"/conditional-const-201": "200=text/csv; 201=",
			"/two-const-200":         "200=text/xml",
			"/two-const-201":         "201=text/xml",
		}},
		{"chi", intspec.DefaultChiConfig(), map[string]string{
			"/conditional-const-200": "200=text/csv",
			"/conditional-const-201": "200=text/csv; 201=",
			"/two-const-200":         "200=text/xml",
			"/two-const-201":         "201=text/xml",
		}},
	}

	for _, fw := range frameworks {
		t.Run(fw.name, func(t *testing.T) {
			out := loadTestdata(t, "runtime_content_type_"+fw.name, fw.cfg)
			noDanglingRefs(t, out)
			want := maps.Clone(common)
			maps.Copy(want, fw.overrides)
			got := map[string]string{}
			for path, item := range out.Paths {
				op := opFor(item, "GET")
				statuses := statusKeys(op)
				slices.Sort(statuses)
				responses := make([]string, 0, len(statuses))
				for _, status := range statuses {
					responses = append(responses, status+"="+strings.ReplaceAll(strings.Join(contentTypesOf(op, status), ","), textPlain, "text/plain"))
				}
				got[path] = strings.Join(responses, "; ")
			}
			for path := range want {
				if got[path] != want[path] {
					t.Errorf("GET %s = %q, want %q", path, got[path], want[path])
				}
			}
			if len(got) != len(want) {
				t.Errorf("got %d paths, want %d", len(got), len(want))
			}
		})
	}
}
