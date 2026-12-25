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

	"github.com/ehabterra/apispec/spec"
)

// ownWriterCase is one route: the statuses it documents, exactly, and the
// schema each carries ("" for none).
type ownWriterCase struct {
	path     string
	statuses map[string]string
}

// TestTestdata_OwnResponseWriter covers #657: a project's own ResponseWriter
// type, one that records the status and forwards WriteHeader to the writer it
// wraps. The status is the call on the wrapper, in the frame the body is
// written in. It used to be seen only at the forwarded call inside the wrapper,
// one function deeper than the body, so a 201 with its body came out as an empty
// 201 and a 200 holding the body, and an interface-typed writer lost its
// statuses altogether.
func TestTestdata_OwnResponseWriter(t *testing.T) {
	// The three shapes every framework has: the writer in a field of a context
	// that answers through it, the handler making the writer itself, and a type
	// that satisfies the interface and writes into a buffer (the 204 is the
	// handler's own).
	common := []ownWriterCase{
		{"create", map[string]string{"201": "Item", "404": "APIError"}},
		{"inline", map[string]string{"202": "Item"}},
		{"recorder", map[string]string{"204": ""}},
	}
	for _, tc := range []struct {
		fixture string
		cfg     func() *spec.APISpecConfig
		cases   []ownWriterCase
	}{
		{"own_response_writer_http", spec.DefaultHTTPConfig, common},
		{"own_response_writer_mux", spec.DefaultMuxConfig, common},
		{"own_response_writer_gin", spec.DefaultGinConfig, append(slices.Clone(common),
			// The code sent is not the one given: the 500 is not claimed. What the
			// flow shows of the code is, and the body is not paired with it.
			ownWriterCase{"remap", map[string]string{"default": "APIError", "502": ""}})},
		{"own_response_writer_echo", spec.DefaultEchoConfig, append(slices.Clone(common),
			ownWriterCase{"remap", map[string]string{"default": "APIError", "502": ""}})},
		{"own_response_writer", spec.DefaultChiConfig, []ownWriterCase{
			{"struct", map[string]string{"201": "Item", "404": "APIError"}},
			// Held as an interface the project declares.
			{"iface", map[string]string{"201": "Item", "404": "APIError"}},
			// The context embeds the writer type.
			{"embedded", map[string]string{"202": "Item"}},
			{"inline", map[string]string{"201": "Item"}},
			{"recorder", map[string]string{"204": ""}},
			{"remap", map[string]string{"200": "APIError", "502": ""}},
		}},
	} {
		t.Run(tc.fixture, func(t *testing.T) {
			out := loadTestdataWithFixtureConfig(t, tc.fixture, tc.cfg())
			noDanglingRefs(t, out)
			noNullSchemas(t, out)
			for _, c := range tc.cases {
				op := opAt(t, out, "POST", "/"+c.path)
				if op == nil {
					continue
				}
				var got []string
				for status := range op.Responses {
					got = append(got, status)
				}
				slices.Sort(got)
				var want []string
				for status := range c.statuses {
					want = append(want, status)
				}
				slices.Sort(want)
				if !slices.Equal(got, want) {
					t.Errorf("POST /%s: statuses %v, want %v", c.path, got, want)
					continue
				}
				for status, schema := range c.statuses {
					ref := schemaRefAt(op, status)
					if schema == "" && ref != "" || schema != "" && !strings.HasSuffix(ref, "_"+schema) {
						t.Errorf("POST /%s %s: $ref %q, want %q", c.path, status, ref, schema)
					}
				}
				// A code the wrapper changes before it forwards is not the code given.
				if c.path == "remap" {
					if _, ok := op.Responses["500"]; ok {
						t.Errorf("POST /remap claims the 500 it was given, which the writer does not send")
					}
				}
			}
		})
	}
}

// TestTestdata_OwnResponseWriter_NotCertain covers what must NOT be read as a
// forwarded status: a context whose own JSON(code, v) sends v inside an envelope
// (the body is the envelope, not v), a recorder held in a field or returned by a
// call (typed as the writer, never sent), a writer that sends another code on
// one path, and an interface a recorder also satisfies.
func TestTestdata_OwnResponseWriter_NotCertain(t *testing.T) {
	for _, tc := range []struct {
		fixture string
		cfg     func() *spec.APISpecConfig
		cases   []ownWriterCase
	}{
		{"own_response_writer_envelope_gin", spec.DefaultGinConfig, []ownWriterCase{
			{"env", map[string]string{"201": "Env"}},
			{"envr", map[string]string{"201": "Env"}},
			{"iface", map[string]string{"201": "Env"}},
			{"plain", map[string]string{"201": "Item"}},
			{"xml", map[string]string{"201": "Item"}},
			{"direct", map[string]string{"201": "Item"}},
			{"str", map[string]string{"202": ""}},
			{"abort", map[string]string{"400": "H"}},
		}},
		{"own_response_writer_envelope_echo", spec.DefaultEchoConfig, []ownWriterCase{
			{"env", map[string]string{"201": "Env"}},
			{"cast", map[string]string{"201": "Env"}},
			{"plain", map[string]string{"201": "Item"}},
		}},
		{"own_response_writer_field_recorder", spec.DefaultHTTPConfig, []ownWriterCase{
			{"field", map[string]string{"202": "Item"}},
			{"fieldhelper", map[string]string{"202": "Item"}},
			{"call", map[string]string{"202": "Item"}},
		}},
		{"own_response_writer_two_path", spec.DefaultHTTPConfig, []ownWriterCase{
			// The code the writer sends is claimed, the one it was given is not
			// known to be sent; the body stays where the flow put it.
			{"drop", map[string]string{"200": "Err", "404": "", "500": ""}},
			{"keep", map[string]string{"201": "Item"}},
		}},
		{"own_response_writer_iface_recorder", spec.DefaultHTTPConfig, []ownWriterCase{
			{"mixed", map[string]string{"default": "Item"}},
			{"other", map[string]string{"default": "Item"}},
		}},
	} {
		t.Run(tc.fixture, func(t *testing.T) {
			out := loadTestdataWithFixtureConfig(t, tc.fixture, tc.cfg())
			noDanglingRefs(t, out)
			for _, c := range tc.cases {
				op := opAt(t, out, "GET", "/"+c.path)
				if op == nil {
					continue
				}
				var got, want []string
				for status := range op.Responses {
					got = append(got, status)
				}
				for status := range c.statuses {
					want = append(want, status)
				}
				slices.Sort(got)
				slices.Sort(want)
				if !slices.Equal(got, want) {
					t.Errorf("GET /%s: statuses %v, want %v", c.path, got, want)
					continue
				}
				for status, schema := range c.statuses {
					ref := schemaRefAt(op, status)
					if schema == "" && ref != "" || schema != "" && !strings.HasSuffix(ref, "_"+schema) {
						t.Errorf("GET /%s %s: $ref %q, want %q", c.path, status, ref, schema)
					}
				}
			}
		})
	}
}
