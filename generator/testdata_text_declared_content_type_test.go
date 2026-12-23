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
			// Change-detector: a runtime-valued Set is read as no declaration.
			{"/runtime", []string{textPlain}},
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
			{"/runtime", []string{textPlain}},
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
				if rt.path != "/undeclared" && rt.path != "/runtime" {
					if _, bad := resp.Content[textPlain]; bad {
						t.Errorf("GET %s documents the text/plain fallback beside a declared Content-Type", rt.path)
					}
				}
			}
		})
	}
}
