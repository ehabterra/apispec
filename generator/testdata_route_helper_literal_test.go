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

package generator

import (
	"strings"
	"testing"

	intspec "github.com/ehabterra/apispec/internal/spec"
	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_RouteHelperLiteral covers a function literal that captures a
// router and is called with each route's path and handler (`handleFunc :=
// func(pattern string, h ...) { mux.HandleFunc(pattern, h) }`). Every call is
// one route, with its own path, method and response, under the prefix of the
// captured router. The documents were none at all, or one path with the
// parameter's name as a placeholder.
func TestTestdata_RouteHelperLiteral(t *testing.T) {
	for _, tc := range []struct {
		fixture string
		cfg     *spec.APISpecConfig
		// Every operation of the document, and the type its 200 response holds.
		want map[string]string
	}{
		{"route_helper_literal_http", spec.DefaultHTTPConfig(), map[string]string{
			"GET /users": "User", "POST /orders": "Order",
			"GET /v2/orders/{id}": "Order", "GET /v2/users": "User",
		}},
		{"route_helper_literal_chi", spec.DefaultChiConfig(), map[string]string{
			"GET /users": "User", "POST /orders": "Order", "GET /shadowed": "Order",
			"GET /secure/users": "User", "GET /secure/orders": "Order",
			"GET /admin/stats": "Order", "GET /pub/users": "User", "GET /pub/orders": "Order",
			"GET /v1/users": "User", "GET /v1/orders": "Order",
			"GET /v2/users": "User", "GET /v2/orders": "Order",
			"GET /m1/list": "User", "GET /m2/list": "Order",
		}},
		{"route_helper_literal_gin", spec.DefaultGinConfig(), map[string]string{
			"GET /api/users": "User", "GET /api/orders": "Order",
			"GET /users": "User", "POST /orders": "Order",
			"GET /api/m1/list": "User", "GET /api/m2/list": "Order",
			"GET /c1/list": "User", "GET /c2/list": "Order",
			// The one direct call of a helper that is also handed on.
			"GET /known": "",
			// Handed on: through a variable, and a helper that registers on two
			// groups. Which handler each call passes is not followed that far.
			"GET /value": "", "GET /left/b1/list": "", "GET /left/b2/list": "",
			"GET /right/b1/list": "", "GET /right/b2/list": "",
		}},
		{"route_helper_literal_mux", spec.DefaultMuxConfig(), map[string]string{
			"GET /api/users": "User", "POST /api/orders": "Order", "GET /api/orders/{id}": "Order",
		}},
	} {
		t.Run(tc.fixture, func(t *testing.T) {
			out := loadTestdata(t, tc.fixture, tc.cfg)
			noDanglingRefs(t, out)
			noUnresolvedPlaceholders(t, out)
			got := map[string]string{}
			for path, item := range out.Paths {
				for method, op := range map[string]*intspec.Operation{
					"GET": item.Get, "POST": item.Post, "PUT": item.Put, "DELETE": item.Delete, "PATCH": item.Patch,
				} {
					if op != nil {
						got[method+" "+path] = responseTypeName(op)
					}
				}
			}
			for op, typ := range tc.want {
				if g, ok := got[op]; !ok {
					t.Errorf("%s is not documented", op)
				} else if g != typ {
					t.Errorf("%s answers with %q, want %q", op, g, typ)
				}
			}
			for op := range got {
				if _, ok := tc.want[op]; !ok {
					t.Errorf("%s is documented, and the server has no such route", op)
				}
			}
		})
	}
}

// responseTypeName is the bare type name of the 200 response, or of the items
// of the list it holds; empty when it refers to none.
func responseTypeName(op *intspec.Operation) string {
	schema := op.Responses["200"].Content["application/json"].Schema
	if schema != nil && schema.Items != nil {
		schema = schema.Items
	}
	if schema == nil || schema.Ref == "" {
		return ""
	}
	parts := strings.Split(schema.Ref, "_")
	return parts[len(parts)-1]
}

// TestTestdata_RouteHelperLiteralReported: every route is documented, so none is
// reported.
func TestTestdata_RouteHelperLiteralReported(t *testing.T) {
	gen := NewGenerator(spec.DefaultGinConfig())
	if _, err := gen.GenerateFromDirectory("../testdata/route_helper_literal_gin"); err != nil {
		t.Fatal(err)
	}
	if missing := gen.UnresolvedPaths(); len(missing) != 0 {
		t.Errorf("reported %+v, want nothing", missing)
	}
}

// TestTestdata_RouteHelperLiteralOwnRouter: a router the helper makes and serves
// by itself takes no prefix from the captured one.
func TestTestdata_RouteHelperLiteralOwnRouter(t *testing.T) {
	out := loadTestdata(t, "route_helper_literal_own_router", spec.DefaultChiConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)
	for _, path := range []string{"/api/a", "/isolated"} {
		if item, ok := out.Paths[path]; !ok || item.Get == nil {
			t.Errorf("GET %s is not documented", path)
		}
	}
	if len(out.Paths) != 2 {
		t.Errorf("%d paths, want 2", len(out.Paths))
	}
}
