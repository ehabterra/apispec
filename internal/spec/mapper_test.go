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
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"reflect"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
)

func TestMapGoTypeToOpenAPISchema_PointerTypes(t *testing.T) {
	// Create a simple metadata with a User struct
	stringPool := metadata.NewStringPool()
	meta := &metadata.Metadata{
		StringPool: stringPool,
		Packages: map[string]*metadata.Package{
			"main": {
				Files: map[string]*metadata.File{
					"user.go": {
						Types: map[string]*metadata.Type{
							"User": {
								Name: stringPool.Get("User"),
								Kind: stringPool.Get("struct"),
								Fields: []metadata.Field{
									{
										Name: stringPool.Get("Name"),
										Type: stringPool.Get("string"),
									},
									{
										Name: stringPool.Get("Age"),
										Type: stringPool.Get("int"),
									},
								},
							},
						},
					},
				},
			},
		},
	}

	cfg := DefaultAPISpecConfig()

	tests := []struct {
		name     string
		goType   string
		expected string
	}{
		{
			name:     "pointer to struct",
			goType:   "*User",
			expected: "", // Should generate a reference (empty Type means it's a reference)
		},
		{
			name:     "pointer to string",
			goType:   "*string",
			expected: "string",
		},
		{
			name:     "pointer to int",
			goType:   "*int",
			expected: "integer",
		},
		{
			name:     "pointer to slice",
			goType:   "*[]string",
			expected: "array",
		},
		{
			name:     "slice of pointers",
			goType:   "[]*User",
			expected: "array",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			usedTypes := make(map[string]*Schema)
			schema, _ := mapGoTypeToOpenAPISchema(usedTypes, tt.goType, meta, cfg, nil)
			if schema.Type != tt.expected {
				t.Errorf("expected type %s, got %s", tt.expected, schema.Type)
			}

			// For pointer to struct, verify it generates a reference and properties are in usedTypes
			if tt.goType == "*User" {
				// Should be a reference
				if schema.Ref == "" {
					t.Error("expected reference for *User, got empty Ref")
				}
				// Extract the referenced type name
				refType := strings.TrimPrefix(schema.Ref, "#/components/schemas/")
				// Check that the referenced schema exists in usedTypes with properties
				if refSchema, exists := usedTypes[refType]; exists && refSchema != nil {
					if refSchema.Properties == nil {
						t.Error("expected properties for User in usedTypes, got nil")
					}
					if len(refSchema.Properties) != 2 {
						t.Errorf("expected 2 properties for User, got %d", len(refSchema.Properties))
					}
					if refSchema.Properties["Name"] == nil {
						t.Error("expected Name property")
					}
					if refSchema.Properties["Age"] == nil {
						t.Error("expected Age property")
					}
				} else {
					t.Errorf("expected User schema in usedTypes, got %v", usedTypes)
				}
			}

			// For slice of pointers, verify it generates array with proper items
			if tt.goType == "[]*User" {
				if schema.Items == nil {
					t.Error("expected items for array, got nil")
				}
				if schema.Items.Ref != "#/components/schemas/User" {
					t.Errorf("expected ref items for []*User, got %s", schema.Items.Ref)
				}
			}
		})
	}
}

func TestAddTypeAndDependenciesWithMetadata_PointerTypes(t *testing.T) {

	usedTypes := make(map[string]*Schema)
	markUsedType(usedTypes, "*User", &Schema{Type: "object"})

	// Should include only the marked type
	if usedTypes["*User"] == nil {
		t.Error("expected *User to be included")
	}
}

func TestFindTypeInMetadata_ExcludesPrimitiveTypes(t *testing.T) {
	// Create a simple metadata with a custom type
	stringPool := metadata.NewStringPool()
	meta := &metadata.Metadata{
		StringPool: stringPool,
		Packages: map[string]*metadata.Package{
			"main": {
				Files: map[string]*metadata.File{
					"user.go": {
						Types: map[string]*metadata.Type{
							"User": {
								Name: stringPool.Get("User"),
								Kind: stringPool.Get("struct"),
								Fields: []metadata.Field{
									{
										Name: stringPool.Get("Name"),
										Type: stringPool.Get("string"),
									},
								},
							},
						},
					},
				},
			},
		},
	}

	// Test primitive types - should return nil
	primitiveTypes := []string{
		"string", "int", "int32", "uint", "float64", "bool", "byte",
		"interface{}", "any", "error",
		"*string", "*int", "*bool", // pointer to primitives
		"[]string", "[]int", "[]bool", // slice of primitives
		"map[string]int", "map[string]string", // map of primitives
	}

	for _, primitiveType := range primitiveTypes {
		t.Run("primitive_"+primitiveType, func(t *testing.T) {
			result := findTypesInMetadata(meta, primitiveType)
			if result != nil {
				t.Errorf("Expected nil for primitive type '%s', got %v", primitiveType, result)
			}
		})
	}

	// Test custom type - should return the type
	t.Run("custom_type", func(t *testing.T) {
		result := findTypesInMetadata(meta, "User")
		if result == nil {
			t.Error("Expected User type to be found, got nil")
			return
		}
		if getStringFromPool(meta, result["User"].Name) != "User" {
			t.Errorf("Expected User type, got %s", getStringFromPool(meta, result["User"].Name))
		}
	})

	// Test qualified custom type - should return the type
	t.Run("qualified_custom_type", func(t *testing.T) {
		result := findTypesInMetadata(meta, "main-->User")
		if result == nil {
			t.Error("Expected main-->User type to be found, got nil")
			return
		}
		userType := result["main-->User"]
		if userType == nil {
			t.Error("Expected User type to be found in result, got nil")
			return
		}
		if getStringFromPool(meta, userType.Name) != "User" {
			t.Errorf("Expected User type, got %s", getStringFromPool(meta, userType.Name))
		}
	})
}

func TestFindTypeInMetadata_HandlesExternalTypes(t *testing.T) {
	// Create a simple metadata
	stringPool := metadata.NewStringPool()
	meta := &metadata.Metadata{
		StringPool: stringPool,
		Packages:   make(map[string]*metadata.Package),
	}

	// Test external types - should return nil (not found in metadata, but recognized as external)
	externalTypes := []string{
		"primitive.ObjectID",
		"primitive.DateTime",
		"*primitive.ObjectID",  // pointer to external type
		"[]primitive.ObjectID", // slice of external type
	}

	for _, externalType := range externalTypes {
		t.Run("external_"+externalType, func(t *testing.T) {
			result := findTypesInMetadata(meta, externalType)
			// External types should return a map with nil values or nil map
			if result != nil {
				// Check if all values in the map are nil (expected for external types)
				allNil := true
				for _, v := range result {
					if v != nil {
						allNil = false
						break
					}
				}
				if !allNil {
					t.Errorf("Expected nil values for external type '%s', got %v", externalType, result)
				}
			}
		})
	}

	// Test unknown external type - should return nil or map with nil values
	t.Run("unknown_external_type", func(t *testing.T) {
		result := findTypesInMetadata(meta, "unknown.ExternalType")
		if result != nil {
			// Check if all values in the map are nil (expected for external types)
			allNil := true
			for _, v := range result {
				if v != nil {
					allNil = false
					break
				}
			}
			if !allNil {
				t.Errorf("Expected nil values for unknown external type, got %v", result)
			}
		}
	})

	// Test without config - should fall back to hardcoded types
	t.Run("external_without_config", func(t *testing.T) {
		result := findTypesInMetadata(meta, "primitive.ObjectID")
		if result != nil {
			// Check if all values in the map are nil (expected for external types)
			allNil := true
			for _, v := range result {
				if v != nil {
					allNil = false
					break
				}
			}
			if !allNil {
				t.Errorf("Expected nil values for external type without config, got %v", result)
			}
		}
	})
}

func TestMapGoTypeToOpenAPISchema_ExternalTypes(t *testing.T) {
	cfg := &APISpecConfig{
		ExternalTypes: []ExternalType{
			{
				Name: "primitive.ObjectID",
				OpenAPIType: &Schema{
					Type:   "string",
					Format: "objectid",
				},
			},
			{
				Name: "primitive.DateTime",
				OpenAPIType: &Schema{
					Type:   "string",
					Format: "date-time",
				},
			},
		},
	}

	tests := []struct {
		name     string
		goType   string
		expected *Schema
	}{
		{
			name:   "external_objectid",
			goType: "primitive.ObjectID",
			expected: &Schema{
				Ref: "#/components/schemas/primitive_ObjectID",
			},
		},
		{
			name:   "external_datetime",
			goType: "primitive.DateTime",
			expected: &Schema{
				Ref: "#/components/schemas/primitive_DateTime",
			},
		},
		{
			name:   "pointer_to_external",
			goType: "*primitive.ObjectID",
			expected: &Schema{
				Ref: "#/components/schemas/primitive_ObjectID",
			},
		},
		{
			name:   "slice_of_external",
			goType: "[]primitive.ObjectID",
			expected: &Schema{
				Type: "array",
				Items: &Schema{
					Ref: "#/components/schemas/primitive_ObjectID",
				},
			},
		},
		{
			name:   "unknown_external",
			goType: "unknown.ExternalType",
			expected: &Schema{
				Ref: "#/components/schemas/unknown_ExternalType",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			usedTypes := make(map[string]*Schema)
			result, _ := mapGoTypeToOpenAPISchema(usedTypes, tt.goType, nil, cfg, nil)
			if !reflect.DeepEqual(result, tt.expected) {
				t.Errorf("mapGoTypeToOpenAPISchema() = %v, want %v", result, tt.expected)
			}
		})
	}
}

