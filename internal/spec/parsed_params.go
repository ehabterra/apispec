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

import (
	"go/constant"
	"go/token"
	"strings"

	"github.com/ehabterra/apispec/internal/metadata"
)

// parsedType is the schema a parse function's accepted strings stand for, and
// the Go kind a default's text is read as.
type parsedType struct {
	schema Schema
	kind   string
}

// stringParsers is what a parameter means once a parse function has accepted
// it (issue #911). The accessors come from the framework's ParamPatterns; these
// functions are the standard library's, the same under every framework.
var stringParsers = map[string]parsedType{
	"strconv.Atoi":       {schema: Schema{Type: "integer"}, kind: "int"},
	"strconv.ParseInt":   {schema: Schema{Type: "integer"}, kind: "int64"},
	"strconv.ParseUint":  {schema: Schema{Type: "integer", Minimum: floatBound(0)}, kind: "uint64"},
	"strconv.ParseFloat": {schema: Schema{Type: "number"}, kind: "float64"},
	"strconv.ParseBool":  {schema: Schema{Type: "boolean"}, kind: "bool"},
}

// parsedTypeOf is the type a parse stands for. Only a decimal ParseInt reads
// what a JSON number spells: base 16 accepts `ff`, and base 0 `0x10`.
func parsedTypeOf(parse *metadata.ParsedResult) (parsedType, bool) {
	if parse == nil {
		return parsedType{}, false
	}
	switch parse.Func {
	case "strconv.ParseInt", "strconv.ParseUint":
		if len(parse.Args) == 0 || parse.Args[0] != "10" {
			return parsedType{}, false
		}
	}
	typ, ok := stringParsers[parse.Func]
	return typ, ok
}

// applyParsedType documents a parameter as the type its handler insists on.
// Only a plain string is refined: a route constraint, or a type read off the
// accessor, already says more.
func applyParsedType(param *Parameter, parse *metadata.ParsedResult) {
	typ, ok := parsedTypeOf(parse)
	if !ok || param == nil {
		return
	}
	if schema := refineString(param.Schema, typ.schema, defaultKind(parse, typ.kind)); schema != nil {
		param.Schema = schema
		param.parsed = true
	}
}

// applyTypeArgument documents a parameter as the type a generic accessor was
// asked for (ParamPattern.TypeParam). A multi-value accessor returns a slice of
// it, so there it is what one occurrence holds. The accessor's fallback is a Go
// value, not the text a client sends.
func applyTypeArgument(param *Parameter, kind string) {
	if kind == "" || kind == "string" || param == nil || param.Schema == nil {
		return
	}
	typ := basicNumberSchema(kind)
	if kind == "bool" {
		typ = &Schema{Type: "boolean"}
	}
	own := *param.Schema
	fallback, _ := own.Default.(string)
	own.Default = nil
	switch {
	case typ == nil:
		// A type with a text form of its own: `5*time.Second` is not what a
		// client writes.
	case own.Type == "array":
		if items := refineString(own.Items, *typ, kind); items != nil {
			own.Items = items
			param.parsed = true
		}
	default:
		if refined := refineString(&own, *typ, kind); refined != nil {
			own = *refined
			param.parsed = true
		}
		// A route constraint may have given the schema its type already.
		if value, ok := goScalar(kind, fallback); ok && own.Type == typ.Type {
			own.Default = value
		}
	}
	param.Schema = &own
}

// goScalar reads a Go literal as a value of kind: `0x10` is 16 and `010` is 8,
// which the text of a request is not.
func goScalar(kind, literal string) (any, bool) {
	if literal == "" {
		return nil, false
	}
	if value := constant.MakeFromLiteral(literal, token.INT, 0); value.Kind() == constant.Int {
		literal = value.ExactString()
	}
	return convertScalarDefault(kind, literal)
}

// refineString returns typ in place of a schema that says only "string", with
// its default read as kind, or nil when the schema says more.
func refineString(from *Schema, typ Schema, kind string) *Schema {
	var fallback any
	if from != nil {
		plain := *from
		fallback, plain.Default = plain.Default, nil
		if plain.Type != "string" || !isBareSchema(&plain) {
			return nil
		}
	}
	schema := typ
	schema.Minimum = cloneBound(schema.Minimum)
	// The accessor's own fallback (`c.DefaultQuery("page", "1")`) is text; the
	// parameter's default is what that text parses to.
	if text, isText := fallback.(string); isText {
		if value, converted := convertScalarDefault(kind, text); converted {
			schema.Default = value
		}
	}
	return &schema
}

