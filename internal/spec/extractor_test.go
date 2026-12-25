// Copyright 2025 Ehab Terra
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
	"net/http"
	"testing"
	"time"

	"github.com/ehabterra/apispec/internal/metadata"
)

func TestRefactoredExtractor(t *testing.T) {
	// Create a simple metadata structure for testing
	meta := &metadata.Metadata{
		StringPool: metadata.NewStringPool(),
	}

	arg := metadata.NewCallArgument(meta)
	arg.SetKind(metadata.KindIdent)
	arg.SetName("router")
	arg.SetType("*chi.Mux")

	// Create call graph after meta is defined
	meta.CallGraph = []metadata.CallGraphEdge{
		{
			Caller: metadata.Call{
				Meta: meta,
				Name: 0, // Will be set after StringPool is created
				Pkg:  1,
			},
			Callee: metadata.Call{
				Meta: meta,
				Name: 2,
				Pkg:  3,
			},
			Args: []*metadata.CallArgument{
				arg,
			},
		},
	}

	// Set the string pool indices after creation
	meta.CallGraph[0].Caller.Name = meta.StringPool.Get("main")
	meta.CallGraph[0].Caller.Pkg = meta.StringPool.Get("main")
	meta.CallGraph[0].Callee.Name = meta.StringPool.Get("NewRouter")
	meta.CallGraph[0].Callee.Pkg = meta.StringPool.Get("chi")

	// Create tracker with limits
	limits := metadata.TrackerLimits{
		MaxNodesPerTree:    100,
		MaxChildrenPerNode: 10,
		MaxArgsPerFunction: 5,
		MaxNestedArgsDepth: 3,
	}

	// Use MockTrackerTree for isolated unit testing
	tree := NewMockTrackerTree(meta, limits)

	// Add a test root node for the extractor to process
	testNode := &TrackerNode{
		key:           "test-router",
		CallGraphEdge: &meta.CallGraph[0],
	}
	tree.AddRoot(testNode)

	// Create a simple config for testing
	cfg := &APISpecConfig{
		Framework: FrameworkConfig{
			RoutePatterns: []RoutePattern{
				{
					CallRegex:      "NewRouter",
					MethodFromCall: true,
					PathFromArg:    true,
					PathArgIndex:   0,
				},
			},
			MountPatterns: []MountPattern{
				{
					CallRegex:      "Mount",
					IsMount:        true,
					PathFromArg:    true,
					PathArgIndex:   0,
					RouterFromArg:  true,
					RouterArgIndex: 1,
				},
			},
		},
		Defaults: Defaults{
			RequestContentType:  "application/json",
			ResponseContentType: "application/json",
			ResponseStatus:      200,
		},
	}

	// Create refactored extractor
	extractor := NewExtractor(tree, cfg)

	// Test extraction
	routes := extractor.ExtractRoutes()

	// Verify results
	if len(routes) == 0 {
		t.Log("No routes extracted, which is expected for this simple test")
	}
}

func TestPatternMatchers(t *testing.T) {
	// Create context provider
	meta := &metadata.Metadata{
		StringPool: metadata.NewStringPool(),
	}
	contextProvider := NewContextProvider(meta)

	// Test route pattern matcher
	routePattern := RoutePattern{
		CallRegex:      "Get",
		MethodFromCall: true,
		PathFromArg:    true,
		PathArgIndex:   0,
	}

	cfg := &APISpecConfig{}
	matcher := NewRoutePatternMatcher(routePattern, cfg, contextProvider)

	// Test pattern matching
	if matcher.GetPriority() <= 0 {
		t.Error("Expected positive priority for route pattern matcher")
	}

	pattern := matcher.GetPattern()
	if pattern == nil {
		t.Error("Expected non-nil pattern")
	}
}