func TestMapMetadataToOpenAPI_WithValidConfig(t *testing.T) {
	// Create metadata with string pool
	stringPool := metadata.NewStringPool()
	meta := &metadata.Metadata{
		StringPool: stringPool,
		Packages: map[string]*metadata.Package{
			"main": {
				Files: map[string]*metadata.File{
					"types.go": {
						Types: map[string]*metadata.Type{
							"User": {
								Name: stringPool.Get("User"),
								Kind: stringPool.Get("struct"),
								Fields: []metadata.Field{
									{
										Name: stringPool.Get("Name"),
										Type: stringPool.Get("string"),
									},
									{
										Name: stringPool.Get("Age"),
										Type: stringPool.Get("int"),
									},
								},
							},
						},
					},
				},
			},
		},
	}

	// Create tracker with limits
	limits := metadata.TrackerLimits{
		MaxNodesPerTree:    100,
		MaxChildrenPerNode: 10,
		MaxArgsPerFunction: 5,
		MaxNestedArgsDepth: 3,
	}

	tree := NewMockTrackerTree(meta, limits)

	// Create config
	cfg := DefaultGinConfig()

	// Create generator config
	genCfg := GeneratorConfig{
		OpenAPIVersion: "3.0.3",
		Title:          "Test API",
		APIVersion:     "1.0.0",
	}

	// Test mapping
	spec, err := MapMetadataToOpenAPI(tree, cfg, genCfg)
	if err != nil {
		t.Fatalf("Failed to map metadata to OpenAPI: %v", err)
	}

	if spec == nil {
		t.Fatal("OpenAPI spec should not be nil")
		return
	}

	// Test basic structure
	if spec.OpenAPI != "3.0.3" {
		t.Errorf("Expected OpenAPI version 3.0.3, got %s", spec.OpenAPI)
	}

	if spec.Info.Title != "Test API" {
		t.Errorf("Expected title 'Test API', got %s", spec.Info.Title)
	}

	if spec.Info.Version != "1.0.0" {
		t.Errorf("Expected version '1.0.0', got %s", spec.Info.Version)
	}

	// Test components
	if spec.Components == nil {
		t.Fatal("Components should not be nil")
	}

	if spec.Components.Schemas == nil {
		t.Fatal("Schemas should not be nil")
	}
}

func TestMapMetadataToOpenAPI_WithConfigInfo(t *testing.T) {
	// Create metadata with string pool
	stringPool := metadata.NewStringPool()
	meta := &metadata.Metadata{
		StringPool: stringPool,
	}

	// Create tracker with limits
	limits := metadata.TrackerLimits{
		MaxNodesPerTree:    100,
		MaxChildrenPerNode: 10,
		MaxArgsPerFunction: 5,
		MaxNestedArgsDepth: 3,
	}

	tree := NewMockTrackerTree(meta, limits)

	// Create config with custom info
	cfg := &APISpecConfig{
		Info: Info{
			Title:       "Custom API",
			Description: "Custom API Description",
			Version:     "2.0.0",
		},
		Framework: FrameworkConfig{
			RoutePatterns: []RoutePattern{
				{
					CallRegex:       `^(?i)(GET|POST|PUT|DELETE|PATCH|OPTIONS|HEAD)$`,
					MethodFromCall:  true,
					PathFromArg:     true,
					HandlerFromArg:  true,
					PathArgIndex:    0,
					HandlerArgIndex: 1,
				},
			},
		},
		Servers: []Server{
			{
				URL:         "https://api.example.com",
				Description: "Production server",
			},
		},
		Security: []SecurityRequirement{
			{
				"bearerAuth": []string{},
			},
		},
		Tags: []Tag{
			{
				Name:        "users",
				Description: "User management",
			},
		},
		ExternalDocs: &ExternalDocumentation{
			Description: "API Documentation",
			URL:         "https://docs.example.com",
		},
	}

	// Create generator config
	genCfg := GeneratorConfig{
		OpenAPIVersion: "3.0.3",
		Title:          "Default Title",
		APIVersion:     "1.0.0",
	}

	// Test mapping
	spec, err := MapMetadataToOpenAPI(tree, cfg, genCfg)
	if err != nil {
		t.Fatalf("Failed to map metadata to OpenAPI: %v", err)
	}

	if spec == nil {
		t.Fatal("OpenAPI spec should not be nil")
		return
	}

	// Test that config info takes precedence
	if spec.Info.Title != "Custom API" {
		t.Errorf("Expected title 'Custom API', got %s", spec.Info.Title)
	}

	if spec.Info.Description != "Custom API Description" {
		t.Errorf("Expected description 'Custom API Description', got %s", spec.Info.Description)
	}

	if spec.Info.Version != "2.0.0" {
		t.Errorf("Expected version '2.0.0', got %s", spec.Info.Version)
	}

	// Test servers
	if len(spec.Servers) != 1 {
		t.Errorf("Expected 1 server, got %d", len(spec.Servers))
	}

	if spec.Servers[0].URL != "https://api.example.com" {
		t.Errorf("Expected server URL 'https://api.example.com', got %s", spec.Servers[0].URL)
	}

	// Test security
	if len(spec.Security) != 1 {
		t.Errorf("Expected 1 security requirement, got %d", len(spec.Security))
	}

	// Test tags
	if len(spec.Tags) != 1 {
		t.Errorf("Expected 1 tag, got %d", len(spec.Tags))
	}

	if spec.Tags[0].Name != "users" {
		t.Errorf("Expected tag name 'users', got %s", spec.Tags[0].Name)
	}

	// Test external docs
	if spec.ExternalDocs == nil {
		t.Fatal("External docs should not be nil")
	}

	if spec.ExternalDocs.Description != "API Documentation" {
		t.Errorf("Expected external docs description 'API Documentation', got %s", spec.ExternalDocs.Description)
	}
}

func TestMapMetadataToOpenAPI_WithSecuritySchemes(t *testing.T) {
	// Create metadata with string pool
	stringPool := metadata.NewStringPool()
	meta := &metadata.Metadata{
		StringPool: stringPool,
	}

	// Create tracker with limits
	limits := metadata.TrackerLimits{
		MaxNodesPerTree:    100,
		MaxChildrenPerNode: 10,
		MaxArgsPerFunction: 5,
		MaxNestedArgsDepth: 3,
	}

	tree := NewMockTrackerTree(meta, limits)

	// Create config with security schemes
	cfg := &APISpecConfig{
		Framework: FrameworkConfig{
			RoutePatterns: []RoutePattern{
				{
					CallRegex:       `^(?i)(GET|POST|PUT|DELETE|PATCH|OPTIONS|HEAD)$`,
					MethodFromCall:  true,
					PathFromArg:     true,
					HandlerFromArg:  true,
					PathArgIndex:    0,
					HandlerArgIndex: 1,
				},
			},
		},
		SecuritySchemes: map[string]SecurityScheme{
			"bearerAuth": {
				Type:         "http",
				Scheme:       "bearer",
				BearerFormat: "JWT",
			},
			"apiKeyAuth": {
				Type: "apiKey",
				In:   "header",
				Name: "X-API-Key",
			},
		},
	}

	// Create generator config
	genCfg := GeneratorConfig{
		OpenAPIVersion: "3.0.3",
		Title:          "Test API",
		APIVersion:     "1.0.0",
	}

	// Test mapping
	spec, err := MapMetadataToOpenAPI(tree, cfg, genCfg)
	if err != nil {
		t.Fatalf("Failed to map metadata to OpenAPI: %v", err)
	}

	if spec == nil {
		t.Fatal("OpenAPI spec should not be nil")
		return
	}

	// Test security schemes
	if spec.Components == nil {
		t.Fatal("Components should not be nil")
	}

	if spec.Components.SecuritySchemes == nil {
		t.Fatal("Security schemes should not be nil")
	}

	if len(spec.Components.SecuritySchemes) != 2 {
		t.Errorf("Expected 2 security schemes, got %d", len(spec.Components.SecuritySchemes))
	}

	// Test bearer auth
	bearerAuth, exists := spec.Components.SecuritySchemes["bearerAuth"]
	if !exists {
		t.Fatal("Bearer auth security scheme should exist")
	}

	if bearerAuth.Type != "http" {
		t.Errorf("Expected bearer auth type 'http', got %s", bearerAuth.Type)
	}

	if bearerAuth.Scheme != "bearer" {
		t.Errorf("Expected bearer auth scheme 'bearer', got %s", bearerAuth.Scheme)
	}

	// Test API key auth
	apiKeyAuth, exists := spec.Components.SecuritySchemes["apiKeyAuth"]
	if !exists {
		t.Fatal("API key auth security scheme should exist")
	}

	if apiKeyAuth.Type != "apiKey" {
		t.Errorf("Expected API key auth type 'apiKey', got %s", apiKeyAuth.Type)
	}

	if apiKeyAuth.In != "header" {
		t.Errorf("Expected API key auth in 'header', got %s", apiKeyAuth.In)
	}
}

func TestLoadAPISpecConfig(t *testing.T) {
	// Test loading non-existent config file
	_, err := LoadAPISpecConfig("/non/existent/path/config.yaml")
	if err == nil {
		t.Error("Expected error when loading non-existent config file")
	}

	// Test loading invalid YAML file
	// We can't easily test this without creating a temporary file
	// So we'll just test that the function exists and can be called
	_ = LoadAPISpecConfig
}

func TestDefaultAPISpecConfig(t *testing.T) {
	config := DefaultAPISpecConfig()
	if config == nil {
		t.Fatal("Default config should not be nil")
	}

	// Test that default config has empty framework
	// Note: DefaultAPISpecConfig returns an empty config, so framework fields are nil
	// This is expected behavior
}

func TestBuildPathsFromRoutes(t *testing.T) {
	// Test with empty routes
	routes := []*RouteInfo{}
	paths := buildPathsFromRoutes(routes)
	if paths == nil {
		t.Fatal("Paths should not be nil")
	}

	if len(paths) != 0 {
		t.Errorf("Expected 0 paths, got %d", len(paths))
	}

	// Test with single route
	routes = []*RouteInfo{
		{
			Path:    "/users",
			Method:  "GET",
			Handler: "getUsers",
		},
	}

	paths = buildPathsFromRoutes(routes)
	if len(paths) != 1 {
		t.Errorf("Expected 1 path, got %d", len(paths))
	}

	pathItem, exists := paths["/users"]
	if !exists {
		t.Fatal("Path '/users' should exist")
	}

	if pathItem.Get == nil {
		t.Error("GET operation should exist")
	}
}

