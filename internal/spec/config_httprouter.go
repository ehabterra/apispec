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

import "net/http"

// httprouterRouterRecv is julienschmidt/httprouter's router, the receiver of
// every registration call.
const httprouterRouterRecv = `^github\.com/julienschmidt/httprouter\.\*?Router$`

// DefaultHttprouterConfig returns a default configuration for
// julienschmidt/httprouter.
//
// An httprouter handler is a net/http handler with the route's parameters
// passed alongside — func(http.ResponseWriter, *http.Request, Params) — so
// its request and response sides are net/http's, shared rather than restated.
// Only the registrations and the Params accessor are httprouter's own.
func DefaultHttprouterConfig() *APISpecConfig {
	return &APISpecConfig{
		Framework: FrameworkConfig{
			IgnoredHeaders: proxyHeaders(),
			// Handler(method, path, h) takes an http.Handler value, invoked
			// through ServeHTTP (issue #204).
			HandlerInterfaceMethods: []string{"ServeHTTP"},
			RoutePatterns: []RoutePattern{
				{
					// router.GET(path, handle). httprouter spells its verb
					// methods in capitals only, so the match is exact.
					CallRegex:       `^(GET|POST|PUT|DELETE|PATCH|OPTIONS|HEAD)$`,
					MethodFromCall:  true,
					PathFromArg:     true,
					HandlerFromArg:  true,
					PathArgIndex:    0,
					HandlerArgIndex: 1,
					RecvTypeRegex:   httprouterRouterRecv,
				},
				{
					// Handle(method, path, handle), and the adapters for a
					// plain http.Handler / http.HandlerFunc. The verb is the
					// first argument; one no OpenAPI path item can hold
					// (PROPFIND) documents no operation rather than a guessed
					// one.
					CallRegex:       `^Handle(r|rFunc)?$`,
					MethodFromArg:   true,
					PathFromArg:     true,
					HandlerFromArg:  true,
					MethodArgIndex:  0,
					PathArgIndex:    1,
					HandlerArgIndex: 2,
					RecvTypeRegex:   httprouterRouterRecv,
				},
				{
					// ServeFiles(path, fs) serves a directory tree on GET. Its
					// second argument is an http.FileSystem, not a handler, so
					// the pattern names none and the route is documented
					// without a handler body: file content, no invented schema.
					CallRegex:       `^ServeFiles$`,
					Method:          http.MethodGet,
					FileServer:      true,
					PathFromArg:     true,
					PathArgIndex:    0,
					HandlerArgIndex: -1,
					RecvTypeRegex:   httprouterRouterRecv,
				},
			},
			RequestContext:  netHTTPRequestContext,
			CredentialReads: stdlibCredentialReads(),
			UpgradePatterns: frameworkUpgradePatterns(),
			ResponseContext: netHTTPResponseContext,
			RequestBodyPatterns: []RequestBodyPattern{
				jsonDecodeRequestPattern(""),
				jsonUnmarshalRequestPattern(""),
			},
			ResponsePatterns: stdlibHandlerResponsePatterns(),
			ParamPatterns: append(append([]ParamPattern{
				{
					// ps.ByName("id"), and the same call on the Params the
					// Handler/HandlerFunc adapters leave in the request
					// context: httprouter.ParamsFromContext(ctx).ByName("id").
					// Both receivers are the Params slice.
					CallRegex:     "^ByName$",
					ParamIn:       "path",
					ParamArgIndex: 0,
					RecvTypeRegex: `^github\.com/julienschmidt/httprouter\.Params$`,
				},
			}, stdlibRequestParamPatterns()...),
				append(requestMultipartParamPatterns(), gorillaSchemaParamPatterns()...)...),
			SecurityPatterns: httprouterSecurityPatterns(),
		},
		Defaults: stdDefaults(http.StatusOK),
	}
}
