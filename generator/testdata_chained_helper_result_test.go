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

	"github.com/ehabterra/apispec/internal/spec"
)

// TestTestdata_ChainedHelperResult pins the frame of a call made inline on a
// helper's result (issue #639):
//
//	w.Header().Set("Content-Type", "application/manifest+json")
//	_ = codec.NewEncoder(w).Encode(m)
//
// Encode hangs beneath the call inside NewEncoder that produced the encoder,
// like its assigned form, but it is still a statement of the handler. Read as
// part of NewEncoder's frame, it no longer paired with the handler's
// declaration and documented application/json beside it. That happened when
// the handler is reached through a registration wrapper's argument frames.
func TestTestdata_ChainedHelperResult(t *testing.T) {
	out := loadTestdata(t, "chained_helper_result", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)

	cases := []struct {
		path string
		want string // the 200's media types, comma-joined
	}{
		{"/routed-inline", "application/manifest+json"},
		// The assigned form and direct registration: the controls.
		{"/routed-assigned", "application/manifest+json"},
		{"/plain-inline", "application/manifest+json"},
		// Nothing declared: the encoder's bytes stay JSON.
		{"/routed-undeclared", "application/json"},
		// Change detector: a helper that encodes beneath the handler's
		// declaration, with the handler reached through the wrapper's argument
		// frames, also documents the JSON default. The same happens with
		// encoding/json called directly, and before #639, so the cause is not
		// the helper's result. When the declaration reaches that helper, this
		// becomes manifest+json only.
		{"/routed-helper", "application/json,application/manifest+json"},
	}
	for _, tc := range cases {
		op := opFor(out.Paths[tc.path], "GET")
		if op == nil {
			t.Errorf("GET %s missing; have %v", tc.path, mapPathKeys(out.Paths))
			continue
		}
		if got := strings.Join(statusKeys(op), ","); got != "200" {
			t.Errorf("GET %s statuses = %s, want 200", tc.path, got)
			continue
		}
		if got := strings.Join(contentTypesOf(op, "200"), ","); got != tc.want {
			t.Errorf("GET %s 200 content = %s, want %s", tc.path, got, tc.want)
		}
	}
}