func TestGenerateComponentSchemas(t *testing.T) {
	// Create metadata with string pool
	stringPool := metadata.NewStringPool()
	meta := &metadata.Metadata{
		StringPool: stringPool,
		Packages: map[string]*metadata.Package{
			"main": {
				Files: map[string]*metadata.File{
					"types.go": {
						Types: map[string]*metadata.Type{
							"User": {
								Name: stringPool.Get("User"),
								Kind: stringPool.Get("struct"),
								Fields: []metadata.Field{
									{
										Name: stringPool.Get("Name"),
										Type: stringPool.Get("string"),
									},
									{
										Name: stringPool.Get("Age"),
										Type: stringPool.Get("int"),
									},
								},
							},
						},
					},
				},
			},
		},
	}

	// Create routes that use the User type
	routes := []*RouteInfo{
		{
			Path:    "/users",
			Method:  "GET",
			Handler: "getUsers",
			Response: map[string]*ResponseInfo{
				"200": {
					BodyType: "User",
				},
			},
		},
	}

	// Create config
	cfg := DefaultGinConfig()

	// Test component schema generation
	components, _ := generateComponentSchemas(meta, cfg, routes)
	if components.Schemas == nil {
		t.Fatal("Schemas should not be nil")
	}

	// Should have at least one schema (User)
	if len(components.Schemas) == 0 {
		t.Error("Should generate schemas for used types")
	}
}

func TestCollectUsedTypesFromRoutes(t *testing.T) {
	// Create routes with various types
	routes := []*RouteInfo{
		{
			Path:    "/users",
			Method:  "GET",
			Handler: "getUsers",
			Request: &RequestInfo{
				BodyType: "CreateUserRequest",
			},
			Response: map[string]*ResponseInfo{
				"200": {
					BodyType: "User",
				},
			},
			Params: []Parameter{
				{
					Name: "id",
					Schema: &Schema{
						Ref: "#/components/schemas/UserID",
					},
				},
			},
		},
	}

	// Test type collection
	usedTypes := collectUsedTypesFromRoutes(routes)
	if len(usedTypes) == 0 {
		t.Error("Should collect types from routes")
	}

	// Check that expected types are collected
	expectedTypes := []string{"CreateUserRequest", "User", "UserID"}
	for _, expectedType := range expectedTypes {
		if _, exists := usedTypes[expectedType]; !exists {
			t.Errorf("Type %s should be collected", expectedType)
		}
	}
}

func TestFindTypesInMetadata(t *testing.T) {
	// Create metadata with string pool
	stringPool := metadata.NewStringPool()
	meta := &metadata.Metadata{
		StringPool: stringPool,
		Packages: map[string]*metadata.Package{
			"main": {
				Files: map[string]*metadata.File{
					"types.go": {
						Types: map[string]*metadata.Type{
							"User": {
								Name: stringPool.Get("User"),
								Kind: stringPool.Get("struct"),
								Fields: []metadata.Field{
									{
										Name: stringPool.Get("Name"),
										Type: stringPool.Get("string"),
									},
								},
							},
						},
					},
				},
			},
		},
	}

	// Test finding existing type
	types := findTypesInMetadata(meta, "User")
	if len(types) == 0 {
		t.Error("Should find existing type")
	}

	// Test finding non-existent type
	types = findTypesInMetadata(meta, "NonExistentType")
	if len(types) == 0 {
		t.Error("Should return map with type name even for non-existent type")
	}

	// The type should exist in the map but be nil
	if types["NonExistentType"] != nil {
		t.Error("Non-existent type should be nil in the map")
	}

	// Test with nil metadata
	types = findTypesInMetadata(nil, "User")
	if types != nil {
		t.Error("Should return nil for nil metadata")
	}
}

func TestTypeByName(t *testing.T) {
	// Create metadata with string pool
	stringPool := metadata.NewStringPool()
	meta := &metadata.Metadata{
		StringPool: stringPool,
		Packages: map[string]*metadata.Package{
			"main": {
				Files: map[string]*metadata.File{
					"types.go": {
						Types: map[string]*metadata.Type{
							"User": {
								Name: stringPool.Get("User"),
								Kind: stringPool.Get("struct"),
								Fields: []metadata.Field{
									{
										Name: stringPool.Get("Name"),
										Type: stringPool.Get("string"),
									},
								},
							},
						},
					},
				},
			},
		},
	}

	// Test finding type by name
	typ := typeByName("main", "User", meta)
	if typ == nil {
		t.Error("Should find type by name")
	}

	// Test finding non-existent type
	typ = typeByName("main", "NonExistentType", meta)
	if typ != nil {
		t.Error("Should not find non-existent type")
	}
}

func TestAddTypeAndDependenciesWithMetadata(t *testing.T) {

	// Test adding type and dependencies
	usedTypes := make(map[string]*Schema)
	markUsedType(usedTypes, "User", &Schema{Type: "object"})

	// Should have User and Profile types
	if usedTypes["User"] == nil {
		t.Error("User type should be added")
	}

	// Test pointer type handling
	usedTypes = make(map[string]*Schema)
	markUsedType(usedTypes, "*User", &Schema{Type: "object"})

	if usedTypes["*User"] == nil {
		t.Error("Pointer type should be added")
	}

	if usedTypes["User"] == nil {
		t.Error("Underlying type should be added")
	}
}

func TestGetStringFromPool(t *testing.T) {
	t.Run("NilMetadataPanic", func(t *testing.T) {
		// This test expects a panic and should pass when panic is caught
		panicCaught := false
		func() {
			defer func() {
				if r := recover(); r != nil {
					panicCaught = true
				}
			}()
			_ = getStringFromPool(nil, 0)
		}()

		if !panicCaught {
			t.Error("Expected panic with nil metadata, but no panic occurred")
		}
	})

	t.Run("NilStringPool", func(t *testing.T) {
		// Test with nil string pool
		meta := &metadata.Metadata{
			StringPool: nil,
		}
		result := getStringFromPool(meta, 0)
		if result != "" {
			t.Error("Should return empty string for nil string pool")
		}
	})

	t.Run("ValidMetadata", func(t *testing.T) {
		// Test with valid metadata
		stringPool := metadata.NewStringPool()
		meta := &metadata.Metadata{
			StringPool: stringPool,
		}

		// Add a string to the pool
		idx := stringPool.Get("test")
		result := getStringFromPool(meta, idx)
		if result != "test" {
			t.Errorf("Expected 'test', got '%s'", result)
		}
	})
}

func TestExtractJSONName(t *testing.T) {
	tests := []struct {
		name     string
		tag      string
		expected string
	}{
		{
			name:     "simple json tag",
			tag:      `json:"name"`,
			expected: "name",
		},
		{
			name:     "json tag with omitempty",
			tag:      `json:"name,omitempty"`,
			expected: "name",
		},
		{
			name:     "json tag with multiple options",
			tag:      `json:"name,omitempty,string"`,
			expected: "name",
		},
		{
			name:     "json tag with dash",
			tag:      `json:"-"`,
			expected: "",
		},
		{
			name:     "empty tag",
			tag:      "",
			expected: "",
		},
		{
			name:     "tag without json",
			tag:      `xml:"name"`,
			expected: "",
		},
		{
			name:     "tag with spaces",
			tag:      `json: "name" `,
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := extractJSONName(tt.tag)
			if result != tt.expected {
				t.Errorf("extractJSONName(%q) = %q, expected %q", tt.tag, result, tt.expected)
			}
		})
	}
}

func TestCompleteNestedStructFlow(t *testing.T) {
	defer RecoverFromPanic(t, "TestCompleteNestedStructFlow")

	// Test source code with nested struct types
	src := `
package main

type X struct {
	Y struct {
		Z string ` + "`json:\"z\"`" + `
	} ` + "`json:\"y\"`" + `
}

type Container struct {
	Data struct {
		ID   int    ` + "`json:\"id\"`" + `
		Name string ` + "`json:\"name\"`" + `
	} ` + "`json:\"data\"`" + `
}
`

	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "test.go", src, 0)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	pkgs := map[string]map[string]*ast.File{"main": {"test.go": file}}
	importPaths := map[string]string{"main": "main"}
	fileToInfo := map[*ast.File]*types.Info{}

	// Generate metadata
	metadata := metadata.GenerateMetadata(pkgs, fileToInfo, importPaths, fset)

	// Create config
	cfg := &APISpecConfig{
		TypeMapping:   []TypeMapping{},
		ExternalTypes: []ExternalType{},
	}

	// Test schema generation for type X
	for _, pkg := range metadata.Packages {
		for _, file := range pkg.Files {
			if xType, exists := file.Types["X"]; exists {
				usedTypes := make(map[string]*Schema)
				schema, _ := generateSchemaFromType(usedTypes, "X", xType, metadata, cfg, nil)

				// Verify the schema structure
				if schema.Type != "object" {
					t.Errorf("Expected schema type 'object', got '%s'", schema.Type)
				}

				if len(schema.Properties) != 1 {
					t.Errorf("Expected 1 property, got %d", len(schema.Properties))
				}

				// Check Y property
				yProp, exists := schema.Properties["y"]
				if !exists {
					t.Error("Expected property 'y' to exist")
				} else {
					if yProp.Type != "object" {
						t.Errorf("Expected Y property type 'object', got '%s'", yProp.Type)
					}

					if len(yProp.Properties) != 1 {
						t.Errorf("Expected 1 property in Y, got %d", len(yProp.Properties))
					}

					// Check Z property
					zProp, exists := yProp.Properties["z"]
					if !exists {
						t.Error("Expected property 'z' to exist in Y")
					} else {
						if zProp.Type != "string" {
							t.Errorf("Expected Z property type 'string', got '%s'", zProp.Type)
						}
					}
				}
			} else {
				t.Error("Expected to find type X")
			}

			// Test schema generation for type Container
			if containerType, exists := file.Types["Container"]; exists {
				usedTypes := make(map[string]*Schema)
				schema, _ := generateSchemaFromType(usedTypes, "Container", containerType, metadata, cfg, nil)

				// Verify the schema structure
				if schema.Type != "object" {
					t.Errorf("Expected schema type 'object', got '%s'", schema.Type)
				}

				if len(schema.Properties) != 1 {
					t.Errorf("Expected 1 property, got %d", len(schema.Properties))
				}

				// Check Data property
				dataProp, exists := schema.Properties["data"]
				if !exists {
					t.Error("Expected property 'data' to exist")
				} else {
					if dataProp.Type != "object" {
						t.Errorf("Expected Data property type 'object', got '%s'", dataProp.Type)
					}

					if len(dataProp.Properties) != 2 {
						t.Errorf("Expected 2 properties in Data, got %d", len(dataProp.Properties))
					}

					// Check ID property
					idProp, exists := dataProp.Properties["id"]
					if !exists {
						t.Error("Expected property 'id' to exist in Data")
					} else {
						if idProp.Type != "integer" {
							t.Errorf("Expected ID property type 'integer', got '%s'", idProp.Type)
						}
					}

					// Check Name property
					nameProp, exists := dataProp.Properties["name"]
					if !exists {
						t.Error("Expected property 'name' to exist in Data")
					} else {
						if nameProp.Type != "string" {
							t.Errorf("Expected Name property type 'string', got '%s'", nameProp.Type)
						}
					}
				}
			} else {
				t.Error("Expected to find type Container")
			}
		}
	}
}

