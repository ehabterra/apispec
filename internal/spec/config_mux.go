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

// DefaultMethodExtractionConfig returns the default verb-from-handler-name
// method extraction rules used by frameworks that don't carry the HTTP
// method on the registration call itself (Mux's HandleFunc/Handle).
func DefaultMethodExtractionConfig() *MethodExtractionConfig {
	return &MethodExtractionConfig{
		MethodMappings: []MethodMapping{
			{Patterns: []string{"get", "list", "show", "find", "fetch", "retrieve"}, Method: "GET", Priority: 10},
			{Patterns: []string{"post", "create", "add", "new", "insert"}, Method: "POST", Priority: 10},
			{Patterns: []string{"put", "update", "edit", "modify", "replace"}, Method: "PUT", Priority: 10},
			{Patterns: []string{"delete", "remove", "destroy"}, Method: "DELETE", Priority: 10},
			{Patterns: []string{"patch", "partial"}, Method: "PATCH", Priority: 10},
			{Patterns: []string{"options"}, Method: "OPTIONS", Priority: 10},
			{Patterns: []string{"head"}, Method: "HEAD", Priority: 10},
		},
		UsePrefix:     true,
		UseContains:   true,
		CaseSensitive: false,
		DefaultMethod: "GET",
	}
}

// DefaultMuxConfig returns a default configuration for Gorilla Mux.
func DefaultMuxConfig() *APISpecConfig {
	return &APISpecConfig{
		Framework: FrameworkConfig{
			IgnoredHeaders: proxyHeaders(),
			// A handler passed as a value (r.Handle("/x", h)) is invoked through
			// http.Handler; without this its body is unreachable (issue #204).
			HandlerInterfaceMethods: []string{"ServeHTTP"},
			RoutePatterns: []RoutePattern{
				{
					CallRegex:        `^HandleFunc$`,
					PathFromArg:      true,
					HandlerFromArg:   true,
					PathArgIndex:     0,
					HandlerArgIndex:  1,
					RecvTypeRegex:    `^github\.com/gorilla/mux\.\*?Router$`,
					MethodExtraction: DefaultMethodExtractionConfig(),
				},
				{
					CallRegex:        `^Handle$`,
					PathFromArg:      true,
					HandlerFromArg:   true,
					PathArgIndex:     0,
					HandlerArgIndex:  1,
					RecvTypeRegex:    `^github\.com/gorilla/mux\.\*?Router$`,
					MethodExtraction: DefaultMethodExtractionConfig(),
				},
				{
					CallRegex:        `^HandlerFunc$`,
					HandlerFromArg:   true,
					HandlerArgIndex:  0,
					RecvTypeRegex:    `^github\.com/gorilla/mux\.\*?Route$`,
					MethodExtraction: DefaultMethodExtractionConfig(),
				},
				{
					CallRegex:              `^Handler$`,
					HandlerFromArg:         true,
					HandlerArgIndex:        0,
					RecvTypeRegex:          `^github\.com/gorilla/mux\.\*?Route$`,
					RouterHandlerTypeRegex: mountableRouterTypeRegex,
					MethodExtraction:       DefaultMethodExtractionConfig(),
				},
				{
					CallRegex:        `^Path$`,
					PathFromArg:      true,
					PathArgIndex:     0,
					RecvTypeRegex:    `^github\.com/gorilla/mux\.\*?(Router|Route)$`,
					MethodExtraction: DefaultMethodExtractionConfig(),
				},
				{
					// `Methods("GET").PathPrefix(p).Handler(h)` serves every path
					// under p. On a router PathPrefix is a mount, which has the
					// same setting (issue #832).
					CallRegex:        `^PathPrefix$`,
					PathFromArg:      true,
					PathArgIndex:     0,
					PathCatchAll:     "wildcard",
					RecvTypeRegex:    `^github\.com/gorilla/mux\.\*?Route$`,
					MethodExtraction: DefaultMethodExtractionConfig(),
				},
				{
					CallRegex:         `^Methods$`,
					MethodFromHandler: true,
					MethodArgIndex:    0,
					MethodArgVariadic: true,
					RecvTypeRegex:     `^github\.com/gorilla/mux\.\*?(Router|Route)$`,
					MethodExtraction:  DefaultMethodExtractionConfig(),
				},
			},
			RequestContext:  netHTTPRequestContext,
			CredentialReads: stdlibCredentialReads(),
			UpgradePatterns: frameworkUpgradePatterns(),
			ResponseContext: netHTTPResponseContext,
			RequestBodyPatterns: []RequestBodyPattern{
				jsonDecodeRequestPattern(".*json(iter)?\\.\\*?Decoder"),
				jsonUnmarshalRequestPattern("json"),
			},
			ResponsePatterns: append(append(append(netHTTPResponsePatterns(),
				nonJSONEncodePatterns()...),
				contentTypeResponsePattern(netHTTPResponseContext.ContentTypeWrites)),
				jsonEncodePattern(".*json(iter)?\\.\\*?Encoder"),
			),
			ParamPatterns: append([]ParamPattern{
				// gorilla/mux exposes path variables as a map: `mux.Vars(r)["id"]`.
				// The parameter name is a map key, not a call argument, so names
				// are recovered from the string-literal index keys used on the
				// Vars(...) result (intersected with the route's `{placeholder}`
				// segments).
				{
					CallRegex:      `^Vars$`,
					ParamIn:        "path",
					NameFromMapKey: true,
					RecvTypeRegex:  `^github\.com/gorilla/mux$`,
				},
			}, append(requestMultipartParamPatterns(), gorillaSchemaParamPatterns()...)...),
			SecurityPatterns: muxSecurityPatterns(),
			MountPatterns: []MountPattern{
				{
					CallRegex:     `^PathPrefix$`,
					PathFromArg:   true,
					PathArgIndex:  0,
					IsMount:       true,
					PathCatchAll:  "wildcard",
					RecvTypeRegex: `^github\.com/gorilla/mux\.\*?Router$`,
				},
				{
					CallRegex:     `^Subrouter$`,
					IsMount:       true,
					RecvTypeRegex: `^github\.com/gorilla/mux\.\*?Route$`,
				},
				{
					// `PathPrefix(p).Handler(http.StripPrefix(p, sub))` serves sub's
					// routes under p (issue #696). Without the wrapper mux hands
					// sub the full request path, so `.Handler(sub)` is no mount
					// at all and sub keeps its own paths; see StripWrappers.
					CallRegex:          `^Handler$`,
					RouterFromArg:      true,
					RouterArgIndex:     0,
					IsMount:            true,
					RecvTypeRegex:      `^github\.com/gorilla/mux\.\*?Route$`,
					RouterArgTypeRegex: mountableRouterTypeRegex,
					StripWrappers:      stdlibStripWrappers(),
				},
			},
		},
		Defaults: stdDefaults(http.StatusOK),
	}
}