func TestContextProvider(t *testing.T) {
	// Create metadata with string pool
	meta := &metadata.Metadata{
		StringPool: metadata.NewStringPool(),
	}
	idx := meta.StringPool.Get("test") // Add a string to the pool

	contextProvider := NewContextProvider(meta)

	// Test GetString. The index comes from Get rather than being written as 0:
	// slot 0 is the reserved empty string (#449).
	result := contextProvider.GetString(idx)
	if result != "test" {
		t.Errorf("Expected 'test', got '%s'", result)
	}
	if got := contextProvider.GetString(0); got != "" {
		t.Errorf("slot 0 is reserved for the empty string, got %q", got)
	}

	// Test GetString with invalid index
	result = contextProvider.GetString(999)
	if result != "" {
		t.Errorf("Expected empty string for invalid index, got '%s'", result)
	}
}

func TestSchemaMapper(t *testing.T) {
	cfg := &APISpecConfig{}
	mapper := NewSchemaMapper(cfg)

	// Test basic type mapping
	schema := mapper.MapGoTypeToOpenAPISchema("string")
	if schema == nil || schema.Type != "string" {
		t.Error("Expected string schema for 'string' type")
	}

	// Test pointer type mapping
	schema = mapper.MapGoTypeToOpenAPISchema("*string")
	if schema == nil || schema.Type != "string" {
		t.Error("Expected string schema for '*string' type")
	}

	// Test slice type mapping
	schema = mapper.MapGoTypeToOpenAPISchema("[]string")
	if schema == nil || schema.Type != "array" {
		t.Error("Expected array schema for '[]string' type")
	}

	// Test status code mapping
	status, ok := mapper.MapStatusCode("200")
	if !ok || status != 200 {
		t.Error("Expected status code 200")
	}

	status, ok = mapper.MapStatusCode("StatusSeeOther")
	if !ok || status != 303 {
		t.Error("Expected status code 303")
	}
}

func TestOverrideApplier(t *testing.T) {
	cfg := &APISpecConfig{
		Overrides: []Override{
			{
				FunctionName:   "testFunc",
				Summary:        "Test Summary",
				ResponseStatus: 201,
				ResponseType:   "TestType",
				Tags:           []string{"test"},
			},
		},
	}

	applier := NewOverrideApplier(cfg)

	// Test HasOverride
	if !applier.HasOverride("testFunc") {
		t.Error("Expected override to exist for 'testFunc'")
	}

	if applier.HasOverride("nonexistent") {
		t.Error("Expected no override for 'nonexistent'")
	}

	// Test ApplyOverrides
	routeInfo := &RouteInfo{
		Function: "testFunc",
		Response: map[string]*ResponseInfo{
			"200": {StatusCode: 200},
		},
	}

	applier.ApplyOverrides(routeInfo)

	if routeInfo.Summary != "Test Summary" {
		t.Errorf("Expected 'Test Summary', got '%s'", routeInfo.Summary)
	}

	if len(routeInfo.Tags) != 1 || routeInfo.Tags[0] != "test" {
		t.Error("Expected tags to be applied")
	}
}