// TestMapGoTypeToOpenAPISchema_CircularReference tests that circular type references
// don't cause stack overflow by using usedTypes to guard against recursion
func TestMapGoTypeToOpenAPISchema_CircularReference(t *testing.T) {
	defer RecoverFromPanic(t, "TestMapGoTypeToOpenAPISchema_CircularReference")

	stringPool := metadata.NewStringPool()
	meta := &metadata.Metadata{
		StringPool: stringPool,
		Packages: map[string]*metadata.Package{
			"main": {
				Files: map[string]*metadata.File{
					"circular.go": {
						Types: map[string]*metadata.Type{
							"Node": {
								Name: stringPool.Get("Node"),
								Kind: stringPool.Get("struct"),
								Fields: []metadata.Field{
									{
										Name: stringPool.Get("Value"),
										Type: stringPool.Get("string"),
									},
									{
										Name: stringPool.Get("Next"),
										Type: stringPool.Get("*Node"), // Circular reference
									},
								},
							},
							"Parent": {
								Name: stringPool.Get("Parent"),
								Kind: stringPool.Get("struct"),
								Fields: []metadata.Field{
									{
										Name: stringPool.Get("Name"),
										Type: stringPool.Get("string"),
									},
									{
										Name: stringPool.Get("Child"),
										Type: stringPool.Get("Child"), // Circular reference
									},
								},
							},
							"Child": {
								Name: stringPool.Get("Child"),
								Kind: stringPool.Get("struct"),
								Fields: []metadata.Field{
									{
										Name: stringPool.Get("Name"),
										Type: stringPool.Get("string"),
									},
									{
										Name: stringPool.Get("Parent"),
										Type: stringPool.Get("Parent"), // Circular reference
									},
								},
							},
						},
					},
				},
			},
		},
	}

	cfg := DefaultAPISpecConfig()

	// Test cases that should not cause stack overflow
	testCases := []struct {
		name   string
		goType string
	}{
		{
			name:   "Node with circular reference",
			goType: "Node",
		},
		{
			name:   "Parent with circular reference",
			goType: "Parent",
		},
		{
			name:   "Child with circular reference",
			goType: "Child",
		},
		{
			name:   "Pointer to Node",
			goType: "*Node",
		},
		{
			name:   "Slice of Nodes",
			goType: "[]Node",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// This should not panic or cause stack overflow
			usedTypes := make(map[string]*Schema)
			schema, _ := mapGoTypeToOpenAPISchema(usedTypes, tc.goType, meta, cfg, nil)

			// Verify we got a valid schema
			if schema == nil {
				t.Errorf("Expected non-nil schema for type %s", tc.goType)
			}

			// For struct types, verify we have a reference and properties are in usedTypes
			if tc.goType == "Node" || tc.goType == "Parent" || tc.goType == "Child" {
				// Should be a reference
				if schema.Ref == "" {
					t.Errorf("Expected reference for struct %s, got empty Ref", tc.goType)
				}
				// Extract the referenced type name
				refType := strings.TrimPrefix(schema.Ref, "#/components/schemas/")
				// Check that the referenced schema exists in usedTypes with properties
				if refSchema, exists := usedTypes[refType]; exists && refSchema != nil {
					if refSchema.Type != "object" {
						t.Errorf("Expected object type for struct %s in usedTypes, got %s", tc.goType, refSchema.Type)
					}
					if refSchema.Properties == nil {
						t.Errorf("Expected properties for struct %s in usedTypes", tc.goType)
					}
				} else {
					t.Errorf("Expected %s schema in usedTypes, got %v", refType, usedTypes)
				}
			}
		})
	}
}

// TestFindTypesInMetadata_CircularReference tests that findTypesInMetadata doesn't cause
// stack overflow when dealing with circular type references
func TestFindTypesInMetadata_CircularReference(t *testing.T) {
	defer RecoverFromPanic(t, "TestFindTypesInMetadata_CircularReference")

	stringPool := metadata.NewStringPool()
	meta := &metadata.Metadata{
		StringPool: stringPool,
		Packages: map[string]*metadata.Package{
			"main": {
				Files: map[string]*metadata.File{
					"circular.go": {
						Types: map[string]*metadata.Type{
							"Node": {
								Name: stringPool.Get("Node"),
								Kind: stringPool.Get("struct"),
								Fields: []metadata.Field{
									{
										Name: stringPool.Get("Value"),
										Type: stringPool.Get("string"),
									},
									{
										Name: stringPool.Get("Next"),
										Type: stringPool.Get("*Node"), // Circular reference
									},
								},
							},
							"Parent": {
								Name: stringPool.Get("Parent"),
								Kind: stringPool.Get("struct"),
								Fields: []metadata.Field{
									{
										Name: stringPool.Get("Name"),
										Type: stringPool.Get("string"),
									},
									{
										Name: stringPool.Get("Child"),
										Type: stringPool.Get("Child"), // Circular reference
									},
								},
							},
							"Child": {
								Name: stringPool.Get("Child"),
								Kind: stringPool.Get("struct"),
								Fields: []metadata.Field{
									{
										Name: stringPool.Get("Name"),
										Type: stringPool.Get("string"),
									},
									{
										Name: stringPool.Get("Parent"),
										Type: stringPool.Get("Parent"), // Circular reference
									},
								},
							},
						},
					},
				},
			},
		},
	}

	// Test cases that should not cause stack overflow
	testCases := []struct {
		name     string
		typeName string
	}{
		{
			name:     "Node with circular reference",
			typeName: "Node",
		},
		{
			name:     "Parent with circular reference",
			typeName: "Parent",
		},
		{
			name:     "Child with circular reference",
			typeName: "Child",
		},
		{
			name:     "Pointer to Node",
			typeName: "*Node",
		},
		{
			name:     "Slice of Nodes",
			typeName: "[]Node",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// This should not panic or cause stack overflow
			// The function currently creates a new usedTypes map each time,
			// which should prevent infinite recursion
			types := findTypesInMetadata(meta, tc.typeName)

			// Verify we got a valid result
			if types == nil {
				t.Errorf("Expected non-nil types for %s", tc.typeName)
			}
		})
	}
}

// TestResolveUnderlyingType_CircularReference tests that resolveUnderlyingType doesn't cause
// stack overflow when dealing with circular type references
func TestResolveUnderlyingType_CircularReference(t *testing.T) {
	defer RecoverFromPanic(t, "TestResolveUnderlyingType_CircularReference")

	stringPool := metadata.NewStringPool()
	meta := &metadata.Metadata{
		StringPool: stringPool,
		Packages: map[string]*metadata.Package{
			"main": {
				Files: map[string]*metadata.File{
					"circular.go": {
						Types: map[string]*metadata.Type{
							"Node": {
								Name:   stringPool.Get("Node"),
								Kind:   stringPool.Get("alias"),
								Target: stringPool.Get("*Node"), // Circular alias reference
							},
							"Parent": {
								Name:   stringPool.Get("Parent"),
								Kind:   stringPool.Get("alias"),
								Target: stringPool.Get("Child"), // Circular alias reference
							},
							"Child": {
								Name:   stringPool.Get("Child"),
								Kind:   stringPool.Get("alias"),
								Target: stringPool.Get("Parent"), // Circular alias reference
							},
						},
					},
				},
			},
		},
	}

	// Test cases that should not cause stack overflow
	testCases := []struct {
		name     string
		typeName string
	}{
		{
			name:     "Node with circular alias",
			typeName: "Node",
		},
		{
			name:     "Parent with circular alias",
			typeName: "Parent",
		},
		{
			name:     "Child with circular alias",
			typeName: "Child",
		},
		{
			name:     "Pointer to Node",
			typeName: "*Node",
		},
		{
			name:     "Slice of Nodes",
			typeName: "[]Node",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// This should not panic or cause stack overflow
			// The function currently doesn't have recursion guards,
			// which should cause infinite recursion
			underlyingType := resolveUnderlyingType(tc.typeName, meta)

			// For circular references, we expect either empty string or the type itself
			// depending on the implementation
			_ = underlyingType // Just ensure it doesn't panic
		})
	}
}