// defaultKind is the Go kind an accessor's fallback is read as: the parse's own,
// narrowed to the bit size it asks for, so a fallback the handler itself would
// refuse (`ParseUint("300", 10, 8)`) is not documented.
func defaultKind(parse *metadata.ParsedResult, kind string) string {
	if len(parse.Args) == 0 {
		return kind
	}
	sized := strings.TrimSuffix(kind, "64") + parse.Args[len(parse.Args)-1]
	if _, known := scalarBits[sized]; known && strings.HasSuffix(kind, "64") {
		return sized
	}
	return kind
}

// isBareSchema reports whether a schema says nothing beyond its type.
func isBareSchema(s *Schema) bool {
	return s.Format == "" && s.Pattern == "" && len(s.Enum) == 0 && s.Ref == "" &&
		s.MinLength == nil && s.MaxLength == nil
}

func cloneBound(bound *float64) *float64 {
	if bound == nil {
		return nil
	}
	return floatBound(*bound)
}

// parsedAccessorKeys is what each path variable is parsed by, for a framework
// whose accessor returns a map (`mux.Vars(r)["id"]`). A key is there only when
// every read of it is seen and parsed: a handler that also hands the request to
// a helper that reads the map has reads this cannot name, so it has none.
func (e *Extractor) parsedAccessorKeys(route *RouteInfo, accessor ParamPattern) map[string]*metadata.ParsedResult {
	meta := route.Metadata
	reach := e.accessorReach(meta, accessor)
	handler := handlerCallerName(route)
	keys := map[string]*metadata.ParsedResult{}
	for i := range meta.CallGraph {
		meta.Guard().Check()
		edge := &meta.CallGraph[i]
		if !callerIs(meta, edge, handler) || getString(meta, edge.Caller.Pkg) != route.Package {
			continue
		}
		if !edgeMatchesAccessor(meta, edge, accessor) {
			if reach[edge.Callee.BaseID()] {
				return nil
			}
			continue
		}
		if edge.ParsedKeys == nil {
			return nil
		}
		for key, parse := range edge.ParsedKeys {
			if known, seen := keys[key]; seen && !sameParsedType(known, parse) {
				parse = nil
			}
			keys[key] = parse
		}
	}
	return keys
}

// handlerCallerName is the route's handler as callerName spells it.
func handlerCallerName(route *RouteInfo) string {
	name := handlerDeclName(route)
	i := strings.LastIndexByte(name, '.')
	if i < 0 || strings.HasPrefix(name, metadata.FuncLitPrefix) {
		return name
	}
	if recv := receiverTypeName(route.Metadata, route.Package, name[:i]); recv != "" {
		return recv + name[i:]
	}
	return name
}

// callerName is the function an edge is in, a method with its receiver
// (`Handler.Get`): two types may both have a Get.
func callerName(meta *metadata.Metadata, edge *metadata.CallGraphEdge) string {
	name := getString(meta, edge.Caller.Name)
	if recv := strings.TrimPrefix(getString(meta, edge.Caller.RecvType), "*"); recv != "" {
		return recv + "." + name
	}
	return name
}

// callerIs reports whether an edge is in the function handlerCallerName names.
// It is asked of every edge for every route, so the plain name, which rules out
// nearly all of them, is compared before callerName builds one.
func callerIs(meta *metadata.Metadata, edge *metadata.CallGraphEdge, handler string) bool {
	return strings.HasSuffix(handler, getString(meta, edge.Caller.Name)) && callerName(meta, edge) == handler
}

// handlerMakes reports whether the route's own handler makes a call, rather
// than a function it calls.
func handlerMakes(route *RouteInfo, edge *metadata.CallGraphEdge) bool {
	meta := route.Metadata
	return meta != nil && callerIs(meta, edge, handlerCallerName(route)) &&
		getString(meta, edge.Caller.Pkg) == route.Package
}

// sameParsedType reports whether two parses document the same type.
func sameParsedType(a, b *metadata.ParsedResult) bool {
	typeA, okA := parsedTypeOf(a)
	typeB, okB := parsedTypeOf(b)
	return okA && okB && typeA.kind == typeB.kind
}