func TestApplyOverridesMatchingAndFields(t *testing.T) {
	pool := metadata.NewStringPool()
	meta := &metadata.Metadata{
		StringPool: pool,
		Packages: map[string]*metadata.Package{
			"github.com/org/svc/users/v2": {
				Name: pool.Get("users"),
				Types: map[string]*metadata.Type{
					"Deps": {
						Fields: []metadata.Field{
							{Name: pool.Get("Handler"), Type: pool.Get("*github.com/org/svc/users/v2.UserHandler")},
						},
					},
					"User": {Kind: pool.Get("struct")},
				},
			},
		},
	}

	t.Run("matches bare, package-qualified, receiver-method, declared-package and full names", func(t *testing.T) {
		cases := []struct {
			name     string
			override string
			route    RouteInfo
			want     bool
		}{
			{
				name:     "bare function name",
				override: "GetUser",
				route:    RouteInfo{Package: "github.com/org/svc/api", Function: "github.com/org/svc/api.GetUser"},
				want:     true,
			},
			{
				name:     "package base name",
				override: "api.GetUser",
				route:    RouteInfo{Package: "github.com/org/svc/api", Function: "github.com/org/svc/api.GetUser"},
				want:     true,
			},
			{
				name:     "declared package name on versioned path",
				override: "users.GetUser",
				route:    RouteInfo{Metadata: meta, Package: "github.com/org/svc/users/v2", Function: "github.com/org/svc/users/v2.GetUser"},
				want:     true,
			},
			{
				name:     "method handler by Type.Method",
				override: "Handler.Login",
				route:    RouteInfo{Package: "github.com/org/svc/auth", Function: "github.com/org/svc/auth" + TypeSep + "github.com/org/svc/auth.Handler.Login"},
				want:     true,
			},
			{
				name:     "method handler by bare method name",
				override: "Login",
				route:    RouteInfo{Package: "github.com/org/svc/auth", Function: "github.com/org/svc/auth" + TypeSep + "github.com/org/svc/auth.Handler.Login"},
				want:     true,
			},
			{
				name:     "field-path method handler by declaring Type.Method",
				override: "UserHandler.List",
				route:    RouteInfo{Metadata: meta, Package: "github.com/org/svc/users/v2", Function: "github.com/org/svc/users/v2" + TypeSep + "Deps.Handler.List"},
				want:     true,
			},
			{
				name:     "field-path method handler by full field path",
				override: "github.com/org/svc/users/v2.Deps.Handler.List",
				route:    RouteInfo{Metadata: meta, Package: "github.com/org/svc/users/v2", Function: "github.com/org/svc/users/v2" + TypeSep + "Deps.Handler.List"},
				want:     true,
			},
			{
				name:     "field-path method handler by bare method name",
				override: "List",
				route:    RouteInfo{Metadata: meta, Package: "github.com/org/svc/users/v2", Function: "github.com/org/svc/users/v2" + TypeSep + "Deps.Handler.List"},
				want:     true,
			},
			{
				name:     "field name is not read as the receiver type",
				override: "Handler.List",
				route:    RouteInfo{Metadata: meta, Package: "github.com/org/svc/users/v2", Function: "github.com/org/svc/users/v2" + TypeSep + "Deps.Handler.List"},
				want:     false,
			},
			{
				name:     "cross-package receiver by package-qualified Type.Method",
				override: "auth.Handler.Login",
				route:    RouteInfo{Metadata: meta, Package: "github.com/org/svc/users/v2", Function: "github.com/org/svc/users/v2" + TypeSep + "github.com/org/svc/auth.Handler.Login"},
				want:     true,
			},
			{
				name:     "substring without boundary does not match",
				override: "User",
				route:    RouteInfo{Package: "github.com/org/svc/api", Function: "github.com/org/svc/api.GetUser"},
				want:     false,
			},
			{
				name:     "partial package suffix without boundary does not match",
				override: "pi.GetUser",
				route:    RouteInfo{Package: "github.com/org/svc/api", Function: "github.com/org/svc/api.GetUser"},
				want:     false,
			},
			{
				name:     "local handler variable sharing a function name does not match",
				override: "GetUser",
				route:    RouteInfo{Package: "github.com/org/svc/api", Function: "GetUser", HandlerVariable: true},
				want:     false,
			},
			{
				name:     "local handler variable's full name does not match",
				override: "github.com/org/svc/api.fv",
				route:    RouteInfo{Package: "github.com/org/svc/api", Function: "github.com/org/svc/api.fv", HandlerVariable: true},
				want:     false,
			},
			{
				name:     "anonymous closure does not match",
				override: "FuncLit:main.go:10:5",
				route:    RouteInfo{Package: "github.com/org/svc/api", Function: "github.com/org/svc/api.FuncLit:main.go:10:5"},
				want:     false,
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				applier := NewOverrideApplier(&APISpecConfig{
					Overrides: []Override{{FunctionName: tc.override, Summary: "hit"}},
				})
				r := tc.route
				applier.ApplyOverrides(&r)
				if got := (r.Summary == "hit"); got != tc.want {
					t.Errorf("match = %v, want %v (Summary=%q)", got, tc.want, r.Summary)
				}
			})
		}
	})

	t.Run("sets description, adds responseStatus, and scopes responseType", func(t *testing.T) {
		cfg := &APISpecConfig{
			Overrides: []Override{
				{
					FunctionName:   "GetUser",
					Summary:        "Fetch a user by ID",
					Description:    "Returns the user record for the given ID.",
					Tags:           []string{"ovtag"},
					ResponseStatus: 401,
					ResponseType:   "string",
				},
			},
		}
		route := &RouteInfo{
			Metadata: meta,
			Package:  "github.com/org/svc/users/v2",
			Function: "github.com/org/svc/users/v2.GetUser",
			Response: map[string]*ResponseInfo{
				"200": {StatusCode: 200, ContentType: "application/json", BodyType: "github.com/org/svc/users/v2.User", Schema: &Schema{Ref: "#/components/schemas/User"}},
				"404": {StatusCode: 404, ContentType: "application/json", BodyType: "ErrBody", Schema: &Schema{Type: "object"}},
			},
		}
		NewOverrideApplier(cfg).ApplyOverrides(route)

		if route.Summary != "Fetch a user by ID" {
			t.Errorf("Summary = %q", route.Summary)
		}
		if route.Description != "Returns the user record for the given ID." {
			t.Errorf("Description = %q", route.Description)
		}
		if r200 := route.Response["200"]; r200.BodyType != "github.com/org/svc/users/v2.User" || r200.Schema.Ref == "" {
			t.Errorf("200 body was overwritten: %+v", r200)
		}
		if r404 := route.Response["404"]; r404.BodyType != "ErrBody" {
			t.Errorf("404 body was overwritten: %+v", r404)
		}
		r401 := route.Response["401"]
		if r401 == nil || r401.StatusCode != 401 || r401.ContentType != "application/json" || r401.Schema == nil || r401.Schema.Type != "string" {
			t.Fatalf("401 response = %+v, want status 401 with string schema", r401)
		}
	})

	t.Run("responseType without responseStatus updates 2xx only and drops unused old type", func(t *testing.T) {
		cfg := &APISpecConfig{
			Overrides: []Override{{FunctionName: "CreateUser", ResponseType: "string"}},
		}
		route := &RouteInfo{
			Package:   "github.com/org/svc/api",
			Function:  "github.com/org/svc/api.CreateUser",
			UsedTypes: map[string]*Schema{"OldResp": {Type: "object"}, "ErrResp": {Type: "object"}},
			Response: map[string]*ResponseInfo{
				"201": {StatusCode: 201, ContentType: "application/json", BodyType: "OldResp", Schema: &Schema{Ref: "#/components/schemas/OldResp"}},
				"400": {StatusCode: 400, ContentType: "application/json", BodyType: "ErrResp", Schema: &Schema{Ref: "#/components/schemas/ErrResp"}},
			},
		}
		NewOverrideApplier(cfg).ApplyOverrides(route)

		if r201 := route.Response["201"]; r201.BodyType != "string" || r201.Schema == nil || r201.Schema.Type != "string" {
			t.Errorf("201 response = %+v, want string schema", r201)
		}
		if r400 := route.Response["400"]; r400.BodyType != "ErrResp" || r400.Schema == nil || r400.Schema.Ref == "" {
			t.Errorf("400 error response was overwritten: %+v", r400)
		}
		if _, leaked := route.UsedTypes["OldResp"]; leaked {
			t.Error("replaced OldResp remained in UsedTypes")
		}
		if _, kept := route.UsedTypes["ErrResp"]; !kept {
			t.Error("still-referenced ErrResp was removed from UsedTypes")
		}
	})

	t.Run("responseType on route with no responses creates default status response", func(t *testing.T) {
		cfg := &APISpecConfig{
			Defaults:  Defaults{ResponseStatus: 202, ResponseContentType: "application/problem+json"},
			Overrides: []Override{{FunctionName: "Trigger", ResponseType: "string"}},
		}
		route := &RouteInfo{Function: "Trigger"}
		NewOverrideApplier(cfg).ApplyOverrides(route)
		if route.Response == nil {
			t.Fatal("routeInfo.Response was not created")
		}
		r202 := route.Response["202"]
		if r202 == nil || r202.StatusCode != 202 || r202.ContentType != "application/problem+json" || r202.Schema == nil || r202.Schema.Type != "string" {
			t.Fatalf("202 response = %+v, want status 202 string under configured content type", r202)
		}
	})

	t.Run("responseStatus and responseType on route with no responses creates the named response", func(t *testing.T) {
		cfg := &APISpecConfig{
			Overrides: []Override{{FunctionName: "Trigger", ResponseStatus: 204, ResponseType: "string"}},
		}
		route := &RouteInfo{Function: "Trigger"}
		NewOverrideApplier(cfg).ApplyOverrides(route)
		if route.Response == nil {
			t.Fatal("routeInfo.Response was not created")
		}
		r204 := route.Response["204"]
		if r204 == nil || r204.StatusCode != 204 || r204.Schema == nil || r204.Schema.Type != "string" {
			t.Fatalf("204 response = %+v, want status 204 string schema", r204)
		}
	})

	t.Run("responseType keeps a replaced type still used by the request body", func(t *testing.T) {
		cfg := &APISpecConfig{
			Overrides: []Override{{FunctionName: "UpdateUser", ResponseType: "string"}},
		}
		route := &RouteInfo{
			Function:  "UpdateUser",
			Request:   &RequestInfo{BodyType: "User"},
			UsedTypes: map[string]*Schema{"User": {Type: "object"}},
			Response: map[string]*ResponseInfo{
				"200": {StatusCode: 200, ContentType: "application/json", BodyType: "User", Schema: &Schema{Ref: "#/components/schemas/User"}},
			},
		}
		NewOverrideApplier(cfg).ApplyOverrides(route)
		if r200 := route.Response["200"]; r200.BodyType != "string" || r200.Schema == nil || r200.Schema.Type != "string" {
			t.Errorf("200 response = %+v, want string schema", r200)
		}
		if _, kept := route.UsedTypes["User"]; !kept {
			t.Error("User still used by the request body was removed from UsedTypes")
		}
	})

	t.Run("responseType keeps a replaced type still used by another response", func(t *testing.T) {
		cfg := &APISpecConfig{
			Overrides: []Override{{FunctionName: "GetUser", ResponseType: "string"}},
		}
		route := &RouteInfo{
			Function:  "GetUser",
			UsedTypes: map[string]*Schema{"User": {Type: "object"}},
			Response: map[string]*ResponseInfo{
				"200": {StatusCode: 200, ContentType: "application/json", BodyType: "User", Schema: &Schema{Ref: "#/components/schemas/User"}},
				"404": {StatusCode: 404, ContentType: "application/json", BodyType: "User", Schema: &Schema{Type: "object"}},
			},
		}
		NewOverrideApplier(cfg).ApplyOverrides(route)
		if r200 := route.Response["200"]; r200.BodyType != "string" || r200.Schema == nil || r200.Schema.Type != "string" {
			t.Errorf("200 response = %+v, want string schema", r200)
		}
		if r404 := route.Response["404"]; r404.BodyType != "User" {
			t.Errorf("404 response was overwritten: %+v", r404)
		}
		if _, kept := route.UsedTypes["User"]; !kept {
			t.Error("User still used by another response was removed from UsedTypes")
		}
	})

	t.Run("responseType keeps a replaced type still used by a request oneOf member", func(t *testing.T) {
		cfg := &APISpecConfig{
			Overrides: []Override{{FunctionName: "Save", ResponseType: "string"}},
		}
		route := &RouteInfo{
			Function:  "Save",
			Request:   &RequestInfo{BodyType: "Payload", OneOfTypes: []string{"User"}},
			UsedTypes: map[string]*Schema{"User": {Type: "object"}},
			Response: map[string]*ResponseInfo{
				"200": {StatusCode: 200, ContentType: "application/json", BodyType: "User", Schema: &Schema{Ref: "#/components/schemas/User"}},
			},
		}
		NewOverrideApplier(cfg).ApplyOverrides(route)
		if r200 := route.Response["200"]; r200.BodyType != "string" {
			t.Errorf("200 response = %+v, want string body", r200)
		}
		if _, kept := route.UsedTypes["User"]; !kept {
			t.Error("User still used by a request oneOf member was removed from UsedTypes")
		}
	})

	t.Run("responseType keeps a replaced type still used by another response oneOf member", func(t *testing.T) {
		cfg := &APISpecConfig{
			Overrides: []Override{{FunctionName: "GetPet", ResponseType: "string"}},
		}
		route := &RouteInfo{
			Function:  "GetPet",
			UsedTypes: map[string]*Schema{"Cat": {Type: "object"}, "Dog": {Type: "object"}},
			Response: map[string]*ResponseInfo{
				"200": {StatusCode: 200, ContentType: "application/json", BodyType: "Cat", Schema: &Schema{Ref: "#/components/schemas/Cat"}},
				"409": {StatusCode: 409, ContentType: "application/json", BodyType: "Pet", OneOfTypes: []string{"Cat", "Dog"}, Schema: &Schema{Type: "object"}},
			},
		}
		NewOverrideApplier(cfg).ApplyOverrides(route)
		if r200 := route.Response["200"]; r200.BodyType != "string" {
			t.Errorf("200 response = %+v, want string body", r200)
		}
		if r409 := route.Response["409"]; r409.BodyType != "Pet" || len(r409.OneOfTypes) != 2 {
			t.Errorf("409 oneOf response was overwritten: %+v", r409)
		}
		if _, kept := route.UsedTypes["Cat"]; !kept {
			t.Error("Cat still used by another response oneOf member was removed from UsedTypes")
		}
	})

	t.Run("responseType drops unused oneOf members of the replaced response", func(t *testing.T) {
		cfg := &APISpecConfig{
			Overrides: []Override{{FunctionName: "GetPet", ResponseType: "string"}},
		}
		route := &RouteInfo{
			Function:  "GetPet",
			UsedTypes: map[string]*Schema{"Pet": {Type: "object"}, "Cat": {Type: "object"}, "Dog": {Type: "object"}},
			Response: map[string]*ResponseInfo{
				"200": {StatusCode: 200, ContentType: "application/json", BodyType: "Pet", OneOfTypes: []string{"Cat", "Dog"}, Schema: &Schema{Type: "object"}},
			},
		}
		NewOverrideApplier(cfg).ApplyOverrides(route)
		if r200 := route.Response["200"]; r200.BodyType != "string" || len(r200.OneOfTypes) != 0 {
			t.Errorf("200 response = %+v, want string body with oneOf cleared", r200)
		}
		for _, name := range []string{"Pet", "Cat", "Dog"} {
			if _, leaked := route.UsedTypes[name]; leaked {
				t.Errorf("replaced %s remained in UsedTypes", name)
			}
		}
	})
}