// TestMapGoTypeToOpenAPISchema_DeepCircularReference tests that mapGoTypeToOpenAPISchema
// doesn't cause stack overflow when dealing with deep circular type references
func TestMapGoTypeToOpenAPISchema_DeepCircularReference(t *testing.T) {
	defer RecoverFromPanic(t, "TestMapGoTypeToOpenAPISchema_DeepCircularReference")

	stringPool := metadata.NewStringPool()
	meta := &metadata.Metadata{
		StringPool: stringPool,
		Packages: map[string]*metadata.Package{
			"main": {
				Files: map[string]*metadata.File{
					"circular.go": {
						Types: map[string]*metadata.Type{
							"Node": {
								Name: stringPool.Get("Node"),
								Kind: stringPool.Get("struct"),
								Fields: []metadata.Field{
									{
										Name: stringPool.Get("Value"),
										Type: stringPool.Get("string"),
									},
									{
										Name: stringPool.Get("Next"),
										Type: stringPool.Get("*Node"), // Circular reference
									},
									{
										Name: stringPool.Get("Prev"),
										Type: stringPool.Get("*Node"), // Another circular reference
									},
								},
							},
							"Tree": {
								Name: stringPool.Get("Tree"),
								Kind: stringPool.Get("struct"),
								Fields: []metadata.Field{
									{
										Name: stringPool.Get("Root"),
										Type: stringPool.Get("*Node"), // References Node
									},
									{
										Name: stringPool.Get("Size"),
										Type: stringPool.Get("int"),
									},
								},
							},
						},
					},
				},
			},
		},
	}

	cfg := DefaultAPISpecConfig()

	// Test cases that should not cause stack overflow
	testCases := []struct {
		name   string
		goType string
	}{
		{
			name:   "Node with multiple circular references",
			goType: "Node",
		},
		{
			name:   "Tree that references Node",
			goType: "Tree",
		},
		{
			name:   "Pointer to Node",
			goType: "*Node",
		},
		{
			name:   "Slice of Nodes",
			goType: "[]Node",
		},
		{
			name:   "Map of string to Node",
			goType: "map[string]Node",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// This should not panic or cause stack overflow
			usedTypes := make(map[string]*Schema)
			schema, _ := mapGoTypeToOpenAPISchema(usedTypes, tc.goType, meta, cfg, nil)

			// Verify we got a valid schema
			if schema == nil {
				t.Errorf("Expected non-nil schema for type %s", tc.goType)
			}

			// For struct types, verify we have a reference and properties are in usedTypes
			if tc.goType == "Node" || tc.goType == "Tree" {
				// Should be a reference
				if schema.Ref == "" {
					t.Errorf("Expected reference for struct %s, got empty Ref", tc.goType)
				}
				// Extract the referenced type name
				refType := strings.TrimPrefix(schema.Ref, "#/components/schemas/")
				// Check that the referenced schema exists in usedTypes with properties
				if refSchema, exists := usedTypes[refType]; exists && refSchema != nil {
					if refSchema.Type != "object" {
						t.Errorf("Expected object type for struct %s in usedTypes, got %s", tc.goType, refSchema.Type)
					}
					if refSchema.Properties == nil {
						t.Errorf("Expected properties for struct %s in usedTypes", tc.goType)
					}
				} else {
					t.Errorf("Expected %s schema in usedTypes, got %v", refType, usedTypes)
				}
			}
		})
	}
}

// TestResolveUnderlyingType_ComplexCircularReference tests that resolveUnderlyingType
// doesn't cause stack overflow when dealing with complex circular type references
func TestResolveUnderlyingType_ComplexCircularReference(t *testing.T) {
	defer RecoverFromPanic(t, "TestResolveUnderlyingType_ComplexCircularReference")

	stringPool := metadata.NewStringPool()
	meta := &metadata.Metadata{
		StringPool: stringPool,
		Packages: map[string]*metadata.Package{
			"main": {
				Files: map[string]*metadata.File{
					"circular.go": {
						Types: map[string]*metadata.Type{
							"Node": {
								Name:   stringPool.Get("Node"),
								Kind:   stringPool.Get("alias"),
								Target: stringPool.Get("*Node"), // Circular alias reference
							},
							"Parent": {
								Name:   stringPool.Get("Parent"),
								Kind:   stringPool.Get("alias"),
								Target: stringPool.Get("Child"), // Circular alias reference
							},
							"Child": {
								Name:   stringPool.Get("Child"),
								Kind:   stringPool.Get("alias"),
								Target: stringPool.Get("Parent"), // Circular alias reference
							},
							"Container": {
								Name: stringPool.Get("Container"),
								Kind: stringPool.Get("struct"),
								Fields: []metadata.Field{
									{
										Name: stringPool.Get("Node"),
										Type: stringPool.Get("Node"), // References the circular alias
									},
									{
										Name: stringPool.Get("Parent"),
										Type: stringPool.Get("Parent"), // References the circular alias
									},
									{
										Name: stringPool.Get("Child"),
										Type: stringPool.Get("Child"), // References the circular alias
									},
								},
							},
						},
					},
				},
			},
		},
	}

	cfg := DefaultAPISpecConfig()

	// Test cases that should not cause stack overflow
	testCases := []struct {
		name   string
		goType string
	}{
		{
			name:   "Container with circular alias references",
			goType: "Container",
		},
		{
			name:   "Node with circular alias",
			goType: "Node",
		},
		{
			name:   "Parent with circular alias",
			goType: "Parent",
		},
		{
			name:   "Child with circular alias",
			goType: "Child",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// This should not panic or cause stack overflow
			usedTypes := make(map[string]*Schema)
			visitedTypes := make(map[string]bool)
			schema, _ := mapGoTypeToOpenAPISchema(usedTypes, tc.goType, meta, cfg, visitedTypes)

			// Verify we got a valid schema
			if schema == nil {
				t.Errorf("Expected non-nil schema for type %s", tc.goType)
			}
		})
	}
}

// TestDetectEnumFromConstantsDirect tests the detectEnumFromConstants function directly
func TestDetectEnumFromConstantsDirect(t *testing.T) {
	stringPool := metadata.NewStringPool()
	meta := &metadata.Metadata{
		StringPool: stringPool,
		Packages: map[string]*metadata.Package{
			"main": {
				Files: map[string]*metadata.File{
					"types.go": {
						Types: map[string]*metadata.Type{
							"Status": {
								Name: stringPool.Get("Status"),
								Kind: stringPool.Get("string"),
							},
						},
						Variables: map[string]*metadata.Variable{
							"StatusActive": {
								Name:          stringPool.Get("StatusActive"),
								Type:          stringPool.Get("main.Status"),
								ResolvedType:  stringPool.Get("main.Status"),
								Tok:           stringPool.Get("const"),
								Value:         stringPool.Get("active"),
								ComputedValue: "active",
								GroupIndex:    0,
							},
							"StatusInactive": {
								Name:          stringPool.Get("StatusInactive"),
								Type:          stringPool.Get("main.Status"),
								ResolvedType:  stringPool.Get("main.Status"),
								Tok:           stringPool.Get("const"),
								Value:         stringPool.Get("inactive"),
								ComputedValue: "inactive",
								GroupIndex:    0,
							},
						},
					},
				},
			},
		},
	}

	// Test direct enum detection
	enumValues := detectEnumFromConstants("Status", "main", meta)

	if len(enumValues) != 2 {
		t.Errorf("Expected 2 enum values, got %d", len(enumValues))
	}

	expectedValues := []string{"active", "inactive"}
	for i, expected := range expectedValues {
		if i < len(enumValues) && enumValues[i] != expected {
			t.Errorf("Expected enum[%d] = %s, got %s", i, expected, enumValues[i])
		}
	}
}

// TestEnumDetectionForArraysSimple tests enum detection for arrays with a simpler approach
func TestEnumDetectionForArraysSimple(t *testing.T) {
	stringPool := metadata.NewStringPool()
	meta := &metadata.Metadata{
		StringPool: stringPool,
		Packages: map[string]*metadata.Package{
			"main": {
				Files: map[string]*metadata.File{
					"types.go": {
						Types: map[string]*metadata.Type{
							"Status": {
								Name: stringPool.Get("Status"),
								Kind: stringPool.Get("string"),
							},
						},
						Variables: map[string]*metadata.Variable{
							"StatusActive": {
								Name:          stringPool.Get("StatusActive"),
								Type:          stringPool.Get("main.Status"),
								ResolvedType:  stringPool.Get("main.Status"),
								Tok:           stringPool.Get("const"),
								Value:         stringPool.Get("active"),
								ComputedValue: "active",
								GroupIndex:    0,
							},
							"StatusInactive": {
								Name:          stringPool.Get("StatusInactive"),
								Type:          stringPool.Get("main.Status"),
								ResolvedType:  stringPool.Get("main.Status"),
								Tok:           stringPool.Get("const"),
								Value:         stringPool.Get("inactive"),
								ComputedValue: "inactive",
								GroupIndex:    0,
							},
						},
					},
				},
			},
		},
	}

	// Test direct enum detection
	enumValues := detectEnumFromConstants("main.Status", "main", meta)
	if len(enumValues) != 2 {
		t.Errorf("Expected 2 enum values, got %d", len(enumValues))
	}

	expectedValues := []string{"active", "inactive"}
	for i, expected := range expectedValues {
		if i < len(enumValues) && enumValues[i] != expected {
			t.Errorf("Expected enum[%d] = %s, got %s", i, expected, enumValues[i])
		}
	}
}

