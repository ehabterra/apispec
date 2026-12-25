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

// Package spec exposes a stable public API for configuration and OpenAPI types,
// re-exported from the internal spec package.
package spec

import intspec "github.com/ehabterra/apispec/internal/spec"

// Re-export core configuration types
type APISpecConfig = intspec.APISpecConfig
type Info = intspec.Info
type Server = intspec.Server
type SecurityRequirement = intspec.SecurityRequirement
type SecurityScheme = intspec.SecurityScheme
type SecurityPattern = intspec.SecurityPattern
type SecurityMapping = intspec.SecurityMapping
type MiddlewareRef = intspec.MiddlewareRef

// UnresolvedRef reports a $ref the generated document could not satisfy, after
// it was repaired with a placeholder — see Generator.UnresolvedRefs.
type UnresolvedRef = intspec.UnresolvedRef
type FrameworkConfig = intspec.FrameworkConfig
type Tag = intspec.Tag

// Security scope values for SecurityPattern.Scope.
const (
	SecurityScopeRouter  = intspec.SecurityScopeRouter
	SecurityScopeSubtree = intspec.SecurityScopeSubtree
	SecurityScopeRoute   = intspec.SecurityScopeRoute
	SecurityScopeWrapper = intspec.SecurityScopeWrapper
)

type ExternalDocumentation = intspec.ExternalDocumentation
type Schema = intspec.Schema
type Components = intspec.Components
type OpenAPISpec = intspec.OpenAPISpec

// Default framework configurations
func DefaultGinConfig() *APISpecConfig        { return intspec.DefaultGinConfig() }
func DefaultChiConfig() *APISpecConfig        { return intspec.DefaultChiConfig() }
func DefaultEchoConfig() *APISpecConfig       { return intspec.DefaultEchoConfig() }
func DefaultFiberConfig() *APISpecConfig      { return intspec.DefaultFiberConfig() }
func DefaultMuxConfig() *APISpecConfig        { return intspec.DefaultMuxConfig() }
func DefaultHttprouterConfig() *APISpecConfig { return intspec.DefaultHttprouterConfig() }
func DefaultHTTPConfig() *APISpecConfig       { return intspec.DefaultHTTPConfig() }

// DefaultConfigForFramework returns the default configuration for a framework
// by name ("gin", "chi", "echo", "fiber", "mux", "httprouter", "net/http"), falling back to
// the net/http configuration for anything unrecognised.
func DefaultConfigForFramework(name string) *APISpecConfig {
	return intspec.DefaultConfigForFramework(name)
}

// HTTPSecondaryConfig is the merge-safe, receiver-scoped subset of the
// net/http config for layering under another framework's config.
func HTTPSecondaryConfig() *APISpecConfig { return intspec.HTTPSecondaryConfig() }

// MergeFrameworkConfigs layers secondary framework configs under the primary
// (first-occurrence-wins pattern dedupe; Info/Defaults stay the primary's).
func MergeFrameworkConfigs(primary *APISpecConfig, secondaries ...*APISpecConfig) *APISpecConfig {
	return intspec.MergeFrameworkConfigs(primary, secondaries...)
}

// SecondaryView returns a config's merge-safe subset: only receiver- or
// package-scoped patterns survive, so the view cannot claim another
// framework's calls when layered under it.
func SecondaryView(cfg *APISpecConfig) *APISpecConfig { return intspec.SecondaryView(cfg) }

// LoadAPISpecConfig loads a YAML configuration file. The file stands alone:
// everything it does not mention is the zero value.
func LoadAPISpecConfig(path string) (*APISpecConfig, error) { return intspec.LoadAPISpecConfig(path) }

// LoadAPISpecConfigOnto loads a YAML configuration file OVER an existing
// configuration, key by key and at every level of nesting: what the file states
// wins, and what it does not mention keeps the value base already had. This is
// how the CLI layers a project's config over the detected framework's defaults,
// so a file that sets only a title keeps the route patterns (issue #524).
//
// A part is emptied by saying so — `routePatterns: []` — since an omitted key
// and one written empty are otherwise the same zero value.
//
// base is modified in place and returned.
func LoadAPISpecConfigOnto(path string, base *APISpecConfig) (*APISpecConfig, error) {
	return intspec.LoadAPISpecConfigOnto(path, base)
}

// ApplyAPISpecConfigYAML layers YAML already in memory over an existing
// configuration, with the same rules as LoadAPISpecConfigOnto.
func ApplyAPISpecConfigYAML(data []byte, base *APISpecConfig) (*APISpecConfig, error) {
	return intspec.ApplyAPISpecConfigYAML(data, base)
}
