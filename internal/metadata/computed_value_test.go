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

package metadata

import (
	"go/constant"
	"go/token"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func roundTripVariable(t *testing.T, v *Variable) Variable {
	t.Helper()
	b, err := yaml.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var back Variable
	if err := yaml.Unmarshal(b, &back); err != nil {
		t.Fatalf("unmarshal %q: %v", b, err)
	}
	return back
}

func TestComputedValueRoundTrip(t *testing.T) {
	big := constant.MakeFromLiteral("123456789012345678901234567890", token.INT, 0)
	cases := map[string]constant.Value{
		"string":        constant.MakeString("X-Test"),
		"escapes":       constant.MakeString("a\"b\\c\n\t</items>; rel=\"next\" \x00 é"),
		"long string":   constant.MakeString(strings.Repeat("/long/route/segment", 10)),
		"empty string":  constant.MakeString(""),
		"float":         constant.MakeFromLiteral("3.14159", token.FLOAT, 0),
		"tiny float":    constant.MakeFromLiteral("1e-300", token.FLOAT, 0),
		"huge float":    constant.MakeFromLiteral("1e400", token.FLOAT, 0),
		"big int":       big,
		"negative int":  constant.MakeInt64(-42),
		"zero (iota)":   constant.MakeInt64(0),
		"iota int":      constant.MakeInt64(7),
		"true":          constant.MakeBool(true),
		"false":         constant.MakeBool(false),
		"negative big":  constant.UnaryOp(token.SUB, big, 0),
		"integral flt":  constant.ToFloat(constant.MakeInt64(3)),
		"negative flot": constant.MakeFromLiteral("-0.5", token.FLOAT, 0),
	}
	for name, orig := range cases {
		t.Run(name, func(t *testing.T) {
			back := roundTripVariable(t, &Variable{ComputedValue: orig})
			got, ok := back.ComputedValue.(constant.Value)
			if !ok {
				t.Fatalf("ComputedValue = %#v, want a constant.Value", back.ComputedValue)
			}
			if got.Kind() != orig.Kind() {
				t.Errorf("Kind = %v, want %v", got.Kind(), orig.Kind())
			}
			if !constant.Compare(got, token.EQL, orig) {
				t.Errorf("value = %s, want %s", got.ExactString(), orig.ExactString())
			}
		})
	}
}

func TestComputedValueLegacyEmptyMapIsUnresolved(t *testing.T) {
	var v Variable
	if err := yaml.Unmarshal([]byte("name: 1\ncomputed_value: {}\nposition: 3\n"), &v); err != nil {
		t.Fatal(err)
	}
	if v.ComputedValue != nil {
		t.Errorf("legacy {} loaded as %#v, want nil", v.ComputedValue)
	}
	if v.Name != 1 || v.Position != 3 {
		t.Errorf("other fields lost: %+v", v)
	}
}

func TestComputedValueUnrestorableIsNil(t *testing.T) {
	for _, src := range []string{
		"computed_value: {kind: int, value: nope}",
		"computed_value: {kind: bool, value: maybe}",
		"computed_value: {kind: float, value: zzz}",
		"computed_value: {kind: weird, value: x}",
		"computed_value: {kind: string}",
		"computed_value: {kind: string, value: null}",
		"computed_value: scalar",
		"computed_value: [1, 2]",
	} {
		var v Variable
		if err := yaml.Unmarshal([]byte(src), &v); err != nil {
			t.Fatalf("%s: %v", src, err)
		}
		if v.ComputedValue != nil {
			t.Errorf("%s: loaded %#v, want nil", src, v.ComputedValue)
		}
	}
}

func TestComputedValueNotWrittenWhenUnrestorable(t *testing.T) {
	for _, cv := range []any{nil, "plain", constant.MakeImag(constant.MakeInt64(1))} {
		b, err := yaml.Marshal(&Variable{Name: 1, ComputedValue: cv})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), computedValueKey) {
			t.Errorf("%#v wrote %q, want no computed_value", cv, b)
		}
	}
}

func TestComputedValueSerialisationDeterministic(t *testing.T) {
	v := &Variable{Name: 1, ComputedValue: constant.MakeString("x"), Position: 2}
	a, _ := yaml.Marshal(v)
	b, _ := yaml.Marshal(v)
	if string(a) != string(b) {
		t.Errorf("unstable output:\n%s\n%s", a, b)
	}
}

func TestComputedValueLegacyScalarsAliasesAndInf(t *testing.T) {
	load := func(t *testing.T, doc string) Variable {
		t.Helper()
		var m map[string]Variable
		if err := yaml.Unmarshal([]byte(doc), &m); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		return m["v"]
	}
	cv := func(v Variable) constant.Value {
		c, _ := v.ComputedValue.(constant.Value)
		return c
	}
	if got := cv(load(t, "v:\n  name: 1\n  computed_value: 42\n")); got == nil || got.ExactString() != "42" {
		t.Errorf("legacy int: got %v", got)
	}
	if got := cv(load(t, "v:\n  name: 1\n  computed_value: true\n")); got == nil || got.ExactString() != "true" {
		t.Errorf("legacy bool: got %v", got)
	}
	alias := "x:\n  name: 1\n  computed_value: &a {kind: string, value: hi}\nv:\n  name: 1\n  computed_value: *a\n"
	if got := cv(load(t, alias)); got == nil || constant.StringVal(got) != "hi" {
		t.Errorf("alias: got %v", got)
	}
	merge := "x: &a\n  name: 1\n  computed_value: {kind: string, value: hi}\nv:\n  <<: *a\n"
	if got := cv(load(t, merge)); got == nil || constant.StringVal(got) != "hi" {
		t.Errorf("merge: got %v", got)
	}
	for _, inf := range []string{"Inf", "-Inf"} {
		doc := "v:\n  name: 1\n  computed_value: {kind: float, value: " + inf + "}\n"
		if got := cv(load(t, doc)); got != nil {
			t.Errorf("%s must stay unresolved, got %v", inf, got)
		}
	}
	if got := cv(load(t, "v:\n  name: 1\n  computed_value: 1.5\n")); got != nil {
		t.Errorf("legacy float scalar stays unresolved, got %v", got)
	}
}

func TestComputedValueExplicitEmptyStringKept(t *testing.T) {
	var v Variable
	if err := yaml.Unmarshal([]byte(`computed_value: {kind: string, value: ""}`), &v); err != nil {
		t.Fatal(err)
	}
	cv, ok := v.ComputedValue.(constant.Value)
	if !ok || cv.Kind() != constant.String || constant.StringVal(cv) != "" {
		t.Errorf("loaded %#v, want empty string constant", v.ComputedValue)
	}
}