// TestEnumDetectionForArrays tests the new enum detection for array elements
func TestEnumDetectionForArrays(t *testing.T) {
	stringPool := metadata.NewStringPool()
	meta := &metadata.Metadata{
		StringPool: stringPool,
		Packages: map[string]*metadata.Package{
			"main": {
				Files: map[string]*metadata.File{
					"types.go": {
						Types: map[string]*metadata.Type{
							"Status": {
								Name: stringPool.Get("Status"),
								Kind: stringPool.Get("string"),
							},
						},
						Variables: map[string]*metadata.Variable{
							"StatusActive": {
								Name:          stringPool.Get("StatusActive"),
								Type:          stringPool.Get("main.Status"),
								ResolvedType:  stringPool.Get("main.Status"),
								Tok:           stringPool.Get("const"),
								Value:         stringPool.Get("active"),
								ComputedValue: "active",
								GroupIndex:    0,
							},
							"StatusInactive": {
								Name:          stringPool.Get("StatusInactive"),
								Type:          stringPool.Get("main.Status"),
								ResolvedType:  stringPool.Get("main.Status"),
								Tok:           stringPool.Get("const"),
								Value:         stringPool.Get("inactive"),
								ComputedValue: "inactive",
								GroupIndex:    0,
							},
						},
					},
				},
			},
		},
	}

	cfg := DefaultAPISpecConfig()

	tests := []struct {
		name         string
		goType       string
		expectedEnum []string
		expectedType string
	}{
		{
			name:         "array of enum type",
			goType:       "[]main.Status",
			expectedEnum: []string{"active", "inactive"},
			expectedType: "array",
		},
		{
			name:         "array of primitive type",
			goType:       "[]string",
			expectedEnum: nil,
			expectedType: "array",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			usedTypes := make(map[string]*Schema)

			schema, _ := mapGoTypeToOpenAPISchema(usedTypes, tc.goType, meta, cfg, nil)

			if schema == nil {
				t.Fatal("Expected non-nil schema")
				return
			}

			if schema.Type != tc.expectedType {
				t.Errorf("Expected type %s, got %s", tc.expectedType, schema.Type)
			}

			if schema.Items == nil {
				t.Fatal("Expected non-nil Items for array type")
			}

			if tc.expectedEnum != nil {
				// Check if Items is a reference schema
				if schema.Items.Ref != "" {
					// Extract the referenced type name from the ref
					refType := strings.TrimPrefix(schema.Items.Ref, "#/components/schemas/")
					// The ref uses schemaComponentNameReplacer, so we need to check the original type name
					// Try to find the schema in usedTypes - it might be stored with the original type name
					var refSchema *Schema
					var found bool
					// Try the original type name first (e.g., "main.Status")
					elementType := strings.TrimPrefix(tc.goType, "[]")
					if s, exists := usedTypes[elementType]; exists {
						refSchema = s
						found = true
					} else if s, exists := usedTypes[refType]; exists {
						refSchema = s
						found = true
					} else {
						// Try without package prefix
						typeParts := strings.Split(elementType, ".")
						if len(typeParts) > 1 {
							if s, exists := usedTypes[typeParts[len(typeParts)-1]]; exists {
								refSchema = s
								found = true
							}
						}
					}
					if found && refSchema != nil {
						if len(refSchema.Enum) != len(tc.expectedEnum) {
							t.Errorf("Expected %d enum values in referenced schema, got %d", len(tc.expectedEnum), len(refSchema.Enum))
						} else {
							for i, expected := range tc.expectedEnum {
								if i < len(refSchema.Enum) && refSchema.Enum[i] != expected {
									t.Errorf("Expected enum[%d] = %s, got %s", i, expected, refSchema.Enum[i])
								}
							}
						}
					} else {
						// If not found in usedTypes, check if enum is in the Items directly (for non-reference case)
						if len(schema.Items.Enum) != len(tc.expectedEnum) {
							t.Errorf("Expected %d enum values, got %d (not found in usedTypes or Items)", len(tc.expectedEnum), len(schema.Items.Enum))
						}
					}
				} else {
					// Direct enum values in Items
					if len(schema.Items.Enum) != len(tc.expectedEnum) {
						t.Errorf("Expected %d enum values, got %d", len(tc.expectedEnum), len(schema.Items.Enum))
					} else {
						for i, expected := range tc.expectedEnum {
							if i < len(schema.Items.Enum) && schema.Items.Enum[i] != expected {
								t.Errorf("Expected enum[%d] = %s, got %s", i, expected, schema.Items.Enum[i])
							}
						}
					}
				}
			} else {
				if len(schema.Items.Enum) > 0 {
					t.Errorf("Expected no enum values, got %v", schema.Items.Enum)
				}
			}
		})
	}
}

// TestEnumDetectionForMaps tests the new enum detection for map values
func TestEnumDetectionForMaps(t *testing.T) {
	stringPool := metadata.NewStringPool()
	meta := &metadata.Metadata{
		StringPool: stringPool,
		Packages: map[string]*metadata.Package{
			"main": {
				Files: map[string]*metadata.File{
					"types.go": {
						Types: map[string]*metadata.Type{
							"Priority": {
								Name: stringPool.Get("Priority"),
								Kind: stringPool.Get("string"),
							},
						},
						Variables: map[string]*metadata.Variable{
							"PriorityHigh": {
								Name:          stringPool.Get("PriorityHigh"),
								Type:          stringPool.Get("main.Priority"),
								ResolvedType:  stringPool.Get("main.Priority"),
								Tok:           stringPool.Get("const"),
								Value:         stringPool.Get("high"),
								ComputedValue: "high",
								GroupIndex:    0,
							},
							"PriorityLow": {
								Name:          stringPool.Get("PriorityLow"),
								Type:          stringPool.Get("main.Priority"),
								ResolvedType:  stringPool.Get("main.Priority"),
								Tok:           stringPool.Get("const"),
								Value:         stringPool.Get("low"),
								ComputedValue: "low",
								GroupIndex:    0,
							},
						},
					},
				},
			},
		},
	}

	cfg := DefaultAPISpecConfig()

	tests := []struct {
		name         string
		goType       string
		expectedEnum []string
		expectedType string
	}{
		{
			name:         "map with enum value type",
			goType:       "map[string]main.Priority",
			expectedEnum: []string{"high", "low"},
			expectedType: "object",
		},
		{
			name:         "map with primitive value type",
			goType:       "map[string]string",
			expectedEnum: nil,
			expectedType: "object",
		},
		{
			name:         "map with package prefix",
			goType:       "map[string]main.Priority",
			expectedEnum: []string{"high", "low"},
			expectedType: "object",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			usedTypes := make(map[string]*Schema)
			schema, _ := mapGoTypeToOpenAPISchema(usedTypes, tc.goType, meta, cfg, nil)

			if schema == nil {
				t.Fatal("Expected non-nil schema")
				return
			}

			if schema.Type != tc.expectedType {
				t.Errorf("Expected type %s, got %s", tc.expectedType, schema.Type)
			}

			if schema.AdditionalProperties == nil {
				t.Fatal("Expected non-nil AdditionalProperties for map type")
			}

			if tc.expectedEnum != nil {
				// Check if AdditionalProperties is a reference schema
				if schema.AdditionalProperties.Ref != "" {
					// Extract the referenced type name from the ref. usedTypes
					// is keyed by the *raw* Go type name (e.g. main.Priority)
					// while the ref uses the sanitized form
					// (main_Priority), so resolve by sanitizing each key.
					refType := strings.TrimPrefix(schema.AdditionalProperties.Ref, "#/components/schemas/")
					var refSchema *Schema
					for rawName, s := range usedTypes {
						if schemaComponentNameReplacer.Replace(rawName) == refType {
							refSchema = s
							break
						}
					}
					if refSchema != nil {
						if len(refSchema.Enum) != len(tc.expectedEnum) {
							t.Errorf("Expected %d enum values in referenced schema, got %d", len(tc.expectedEnum), len(refSchema.Enum))
						} else {
							for i, expected := range tc.expectedEnum {
								if i < len(refSchema.Enum) && refSchema.Enum[i] != expected {
									t.Errorf("Expected enum[%d] = %s, got %s", i, expected, refSchema.Enum[i])
								}
							}
						}
					} else {
						t.Errorf("Referenced schema %s not found in usedTypes", refType)
					}
				} else {
					// Direct enum values in AdditionalProperties
					if len(schema.AdditionalProperties.Enum) != len(tc.expectedEnum) {
						t.Errorf("Expected %d enum values, got %d", len(tc.expectedEnum), len(schema.AdditionalProperties.Enum))
					} else {
						for i, expected := range tc.expectedEnum {
							if i < len(schema.AdditionalProperties.Enum) && schema.AdditionalProperties.Enum[i] != expected {
								t.Errorf("Expected enum[%d] = %s, got %s", i, expected, schema.AdditionalProperties.Enum[i])
							}
						}
					}
				}
			} else {
				if len(schema.AdditionalProperties.Enum) > 0 {
					t.Errorf("Expected no enum values, got %v", schema.AdditionalProperties.Enum)
				}
			}
		})
	}
}