func TestExtractResponse_WithLiteralValue(t *testing.T) {
	// Create a simple metadata structure for testing
	meta := &metadata.Metadata{
		StringPool: metadata.NewStringPool(),
	}

	// Test different types of literals
	testCases := []struct {
		name               string
		literalValue       string
		expectedType       string
		expectedSchemaType string
	}{
		{"string_literal", "OK", "string", "string"},
		{"numeric_literal", "42", "int", "integer"},
		{"float_literal", "3.14", "float64", "number"},
		{"boolean_literal", "true", "bool", "boolean"},
		{"nil_literal", "nil", "interface{}", "object"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// Create a call argument that represents a literal value
			arg := metadata.NewCallArgument(meta)
			arg.SetKind("literal")        // Set kind to literal
			arg.SetValue(tc.literalValue) // Set value to the test case value

			// Create call graph edge with the literal argument
			edge := &metadata.CallGraphEdge{
				Args: []*metadata.CallArgument{arg},
			}

			// Create a tracker node
			node := &TrackerNode{
				CallGraphEdge: edge,
			}

			// Create a simple config
			cfg := &APISpecConfig{
				Defaults: Defaults{
					ResponseStatus:      200,
					ResponseContentType: "application/json",
				},
			}

			// Create context provider and schema mapper
			contextProvider := NewContextProvider(meta)
			schemaMapper := NewSchemaMapper(cfg)

			// Create the response pattern matcher
			matcher := &ResponsePatternMatcherImpl{
				BasePatternMatcher: &BasePatternMatcher{
					cfg:             cfg,
					contextProvider: contextProvider,
					schemaMapper:    schemaMapper,
				},
				pattern: ResponsePattern{
					TypeFromArg:    true,
					TypeArgIndex:   0,
					StatusFromArg:  false,
					StatusArgIndex: -1,
				},
			}

			// Extract response (now returns []*ResponseInfo)
			results := matcher.ExtractResponse(node, &RouteInfo{
				Path:     "/test",
				Method:   "POST",
				Handler:  "testHandler",
				Package:  "testPackage",
				File:     "testFile",
				Function: "testFunction",
				Summary:  "testSummary",
				Tags:     []string{"test"},
				Request: &RequestInfo{
					BodyType: "testBodyType",
				},
				Response: map[string]*ResponseInfo{
					"200": {
						BodyType: "testBodyType",
					},
				},
				Params: []Parameter{
					{
						Name: "testParam",
						Schema: &Schema{
							Type: "string",
						},
					},
				},
				UsedTypes:   make(map[string]*Schema),
				Metadata:    meta,
				GroupPrefix: "testGroup",
			})

			// Verify that literal values are handled correctly
			if len(results) == 0 {
				t.Fatal("Expected non-empty result")
				return
			}
			result := results[0]

			// For literal values, we expect the appropriate type based on the value
			if result.BodyType != tc.expectedType {
				t.Errorf("Expected BodyType to be '%s' for literal value '%s', got '%s'",
					tc.expectedType, tc.literalValue, result.BodyType)
			}

			if result.Schema == nil {
				t.Fatal("Expected non-nil Schema")
			}

			// The schema should match the expected OpenAPI type
			if result.Schema.Type != tc.expectedSchemaType && result.Schema.Type != "" {
				t.Errorf("Expected Schema.Type to be '%s', got '%s'", tc.expectedSchemaType, result.Schema.Type)
			}
		})
	}
}

