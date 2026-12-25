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
	"slices"

	"github.com/ehabterra/apispec/internal/metadata"
)

func (e *Extractor) addRequestIndexParams(route *RouteInfo, baseID string, node TrackerNodeInterface) {
	if route.Metadata == nil {
		return
	}
	written := map[metadata.RequestIndexRead]bool{}
	for _, read := range route.Metadata.RequestIndexReads(baseID) {
		name := read.Key
		if read.KeyParam != "" {
			name = e.boundConstant(node, read.KeyParam)
		}
		target := metadata.RequestIndexRead{Request: read.Request, Member: read.Member, Query: read.Query, PostForm: read.PostForm, Key: name}
		if read.Written {
			written[target] = true
			continue
		}
		if name == "" || written[target] || !read.Member && !e.indexesIncomingRequest(node, baseID, read.Request) {
			continue
		}
		in := paramInForm
		switch {
		case read.Query:
			in = "query"
		case read.PostForm:
			in = paramInPostForm
		}
		route.indexParams = appendDistinctParams(route.indexParams, []Parameter{{
			Name:   name,
			In:     in,
			Schema: &Schema{Type: "array", Items: &Schema{Type: "string"}},
		}})
	}
}

func (e *Extractor) indexesIncomingRequest(node TrackerNodeInterface, function, param string) bool {
	if node == nil {
		return true
	}
	w := requestOriginWalker{
		cp:            e.contextProvider,
		requestTypes:  compileAll(e.cfg.Framework.RequestContext.TypeRegexes),
		outboundBuilt: true,
	}
	if node.GetEdge() != nil {
		if bound, ok := node.GetEdge().ParamArgMap[param]; ok {
			return w.valueOrigin(&bound, node, 1) != requestOriginElsewhere
		}
	}
	origin, _ := w.originFromCallersOf(param, function, 0)
	return origin != requestOriginElsewhere
}

func (e *Extractor) boundConstant(node TrackerNodeInterface, param string) string {
	if node == nil || node.GetEdge() == nil {
		return ""
	}
	bound, ok := node.GetEdge().ParamArgMap[param]
	if !ok {
		return ""
	}
	arg, _ := resolveValueThroughParams(&bound, node)
	text, _ := constantText(arg)
	return text
}

func constantText(arg *metadata.CallArgument) (string, bool) {
	if arg == nil {
		return "", false
	}
	switch arg.GetKind() {
	case metadata.KindParen:
		return constantText(arg.X)
	case metadata.KindBinary:
		left, leftOK := constantText(arg.X)
		right, rightOK := constantText(arg.Fun)
		if arg.GetValue() == "+" && leftOK && rightOK {
			return left + right, true
		}
	case metadata.KindLiteral:
		return literalValue(arg.GetValue()), true
	case metadata.KindIdent, metadata.KindSelector:
		if value := arg.GetValue(); value != "" {
			return literalValue(value), true
		}
	}
	return "", false
}

func mergeRequestIndexParams(route *RouteInfo) {
	queried := !methodTakesRequestBody(route.Method) || route.Request != nil
	for _, p := range route.indexParams {
		if !slices.ContainsFunc(route.Params, func(have Parameter) bool {
			return len(have.methods) == 0 && have.Name == p.Name && (have.In == p.In ||
				queried && (have.In == paramInForm && p.In == "query" || have.In == "query" && p.In == paramInForm))
		}) {
			route.Params = append(route.Params, p)
		}
	}
	route.indexParams = nil
}