// TestEnumDetectionForAliasTypes tests the new enum detection for alias types
func TestEnumDetectionForAliasTypes(t *testing.T) {
	stringPool := metadata.NewStringPool()
	meta := &metadata.Metadata{
		StringPool: stringPool,
		Packages: map[string]*metadata.Package{
			"main": {
				Files: map[string]*metadata.File{
					"types.go": {
						Types: map[string]*metadata.Type{
							"UserRole": {
								Name:   stringPool.Get("main.UserRole"),
								Kind:   stringPool.Get("alias"),
								Target: stringPool.Get("string"),
							},
						},
						Variables: map[string]*metadata.Variable{
							"RoleAdmin": {
								Name:          stringPool.Get("RoleAdmin"),
								Type:          stringPool.Get("main.UserRole"),
								ResolvedType:  stringPool.Get("main.UserRole"),
								Tok:           stringPool.Get("const"),
								Value:         stringPool.Get("admin"),
								ComputedValue: "admin",
								GroupIndex:    0,
							},
							"RoleUser": {
								Name:          stringPool.Get("RoleUser"),
								Type:          stringPool.Get("main.UserRole"),
								ResolvedType:  stringPool.Get("main.UserRole"),
								Tok:           stringPool.Get("const"),
								Value:         stringPool.Get("user"),
								ComputedValue: "user",
								GroupIndex:    0,
							},
						},
					},
				},
			},
		},
	}

	cfg := DefaultAPISpecConfig()

	tests := []struct {
		name         string
		goType       string
		expectedEnum []string
		expectedType string
	}{
		{
			name:         "alias type with enum",
			goType:       "main.UserRole",
			expectedEnum: []string{"admin", "user"},
			expectedType: "string",
		},
		{
			name:         "primitive type without enum",
			goType:       "string",
			expectedEnum: nil,
			expectedType: "string",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			usedTypes := make(map[string]*Schema)
			schema, _ := mapGoTypeToOpenAPISchema(usedTypes, tc.goType, meta, cfg, nil)

			if schema == nil {
				t.Fatal("Expected non-nil schema")
				return
			}

			// For alias types, check if it's a reference or inline
			if schema.Ref != "" {
				// It's a reference, check the schema in usedTypes
				refType := strings.TrimPrefix(schema.Ref, "#/components/schemas/")
				// Try to find the schema in usedTypes
				var refSchema *Schema
				var found bool
				// Try the original type name first (e.g., "main.UserRole")
				if s, exists := usedTypes[tc.goType]; exists {
					refSchema = s
					found = true
				} else if s, exists := usedTypes[refType]; exists {
					refSchema = s
					found = true
				} else {
					// Try without package prefix
					typeParts := strings.Split(tc.goType, ".")
					if len(typeParts) > 1 {
						if s, exists := usedTypes[typeParts[len(typeParts)-1]]; exists {
							refSchema = s
							found = true
						}
					}
				}
				if found && refSchema != nil {
					if refSchema.Type != tc.expectedType {
						t.Errorf("Expected type %s in referenced schema, got %s", tc.expectedType, refSchema.Type)
					}
					if tc.expectedEnum != nil {
						if len(refSchema.Enum) != len(tc.expectedEnum) {
							t.Errorf("Expected %d enum values in referenced schema, got %d", len(tc.expectedEnum), len(refSchema.Enum))
						} else {
							for i, expected := range tc.expectedEnum {
								if i < len(refSchema.Enum) && refSchema.Enum[i] != expected {
									t.Errorf("Expected enum[%d] = %s, got %s", i, expected, refSchema.Enum[i])
								}
							}
						}
					}
				} else {
					t.Errorf("Expected %s schema in usedTypes, got %v", refType, usedTypes)
				}
			} else {
				// Inline schema
				if schema.Type != tc.expectedType {
					t.Errorf("Expected type %s, got %s", tc.expectedType, schema.Type)
				}
				if tc.expectedEnum != nil {
					if len(schema.Enum) != len(tc.expectedEnum) {
						t.Errorf("Expected %d enum values, got %d", len(tc.expectedEnum), len(schema.Enum))
					} else {
						for i, expected := range tc.expectedEnum {
							if i < len(schema.Enum) && schema.Enum[i] != expected {
								t.Errorf("Expected enum[%d] = %s, got %s", i, expected, schema.Enum[i])
							}
						}
					}
				} else {
					if len(schema.Enum) > 0 {
						t.Errorf("Expected no enum values, got %v", schema.Enum)
					}
				}
			}
		})
	}
}

// TestValidationConstraintsWithEnums tests the new enum constraint application
func TestValidationConstraintsWithEnums(t *testing.T) {
	tests := []struct {
		name          string
		schemaType    string
		constraints   *ValidationConstraints
		expectedEnum  []string
		expectedItems bool
		expectedProps bool
	}{
		{
			name:       "string type with enum constraint",
			schemaType: "string",
			constraints: &ValidationConstraints{
				Enum: []interface{}{"value1", "value2"},
			},
			expectedEnum:  []string{"value1", "value2"},
			expectedItems: false,
			expectedProps: false,
		},
		{
			name:       "array type with enum constraint",
			schemaType: "array",
			constraints: &ValidationConstraints{
				Enum: []interface{}{"item1", "item2"},
			},
			expectedEnum:  []string{"item1", "item2"},
			expectedItems: true,
			expectedProps: false,
		},
		{
			name:       "object type with enum constraint",
			schemaType: "object",
			constraints: &ValidationConstraints{
				Enum: []interface{}{"prop1", "prop2"},
			},
			expectedEnum:  []string{"prop1", "prop2"},
			expectedItems: false,
			expectedProps: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			schema := &Schema{
				Type: tc.schemaType,
			}

			if tc.expectedItems {
				schema.Items = &Schema{}
			}

			if tc.expectedProps {
				schema.AdditionalProperties = &Schema{}
			}

			applyValidationConstraints(schema, tc.constraints)

			if tc.expectedItems {
				if schema.Items == nil {
					t.Fatal("Expected non-nil Items")
				}
				if len(schema.Items.Enum) != len(tc.expectedEnum) {
					t.Errorf("Expected %d enum values in Items, got %d", len(tc.expectedEnum), len(schema.Items.Enum))
				}
			}

			if tc.expectedProps {
				if schema.AdditionalProperties == nil {
					t.Fatal("Expected non-nil AdditionalProperties")
				}
				if len(schema.AdditionalProperties.Enum) != len(tc.expectedEnum) {
					t.Errorf("Expected %d enum values in AdditionalProperties, got %d", len(tc.expectedEnum), len(schema.AdditionalProperties.Enum))
				}
			}

			if !tc.expectedItems && !tc.expectedProps {
				if len(schema.Enum) != len(tc.expectedEnum) {
					t.Errorf("Expected %d enum values, got %d", len(tc.expectedEnum), len(schema.Enum))
				}
			}
		})
	}
}

// TestMapTypeWithPackagePrefix tests the new map type handling with package prefixes
func TestMapTypeWithPackagePrefix(t *testing.T) {
	stringPool := metadata.NewStringPool()
	meta := &metadata.Metadata{
		StringPool: stringPool,
		Packages: map[string]*metadata.Package{
			"pkg": {
				Files: map[string]*metadata.File{
					"types.go": {
						Types: map[string]*metadata.Type{
							"CustomType": {
								Name: stringPool.Get("CustomType"),
								Kind: stringPool.Get("struct"),
								Fields: []metadata.Field{
									{
										Name: stringPool.Get("Value"),
										Type: stringPool.Get("string"),
									},
								},
							},
						},
					},
				},
			},
		},
	}

	cfg := DefaultAPISpecConfig()

	tests := []struct {
		name         string
		goType       string
		expectedType string
	}{
		{
			name:         "map with package prefix",
			goType:       "pkg.map[string]CustomType",
			expectedType: "object",
		},
		{
			name:         "map without package prefix",
			goType:       "map[string]CustomType",
			expectedType: "object",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			usedTypes := make(map[string]*Schema)
			schema, _ := mapGoTypeToOpenAPISchema(usedTypes, tc.goType, meta, cfg, nil)

			if schema == nil {
				t.Fatal("Expected non-nil schema")
				return
			}

			if schema.Type != tc.expectedType {
				t.Errorf("Expected type %s, got %s", tc.expectedType, schema.Type)
			}

			if schema.AdditionalProperties == nil {
				t.Fatal("Expected non-nil AdditionalProperties for map type")
			}
		})
	}
}

// TestCanAddRefSchemaForTypeWithMap tests the updated canAddRefSchemaForType function
func TestCanAddRefSchemaForTypeWithMap(t *testing.T) {
	tests := []struct {
		name     string
		key      string
		expected bool
	}{
		{
			name:     "primitive type",
			key:      "string",
			expected: false,
		},
		{
			name:     "array type",
			key:      "[]string",
			expected: false,
		},
		{
			name:     "map type with prefix",
			key:      "map[string]int",
			expected: false,
		},
		{
			name:     "map type with package prefix",
			key:      "pkg.map[string]int",
			expected: false,
		},
		{
			name:     "nested type",
			key:      "SomeType_nested",
			expected: false,
		},
		{
			// A container carries no package, so a qualified one is
			// mis-qualified (#329) — and the qualifier hid the shape from the
			// prefix test, which is how a fixed-size array became a component
			// (#326).
			name:     "fixed-size array with package prefix",
			key:      "github.com/x/y" + TypeSep + "[2]int64",
			expected: false,
		},
		{
			name:     "fixed-size array",
			key:      "[2]int64",
			expected: false,
		},
		{
			name:     "slice with package prefix",
			key:      "github.com/x/y" + TypeSep + "[]string",
			expected: false,
		},
		{
			// An untyped constant has a default type; it is not a name.
			name:     "untyped constant",
			key:      "untyped bool",
			expected: false,
		},
		{
			name:     "custom type",
			key:      "CustomType",
			expected: true,
		},
		{
			name:     "package qualified type",
			key:      "pkg.CustomType",
			expected: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result := canAddRefSchemaForType(tc.key)
			if result != tc.expected {
				t.Errorf("Expected %v for key %s, got %v", tc.expected, tc.key, result)
			}
		})
	}
}

