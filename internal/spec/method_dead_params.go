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

// A handler's own r.Method arms scope its bodies (splitMethodDispatchRoutes),
// but the arms of what it calls, and of the middleware around it, decide what a
// verb reads just as much: `if r.Method == http.MethodPost { r.Form.Get("T") }
// else { r.Header.Get("Authorization") }` reads one of the two, never both. A
// parameter carries the verbs that cannot reach the read it was taken from, and
// is dropped from their operations once every route's verb is settled.
//
// Only reads reached through a function variable are marked (issue #999): that
// is where a whole middleware chain newly came into the walk. Reads reached any
// other way are documented as before.

// verbBit is the bit of a verb in a Parameter's deadFor set, or 0.
func verbBit(verb string) uint16 {
	i := slices.Index(dispatchVerbs, verb)
	if i < 0 {
		return 0
	}
	return 1 << uint(i)
}

// dispatchVerbs are the verbs an r.Method arm can name.
var dispatchVerbs = []string{"CONNECT", "DELETE", "GET", "HEAD", "OPTIONS", "PATCH", "POST", "PUT", "TRACE"}

// fileArms indexes every recorded r.Method dispatch by the file it is in.
func fileArms(meta *metadata.Metadata) map[string][]armScope {
	out := map[string][]armScope{}
	add := func(file string, branches []metadata.MethodBranch) {
		if file == "" || len(branches) == 0 {
			return
		}
		ranges, _, open := dispatchRanges(branches)
		out[file] = append(out[file], armScope{ranges: ranges, open: open})
	}
	for _, ds := range meta.LitDispatch {
		add(meta.StringPool.GetString(ds.File), ds.Branches)
	}
	for _, pkg := range meta.Packages {
		for _, file := range pkg.Files {
			for _, fn := range file.Functions {
				add(fileOfPosition(meta.StringPool.GetString(fn.Position)), fn.MethodDispatch)
			}
			for _, typ := range file.Types {
				for i := range typ.Methods {
					if ds := typ.Methods[i].Dispatch; ds != nil {
						add(meta.StringPool.GetString(ds.File), ds.Branches)
					}
				}
			}
		}
	}
	return out
}

// reachedThroughVariable reports whether a call through a function variable is
// among the calls that led to n, one written as an argument included
// (`mux.Handle("GET /x", wrap(h))`).
func (n *LazyNode) reachedThroughVariable() bool {
	for ; n != nil; n = n.parent {
		if n.viaVar || n.edge != nil && n.edge.ThroughVariable {
			return true
		}
	}
	return false
}

// deadVerbs returns the verbs that cannot reach a read made through these call
// sites: one of them is in an arm that the verb does not enter.
func (e *Extractor) deadVerbs(meta *metadata.Metadata, sites []codePos) uint16 {
	if meta == nil {
		return 0
	}
	if e.armsByFile == nil {
		e.armsByFile = fileArms(meta)
	}
	var dead uint16
	for _, s := range sites {
		for _, arms := range e.armsByFile[s.file] {
			for _, verb := range dispatchVerbs {
				arms.method = verb
				if !arms.inArm(s.line) && arms.inAnyArm(s.line) && !arms.inOpenArm(s.line) {
					dead |= verbBit(verb)
				}
			}
		}
	}
	return dead
}

// dropDeadParams removes from each route the parameters its verb never reads.
// A route whose verb is a guess keeps them all, as it may well be served the
// verb that does, unless a registration names that verb for the same path: the
// two are then one operation, and the verb is that one.
func dropDeadParams(routes []*RouteInfo) []*RouteInfo {
	type operation struct{ path, method string }
	guessed := func(r *RouteInfo) bool { return r.MethodGuessed && !r.MethodExplicit || r.VerbsUnknown }
	named := map[operation]bool{}
	for _, r := range routes {
		if !guessed(r) {
			named[operation{r.OpenAPIPath(), r.Method}] = true
		}
	}
	for i, r := range routes {
		bit := verbBit(r.Method)
		dead := func(p Parameter) bool { return p.deadFor&bit != 0 }
		if !slices.ContainsFunc(r.Params, dead) || guessed(r) && !named[operation{r.OpenAPIPath(), r.Method}] {
			continue
		}
		nr := *r // the parameters are shared with the other verbs' copies
		nr.Params = slices.DeleteFunc(slices.Clone(r.Params), dead)
		routes[i] = &nr
	}
	return routes
}
