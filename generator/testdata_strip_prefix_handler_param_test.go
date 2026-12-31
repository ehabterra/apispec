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
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_StripPrefixHandlerParamGin covers issue #1249: a gin router
// returned or passed as http.Handler and mounted behind http.StripPrefix keeps
// its mount prefixes rather than falling back to the unmounted path and mount
// wildcard route.
func TestTestdata_StripPrefixHandlerParamGin(t *testing.T) {
	gen := NewGenerator(spec.DefaultGinConfig())
	out, err := gen.GenerateFromDirectory("../testdata/strip_prefix_handler_param_gin")
	if err != nil {
		t.Fatal(err)
	}
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	want := []string{
		"GET /a/v/users",
		"GET /both/vh/users",
		"GET /direct/users",
		"GET /hop/v/users",
		"GET /lstrip/vl/users",
		"GET /m-files/{p}",
		"GET /m-router/users",
		"GET /maybe/{p}",
		"GET /mwin/vmw/users",
		"GET /mwout/v/users",
		"GET /ornil/or-nil",
		"GET /stacked/users",
		"GET /stacked/v/{p}",
		"GET /static/{p}",
		"GET /uvar-h/v/users",
		"GET /uvar/users",
		"GET /vialocal/via-local",
	}
	if have := operationsOf(out); !slices.Equal(have, want) {
		t.Errorf("operations:\n have %v\n want %v", have, want)
	}
	for _, dropped := range []string{"/a/users", "/a/v/{p}"} {
		if _, ok := out.Paths[dropped]; ok {
			t.Errorf("%s should not be documented", dropped)
		}
	}
	if unknown := gen.UnknownPrefixes(); len(unknown) != 0 {
		t.Errorf("reported as without prefix: %v", unknown)
	}
}

// TestTestdata_StripPrefixHandlerParamHTTP verifies the same http.Handler
// parameter and return resolution works identically for net/http ServeMux
// (golden rule #5).
func TestTestdata_StripPrefixHandlerParamHTTP(t *testing.T) {
	gen := NewGenerator(spec.DefaultHTTPConfig())
	out, err := gen.GenerateFromDirectory("../testdata/strip_prefix_handler_param_http")
	if err != nil {
		t.Fatal(err)
	}
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	want := []string{
		"GET /a/v/users",
		"GET /direct/users",
		"GET /m-router/users",
		"POST /m-files/",
	}
	if have := operationsOf(out); !slices.Equal(have, want) {
		t.Errorf("operations:\n have %v\n want %v", have, want)
	}
	if unknown := gen.UnknownPrefixes(); len(unknown) != 0 {
		t.Errorf("reported as without prefix: %v", unknown)
	}
}
