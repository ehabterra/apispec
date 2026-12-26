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
	"github.com/ehabterra/apispec/internal/metadata"
)

// Connection upgrades (issue #371).
//
// A handler that upgrades its connection answers the HTTP request with 101
// Switching Protocols and then speaks another protocol on the socket. There is
// no HTTP response body to find, so such a route used to come out as the
// mapper's no-response placeholder: a `default` response with an invented JSON
// object, and nothing saying the endpoint is a WebSocket. The upgrade call is
// the fact that says it, so it is recorded on the route, and the mapper turns
// it into the 101 the endpoint really sends.

// frameworkUpgradePatterns is the upgrade seed every framework config carries.
// The WebSocket libraries take a net/http writer and request (gin and echo hand
// theirs over as c.Writer / c.Request), so they are not tied to any router and
// one list serves all of them. Each entry is scoped by package or receiver, so
// it survives SecondaryView and merges as itself.
func frameworkUpgradePatterns() UpgradePatternList {
	return UpgradePatternList{
		// gorilla/websocket: upgrader.Upgrade(w, r, header).
		{CallRegex: `^Upgrade$`, RecvTypeRegex: `^github\.com/gorilla/websocket\.\*?Upgrader$`},
		// github.com/coder/websocket, and nhooyr.io/websocket before its move:
		// websocket.Accept(w, r, opts) is a package function.
		{CallRegex: `^Accept$`, PkgRegex: `^github\.com/coder/websocket$`},
		{CallRegex: `^Accept$`, PkgRegex: `^nhooyr\.io/websocket$`},
		// gofiber's websocket middleware: websocket.New(func(*websocket.Conn))
		// is the route's handler, and it upgrades before calling the function.
		// IsWebSocketUpgrade is deliberately absent: it only asks whether the
		// request wants an upgrade, and the middleware that asks may still
		// answer with an ordinary response.
		{CallRegex: `^New$`, PkgRegex: `^github\.com/gofiber/(contrib(/v\d+)?/websocket|websocket/v\d+)$`},
	}
}

// kind is the connection the pattern documents, or "" when it names one the
// mapper does not know how to describe.
func (p UpgradePattern) kind() ConnectionKind {
	switch p.Kind {
	case "", ConnectionWebSocket:
		return ConnectionWebSocket
	}
	return ""
}

// matchUpgrade returns the index of the first upgrade pattern the call
// matches, or -1.
func matchUpgrade(cp ContextProvider, call *metadata.Call, patterns []UpgradePattern) int {
	if cp == nil || call == nil {
		return -1
	}
	name := cp.GetString(call.Name)
	if name == "" {
		return -1
	}
	for i, p := range patterns {
		if p.CallRegex == "" || (p.PkgRegex == "" && p.RecvTypeRegex == "") || p.kind() == "" {
			continue
		}
		if re, err := cachedRegex(p.CallRegex); err != nil || !re.MatchString(name) {
			continue
		}
		if p.PkgRegex != "" {
			if re, err := cachedRegex(p.PkgRegex); err != nil || !re.MatchString(cp.GetString(call.Pkg)) {
				continue
			}
		}
		if p.RecvTypeRegex != "" && !matchesRecvType(cp, call, "", p.RecvTypeRegex) {
			continue
		}
		return i
	}
	return -1
}

// upgradeKind reports the connection the node's call switches its route to,
// or "" when it is not an upgrade. Memoized per edge, like the response and
// parameter matchers: the route walk asks for every node it visits, and a
// node's answer depends only on its call.
func (e *Extractor) upgradeKind(node TrackerNodeInterface) ConnectionKind {
	if e.cfg == nil || len(e.cfg.Framework.UpgradePatterns) == 0 || node == nil {
		return ""
	}
	edge := node.GetEdge()
	if edge == nil {
		return ""
	}
	patterns := e.cfg.Framework.UpgradePatterns
	idx, ok := e.upgradeByEdge[edge]
	if !ok {
		idx = int16(matchUpgrade(e.contextProvider, &edge.Callee, patterns))
		if e.upgradeByEdge == nil {
			e.upgradeByEdge = map[*metadata.CallGraphEdge]int16{}
		}
		e.upgradeByEdge[edge] = idx
	}
	if idx < 0 {
		return ""
	}
	return patterns[idx].kind()
}