func TestResponsePattern_DefaultStatus(t *testing.T) {
	meta := &metadata.Metadata{
		StringPool: metadata.NewStringPool(),
	}

	cfg := &APISpecConfig{
		Defaults: Defaults{
			ResponseContentType: "application/json",
		},
	}

	matcher := &ResponsePatternMatcherImpl{
		BasePatternMatcher: &BasePatternMatcher{
			cfg:             cfg,
			contextProvider: NewContextProvider(meta),
			schemaMapper:    NewSchemaMapper(cfg),
		},
		pattern: ResponsePattern{
			DefaultStatus:      http.StatusNotFound,
			DefaultContentType: "application/problem+json",
		},
	}

	results := matcher.ExtractResponse(&TrackerNode{
		CallGraphEdge: &metadata.CallGraphEdge{},
	}, &RouteInfo{
		Response: map[string]*ResponseInfo{},
	})

	if len(results) != 1 {
		t.Fatalf("expected single response info when default status is configured, got %d", len(results))
	}
	result := results[0]

	if result.StatusCode != http.StatusNotFound {
		t.Fatalf("expected status %d, got %d", http.StatusNotFound, result.StatusCode)
	}

	if result.ContentType != "application/problem+json" {
		t.Fatalf("expected content type application/problem+json, got %s", result.ContentType)
	}
}

