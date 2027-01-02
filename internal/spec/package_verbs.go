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
	"strings"

	"github.com/ehabterra/apispec/internal/metadata"
)

type verbListChain struct {
	call    string
	values  []string
	changed bool
}

func verbListChainOf(provider ContextProvider, cfg *APISpecConfig, edge *metadata.CallGraphEdge) *verbListChain {
	cp, ok := provider.(*ContextProviderImpl)
	if !ok || cp.meta == nil || edge == nil {
		return nil
	}
	if cp.verbChains == nil {
		cp.verbChains = directVerbListChains(cp, cfg)
	}
	return cp.verbChains[edge.Callee.ID()]
}

func directVerbListChains(cp *ContextProviderImpl, cfg *APISpecConfig) map[string]*verbListChain {
	routes := make([]*RoutePatternMatcherImpl, 0, len(cfg.Framework.RoutePatterns))
	for _, pattern := range cfg.Framework.RoutePatterns {
		routes = append(routes, NewRoutePatternMatcher(pattern, cfg, cp))
	}
	inner := map[string]bool{}
	for i := range cp.meta.CallGraph {
		cp.meta.Guard().Check()
		if parent := cp.meta.CallGraph[i].ChainParent; parent != nil {
			inner[parent.Callee.ID()] = true
		}
	}
	chains := map[string]*verbListChain{}
	for i := range cp.meta.CallGraph {
		cp.meta.Guard().Check()
		outer := &cp.meta.CallGraph[i]
		if inner[outer.Callee.ID()] {
			continue
		}
		if !spreadsPackageList(cp.meta, outer) {
			continue
		}
		var path, handler, subrouter bool
		var verbCalls int
		var list *verbListChain
		for call := outer; call != nil; call = call.ChainParent {
			variadic := false
			for _, route := range routes {
				if !route.MatchEdge(call) {
					continue
				}
				path = path || route.pattern.PathFromArg
				handler = handler || route.pattern.HandlerFromArg
				if route.pattern.MethodArgVariadic {
					variadic = true
					if found := spreadPackageList(cp.meta, call, route.pattern.MethodArgIndex); found != nil {
						list = found
					}
				}
			}
			if variadic {
				verbCalls++
			}
			subrouter = subrouter || opensSubrouter(cp, cfg, call)
		}
		if list == nil || verbCalls != 1 || !path || !handler || subrouter {
			continue
		}
		for call := outer; call != nil; call = call.ChainParent {
			chains[call.Callee.ID()] = list
		}
	}
	return chains
}

func spreadsPackageList(meta *metadata.Metadata, outer *metadata.CallGraphEdge) bool {
	for call := outer; call != nil; call = call.ChainParent {
		if spreadPackageList(meta, call, len(call.Args)-1) != nil {
			return true
		}
	}
	return false
}

func spreadPackageList(meta *metadata.Metadata, call *metadata.CallGraphEdge, index int) *verbListChain {
	if index < 0 || index != len(call.Args)-1 || call.Args[index] != spreadArgOf(call) {
		return nil
	}
	arg := call.Args[index]
	for arg != nil && arg.GetKind() == metadata.KindParen {
		arg = arg.X
	}
	if arg == nil || arg.Var == nil {
		return nil
	}
	values, changed, ok := meta.PackageStringList(*arg.Var)
	if !ok {
		return nil
	}
	return &verbListChain{call: call.Callee.ID(), values: values, changed: changed}
}

func opensSubrouter(cp *ContextProviderImpl, cfg *APISpecConfig, call *metadata.CallGraphEdge) bool {
	name := cp.GetString(call.Callee.Name)
	return slices.ContainsFunc(cfg.Framework.MountPatterns, func(p MountPattern) bool {
		return p.IsMount && !p.PathFromArg && !p.RouterFromArg &&
			NewMountPatternMatcher(p, cfg, cp).matchPattern(p.CallRegex, name) &&
			matchesRecvType(cp, &call.Callee, p.RecvType, p.RecvTypeRegex)
	})
}

func (r *RoutePatternMatcherImpl) packageListVerbs(edge *metadata.CallGraphEdge) []string {
	list := verbListChainOf(r.contextProvider, r.cfg, edge)
	if list == nil || list.changed || list.call != edge.Callee.ID() {
		return nil
	}
	var verbs []string
	for _, value := range list.values {
		if verb := strings.ToUpper(value); r.isValidHTTPMethod(verb) && !slices.Contains(verbs, verb) {
			verbs = append(verbs, verb)
		}
	}
	return verbs
}