// TestNoDanglingRefForUnknownExternalType pins the Redoc-compat fix: when an
// genuinely unknown external type is mapped, the produced $ref must point
// at a component that actually exists. Otherwise Redoc aborts with
// "Invalid reference token". Uses a clearly-fictional package to avoid the
// well-known-types fast path (uuid.UUID, decimal.Decimal, …) which now
// render inline.
func TestNoDanglingRefForUnknownExternalType(t *testing.T) {
	meta := &metadata.Metadata{
		StringPool: metadata.NewStringPool(),
		Packages:   map[string]*metadata.Package{},
	}
	cfg := DefaultAPISpecConfig()

	const goType = "example.com/some/unknown.WeirdType"

	usedTypes := make(map[string]*Schema)
	schema, schemas := mapGoTypeToOpenAPISchema(usedTypes, goType, meta, cfg, nil)

	if schema == nil || schema.Ref == "" {
		t.Fatalf("Expected a $ref schema for %s, got %+v", goType, schema)
	}
	refName := strings.TrimPrefix(schema.Ref, "#/components/schemas/")
	if refName == "" {
		t.Fatalf("Ref did not start with #/components/schemas/: %q", schema.Ref)
	}

	// The returned schemas map must contain an entry whose sanitized name
	// matches the ref target — otherwise the $ref would dangle.
	found := false
	for raw := range schemas {
		if schemaComponentNameReplacer.Replace(raw) == refName {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("$ref %q has no matching entry in returned schemas; keys=%v", schema.Ref, mapKeys(schemas))
	}
}

// Note: external-type resolution is exercised end-to-end in
// internal/metadata/external_types_test.go, which runs the real type
// checker against synthesised packages. String-level mapper tests against
// a bare "uuid.UUID" can't represent what the analyzer sees and were
// removed when the hard-coded lookup table was replaced by the general
// types.Type walker (resolveExternalNamedTypes).

func mapKeys(m map[string]*Schema) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// TestSliceOfUnknownExternalType_NoSelfRef pins the second half of the Redoc
// fix: when a slice/map element resolves to a $ref (genuinely unknown
// external type), the surrounding handler must NOT clobber the component
// entry with that same $ref. The previous code produced
// SomeWeirdType → $ref(SomeWeirdType), an effectively self-referential
// definition that Redoc rejects.
func TestSliceOfUnknownExternalType_NoSelfRef(t *testing.T) {
	meta := &metadata.Metadata{
		StringPool: metadata.NewStringPool(),
		Packages:   map[string]*metadata.Package{},
	}
	cfg := DefaultAPISpecConfig()

	usedTypes := make(map[string]*Schema)
	schema, schemas := mapGoTypeToOpenAPISchema(usedTypes, "[]example.com/some/unknown.WeirdType", meta, cfg, nil)

	if schema == nil || schema.Type != "array" || schema.Items == nil || schema.Items.Ref == "" {
		t.Fatalf("Expected array of $ref, got %+v", schema)
	}

	refName := strings.TrimPrefix(schema.Items.Ref, "#/components/schemas/")
	var stored *Schema
	for raw, s := range schemas {
		if schemaComponentNameReplacer.Replace(raw) == refName {
			stored = s
			break
		}
	}
	if stored == nil {
		t.Fatalf("Component for %s missing; keys=%v", refName, mapKeys(schemas))
	}
	if stored.Ref != "" {
		t.Fatalf("Component %s must be a real schema, not a $ref (self-reference): %+v", refName, stored)
	}
	if stored.Type == "" {
		t.Fatalf("Component %s should have a type set as a fallback, got %+v", refName, stored)
	}
}

// TestMapGoTypeToOpenAPISchema_AnonymousStruct exercises the metadata-side
// representation of inline anonymous structs: a synthetic *metadata.Type
// is registered under metadata.AnonStructKey(pos), and downstream lookup
// resolves it to an inline object schema with properly resolved field
// types — including named types that get promoted to components and
// nested anonymous structs that stay inline.
func TestMapGoTypeToOpenAPISchema_AnonymousStruct(t *testing.T) {
	stringPool := metadata.NewStringPool()

	const anonKey = "_apispec_anonstruct_42"
	const anonKeyNested = "_apispec_anonstruct_99"

	itemReq := &metadata.Type{
		Name: stringPool.Get("itemReq"),
		Kind: stringPool.Get("struct"),
		Fields: []metadata.Field{
			{Name: stringPool.Get("SKU"), Type: stringPool.Get("string")},
			{Name: stringPool.Get("Quantity"), Type: stringPool.Get("int")},
		},
	}
	anonTopPrimitives := &metadata.Type{
		Name: stringPool.Get(anonKey),
		Kind: stringPool.Get("struct"),
		Fields: []metadata.Field{
			{
				Name: stringPool.Get("Tags"),
				Type: stringPool.Get("[]string"),
				Tag:  stringPool.Get(`json:"tags"`),
			},
		},
	}
	anonTopWithRef := &metadata.Type{
		Name: stringPool.Get(anonKey),
		Kind: stringPool.Get("struct"),
		Fields: []metadata.Field{
			{
				Name: stringPool.Get("Items"),
				Type: stringPool.Get("[]main.itemReq"),
				Tag:  stringPool.Get(`json:"items"`),
			},
		},
	}
	anonNested := &metadata.Type{
		Name: stringPool.Get(anonKey),
		Kind: stringPool.Get("struct"),
		Fields: []metadata.Field{
			{
				Name: stringPool.Get("Meta"),
				Type: stringPool.Get(anonKeyNested),
				Tag:  stringPool.Get(`json:"meta"`),
				NestedType: &metadata.Type{
					Name: stringPool.Get(anonKeyNested),
					Kind: stringPool.Get("struct"),
					Fields: []metadata.Field{
						{Name: stringPool.Get("Source"), Type: stringPool.Get("string"), Tag: stringPool.Get(`json:"source"`)},
						{Name: stringPool.Get("DryRun"), Type: stringPool.Get("bool"), Tag: stringPool.Get(`json:"dry_run"`)},
					},
				},
			},
		},
	}

	cfg := DefaultAPISpecConfig()

	makeMeta := func(anon *metadata.Type) *metadata.Metadata {
		return &metadata.Metadata{
			StringPool: stringPool,
			Packages: map[string]*metadata.Package{
				"main": {
					Files: map[string]*metadata.File{
						"main.go": {
							Types: map[string]*metadata.Type{
								"itemReq": itemReq,
								anonKey:   anon,
							},
						},
					},
				},
			},
		}
	}

	t.Run("primitive fields inline", func(t *testing.T) {
		usedTypes := make(map[string]*Schema)
		schema, _ := mapGoTypeToOpenAPISchema(usedTypes, "main-->"+anonKey, makeMeta(anonTopPrimitives), cfg, nil)
		if schema == nil || schema.Type != "object" || schema.Ref != "" {
			t.Fatalf("expected inline object, got %+v", schema)
		}
		tags := schema.Properties["tags"]
		if tags == nil || tags.Type != "array" || tags.Items == nil || tags.Items.Type != "string" {
			t.Fatalf("expected tags: []string, got %+v", tags)
		}
	})

	t.Run("named field type promoted to component", func(t *testing.T) {
		usedTypes := make(map[string]*Schema)
		schema, schemas := mapGoTypeToOpenAPISchema(usedTypes, "main-->"+anonKey, makeMeta(anonTopWithRef), cfg, nil)
		if schema == nil || schema.Type != "object" || schema.Ref != "" {
			t.Fatalf("expected inline object, got %+v", schema)
		}
		items := schema.Properties["items"]
		if items == nil || items.Type != "array" || items.Items == nil || items.Items.Ref == "" {
			t.Fatalf("expected items: array of $ref, got %+v", items)
		}
		if !strings.HasSuffix(items.Items.Ref, "itemReq") {
			t.Fatalf("expected $ref to itemReq, got %q", items.Items.Ref)
		}
		var found bool
		for k := range schemas {
			if strings.Contains(k, "itemReq") {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("itemReq component not registered; keys=%v", mapKeys(schemas))
		}
	})

	t.Run("nested anonymous struct stays inline", func(t *testing.T) {
		usedTypes := make(map[string]*Schema)
		schema, _ := mapGoTypeToOpenAPISchema(usedTypes, "main-->"+anonKey, makeMeta(anonNested), cfg, nil)
		if schema == nil {
			t.Fatalf("nil schema")
		}
		m := schema.Properties["meta"]
		if m == nil || m.Type != "object" || m.Ref != "" {
			t.Fatalf("nested anonymous struct must inline, got %+v", m)
		}
		if src := m.Properties["source"]; src == nil || src.Type != "string" {
			t.Fatalf("expected source: string, got %+v", src)
		}
		if dry := m.Properties["dry_run"]; dry == nil || dry.Type != "boolean" {
			t.Fatalf("expected dry_run: boolean, got %+v", dry)
		}
	})
}

// TestCanAddRefSchemaForType_AnonymousStruct guards the invariant that
// synthetic anon-struct keys are not eligible to become $ref targets, so
// the schema is always inlined at the use site.
func TestCanAddRefSchemaForType_AnonymousStruct(t *testing.T) {
	cases := []string{
		"_apispec_anonstruct_42",
		"main-->_apispec_anonstruct_42",
	}
	for _, c := range cases {
		if canAddRefSchemaForType(c) {
			t.Errorf("canAddRefSchemaForType(%q) = true, want false", c)
		}
	}
}

// TestStripHeadResponseBodies: HEAD content is stripped and only schemas reached solely from a HEAD body are dropped (RFC 9110 §9.3.2).
func TestStripHeadResponseBodies(t *testing.T) {
	spec := specWithSchemas(map[string]*Schema{"Dog": {}, "Unused": {}, "HeadOnly": {Properties: map[string]*Schema{"p": refTo("HeadChild")}}, "HeadChild": {}})
	disc := &Schema{Discriminator: &Discriminator{PropertyName: "k", Mapping: map[string]string{"d": "Dog"}}}
	head := &Operation{Responses: map[string]Response{"200": {Headers: map[string]Header{"X-A": {}}, Content: map[string]MediaType{"application/json": {Schema: refTo("HeadOnly")}}}}}
	spec.Paths["/p"] = PathItem{Get: &Operation{Responses: map[string]Response{"200": {Content: map[string]MediaType{"application/json": {Schema: disc}}}}}, Head: head}
	stripHeadResponseBodies(spec)
	if _, ok := head.Responses["200"].Headers["X-A"]; !ok || len(head.Responses["200"].Content) != 0 {
		t.Errorf("HEAD 200 = %+v, want headers kept and content stripped", head.Responses["200"])
	}
	if got := spec.Components.Schemas; got["Dog"] == nil || got["Unused"] == nil || got["HeadOnly"] != nil || got["HeadChild"] != nil {
		t.Errorf("schemas left = %v, want only Dog and Unused", got)
	}
}