func TestTraverseForRoutesWithVisited_CycleDetection(t *testing.T) {
	// Create a mock extractor
	extractor := &Extractor{}

	// Create nodes that form a cycle
	node1 := &MockTrackerNode{
		key:      "node1",
		children: []TrackerNodeInterface{},
	}

	node2 := &MockTrackerNode{
		key:      "node2",
		children: []TrackerNodeInterface{},
	}

	node3 := &MockTrackerNode{
		key:      "node3",
		children: []TrackerNodeInterface{},
	}

	// Create a cycle: node1 -> node2 -> node3 -> node1
	node1.children = append(node1.children, node2)
	node2.children = append(node2.children, node3)
	node3.children = append(node3.children, node1)

	// Test that cycle detection prevents infinite recursion
	routes := []*RouteInfo{}
	visited := make(map[string]bool)

	start := time.Now()
	extractor.traverseForRoutesWithVisited(node1, fwdFrame{}, "", []string{}, nil, nil, &routes, visited)
	duration := time.Since(start)

	// Should complete quickly (cycle detection should work)
	if duration > 100*time.Millisecond {
		t.Errorf("traverseForRoutesWithVisited took too long (%v), cycle detection may not be working", duration)
	}

	// Check that visited map was populated
	if len(visited) == 0 {
		t.Error("Expected visited map to be populated")
	}
}

