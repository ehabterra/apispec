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

package spec

import "testing"

func TestApplyTypeArgument(t *testing.T) {
	// A constraint gave the type and a bound already: both stay, and the
	// fallback becomes a value of that type.
	p := &Parameter{Schema: &Schema{Type: "integer", Maximum: floatBound(9), Default: "1"}}
	applyTypeArgument(p, "int")
	if p.Schema.Default != int64(1) || p.Schema.Maximum == nil || p.Schema.Type != "integer" {
		t.Errorf("constrained schema = %+v", p.Schema)
	}
	// A value the type cannot hold is no default.
	p = &Parameter{Schema: &Schema{Type: "string", Default: "300"}}
	applyTypeArgument(p, "uint8")
	if p.Schema.Default != nil || p.Schema.Type != "integer" {
		t.Errorf("out of range default = %+v", p.Schema)
	}
	// An unread type argument changes nothing.
	p = &Parameter{Schema: &Schema{Type: "string", Default: "x"}}
	applyTypeArgument(p, "")
	if p.Schema.Default != "x" {
		t.Errorf("schema without a type argument = %+v", p.Schema)
	}
}