// upgradeResponses is the response map of a route whose connection is
// upgraded: the 101 the upgrade sends, beside whatever HTTP responses the
// handler writes on its other paths (a 400 before the upgrade). The
// no-response placeholder is never among them: an upgrade is a response, and
// the placeholder's JSON object would describe a body the endpoint never sends
// (golden rule #7).
func upgradeResponses(respInfo map[string]*ResponseInfo) map[string]Response {
	responses := map[string]Response{}
	if len(respInfo) > 0 {
		responses = buildResponses(respInfo)
	}
	if _, ok := responses["101"]; !ok {
		responses["101"] = Response{Description: "Switching Protocols"}
	}
	return responses
}

// connectionExtensions are the operation extensions that mark a connection
// kind, so a reader of the document can tell the endpoint apart from an
// ordinary GET.
func connectionExtensions(kind ConnectionKind) map[string]interface{} {
	switch kind {
	case ConnectionWebSocket:
		return map[string]interface{}{"x-websocket": true}
	}
	return nil
}

// applyUpgradeMethod makes a WebSocket upgrade a source in the method chain
// (golden rule #8): a handshake is always GET (RFC 6455), so a route that
// upgrades and whose verb is only a guess — the POST default, or a verb read off
// the handler's name — is a GET.
//
// It runs after dispatch splitting because a split arm's verb is the switch's
// and must stay (the arm is not MethodGuessed, and neither is an explicit
// registration, which the router sends that verb only). Only a WebSocket
// forces a verb; any other connection kind leaves the chain alone. Routes are
// updated in place, in slice order, so no map order reaches the output.
func applyUpgradeMethod(routes []*RouteInfo) []*RouteInfo {
	for _, route := range routes {
		if route.Connection == ConnectionWebSocket && route.MethodGuessed && !route.MethodExplicit {
			route.Method = "GET"
			route.MethodGuessed = false
		}
	}
	return routes
}

// sameUpgradeProvenance keeps two registrations of one WebSocket handler apart
// while their verbs are still provisional: `HandleFunc("/ws", h)` (a guessed
// POST, soon GET) and `HandleFunc("POST /ws", h)` (an explicit POST) share
// Method until applyUpgradeMethod settles it, and merging them early would keep
// only the first one's flags and lose the other route. Anything that is not a
// WebSocket merges exactly as before.
func sameUpgradeProvenance(a, b *RouteInfo) bool {
	if a.Connection != ConnectionWebSocket && b.Connection != ConnectionWebSocket {
		return true
	}
	return a.MethodExplicit == b.MethodExplicit && a.MethodGuessed == b.MethodGuessed
}

// mergeSettledDuplicates folds routes that, once the upgrade verb is settled,
// share an identity (handler, mount, path, method) — the guessed registration
// that became GET and an explicit GET registration of the same handler. Only
// WebSocket routes are touched, so no other route set can change.
func mergeSettledDuplicates(routes []*RouteInfo) []*RouteInfo {
	out := routes[:0:0]
	for _, r := range routes {
		var kept *RouteInfo
		for _, o := range out {
			if r.Connection == ConnectionWebSocket && o.Connection == ConnectionWebSocket && o.Function == r.Function && o.MountPath == r.MountPath && o.Path == r.Path && o.Method == r.Method && o.verbsUnread() == r.verbsUnread() {
				kept = o
				break
			}
		}
		if kept == nil {
			out = append(out, r)
			continue
		}
		mergeRouteExtraction(kept, r)
	}
	return out
}
