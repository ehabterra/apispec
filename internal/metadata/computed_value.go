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
	"math/big"

	"gopkg.in/yaml.v3"
)

// Variable.ComputedValue holds a live go/constant.Value, whose concrete types
// have only unexported fields: yaml reflection wrote a string, float or big
// int as `{}`, and a loaded `{}` is a non-nil empty map that a consumer reads
// as a resolved value (`map[]`). The serialised form below is the constant's
// kind plus its exact text, so a loaded Variable carries a real constant.Value
// again; a value that cannot be restored loads as nil, i.e. unresolved.

const computedValueKey = "computed_value"

// computedValueYAML is the on-disk shape of a constant.Value.
type computedValueYAML struct {
	Kind string `yaml:"kind"`
	// Value is a pointer so a missing or null payload is distinguishable from
	// an explicit empty string, which is a real constant.
	Value *string `yaml:"value"`
}

func strp(s string) *string { return &s }

// encodeComputedValue returns the serialisable form of a computed value, or
// nil when it has none that can be restored (complex constants, and plain
// values that never were a constant.Value).
func encodeComputedValue(v any) *computedValueYAML {
	cv, ok := v.(constant.Value)
	if !ok {
		return nil
	}
	switch cv.Kind() {
	case constant.String:
		return &computedValueYAML{Kind: "string", Value: strp(constant.StringVal(cv))}
	case constant.Bool:
		return &computedValueYAML{Kind: "bool", Value: strp(cv.ExactString())}
	case constant.Int:
		return &computedValueYAML{Kind: "int", Value: strp(cv.ExactString())}
	case constant.Float:
		return &computedValueYAML{Kind: "float", Value: strp(cv.ExactString())}
	}
	return nil
}

// decodeComputedValue rebuilds a constant.Value, or returns nil when the text
// does not restore one.
func decodeComputedValue(c computedValueYAML) constant.Value {
	if c.Value == nil {
		return nil
	}
	val := *c.Value
	switch c.Kind {
	case "string":
		return constant.MakeString(val)
	case "bool":
		switch val {
		case "true":
			return constant.MakeBool(true)
		case "false":
			return constant.MakeBool(false)
		}
	case "int":
		if i, ok := new(big.Int).SetString(val, 10); ok {
			return constant.Make(i)
		}
	case "float":
		if r, ok := new(big.Rat).SetString(val); ok {
			return constant.ToFloat(constant.Make(r))
		}
		if f, _, err := big.ParseFloat(val, 0, 512, big.ToNearestEven); err == nil && !f.IsInf() {
			return constant.ToFloat(constant.Make(f))
		}
	}
	return nil
}

// MarshalYAML writes ComputedValue in its restorable form. The rest of the
// Variable goes through the ordinary struct encoding so field order and the
// goldens do not move.
func (v Variable) MarshalYAML() (interface{}, error) {
	type plain Variable
	var n yaml.Node
	if err := n.Encode(plain(v)); err != nil {
		return nil, err
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value != computedValueKey {
			continue
		}
		enc := encodeComputedValue(v.ComputedValue)
		if enc == nil {
			n.Content = append(n.Content[:i], n.Content[i+2:]...)
			break
		}
		var val yaml.Node
		if err := val.Encode(enc); err != nil {
			return nil, err
		}
		n.Content[i+1] = &val
		break
	}
	return &n, nil
}

// UnmarshalYAML restores ComputedValue to a constant.Value. Legacy metadata
// wrote `{}` for most constants; that, and anything else unrestorable, loads
// as nil rather than as an empty map.
func (v *Variable) UnmarshalYAML(node *yaml.Node) error {
	type plain Variable
	var p plain
	if err := node.Decode(&p); err != nil {
		return err
	}
	p.ComputedValue = restoreComputedValue(node)
	*v = Variable(p)
	return nil
}

// restoreComputedValue reads the computed_value field of a Variable node. The
// field is decoded through a struct so YAML merge keys apply, and an alias is
// followed to its anchor. Legacy metadata also wrote plain integer and bool
// scalars (the types yaml could still reflect); those restore to constants.
func restoreComputedValue(node *yaml.Node) constant.Value {
	var f struct {
		CV yaml.Node `yaml:"computed_value"`
	}
	if node.Decode(&f) != nil {
		return nil
	}
	n := &f.CV
	if n.Kind == yaml.AliasNode && n.Alias != nil {
		n = n.Alias
	}
	switch n.Kind {
	case yaml.MappingNode:
		var c computedValueYAML
		if n.Decode(&c) == nil {
			return decodeComputedValue(c)
		}
	case yaml.ScalarNode:
		switch n.Tag {
		case "!!int":
			var i int64
			if n.Decode(&i) == nil {
				return constant.MakeInt64(i)
			}
			var u uint64
			if n.Decode(&u) == nil {
				return constant.MakeUint64(u)
			}
		case "!!bool":
			var b bool
			if n.Decode(&b) == nil {
				return constant.MakeBool(b)
			}
		}
	}
	return nil
}
