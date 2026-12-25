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
)

// What a general binder reads depends on the verb: gin's ShouldBind takes the
// query string on a GET and the body on a POST (issue #1120). One extraction can
// serve several verbs, through a registration naming more than one or a handler
// that switches on r.Method, so the walk records both readings and
// settleVerbBindings gives each operation its own once the verbs are final.

// isGetOrHead reports whether method is one AllowForGetMethods is about.
func isGetOrHead(method string) bool {
	return strings.EqualFold(method, "GET") || strings.EqualFold(method, "HEAD")
}

// routeVerbs lists the verbs route's operations will have, as far as they are
// known during the walk: the registration's, or those the handler dispatches on.
func routeVerbs(route *RouteInfo) []string {
	if !route.MethodExplicit {
		if branches, _ := methodDispatchFor(route); len(branches) > 0 {
			if _, order, _ := dispatchRanges(branches); len(order) > 0 {
				return order
			}
		}
	}
	return append([]string{route.Method}, route.ExtraMethods...)
}

// countVerbs returns how many of verbs are among methods.
func countVerbs(verbs, methods []string) int {
	n := 0
	for _, v := range verbs {
		if verbIn(methods, v) {
			n++
		}
	}
	return n
}

func verbIn(methods []string, verb string) bool {
	return slices.ContainsFunc(methods, func(m string) bool { return strings.EqualFold(m, verb) })
}

// servesOnlyGet reports whether every operation of route is a GET or HEAD. A
// body no operation keeps is then never read, so its type leaves no component
// behind.
func servesOnlyGet(route *RouteInfo) bool {
	if route == nil {
		return false
	}
	return !slices.ContainsFunc(routeVerbs(route), func(v string) bool { return !isGetOrHead(v) })
}

// forGet returns the body r stands for on a GET or HEAD, or nil.
func (r *RequestInfo) forGet() *RequestInfo {
	if r == nil || !r.notOnGet {
		return r
	}
	return r.onGet
}

// settleVerbBindings drops from each route what its binders do not read under
// its verb. Routes split from one registration share their Params, so a filtered
// list is a new slice.
func settleVerbBindings(routes []*RouteInfo) {
	for _, route := range routes {
		if isGetOrHead(route.Method) {
			route.Request = route.Request.forGet()
		}
		if !slices.ContainsFunc(route.Params, func(p Parameter) bool { return len(p.methods) > 0 }) {
			continue
		}
		params := make([]Parameter, 0, len(route.Params))
		for _, p := range route.Params {
			if len(p.methods) > 0 && !verbIn(p.methods, route.Method) {
				continue
			}
			p.methods = nil
			params = append(params, p)
		}
		route.Params = params
	}
}
