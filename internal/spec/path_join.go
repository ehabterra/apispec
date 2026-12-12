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
	"path"

	"github.com/ehabterra/apispec/internal/metadata"
)

// joinedPath resolves a path written as a stdlib `path.Join` call (issue #708):
//
//	func (r *Router) Join(p string, h http.HandlerFunc) { r.chi.Get(path.Join("/fixed", p), h) }
//
// `"/fixed" + p` already resolved through the concatenation rung, and the Join
// spelling of the same route fell off the ladder as a path built at runtime, so
// the route was reported and left out of the document.
//
// Each argument is resolved by the same ladder a concatenation operand is — a
// literal or constant, the argument a caller bound to a parameter, a local's
// assignments — and the results are joined by path.Join itself, so the
// cleaning (a trailing slash dropped, `//` and `..` collapsed) is exactly what
// the server registers. With no node (a call-site rung with no frame to read
// in) only frame-free arguments are accepted, as callSiteArgValue does.
//
// Every argument must resolve, or the call declines as a whole. Joining the
// parts that did resolve and dropping the rest would document `/fixed` for a
// route the server serves at `/fixed/<something>` (golden rule #7); declining
// leaves the call to the placeholder, which #428 reports instead.
//
// The function is identified by its declaring package as metadata recorded it
// (calleePkgOf) and its name (calleeNameOf), never by how the call is spelled:
// an import alias still resolves, and a module's own `Join` — or
// `strings.Join`, which inserts no separator — is not taken for it.
func (b *BasePatternMatcher) joinedPath(call *metadata.CallArgument, node TrackerNodeInterface, at codePos, depth int) (string, bool) {
	if !isPathJoin(call) || depth >= maxPathVarDepth {
		return "", false
	}
	// `path.Join(parts...)` hands over a slice whose elements the ladder
	// cannot read one by one.
	if call.Spread {
		return "", false
	}
	parts := make([]string, 0, len(call.Args))
	for _, arg := range call.Args {
		if arg == nil {
			return "", false
		}
		var (
			v  string
			ok bool
		)
		if node == nil {
			v, ok = b.callSiteArgValue(arg, depth+1)
		} else {
			v, ok = b.pathValue(arg, node, at, depth+1)
		}
		if !ok {
			return "", false
		}
		parts = append(parts, v)
	}
	return path.Join(parts...), true
}

// isPathJoin reports whether a call invokes the standard library's path.Join.
func isPathJoin(call *metadata.CallArgument) bool {
	if call == nil || call.GetKind() != metadata.KindCall {
		return false
	}
	return calleeNameOf(call.Fun) == "Join" && calleePkgOf(call.Fun) == "path"
}