func TestTraverseForRoutesWithVisited_NoCycle(t *testing.T) {
	// Create a mock extractor
	extractor := &Extractor{}

	// Create a normal tree without cycles
	node1 := &MockTrackerNode{
		key:      "node1",
		children: []TrackerNodeInterface{},
	}

	node2 := &MockTrackerNode{
		key:      "node2",
		children: []TrackerNodeInterface{},
	}

	node3 := &MockTrackerNode{
		key:      "node3",
		children: []TrackerNodeInterface{},
	}

	// Create a normal tree: node1 -> node2 -> node3
	node1.children = append(node1.children, node2)
	node2.children = append(node2.children, node3)

	// Test traversal
	routes := []*RouteInfo{}
	visited := make(map[string]bool)

	extractor.traverseForRoutesWithVisited(node1, fwdFrame{}, "", []string{}, nil, nil, &routes, visited)

	// Check that visited map was populated
	if len(visited) == 0 {
		t.Error("Expected visited map to be populated")
	}
}

// MockTrackerNode for testing
type MockTrackerNode struct {
	key      string
	children []TrackerNodeInterface
}

func (m *MockTrackerNode) GetKey() string {
	return m.key
}

func (m *MockTrackerNode) GetChildren() []TrackerNodeInterface {
	return m.children
}

func (m *MockTrackerNode) GetCallGraphEdge() *metadata.CallGraphEdge {
	return nil
}

func (m *MockTrackerNode) GetCallArgument() *metadata.CallArgument {
	return nil
}

func (m *MockTrackerNode) GetArgContext() string {
	return ""
}

func (m *MockTrackerNode) GetArgIndex() int {
	return 0
}

func (m *MockTrackerNode) GetArgType() metadata.ArgumentType {
	return metadata.ArgTypeDirectCallee
}

func (m *MockTrackerNode) GetArgument() *metadata.CallArgument {
	return nil
}

func (m *MockTrackerNode) GetEdge() *metadata.CallGraphEdge {
	return nil
}

func (m *MockTrackerNode) GetParent() TrackerNodeInterface {
	return nil
}

func (m *MockTrackerNode) GetTypeParamMap() map[string]string {
	return nil
}

func (m *MockTrackerNode) GetRootAssignmentMap() map[string][]metadata.Assignment {
	return nil
}
