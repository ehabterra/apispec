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
	"cmp"
	"fmt"
	"go/ast"
	goconstant "go/constant"
	godoc "go/doc"
	"go/scanner"
	"go/token"
	"go/types"
	"log"
	"maps"
	"net/http"
	"os"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/ehabterra/apispec/internal/metadata"
	"github.com/ehabterra/apispec/internal/typemodel"
)

const (
	refComponentsSchemasPrefix = "#/components/schemas/"
)

// schemaComponentNameReplacer sanitizes a Go-flavoured type identifier into a
// safe OpenAPI component schema name. Every component key and every $ref to one
// is named here, so the two cannot disagree.
var schemaComponentNameReplacer componentNameReplacer

type componentNameReplacer struct{}

// Dots are deliberately collapsed to underscores: Redoc's JSON-pointer resolver
// splits on '.' when looking up `$ref` targets and rejects any component name
// containing one (see https://github.com/Redocly/redoc/issues/1816). Swagger UI
// and Scalar tolerate dots, but the underscore form works everywhere, so we
// normalise to it.
var goNameSeparators = strings.NewReplacer(
	"/", "_",
	"-->", "_", // internal type separator → safe word break
	".", "_", // dotted package paths (github.com/...) → safe word break
	" ", "-",
	"[", "_",
	"]", "",
	", ", "-",
)

// Replace names goType. A component name may hold only letters, digits, '.',
// '_' and '-', and a type argument can bring other characters (`Env[*User]`).
// They are spelled out rather than dropped, so that `Env[*User]` and
// `Env[User]` stay two components: a pointer is written `ptr--`, anything else
// `-0` and its code point. Neither can be read as a type name, so a type called
// `ptr` or `dc` cannot collide with them. A name that was already valid is
// returned unchanged.
func (componentNameReplacer) Replace(goType string) string {
	name := goNameSeparators.Replace(goType)
	if strings.IndexFunc(name, invalidInComponentName) < 0 {
		return name
	}
	var b strings.Builder
	for _, r := range name {
		switch {
		case r == '*':
			b.WriteString("ptr--")
		case invalidInComponentName(r):
			fmt.Fprintf(&b, "-0%x-", r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// invalidInComponentName reports whether OpenAPI refuses r in a component name
// (`^[a-zA-Z0-9._-]+$`).
func invalidInComponentName(r rune) bool {
	switch {
	case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9',
		r == '.', r == '_', r == '-':
		return false
	}
	return true
}

// unresolvedExternalPlaceholder returns the schema we register when a
// referenced type can't be resolved through metadata, typeMapping,
// externalTypes, or the well-known table. Without it, the $ref dangles and
// Redoc aborts with "Invalid reference token".
func unresolvedExternalPlaceholder(name string) *Schema {
	return &Schema{
		Type:        "object",
		Description: "External or unresolved type: " + name,
	}
}

// mapGoTypeForRoute maps a Go type for a route's request/response/parameter and
// keeps the nested schemas the mapping produced.
//
// mapGoTypeToOpenAPISchema returns two things: the schema for goType, and the
// components that schema's $refs point at — including the placeholder it
// registers for a type it could not resolve. Callers that took the schema and
// discarded the map emitted references to components nothing then created, so a
// field of a dependency type (jwt.RegisteredClaims, timestamppb.Timestamp,
// url.Values) left a $ref that no consumer can resolve (issue #325).
//
// Recording them in route.UsedTypes is what carries them to component
// generation: collectUsedTypesFromRoutes merges that map, and generateSchemas
// emits a real schema for a declared type or the unresolved placeholder for one
// that is not.
func mapGoTypeForRoute(usedTypes map[string]*Schema, goType string, meta *metadata.Metadata, cfg *APISpecConfig) *Schema {
	schema, nested := mapGoTypeToOpenAPISchema(usedTypes, goType, meta, cfg, nil)
	for name, s := range nested {
		if s == nil {
			continue
		}
		// Only record what is missing: an entry already present was resolved by
		// the generation pass itself and must not be overwritten by a nested
		// (possibly placeholder) view of the same type.
		if existing, ok := usedTypes[name]; !ok || existing == nil {
			usedTypes[name] = s
		}
	}
	return schema
}

// canonicalPackageQualifier rewrites a type qualified by a package NAME
// ("structs.User") into one qualified by its import PATH
// ("gitea.dev/modules/structs.User"), when metadata names exactly one package
// that fits.
//
// Both forms arrive here for the same type. Metadata's own type strings come
// from go/types and always carry the full path, but a type recovered by
// RENDERING an argument carries CallArgument.Pkg, which is the package's name —
// deliberate naming behavior (golden rule #3), not a bug in itself. The bug was
// that each form became its own schema key, so one Go type produced two
// components. On a real project twelve types were emitted twice, and the
// short-keyed copy was also WRONG: its qualifier matches no package key, so
// typeByName fell through to a bare-name scan over sorted packages and returned
// the first same-named type it found — a migration's function-local
// `type User struct` beat modules/structs.User, and an endpoint documented a
// User with one of its twenty-two fields (issue #457).
//
// Nothing is guessed. A candidate package must both end in that name AND
// declare the type, and the match must be unique; otherwise the name is left
// exactly as it came (golden rule #7). Resolution is over SortedPackageNames so
// the answer cannot depend on map order (golden rule #1).
func canonicalPackageQualifier(goType string, meta *metadata.Metadata) string {
	// Cheap gate first: this runs for every type mapped. Only a dotted name
	// with no slash can be qualified by a bare package name.
	if meta == nil || goType == "" || strings.Contains(goType, "/") || !strings.Contains(goType, ".") {
		return goType
	}
	ref := typemodel.Parse(goType)
	core := ref.Core()
	if core == nil || !core.IsNamed() || core.Pkg == "" || strings.Contains(core.Pkg, "/") {
		return goType
	}
	full, matches := "", 0
	for _, pkg := range meta.SortedPackageNames() {
		if pkg == core.Pkg || !packageDeclares(meta, pkg, core.Pkg) {
			continue
		}
		if meta.TypeInPackage(pkg, core.Name) == nil {
			continue
		}
		full = pkg
		matches++
	}
	if matches != 1 {
		return goType
	}
	// Clone before mutating: TypeRefs are shared (golden rule #2).
	c := ref.Clone()
	c.Core().Pkg = full
	return c.String()
}

// packageDeclares reports whether the package at pkgPath is the one a type
// qualified by `name` refers to.
//
// It asks metadata for the DECLARED package name, because the import path does
// not carry it: a module major version puts the package in a directory named
// v2 (github.com/go-chi/chi/v5 declares `package chi`), and gopkg.in/yaml.v3
// declares `package yaml`. Matching the path's last segment would answer "v5"
// and "yaml.v3" for those, so a qualifier could never be resolved and the type
// would keep falling into the bare-name scan this whole change exists to avoid
// — measurably: a package laid out under a v2 directory documented a
// migration's throwaway struct instead of the real type.
//
// The last segment is the fallback for metadata deserialized before the
// declared name was recorded, where it is the best available answer and right
// for every unversioned path.
func packageDeclares(meta *metadata.Metadata, pkgPath, name string) bool {
	if declared := meta.PackageDeclaredName(pkgPath); declared != "" {
		return declared == name
	}
	return packageBaseName(pkgPath) == name
}

// packageBaseName is the last segment of an import path.
func packageBaseName(pkgPath string) string {
	if i := strings.LastIndex(pkgPath, "/"); i >= 0 {
		return pkgPath[i+1:]
	}
	return pkgPath
}

// untypedConstantDefault maps go/types' rendering of an untyped constant to the
// type it defaults to. Go defines these exactly (spec, "Constants"), so `true`
// in a response body is a bool and the schema is derived, not guessed. Without
// this, "untyped bool" is not a primitive by name, so it passed the ref gate
// and became a component named `untyped-bool` that nothing declares (#326).
func untypedConstantDefault(goType string) (string, bool) {
	switch goType {
	case "untyped bool":
		return "bool", true
	case "untyped int":
		return "int", true
	case "untyped rune":
		return "rune", true
	case "untyped float":
		return "float64", true
	case "untyped complex":
		return "complex128", true
	case "untyped string":
		return "string", true
	}
	// "untyped nil" has no default type; leave it to the caller.
	return "", false
}

// isContainerCoreName reports whether a type's core name is itself a container
// ("[2]int64", "map[string]int") rather than a declarable name.
//
// A container has no package, so a qualified one — `pkg-->[2]int64` — is
// mis-qualified (issue #329), and the qualifier hides the shape from a test on
// the whole key: that is how a fixed-size array became a component. Parsing the
// core name recovers the shape structurally, so the judgement is the type model's
// rather than a prefix guess (golden rule #2).
func isContainerCoreName(name string) bool {
	switch typemodel.Parse(name).Kind {
	case typemodel.KindSlice, typemodel.KindArray, typemodel.KindMap:
		return true
	}
	return false
}

// unqualifyContainer drops a package qualifier from a container type, so the
// shape is visible to the structural handling below.
func unqualifyContainer(goType string) string {
	core := typemodel.Parse(goType).Core()
	if core == nil || core.Pkg == "" || !isContainerCoreName(core.Name) {
		return goType
	}
	return strings.Replace(goType, core.Pkg+TypeSep, "", 1)
}

// shouldPromoteToComponent reports whether an inline schema should be
// promoted into a named component and replaced with a $ref at the call
// site. Three reasons it shouldn't:
//   - The schema is already a $ref (avoid self-referencing components).
//   - The schema is primitive-shaped (uuid → {string, uuid} reads better
//     inline than as a one-line wrapper component).
//   - The key isn't ref-eligible (primitives, containers, _nested types).
func shouldPromoteToComponent(key string, s *Schema) bool {
	if s == nil || s.Ref != "" {
		return false
	}
	if !canAddRefSchemaForType(key) {
		return false
	}
	return !isInlineShapedSchema(s)
}

// GeneratorConfig holds generation configuration
type GeneratorConfig struct {
	OpenAPIVersion string `yaml:"openapiVersion"`
	Title          string `yaml:"title"`
	APIVersion     string `yaml:"apiVersion"`

	// Placed is where the program serves its routes, as the router model tells.
	Placed []PlacedRoute `yaml:"-"`
}

// LoadAPISpecConfig loads an APISpecConfig from a YAML file.
//
// The file stands alone: everything it does not mention is the zero value. Use
// LoadAPISpecConfigOnto to layer it over the detected framework's defaults,
// which is what a run of the CLI does.
func LoadAPISpecConfig(path string) (*APISpecConfig, error) {
	return LoadAPISpecConfigOnto(path, &APISpecConfig{})
}

// LoadAPISpecConfigOnto loads a YAML file OVER an existing configuration,
// key by key and at every level of nesting: what the file states wins, and
// what it does not mention keeps the value base already had.
//
// This is what makes a partial config partial. Previously a supplied file
// REPLACED the composed framework configuration, so one setting only `info:`
// carried no route patterns and the run documented zero paths while exiting 0
// (issue #524) — and even a file that did name `routePatterns` silently lost
// the response, parameter and security patterns it never mentioned.
//
// Saying a part is empty is still possible, and is now said explicitly:
//
//	framework:
//	  routePatterns: []      # this project registers no routes my way
//
// which is the distinction a struct cannot carry on its own — an omitted key
// and one written empty are the same zero value, so the difference has to be
// read from the document. Mapping keys merge the same way, so
// `securitySchemes` adds to the detected ones rather than replacing them.
//
// Lists under `framework:` and the top-level `externalTypes` are layered too:
// the entries a file writes are added ahead of the built-ins rather than
// replacing them (issue #571), unless framework.replaceDefaults names the list.
// See layerFrameworkLists.
//
// base is modified in place and returned.
func LoadAPISpecConfigOnto(path string, base *APISpecConfig) (*APISpecConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ApplyAPISpecConfigYAML(data, base)
}

// ApplyAPISpecConfigYAML is LoadAPISpecConfigOnto for YAML already in memory:
// the same layering over base, used by the UI's YAML editor.
func ApplyAPISpecConfigYAML(data []byte, base *APISpecConfig) (*APISpecConfig, error) {
	if base == nil {
		base = &APISpecConfig{}
	}
	// What the file states on its own, to tell the lists it names from the
	// ones decoding merely left alone. The snapshot of base is a value copy:
	// decoding a sequence allocates a new slice, so the old headers stay intact.
	var own APISpecConfig
	if err := yaml.Unmarshal(data, &own); err != nil {
		return nil, err
	}
	beforeFramework, beforeExternal := base.Framework, base.ExternalTypes

	config := base
	if err := yaml.Unmarshal(data, config); err != nil {
		return nil, err
	}
	if err := layerFrameworkLists(config, beforeFramework, own.Framework); err != nil {
		return nil, err
	}
	layerExternalTypes(config, beforeExternal, own.ExternalTypes)

	if err := config.ValidateSecurity(); err != nil {
		return nil, err
	}

	// Advisory, and only for a config the user wrote — the presets never trip it
	// (issue #294). Reported at load rather than at extraction because the fix is
	// an edit to this file, and because the symptom it produces (a response body
	// the endpoint can never return) looks like a resolution bug, not a config
	// one, to anyone reading the generated spec.
	if bare := config.UnanchoredResponsePatterns(); len(bare) > 0 {
		// The remedies are listed in the order they can actually be applied, and
		// the last sentence exists because the first two do not fit the pattern
		// this fires on most. `json.Marshal(v)` has no receiver to match and
		// takes no writer, so requireResponseDestination has nothing to gate on;
		// telling someone to add one of those is advice they cannot follow.
		// calleePkgPatterns at least pins WHICH Marshal, and dropping the pattern
		// is what the measurement in UnanchoredResponsePatterns' doc supports.
		log.Printf("[config] %d response pattern(s) match a bare call name anywhere in the call graph "+
			"and may document an outbound request body as a response: %s — anchor each with "+
			"recvType/recvTypeRegex (a method), calleePkgPatterns (a package-level function), "+
			"or requireResponseDestination (a call handed the response writer). A serializer "+
			"that just returns bytes has none of those, so there the honest fix is to drop the pattern",
			len(bare), strings.Join(bare, ", "))
	}

	return config, nil
}

// DefaultAPISpecConfig returns a default configuration
func DefaultAPISpecConfig() *APISpecConfig {
	return &APISpecConfig{}
}

// SecurityDiagnostics carries non-fatal findings from extraction.
type SecurityDiagnostics struct {
	// UnresolvedMiddleware lists middleware that looks like authentication —
	// it reads a credential, or refuses with an auth status — and matched no
	// SecurityMapping (deduped). Its operations are therefore documented as
	// public. The UI uses this to offer interactive mapping.
	UnresolvedMiddleware []MiddlewareRef

	// UnclassifiedMiddleware lists middleware that matched no SecurityMapping
	// and shows no auth signal at all: logging, recovery, rate limiting. Kept
	// apart so the warning above can be about auth, and exposed rather than
	// dropped so a project whose auth middleware fetches its credential
	// somewhere the walk does not reach can still find it (issue #520).
	UnclassifiedMiddleware []MiddlewareRef

	// UnreadMiddleware lists middleware variables that may hold a value that
	// could not be read (a list from a parameter, an index, a cycle). The
	// operations behind them may be guarded and are documented without security.
	UnreadMiddleware []MiddlewareRef

	// PackageMappedMiddleware lists middleware variables covered only by a
	// mapping that names a package or receiver, which says nothing about what
	// they hold.
	PackageMappedMiddleware []MiddlewareRef

	// UnguardedWith lists chi With calls whose middleware guards routes the
	// document shows as open: the router they return is held in a variable or
	// passed on, and only a With directly in front of a route is read.
	UnguardedWith []string

	// PathParamMismatches lists handlers that read a map-key path variable
	// (mux.Vars(r)["userId"]) whose key matches no route placeholder — a likely
	// typo, since the read is always empty.
	PathParamMismatches []PathParamMismatch

	// UnresolvedRefs lists references the document could not satisfy, after
	// they were repaired with a placeholder so the spec still loads. Non-empty
	// means some type resolved to nothing useful: the operation is documented,
	// its shape is not. Reported here rather than only on stderr so the UI and
	// a CI gate can read it (issue #327).
	UnresolvedRefs []UnresolvedRef

	// UnresolvedPaths lists registrations left OUT of the document because
	// their path is built at runtime. The complement of UnresolvedRefs: there
	// the operation is documented and its shape is not, here there is no
	// operation to document (issue #428).
	UnresolvedPaths []UnresolvedPathRoute

	// UnknownPrefixes lists documented routes whose path may lack a prefix,
	// because the router they are registered on is not known (issue #999).
	UnknownPrefixes []UnresolvedPathRoute

	// TruncatedOperations names the endpoints the per-route node budget cut
	// short. A third way the document can be quietly incomplete, and the one
	// that was hardest to see: the operation IS there and reads as finished, it
	// simply has fewer parameters or responses than the code supports (#503).
	TruncatedOperations []TruncatedOperation

	// ThinOperations names the responses that say nothing — content present,
	// schema empty. This is what the instance cap costs WHEN it costs anything,
	// and the number issue #296 asked for: the cap's own count runs to millions
	// on a large project and is almost always harmless, so it cannot be read on
	// its own.
	ThinOperations []ThinOperation
}

// MapMetadataToOpenAPI maps metadata to OpenAPI specification.
func MapMetadataToOpenAPI(tree TrackerTreeInterface, cfg *APISpecConfig, genCfg GeneratorConfig) (*OpenAPISpec, error) {
	spec, _, err := MapMetadataToOpenAPIWithDiagnostics(tree, cfg, genCfg)
	return spec, err
}

// MapMetadataToOpenAPIWithDiagnostics is MapMetadataToOpenAPI plus the security
// diagnostics gathered during extraction (e.g. unresolved middleware).
func MapMetadataToOpenAPIWithDiagnostics(tree TrackerTreeInterface, cfg *APISpecConfig, genCfg GeneratorConfig) (*OpenAPISpec, *SecurityDiagnostics, error) {
	// Create extractor
	extractor := NewExtractor(tree, cfg)
	extractor.placed = genCfg.Placed

	// Extract routes
	routes := extractor.ExtractRoutes()

	// Drop the registrations whose own path never resolved, before anything
	// downstream builds an operation out of one. They are reported instead:
	// a placeholder path is not an endpoint (issue #428).
	routes, unresolvedPaths := dropUnresolvedPathRoutes(routes)
	unresolvedPaths = append(unresolvedPaths, extractor.unmetReports()...)

	// Point each apiKey requirement at a scheme that says where the credential
	// really travels, per the middleware's own configuration (issue #370).
	discoveredSchemes := specializeAPIKeySchemes(routes, allDeclaredSchemes(cfg), cfg.SecuritySchemes)
	// Name the schemes that were read out of the project's own middleware. After
	// the lookups, whose names are then taken.
	if inferredSchemes := nameInferredSchemes(routes, cfg, extractor.inferred, discoveredSchemes); len(inferredSchemes) > 0 {
		if discoveredSchemes == nil {
			discoveredSchemes = map[string]SecurityScheme{}
		}
		maps.Copy(discoveredSchemes, inferredSchemes)
	}

	// Drop the header parameters the operation's own security schemes already
	// govern, so a credential is not documented twice (issue #412). After
	// specialisation, since which header an apiKey scheme consumes is only
	// settled there.
	dropSchemeConsumedParams(routes, cfg.Security, effectiveSchemes(cfg, discoveredSchemes))
	dropIgnoredHeaderParams(routes, cfg.Framework.IgnoredHeaders)
	for _, r := range unresolvedPaths {
		where := r.Position
		if where == "" {
			where = "position unknown"
		}
		// A file-server registration (Static, ServeFiles) has no handler of
		// its own to name, so the route is named by its method instead.
		what := "handler " + r.Handler
		if r.Handler == "" {
			what = "the " + r.Method + " route"
		}
		log.Printf("[routes] %s: %s, so %s is not documented "+
			"(it would have been emitted at %s)",
			where, r.Reason, what, r.Path)
	}

	// Warn about auth middleware that was detected but matched no
	// SecurityMapping, so the user knows what to map. apispecui surfaces the
	// same list for interactive assignment (see design doc §5). Only warn when
	// some mappings exist (a library was detected or the user configured them);
	// otherwise auth detection is effectively off and the noise is unwanted.
	if unresolved := extractor.UnresolvedSecurity(); len(unresolved) > 0 && len(cfg.SecurityMappings) > 0 {
		names := make([]string, len(unresolved))
		for i, r := range unresolved {
			names[i] = r.Label()
		}
		advice := ""
		for _, r := range unresolved {
			if r.Alts != nil {
				advice = VariableMiddlewareAdvice
				break
			}
		}
		// Says the CONSEQUENCE, not just the condition: the operations these
		// guard are documented as public, which is the reason to act on it.
		log.Printf("[security] %d middleware look like authentication (they read a credential, "+
			"or refuse with 401) but map to no security scheme, so the operations they "+
			"guard are documented as PUBLIC (add securityMappings to resolve): %s.%s",
			len(unresolved), strings.Join(names, ", "), advice)
	}

	// The two ways a middleware variable is left without a scheme that are not a
	// finding of authentication: its value could not be read at all, or only a
	// mapping on its package covers it. Each says what it is, since "looks like
	// authentication" would not be true of either. Same gate as above.
	if cfg != nil && len(cfg.SecurityMappings) > 0 {
		if unread := extractor.UnreadMiddleware(); len(unread) > 0 {
			log.Printf("[security] %d middleware variable(s) hold a value that could not be read, "+
				"so the operations behind them may be guarded and are documented WITHOUT security: %s.%s",
				len(unread), labels(unread), VariableMiddlewareAdvice)
		}
		if covered := extractor.PackageMappedMiddleware(); len(covered) > 0 {
			log.Printf("[security] %d middleware variable(s) are covered only by a mapping on a package or receiver, "+
				"which says nothing about what they hold, so the operations behind them are documented without its scheme: %s.%s",
				len(covered), labels(covered), VariableMiddlewareAdvice)
		}
	}

	if guarded := extractor.UnguardedWith(); len(guarded) > 0 && cfg != nil && len(cfg.SecurityMappings) > 0 {
		log.Printf("[security] %d router(s) from With carry authentication middleware, and routes registered on them "+
			"may be documented WITHOUT it: %s.%s",
			len(guarded), strings.Join(guarded, ", "), UnguardedWithAdvice)
	}

	// Warn about handlers that read a path variable by a key with no matching
	// path placeholder (e.g. mux.Vars(r)["userId"] on a /users/{id} route) — a
	// likely typo, since the read is always empty.
	//
	// Not when a SIBLING route of the same handler declares the key: a handler
	// mounted at two templates reads the union of their names, and on each route
	// the other's names are absent by design. Reporting those said "likely typo"
	// about correct code, on every such handler (issue #514).
	siblings := handlerPlaceholderUnion(routes)
	for _, m := range unboundPathParams(routes, extractor.PathParamMismatches()) {
		if siblings[m.Handler][m.Key] {
			continue
		}
		log.Printf("[path-params] %s %s: handler %s reads path variable %q, "+
			"but the path declares no such parameter (did you mean a different key or path segment?)",
			m.Method, m.Path, m.Handler, m.Key)
	}

	// Build paths
	// cfg is optional here (the nil case is handled below for Info), so read the
	// handler methods defensively rather than dereferencing it unconditionally.
	var handlerMethods []string
	if cfg != nil {
		handlerMethods = cfg.Framework.HandlerInterfaceMethods
	}
	paths := buildPathsFromRoutes(routes, handlerMethods...)

	// Generate component schemas
	components, usedTypes := generateComponentSchemas(tree.GetMetadata(), cfg, routes)

	// Register shared component parameters for dynamic-path placeholders
	// (issue #34). Each unique placeholder name across routes becomes one
	// component, $ref'd from every operation that uses it — see
	// buildPathsFromRoutes for the per-operation wiring.
	addDynamicPathParamComponents(&components, routes)

	// Use Info from config if present, else fallback to GeneratorConfig
	var info Info
	if cfg != nil && (cfg.Info.Title != "" || cfg.Info.Description != "" || cfg.Info.Version != "") {
		info = cfg.Info
		if info.Title == "" {
			info.Title = genCfg.Title
		}
		if info.Version == "" {
			info.Version = genCfg.APIVersion
		}
	} else {
		info = Info{Title: genCfg.Title, Version: genCfg.APIVersion}
	}

	// Build OpenAPI spec
	spec := &OpenAPISpec{
		OpenAPI:      genCfg.OpenAPIVersion,
		Info:         info,
		Paths:        paths,
		Components:   &components,
		Servers:      cfg.Servers,
		Security:     cfg.Security,
		Tags:         cfg.Tags,
		ExternalDocs: cfg.ExternalDocs,
	}

	// Fill securitySchemes in components: always include user-defined schemes,
	// plus any library-preset schemes actually referenced by a resolved
	// operation (or the global security). Unused presets are omitted so the spec
	// stays lean; a referenced-but-undefined scheme is reported.
	if schemes := reconcileSecuritySchemes(cfg, routes, discoveredSchemes); len(schemes) > 0 {
		if spec.Components == nil {
			spec.Components = &Components{}
		}
		spec.Components.SecuritySchemes = schemes
	}

	// Strip HEAD bodies now, so only schemas used solely by a HEAD body are dropped (RFC 9110 §9.3.2).
	if slices.ContainsFunc(routes, func(r *RouteInfo) bool { return strings.EqualFold(r.Method, "HEAD") }) {
		stripHeadResponseBodies(spec)
	}

	// Rename before the consistency check, not after: if a rename ever missed a
	// $ref site, the repair below reports it instead of the spec shipping a
	// dangling reference (issue #298).
	applyNaming(spec, cfg, usedTypes)

	// Last, once every component is registered: make the document internally
	// consistent. Anything still pointing at nothing is repaired with the
	// honest placeholder and reported, so a spec that cannot resolve never
	// reaches a viewer (issue #327).
	unresolvedRefs := repairDanglingRefs(spec, usedTypes)

	diag := &SecurityDiagnostics{
		UnresolvedMiddleware:    extractor.UnresolvedSecurity(),
		UnclassifiedMiddleware:  extractor.UnclassifiedMiddleware(),
		UnreadMiddleware:        extractor.UnreadMiddleware(),
		PackageMappedMiddleware: extractor.PackageMappedMiddleware(),
		UnguardedWith:           extractor.UnguardedWith(),
		PathParamMismatches:     extractor.PathParamMismatches(),
		UnresolvedRefs:          unresolvedRefs,
		UnresolvedPaths:         unresolvedPaths,
		UnknownPrefixes:         unknownPrefixes(routes),
	}
	// Joined here because this is the one place both halves exist: the tree
	// knows which registrations a limit cut short, and `routes` is what those
	// registrations became. Asked of the tree AFTER extraction, since with the
	// lazy tree the expansion those limits bound is what extraction triggers.
	if reporter, ok := tree.(interface {
		TruncatedScopes() []int32
		ScopeRegistration(int32) string
	}); ok {
		diag.TruncatedOperations = truncatedOperations(routes, reporter.TruncatedScopes(), reporter.ScopeRegistration)
	}
	diag.ThinOperations = thinOperations(spec)

	// After everything that reads or compares schemas: those know null in its
	// 3.1 form only.
	if isOpenAPI30(spec.OpenAPI) {
		lowerNullTypes(spec)
	}
	return spec, diag, nil
}

// reconcileSecuritySchemes returns the securityScheme catalog to emit: all
// user-defined schemes, plus preset schemes referenced by an operation or the
// global security. Referenced names defined in neither are logged as warnings.
func reconcileSecuritySchemes(cfg *APISpecConfig, routes []*RouteInfo, discovered map[string]SecurityScheme) map[string]SecurityScheme {
	out := make(map[string]SecurityScheme, len(cfg.SecuritySchemes))
	for name, scheme := range cfg.SecuritySchemes {
		out[name] = scheme
	}
	// A scheme shaped from the middleware's own configuration describes what the
	// code does, so it wins over the library default it specialises — but not
	// over a scheme the user wrote themselves.
	for name, scheme := range discovered {
		if _, userDefined := cfg.SecuritySchemes[name]; !userDefined {
			out[name] = scheme
		}
	}

	// Collect referenced scheme names from per-operation and global security.
	referenced := make(map[string]struct{})
	collect := func(reqs []SecurityRequirement) {
		for _, req := range reqs {
			for name := range req {
				referenced[name] = struct{}{}
			}
		}
	}
	collect(cfg.Security)
	for _, r := range routes {
		collect(r.Security)
	}

	var dangling []string
	for name := range referenced {
		if _, ok := out[name]; ok {
			continue
		}
		if def, ok := cfg.presetSchemes[name]; ok {
			out[name] = def
			continue
		}
		dangling = append(dangling, name)
	}
	if len(dangling) > 0 {
		sort.Strings(dangling)
		log.Printf("[security] %d security scheme(s) referenced but not defined "+
			"(add them to securitySchemes): %s", len(dangling), strings.Join(dangling, ", "))
	}

	return out
}

// effectiveSchemes is the scheme catalog as the document will have it, with the
// same precedence reconcileSecuritySchemes emits: a preset, specialised by
// discovery, overridden by anything the user defined themselves.
//
// The two MUST agree. A consumer that filtered on a different definition than
// the document publishes would drop a header parameter the emitted scheme does
// not consume (CodeRabbit, PR #441) — so the precedence is asserted by a test
// rather than left to the two call sites to remember.
func effectiveSchemes(cfg *APISpecConfig, discovered map[string]SecurityScheme) map[string]SecurityScheme {
	out := make(map[string]SecurityScheme, len(cfg.presetSchemes)+len(discovered)+len(cfg.SecuritySchemes))
	for name, scheme := range cfg.presetSchemes {
		out[name] = scheme
	}
	for name, scheme := range discovered {
		out[name] = scheme
	}
	// Last: a definition the user wrote is a statement of intent that beats
	// both the preset and what was inferred from the code.
	for name, scheme := range cfg.SecuritySchemes {
		out[name] = scheme
	}
	return out
}

// allDeclaredSchemes is every scheme definition available before discovery: the
// user's, plus the presets the detected libraries contributed. It is what a
// discovered shape specialises, so an apiKey scheme keeps whatever else its
// preset says while its location is corrected.
func allDeclaredSchemes(cfg *APISpecConfig) map[string]SecurityScheme {
	out := make(map[string]SecurityScheme, len(cfg.presetSchemes)+len(cfg.SecuritySchemes))
	for name, scheme := range cfg.presetSchemes {
		out[name] = scheme
	}
	for name, scheme := range cfg.SecuritySchemes {
		out[name] = scheme
	}
	return out
}

// buildPathsFromRoutes builds OpenAPI paths from extracted routes
func buildPathsFromRoutes(routes []*RouteInfo, handlerMethods ...string) map[string]PathItem {
	paths := make(map[string]PathItem)

	for _, route := range routes {
		// Convert path to OpenAPI format
		rawPath := joinPaths(route.MountPath, route.Path)
		openAPIPath, catchAllParams := convertPathToOpenAPI(rawPath)

		// Get or create path item
		pathItem, exists := paths[openAPIPath]
		if !exists {
			pathItem = PathItem{}
		}

		var pkg string

		if route.Package != "" {
			pkg = route.Package + "."
		}

		// Create operation
		operationID := pkg + strings.Replace(strings.Replace(simpleReceiverArgs(route.Function), TypeSep, ".", 1), pkg, "", 1)
		if route.OperationIDSuffix != "" {
			operationID += "_" + route.OperationIDSuffix
		}
		// An unbound handler renders as its type; left empty, the id is
		// repaired to the operation's method and path (repairOperationIDs).
		if route.HandlerUnbound || route.HandlerNone {
			operationID = ""
		}
		// Fill the summary/description from the handler's Go doc comment (issue
		// #168) when not already set by a more specific source.
		// Each field falls back independently: a comment carrying only a
		// @Description (no @Summary) must still contribute its description.
		//
		// Deprecation is read from the same comment regardless (issue #358): it
		// is a fact about the handler, not prose a more specific source replaces.
		doc := handlerComments(route, handlerMethods...)
		summary, description := route.Summary, route.Description
		if summary == "" || description == "" {
			s, d := docSummary(doc)
			if summary == "" {
				summary = s
			}
			if description == "" {
				description = d
			}
		}
		operation := &Operation{
			OperationID: operationID,
			Summary:     summary,
			Description: description,
			Tags:        route.Tags,
			Deprecated:  handlerDeprecated(doc),
		}

		// Add request body if present. A detected request body means the handler
		// decodes it, so it is required (issue #167) — an OpenAPI requestBody
		// defaults to optional otherwise.
		if route.Request != nil {
			content := map[string]MediaType{
				route.Request.ContentType: {
					Schema: route.Request.Schema,
				},
			}
			for _, ct := range sortedKeys(route.Request.Alternates) {
				if _, taken := content[ct]; taken {
					continue
				}
				content[ct] = MediaType{
					Schema: route.Request.Alternates[ct],
				}
			}
			operation.RequestBody = &RequestBody{
				Required: true,
				Content:  content,
			}
		}

		// r.FormValue-style reads carry the sentinel location "form", which is
		// not a valid OpenAPI parameter location (issue #171). Resolve it to a
		// real location from the HTTP method: for body-bearing methods
		// (POST/PUT/PATCH) the values form a request body — urlencoded, or
		// multipart/form-data when the handler reads a file part or parses a
		// multipart form (issue #207); otherwise (GET/HEAD/DELETE/…) they are
		// query params — Go's FormValue reads the URL query for those. A
		// pre-existing request body (e.g. decoded JSON) is never clobbered: form
		// params then fall back to query so we still emit a valid location.
		params, formBody := resolveFormParams(route.Method, route.Params, operation.RequestBody != nil, route.Multipart)
		if formBody != nil {
			operation.RequestBody = formBody
		}
		params = dropForeignPathParams(params, openAPIPath)

		// Add parameters (deduplicated and ensure all path params)
		if len(params) > 0 {
			operation.Parameters = deduplicateParameters(params)
		} else {
			operation.Parameters = nil
		}
		// Emit $refs for dynamic-path placeholders so each operation
		// reuses the shared component parameter rather than inlining a
		// fresh declaration. The matching {name} in the path is then
		// considered "covered" by ensureAllPathParams below.
		operation.Parameters = appendDynamicParamRefs(operation.Parameters, route.DynamicParams)
		operation.Parameters = ensureAllPathParams(openAPIPath, operation.Parameters, pathParamConstraints(rawPath), catchAllParams)

		// Add responses
		operation.Responses = buildResponses(route.Response)
		if route.FileServer && len(route.Response) == 0 {
			operation.Responses = fileServerResponses()
		}
		if route.Connection == ConnectionWebSocket {
			operation.Responses = upgradeResponses(route.Response)
		}
		operation.Extensions = connectionExtensions(route.Connection)

		// Per-operation security resolved from detected auth middleware.
		// route.Security: nil => inherit the document-level security (field
		// omitted); non-nil empty => explicitly public (`security: []`);
		// non-empty => the operation's requirements. The pointer field preserves
		// that distinction (a non-nil pointer is never dropped by omitempty).
		if route.Security != nil {
			sec := route.Security
			operation.Security = &sec
		}

		// Set operation on path item
		setOperationOnPathItem(&pathItem, route.Method, operation)
		paths[openAPIPath] = pathItem
	}

	return paths
}

// stripHeadResponseBodies strips HEAD content and drops schemas left unreachable (RFC 9110 §9.3.2).
func stripHeadResponseBodies(spec *OpenAPISpec) {
	if spec == nil || spec.Components == nil {
		return
	}
	before := reachableSchemas(spec)
	for _, item := range spec.Paths {
		if item.Head == nil {
			continue
		}
		for status, resp := range item.Head.Responses {
			resp.Content = nil
			item.Head.Responses[status] = resp
		}
	}
	after := reachableSchemas(spec)
	for name := range before {
		if !after[name] {
			delete(spec.Components.Schemas, name)
		}
	}
}

// reachableSchemas lists component schemas reachable from the paths, following $refs and bare discriminator names through components.
func reachableSchemas(spec *OpenAPISpec) map[string]bool {
	comps, used := spec.Components, map[string]bool{}
	var walk func(*Schema)
	visit := func(ref string) string {
		if name := strings.TrimPrefix(ref, refComponentsSchemasPrefix); comps.Schemas[name] != nil && !used[name] {
			used[name] = true
			walk(comps.Schemas[name])
		}
		return ref
	}
	walk = func(s *Schema) {
		mapSchemaRefs(&OpenAPISpec{Components: &Components{Schemas: map[string]*Schema{"s": s}}}, visit)
	}
	mapSchemaRefs(&OpenAPISpec{Paths: spec.Paths}, visit)
	return used
}

// unboundPathParams returns the recorded mismatches plus every `in: path`
// parameter a route carries that its own template does not declare — the same
// parameters dropForeignPathParams drops, so that a drop is never silent.
//
// The recorded ones come from the map-key recovery, which only gorilla/mux
// needs (a name read as `vars["id"]` is a map index, not an argument). Reading
// the resolved parameters instead covers every other framework, where the name
// reached the route as a parameter already: before this, a misspelled
// `chi.URLParam(r, "teamID")` was emitted as a real path parameter — invalid,
// and reported by nothing.
//
// Deduped so mux, which both records and resolves the name, is reported once.
func unboundPathParams(routes []*RouteInfo, recorded []PathParamMismatch) []PathParamMismatch {
	out := append([]PathParamMismatch(nil), recorded...)
	seen := make(map[string]struct{}, len(recorded))
	key := func(m PathParamMismatch) string {
		return m.Method + " " + m.Path + " " + m.Handler + " " + m.Key
	}
	for _, m := range recorded {
		seen[key(m)] = struct{}{}
	}
	for _, route := range routes {
		if route == nil || route.Function == "" {
			continue
		}
		openAPIPath, catchAll := convertPathToOpenAPI(joinPaths(route.MountPath, route.Path))
		declared := make(map[string]bool)
		for _, name := range pathPlaceholders(openAPIPath) {
			declared[name] = true
		}
		// A catch-all is read by the token the router spells it with —
		// `ctx.PathParam("*")` — while the template has to name it, since
		// OpenAPI has no wildcard. The read is of the parameter the route does
		// declare, so it is neither a typo nor unbound; it was 74 of gitea's
		// 112 reports before this.
		if len(catchAll) > 0 {
			declared[catchAllToken] = true
		}
		for _, p := range route.Params {
			if p.In != "path" || p.Name == "" || declared[p.Name] {
				continue
			}
			m := PathParamMismatch{
				Method:  route.Method,
				Path:    openAPIPath,
				Handler: route.Function,
				Key:     p.Name,
			}
			if _, ok := seen[key(m)]; ok {
				continue
			}
			seen[key(m)] = struct{}{}
			out = append(out, m)
		}
	}
	// Sorted: the routes slice feeds the output, so the order diagnostics are
	// printed in must not depend on how it was assembled (golden rule #1).
	sort.Slice(out, func(i, j int) bool { return key(out[i]) < key(out[j]) })
	return out
}

// handlerPlaceholderUnion maps each handler to every placeholder name declared
// by ANY route it serves, so a name can be told apart from a typo: a handler
// mounted at two templates legitimately reads the union of their names.
func handlerPlaceholderUnion(routes []*RouteInfo) map[string]map[string]bool {
	union := make(map[string]map[string]bool)
	for _, route := range routes {
		if route == nil || route.Function == "" {
			continue
		}
		openAPIPath, catchAll := convertPathToOpenAPI(joinPaths(route.MountPath, route.Path))
		names := pathPlaceholders(openAPIPath)
		if len(catchAll) > 0 {
			// The token the read uses, which the template renames — see
			// catchAllToken. A handler serving a catch-all route reads `*`
			// wherever else it is mounted too.
			names = append(names, catchAllToken)
		}
		for _, name := range names {
			if union[route.Function] == nil {
				union[route.Function] = make(map[string]bool)
			}
			union[route.Function][name] = true
		}
	}
	return union
}

// dropForeignPathParams removes `in: path` parameters that the operation's own
// path template does not declare.
//
// Parameters are attributed to a HANDLER, and one handler can be mounted at
// more than one template — `/codes/{codeId}/thing` and
// `/groups/{id}/codes/{codeId}/thing` in the same router. The handler reads both
// names, so both were emitted on both operations, and the shorter one declared
// an `id` its own path has nowhere to bind. OpenAPI requires every `in: path`
// parameter to appear in the template, so that operation is not merely
// imprecise, it is INVALID — `redocly lint` reports it as
// `path-parameters-defined`, and a generated client gets a required argument it
// cannot place (issue #514).
//
// Dropping is the whole of the fix: a name that belongs to a sibling route is
// documented there, on the operation whose path actually has it.
//
// Query, header and cookie parameters are untouched — they are not bound to the
// template and a handler may legitimately read them on either route.
func dropForeignPathParams(params []Parameter, openAPIPath string) []Parameter {
	if len(params) == 0 {
		return params
	}
	declared := make(map[string]bool)
	for _, name := range pathPlaceholders(openAPIPath) {
		declared[name] = true
	}
	out := params[:0:0]
	for _, p := range params {
		// A $ref carries no location here; appendDynamicParamRefs owns those,
		// and they are keyed off this route's own placeholders already.
		if p.In == "path" && p.Name != "" && !declared[p.Name] {
			continue
		}
		out = append(out, p)
	}
	return out
}

// ensureAllPathParams ensures all path parameters in the path are present in
// the parameters slice. openAPIPath is already normalised (regex constraints
// stripped); patterns carries any `{name:pattern}` constraints recovered from
// the raw path so synthesized params still surface them as a schema pattern.
func ensureAllPathParams(openAPIPath string, params []Parameter, constraints map[string]pathParamConstraint, catchAll []string) []Parameter {
	paramMap := make(map[string]bool)
	for _, p := range params {
		if p.In == "path" {
			paramMap[p.Name] = true
		}
		// Treat a $ref parameter as covering its target name so we don't
		// re-inline an auto-declared duplicate (issue #34).
		if p.Ref != "" {
			if name := refTargetName(p.Ref); name != "" {
				paramMap[name] = true
			}
		}
	}
	// Find all {param} in the path
	re := mustCachedRegex(`\{([a-zA-Z_][a-zA-Z0-9_]*)\}`)
	matches := re.FindAllStringSubmatch(openAPIPath, -1)
	for _, match := range matches {
		name := match[1]
		if !paramMap[name] {
			constraint := constraints[name]
			param := Parameter{
				Name:     name,
				In:       "path",
				Required: true,
				Schema:   constraint.clone(),
			}
			switch {
			case slices.Contains(catchAll, name):
				// A catch-all is not a parameter the handler failed to read —
				// it is the router matching the rest of the path, so it carries
				// a description rather than the warning below (issue #403).
				param.Description = "Matches the remainder of the path."
			case constraint.described:
				// The route pattern TYPED this parameter (`:id<int>`), so it is
				// better attested than one a handler happens to read, and
				// warning that it was "not found in the code" reads as a defect
				// where there is none (issue #357).
			default:
				param.Extensions = map[string]any{
					"x-warning": "This parameter is present in the path but not found in the code.",
				}
			}
			params = append(params, param)
		}
	}
	return params
}

// appendDynamicParamRefs adds one $ref entry per dynamic placeholder name,
// pointing at the shared component parameter. Duplicates (a name already
// covered by an inline parameter or another $ref) are skipped.
func appendDynamicParamRefs(params []Parameter, dynamic []string) []Parameter {
	if len(dynamic) == 0 {
		return params
	}
	covered := make(map[string]struct{}, len(params))
	for _, p := range params {
		if p.In == "path" && p.Name != "" {
			covered[p.Name] = struct{}{}
		}
		if p.Ref != "" {
			if name := refTargetName(p.Ref); name != "" {
				covered[name] = struct{}{}
			}
		}
	}
	for _, name := range dynamic {
		if _, ok := covered[name]; ok {
			continue
		}
		covered[name] = struct{}{}
		params = append(params, Parameter{Ref: dynamicParamRef(name)})
	}
	return params
}

// addDynamicPathParamComponents registers one component parameter per
// unique dynamic placeholder name found across all routes. Once registered,
// each operation references it via $ref (see appendDynamicParamRefs).
func addDynamicPathParamComponents(components *Components, routes []*RouteInfo) {
	if components == nil {
		return
	}
	for _, route := range routes {
		for _, name := range route.DynamicParams {
			if components.Parameters == nil {
				components.Parameters = map[string]*Parameter{}
			}
			key := dynamicParamComponentName(name)
			if _, exists := components.Parameters[key]; exists {
				continue
			}
			components.Parameters[key] = &Parameter{
				Name:        name,
				In:          "path",
				Required:    true,
				Description: "Auto-declared from an unresolved path expression (e.g. a function call evaluated at runtime). APISpec could not statically determine the path segment — see issue #34.",
				Schema:      &Schema{Type: "string"},
				Extensions: map[string]any{
					"x-warning": "This parameter was synthesized from an unresolved path expression and may not represent a real per-request parameter.",
				},
			}
		}
	}
}

// exactParamSuffix ends the component key of a placeholder whose name the key
// spells exactly, instead of capitalizing it: a name that is already
// capitalized, or one with a character OpenAPI does not allow in a key. The
// hyphen cannot occur in a Go identifier, so `{Path}` (Path-Param) and `{path}`
// (PathParam) never share a key, and refTargetName can tell which of the two a
// key stands for (issue #692).
const exactParamSuffix = "-Param"

// dynamicParamComponentName returns the key under components.parameters for a
// synthesized placeholder: PascalCase + "Param", or the exact name +
// exactParamSuffix. OpenAPI allows only [a-zA-Z0-9._-] in a key while a Go
// identifier may hold any Unicode letter, so every other character is written
// as `-uXXXX-`, its code point in hex (`Étage` is `-u00C9-tage-Param`).
func dynamicParamComponentName(name string) string {
	if name == "" {
		return "PathParam"
	}
	var b strings.Builder
	for _, r := range name {
		if isParamKeyRune(r) {
			b.WriteRune(r)
		} else {
			fmt.Fprintf(&b, "-u%04X-", r)
		}
	}
	key := b.String()
	if key != name || (name[0] >= 'A' && name[0] <= 'Z') {
		return key + exactParamSuffix
	}
	return strings.ToUpper(name[:1]) + name[1:] + "Param"
}

// isParamKeyRune reports whether r stands for itself in a component key. The
// hyphen and the dot are legal there but are not in a Go identifier; leaving
// them out keeps `-uXXXX-` unambiguous.
func isParamKeyRune(r rune) bool {
	return r == '_' || (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}

// dynamicParamRef returns the $ref string pointing at the component
// parameter for the given synthesized placeholder name.
func dynamicParamRef(name string) string {
	return "#/components/parameters/" + dynamicParamComponentName(name)
}

// refTargetName extracts the trailing segment of a #/components/parameters/<X>
// ref and reverses dynamicParamComponentName so callers can match against
// placeholder names found in a path.
func refTargetName(ref string) string {
	const prefix = "#/components/parameters/"
	if !strings.HasPrefix(ref, prefix) {
		return ""
	}
	key := strings.TrimPrefix(ref, prefix)
	if name, ok := strings.CutSuffix(key, exactParamSuffix); ok {
		return mustCachedRegex(`-u[0-9A-F]{4,6}-`).ReplaceAllStringFunc(name, func(esc string) string {
			r, err := strconv.ParseInt(esc[2:len(esc)-1], 16, 32)
			if err != nil {
				return esc
			}
			return string(rune(r))
		})
	}
	key = strings.TrimSuffix(key, "Param")
	if key == "" {
		return ""
	}
	return strings.ToLower(key[:1]) + key[1:]
}

// deduplicateParameters removes duplicate parameters by (name, in). The first
// occurrence keeps its position, but a declared parameter replaces an
// accessor-read one with the same key: `c.Query("page")` says only "a string",
// while the bound struct field says `int` and `binding:"required"`, and which
// call the handler happens to make first must not decide what the document
// says (CodeRabbit on #601).
//
// Between accessor reads the wider one is documented: a parameter one read
// parses as an integer and another takes as it comes accepts any string.
func deduplicateParameters(params []Parameter) []Parameter {
	seen := make(map[string]int)
	result := make([]Parameter, 0, len(params))
	for _, p := range params {
		// A nameless inline parameter never reaches the document: OpenAPI
		// requires `name`, and one without it cannot be sent, matched or
		// validated, so emitting it makes the spec invalid while saying
		// nothing. A $ref is exempt — it carries its name in the component it
		// points at.
		//
		// These were previously emitted under whichever string sat at pool
		// slot 0 (`name: func_type` on a real project), which read as a real
		// header until slot 0 was reserved (#449) and left the name empty.
		// This keeps the document valid; why a parameter is recorded with no
		// name is #452.
		if p.Name == "" && p.Ref == "" {
			continue
		}
		key := p.Name + ":" + p.In
		if i, exists := seen[key]; exists {
			have := &result[i]
			switch {
			case p.declared && !have.declared:
				*have = p
			case have.declared || !have.parsed:
			case !p.parsed:
				*have = p
			case p.Schema.Type != have.Schema.Type:
				have.Schema, have.parsed = &Schema{Type: "string"}, false
			case p.Schema.Minimum == nil:
				// Read as signed on one path and unsigned on another.
				have.Schema.Minimum = nil
			}
			continue
		}
		seen[key] = len(result)
		result = append(result, p)
	}
	return result
}

// buildResponses builds OpenAPI responses from response info
// uninformativeDefault reports whether the "could not determine status"
// response `def` adds no response-body information beyond the resolved-status
// responses already in `chosen`: either its body duplicates a resolved one, or
// it is the bare generic `object` fallback. That fallback stands for a body
// nothing traced, so it does not count under a status write that could not be
// read (underUnread): the handler answers there, whatever it sends.
func uninformativeDefault(def *ResponseInfo, chosen map[string]*ResponseInfo, underUnread bool) bool {
	if !underUnread && isGenericObjectResponse(def) {
		return true
	}
	for status, r := range chosen {
		if status != "default" && sameRenderedBody(r.Schema, def.Schema) {
			return true
		}
	}
	return false
}

// sameRenderedBody compares the actual schemas the spec will render, not the Go
// BodyType label: two responses can share an (often empty) BodyType yet render
// different bodies, so matching on BodyType could prune a distinct fallback.
func sameRenderedBody(a, b *Schema) bool {
	if a == nil || b == nil {
		return a == b
	}
	// Rendering is the answer, and these tell the same for most pairs.
	if a.Ref != b.Ref || a.Type != b.Type || a.Format != b.Format {
		return false
	}
	if reflect.DeepEqual(a, b) {
		return true
	}
	ab, _ := yaml.Marshal(a)
	bb, _ := yaml.Marshal(b)
	return string(ab) == string(bb)
}

// isGenericObjectResponse reports whether a response body is the featureless
// `{type: object}` fallback (no $ref, properties, composition, or items) — the
// least-informative possible body.
func isGenericObjectResponse(r *ResponseInfo) bool {
	s := r.Schema
	if s == nil {
		return true
	}
	if s.Ref != "" || len(s.Properties) > 0 || len(s.AllOf) > 0 || len(s.OneOf) > 0 ||
		len(s.AnyOf) > 0 || s.Items != nil || s.AdditionalProperties != nil {
		return false
	}
	return s.Type == "" || s.Type == "object"
}

// methodTakesRequestBody reports whether an HTTP method conventionally carries
// a request body — the methods for which form values live in the body rather
// than the query string.
func methodTakesRequestBody(method string) bool {
	switch strings.ToUpper(method) {
	case "POST", "PUT", "PATCH":
		return true
	default:
		return false
	}
}

// resolveFormParams rewrites the sentinel form locations (emitted for
// r.FormValue/r.FormFile-style reads) into a valid OpenAPI shape (issues #171,
// #207). Form values are ambiguous in Go — FormValue reads the URL query for GET
// and the body for POST — so the HTTP method decides:
//
//   - body-bearing method (POST/PUT/PATCH) with no existing request body:
//     the form params are folded into a request body and removed from the
//     parameter list. multipart says which media type: a file part or an
//     explicit ParseMultipartForm/MultipartForm call makes it
//     multipart/form-data, otherwise application/x-www-form-urlencoded.
//   - otherwise: each form param is rewritten to `in: query`, a valid location.
//
// A PostForm read never sees the URL query, so on the fallback path it is
// dropped.
//
// A file part has no query form, so on the fallback path file params are dropped
// rather than mislabelled — a GET handler reading FormFile is describing a body
// the method does not carry, and inventing `in: query, format: binary` for it
// would be wrong rather than merely incomplete.
//
// hasRequestBody guards against clobbering an already-detected body (e.g.
// decoded JSON); in that case the query-param fallback is used. Non-form
// params pass through untouched. The input slice is never mutated.
func resolveFormParams(method string, params []Parameter, hasRequestBody, multipart bool) ([]Parameter, *RequestBody) {
	hasForm := false
	for i := range params {
		if isFormSentinel(params[i].In) {
			hasForm = true
			break
		}
	}
	// A multipart marker with no readable field still describes a multipart
	// body, so it must not fall through to "no form params, nothing to do".
	if !hasForm && !multipart {
		return params, nil
	}

	kept := make([]Parameter, 0, len(params))
	var formParams []Parameter
	for _, p := range params {
		if isFormSentinel(p.In) {
			formParams = append(formParams, p)
			continue
		}
		kept = append(kept, p)
	}

	// The same field arrives once per place the walk met its read, so the list
	// is deduplicated first, by the rule every other parameter follows. The
	// property map hid the repeats, but `required` is a list and took one entry
	// per copy — latent until a struct binding made a form field required
	// (issue #602).
	formParams = deduplicateParameters(formParams)

	if methodTakesRequestBody(method) && !hasRequestBody {
		schema := &Schema{Type: "object"}
		for _, fp := range formParams {
			// An unnamed field cannot become a property: the name is the wire
			// key. This is a read whose argument could not be resolved to a
			// literal, not a field called "".
			if fp.Name == "" {
				continue
			}
			s := fp.Schema
			if s == nil {
				s = &Schema{Type: "string"}
			}
			if schema.Properties == nil {
				schema.Properties = make(map[string]*Schema, len(formParams))
			}
			if schema.Properties[fp.Name] != nil && fp.In == paramInPostForm {
				continue
			}
			schema.Properties[fp.Name] = s
			if fp.Required {
				schema.Required = append(schema.Required, fp.Name)
			}
		}
		sort.Strings(schema.Required)
		contentType := contentTypeFormURLEncoded
		if multipart {
			contentType = contentTypeMultipartForm
		}
		body := &RequestBody{
			Content: map[string]MediaType{
				contentType: {Schema: schema},
			},
		}
		return kept, body
	}

	// Query-param fallback (non-body methods, or a body already exists).
	for _, fp := range formParams {
		if fp.In == paramInFormFile || fp.In == paramInPostForm {
			continue
		}
		fp.In = "query"
		kept = append(kept, fp)
	}
	return kept, nil
}

// isFormSentinel reports whether a parameter location is one of the form
// sentinels the mapper consumes rather than emits.
func isFormSentinel(in string) bool {
	return in == paramInForm || in == paramInPostForm || in == paramInFormFile
}

// fileServerResponses is the response of a registration that serves files with
// no handler to read: the bytes of whatever file the path names, so an opaque
// binary body rather than the JSON object the no-response default would invent
// (golden rule #7). A missing file is the other outcome every file server has.
func fileServerResponses() map[string]Response {
	return map[string]Response{
		"200": {
			Description: "File content",
			Content: map[string]MediaType{
				"application/octet-stream": {Schema: &Schema{Type: "string", Format: "binary"}},
			},
		},
		"404": {Description: "File not found"},
	}
}

func buildResponses(respInfo map[string]*ResponseInfo) map[string]Response {
	responses := make(map[string]Response)

	// Handle nil case - return default response indicating no response was found
	if len(respInfo) == 0 {
		responses["default"] = Response{
			Description: "Default response (no response found)",
			Content: map[string]MediaType{
				"application/json": {
					Schema: &Schema{Type: "object"},
				},
			},
		}
		return responses
	}

	// Choose one ResponseInfo per OpenAPI status key. Iterate sorted so the
	// outcome never depends on map order. Several unresolved-status bodies
	// (StatusCode < 0) collapse onto "default" — a handler returning its
	// success type plus a framework error map; reconcile those with
	// preferResponseInfo (concrete beats generic, success beats error, stable
	// tie-break) so the winner is deterministic. Resolved statuses keep
	// last-in-sorted-order to preserve prior behaviour (no concrete-preference
	// that could let a mis-paired body displace an intentional one).
	keys := make([]string, 0, len(respInfo))
	for k := range respInfo {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	chosen := make(map[string]*ResponseInfo)
	// What the status writes nothing could read send (issue #828): a response
	// that exists whatever the bodies beside it resolved to. They are all the one
	// "default", so it carries what each of them sets, body or none.
	var unread *ResponseInfo
	var undetermined []*ResponseInfo
	// Whether one of those writes sends a body of undetermined status.
	underUnread := false
	for _, k := range keys {
		resp := respInfo[k]
		statusCode := k
		// if status less than 0, use "default" to indicate unknown/invalid status
		// OpenAPI only accepts status codes 100-599, "default", or vendor extensions
		if resp.StatusCode < 0 {
			if resp.StatusUnresolved {
				undetermined = append(undetermined, resp)
				if otherMediaType(unread, resp) {
					unread = addAlternateMediaType(unread, resp)
				} else {
					unread = preferResponseInfo(unread, resp)
				}
				continue
			}
			underUnread = underUnread || resp.underUnread
			statusCode = "default"
			chosen[statusCode] = preferResponseInfo(chosen[statusCode], resp)
			continue
		}
		chosen[statusCode] = resp
	}

	// "default" here means "status could not be determined" — a fallback, not an
	// OpenAPI catch-all. Once concrete statuses are resolved, a default adds
	// nothing if it carries no new response-body information: either (a) its
	// body is already emitted under a resolved status (the status WAS
	// determined for that body via another call path), or (b) its body is the
	// bare generic `object` fallback (e.g. an `any` parameter that couldn't be
	// traced through an indirection helper). Drop it in those cases; keep a
	// default whose body is concrete and distinct — that's a real response
	// whose status genuinely couldn't be resolved — and one of unknown schema
	// sent under a status the handler does write.
	if def := chosen["default"]; def != nil && len(chosen) > 1 && uninformativeDefault(def, chosen, underUnread) {
		delete(chosen, "default")
	}
	// An unread status write is no such fallback: the handler states a status
	// there, and dropping it leaves the operation claiming it answers only with
	// the others. It joins a default that stays, and is one where none does.
	if unread != nil {
		def := chosen["default"]
		if def != nil {
			undetermined = append(undetermined, def)
		}
		switch {
		case def == nil || bodyless(def):
			chosen["default"] = unread
		case !bodyless(unread) && (unread.ContentType != def.ContentType || len(unread.Alternates) > 0):
			chosen["default"] = addAlternateMediaType(def, unread)
		}
		merged := *chosen["default"]
		mergeHeaders(&merged, undetermined...)
		chosen["default"] = &merged
	}

	for statusCode, resp := range chosen {
		description := http.StatusText(resp.StatusCode)
		if resp.StatusCode < 0 || description == "" {
			description = "Status code could not be determined"
		}

		// Bodyless status codes (204, 304, 1xx) must not carry a response body
		// per the OpenAPI spec — emit them with no `content` block. Any body the
		// handler appears to write is spurious for these codes and would produce
		// an invalid document.
		headers := responseHeaders(resp)
		if isBodylessStatus(resp.StatusCode) {
			responses[statusCode] = Response{Description: description, Headers: headers}
			continue
		}

		// No body was found at this status, so say so by omitting `content`
		// (issue #393). An empty media-type object is not "no body" — it reads
		// as "there IS a body of this type and I cannot describe its shape",
		// which a handler that only calls WriteHeader never claims.
		//
		// A body that WAS found but could not be typed keeps its content block:
		// BodyType and Schema are set together in the extractor, so a set
		// BodyType means a body is really written here, and dropping it would
		// assert an empty response just as wrongly (golden rule #7).
		if resp.Schema == nil && resp.BodyType == "" {
			responses[statusCode] = Response{Description: description, Headers: headers}
			continue
		}

		// One entry per representation this status can carry. Usually exactly
		// one; a content-negotiating handler contributes the rest (issue #470).
		content := map[string]MediaType{
			resp.ContentType: {Schema: mediaTypeSchema(resp.ContentType, resp.Schema)},
		}
		for _, ct := range sortedKeys(resp.Alternates) {
			if _, taken := content[ct]; taken {
				continue // the primary pair wins its own media type
			}
			content[ct] = MediaType{Schema: mediaTypeSchema(ct, resp.Alternates[ct])}
		}

		responses[statusCode] = Response{
			Description: description,
			Headers:     headers,
			Content:     content,
		}
	}

	return responses
}

// mediaTypeSchema is the schema a body takes under the media type it is
// documented with, where the media type says more than the writer did.
//
// An event stream is TEXT: text/event-stream is UTF-8 by definition (WHATWG
// HTML, Server-sent events), a sequence of `field: value` lines. A handler
// that declares it and writes the frames itself is documented, like any
// declared stream, as opaque bytes — `format: binary` — and a generated client
// reading that buffers a body that never ends. Decided here, on the media
// type, rather than per framework or per writer: every shape that produces an
// event stream ends at this boundary (issue #374). The shared schema is not
// mutated.
func mediaTypeSchema(contentType string, s *Schema) *Schema {
	if sameMediaType(contentType, contentTypeEventStream) && isBinarySchema(s) {
		return &Schema{Type: "string"}
	}
	return s
}

// responseHeaders documents the headers a response is sent with (issue #363).
// The value a handler sets is a string on the wire whatever produced it, so
// that is the schema; a constant it is set to is the example. nil when the
// response sets none, which keeps `headers` out of the document.
func responseHeaders(resp *ResponseInfo) map[string]Header {
	if len(resp.Headers) == 0 {
		return nil
	}
	out := make(map[string]Header, len(resp.Headers))
	for _, key := range sortedKeys(resp.Headers) {
		h := resp.Headers[key]
		doc := Header{Schema: &Schema{Type: "string"}}
		if h.Example != "" {
			doc.Example = h.Example
		}
		out[h.Name] = doc
	}
	return out
}

// schemaOrAny replaces a schema that could not be derived with the empty
// schema, which is OpenAPI for "any JSON value".
//
// A property whose value is null is not a weaker description than `{}` — it is
// an invalid document. The field is genuinely there and its shape is genuinely
// unknown, so `{}` says exactly that; null says nothing and breaks every reader
// that walks the schema (issue #395).
//
// The types that reach here are the ones metadata calls primitive but has no
// mapping for — `complex64`, `complex128`, `nil` — which encoding/json cannot
// marshal at all. Guessing a type for them would be worse than saying nothing
// (golden rule #7).
func schemaOrAny(s *Schema) *Schema {
	if s == nil {
		return &Schema{}
	}
	return s
}

// isEmptySchema reports whether a schema constrains nothing at all — the `{}`
// schemaOrAny produces for a type with no mapping.
//
// It exists because several callers used to read a NIL schema as "nothing
// usable here, skip it", and that nil is now an empty schema (issue #395). The
// judgement they were making is still the right one: composing an empty schema
// into a oneOf member or an allOf override adds a term that says nothing, so it
// is noise rather than detail.
func isEmptySchema(s *Schema) bool {
	if s == nil {
		return false
	}
	return s.Type == "" && s.Ref == "" && s.Format == "" &&
		s.Description == "" && s.Title == "" &&
		s.Default == nil && s.Example == nil && s.Not == nil &&
		s.Items == nil && s.AdditionalProperties == nil &&
		len(s.Properties) == 0 && len(s.AllOf) == 0 &&
		len(s.OneOf) == 0 && len(s.AnyOf) == 0 && len(s.Enum) == 0
}

// isBodylessStatus reports whether an HTTP status code must not carry a
// response body per RFC 9110 / the OpenAPI spec: 1xx (informational), 204
// (No Content), 205 (Reset Content), and 304 (Not Modified). Responses for
// these codes must omit the `content` block entirely.
func isBodylessStatus(code int) bool {
	return (code >= 100 && code < 200) || code == 204 || code == 205 || code == 304
}

// setOperationOnPathItem sets an operation on a path item based on HTTP method
func setOperationOnPathItem(item *PathItem, method string, op *Operation) {
	switch strings.ToUpper(method) {
	case "GET":
		item.Get = op
	case "POST":
		item.Post = op
	case "PUT":
		item.Put = op
	case "DELETE":
		item.Delete = op
	case "PATCH":
		item.Patch = op
	case "OPTIONS":
		item.Options = op
	case "HEAD":
		item.Head = op
	}
}

// convertPathToOpenAPI converts a Go path to OpenAPI format
func convertPathToOpenAPI(path string) (string, []string) {
	// Strip regex constraints from `{name:pattern}` placeholders (gorilla/mux
	// and chi allow them, e.g. `/users/{id:[0-9]+}`). OpenAPI path templates
	// cannot carry a regex, so the constraint is removed here and surfaced
	// separately as a schema `pattern` on the parameter.
	path = stripParamPatterns(path)

	// Strip a `<...>` constraint tail from a parameter (fiber: `:id<int>`).
	// Runs before the :param conversion so the tail never reaches the template.
	path = stripAngleConstraints(path)

	// Convert :param (gin/echo) -> {param}.
	// This matches a colon followed by one or more word characters (letters, digits, underscore)
	re := mustCachedRegex(`:([a-zA-Z_][a-zA-Z0-9_]*)`)

	// Replace all matches with {param} format
	result := re.ReplaceAllString(path, "{$1}")

	return convertCatchAll(result)
}

// convertCatchAll turns a router's catch-all into a path template parameter and
// reports the names it created.
//
// OpenAPI has no wildcard, so a `*` left in the path is emitted verbatim and
// matches nothing a client could request (issue #403). Every router spells the
// catch-all differently and only gorilla/mux comes out right today, by accident
// of stripParamPatterns turning `{rest:.*}` into `{rest}`:
//
//	gin          /files/*filepath  ->  /files/{filepath}   (the router names it)
//	chi, echo    /files/*          ->  /files/{wildcard}
//	chi          /files*           ->  /files/{wildcard}
//
// The last form is a narrowing worth stating: chi's `/files*` also matches
// `/files` with nothing after it, while `/files/{wildcard}` requires a segment.
// A template that covers most of the routes beats a literal `*` that covers
// none, and OpenAPI cannot express the optional tail either way.
func convertCatchAll(path string) (string, []string) {
	star := strings.IndexByte(path, '*')
	if star < 0 {
		return path, nil
	}

	head, tail := path[:star], path[star+1:]
	// gin writes the name after the star: /files/*filepath. A name the path
	// already uses for another segment is not kept either: `/u/:filepath/*filepath`
	// (or echo's Static("/u/:filepath/", dir), which RoutePattern.PathCatchAll
	// names) would declare two path parameters `filepath`, which OpenAPI
	// forbids, so the catch-all takes the next free name instead.
	name := "wildcard"
	if isPathParamName(tail) {
		name = tail
	}
	name = freeCatchAllName(head, name)

	head = strings.TrimSuffix(head, "/")
	return head + "/{" + name + "}", []string{name}
}

// isPathParamName reports whether s is usable as a template parameter name.
func isPathParamName(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c == '_':
		case c >= '0' && c <= '9' && i > 0:
		default:
			return false
		}
	}
	return true
}

// catchAllToken is how a router spells the catch-all segment in a registration
// and in the read that fetches it (`chi.URLParam(r, "*")`,
// `ctx.PathParam("*")`). The template names it instead, because OpenAPI has no
// wildcard — see freeCatchAllName.
const catchAllToken = "*"

// freeCatchAllName picks the catch-all's name, base or the first of base2,
// base3, ... that no placeholder on the path before it already uses, so
// `/files/{wildcard}` cannot collide with a real `{wildcard}` the route declares
// itself.
func freeCatchAllName(head, base string) string {
	taken := map[string]bool{}
	forEachPathParam(head, func(name, _ string) { taken[name] = true })
	if !taken[base] {
		return base
	}
	for i := 2; ; i++ {
		candidate := base + strconv.Itoa(i)
		if !taken[candidate] {
			return candidate
		}
	}
}

// forEachPathParam scans a URL path and invokes fn once per `{...}` placeholder
// with its name and optional regex pattern (the substring after the first ':').
// Braces are matched with depth counting so patterns that themselves contain
// braces — mux's `{id:[0-9]{3}}` — parse correctly. A malformed (unbalanced)
// placeholder stops the scan.
func forEachPathParam(path string, fn func(name, pattern string)) {
	for i := 0; i < len(path); i++ {
		if path[i] != '{' {
			continue
		}
		depth, j := 1, i+1
		for ; j < len(path) && depth > 0; j++ {
			switch path[j] {
			case '{':
				depth++
			case '}':
				depth--
			}
		}
		if depth != 0 {
			return // unbalanced — give up rather than emit garbage
		}
		inner := path[i+1 : j-1]
		name, pattern := inner, ""
		if c := strings.IndexByte(inner, ':'); c >= 0 {
			name, pattern = inner[:c], inner[c+1:]
		}
		fn(name, pattern)
		i = j - 1
	}
}

// stripParamPatterns rewrites `{name:pattern}` placeholders to `{name}`, leaving
// plain `{name}` and ordinary text untouched.
func stripParamPatterns(path string) string {
	if !strings.ContainsRune(path, '{') {
		return path
	}
	var b strings.Builder
	b.Grow(len(path))
	for i := 0; i < len(path); i++ {
		if path[i] != '{' {
			b.WriteByte(path[i])
			continue
		}
		depth, j := 1, i+1
		for ; j < len(path) && depth > 0; j++ {
			switch path[j] {
			case '{':
				depth++
			case '}':
				depth--
			}
		}
		if depth != 0 {
			b.WriteString(path[i:]) // unbalanced — copy the remainder verbatim
			return b.String()
		}
		inner := path[i+1 : j-1]
		name := inner
		if c := strings.IndexByte(inner, ':'); c >= 0 {
			name = inner[:c]
		}
		b.WriteByte('{')
		b.WriteString(name)
		b.WriteByte('}')
		i = j - 1
	}
	return b.String()
}

// stripAngleConstraints removes a `<...>` constraint tail from a path
// parameter. fiber writes its whole constraint vocabulary that way — `:id<int>`,
// `:uid<guid>`, `:day<datetime(2006-01-02)>`, and `;`-separated chains such as
// `:n<min(1);max(500)>` — and none of it is part of the URL, so carrying the
// tail into the template emits a path key no request can ever match, keyed to an
// operation no consumer can route (issue #357).
//
// Deliberately not gated on a framework: `<` and `>` are not legal literals in a
// URL path (RFC 3986 reserves them, so a real one arrives percent-encoded), which
// makes an angle-bracket tail unambiguous whatever router produced it.
//
// Parentheses are tracked rather than stopping at the first `>`, because a
// constraint's argument is arbitrary text — `regex([^>]+)` closes its own
// bracket inside the argument, and cutting there would leave the remainder of
// the pattern in the path.
func stripAngleConstraints(path string) string {
	if !strings.ContainsRune(path, '<') {
		return path
	}
	var b strings.Builder
	b.Grow(len(path))
	for i := 0; i < len(path); i++ {
		if path[i] != '<' {
			b.WriteByte(path[i])
			continue
		}
		depth, closed, j := 0, false, i+1
		for ; j < len(path) && !closed; j++ {
			switch path[j] {
			case '(':
				depth++
			case ')':
				if depth > 0 {
					depth--
				}
			case '>':
				if depth == 0 {
					closed = true
				}
			}
		}
		if !closed {
			// Unterminated: keep the remainder verbatim rather than swallowing
			// the rest of the path on what is probably not a constraint at all.
			b.WriteString(path[i:])
			return b.String()
		}
		i = j - 1 // the loop's i++ steps past the closing '>'
	}
	return b.String()
}

// pathParamPatterns returns the name->regex-pattern map for the constrained
// `{name:pattern}` placeholders in a path (unconstrained `{name}` are omitted).
func pathParamPatterns(path string) map[string]string {
	var out map[string]string
	forEachPathParam(path, func(name, pattern string) {
		if name == "" || pattern == "" {
			return
		}
		if out == nil {
			out = map[string]string{}
		}
		out[name] = pattern
	})
	return out
}

// generateComponentSchemas generates component schemas from metadata
// generateComponentSchemas returns the components and the used-type map they
// were built from. The map is the only place the ORIGINAL Go type names
// survive — component naming mangles them — so the ref repair needs it to
// report something a user can act on.
func generateComponentSchemas(meta *metadata.Metadata, cfg *APISpecConfig, routes []*RouteInfo) (Components, map[string]*Schema) {
	components := Components{
		Schemas: make(map[string]*Schema),
	}

	// Collect all types used in routes
	usedTypes := collectUsedTypesFromRoutes(routes)

	// One Go type, one key: fold a key qualified by a package NAME into the
	// same type's import-path-qualified key before anything is emitted.
	mergeShortQualifiedKeys(usedTypes, meta)

	// Generate schemas for used types
	generateSchemas(usedTypes, cfg, components, meta)

	return components, usedTypes
}

// mergeShortQualifiedKeys folds a used-type key qualified by a package NAME
// into the same type's import-path-qualified key, so one Go type yields one
// component.
//
// Both spellings arrive for the same type (see canonicalPackageQualifier) and
// each used to produce its own entry here. Canonicalising at the mapping entry
// already sends every $ref to the import-path name, which left the short-keyed
// components as ORPHANS — 15 of them on a real project, referenced by nothing —
// so folding the keys is what stops them being emitted at all.
//
// Iterates in sorted order: a merge decides which schema survives when both
// keys carry one, and map order must not (golden rule #1).
func mergeShortQualifiedKeys(usedTypes map[string]*Schema, meta *metadata.Metadata) {
	if meta == nil {
		return
	}
	for _, name := range slices.Sorted(maps.Keys(usedTypes)) {
		canon := canonicalPackageQualifier(name, meta)
		if canon == name {
			continue
		}
		// A resolved schema wins over an unresolved placeholder; otherwise the
		// canonical entry stands, since it is the one every $ref now names.
		if existing, ok := usedTypes[canon]; !ok || existing == nil {
			usedTypes[canon] = usedTypes[name]
		}
		delete(usedTypes, name)
	}
}

func generateSchemas(usedTypes map[string]*Schema, cfg *APISpecConfig, components Components, meta *metadata.Metadata) {
	// Iterate in sorted order: generateSchemaFromType's recursion guard turns
	// already-visited types into $refs, so map-range order would decide
	// inline-vs-$ref per run.
	for _, typeName := range slices.Sorted(maps.Keys(usedTypes)) {
		meta.Guard().Check()
		// Synthetic anonymous-struct types (see metadata.AnonStructKey)
		// are emitted inline at the use site, so they have no name to
		// register under components/schemas.
		if metadata.IsAnonStructTypeName(typeName) {
			continue
		}

		// Check external types
		if cfg != nil {
			if externalType := lookupExternalType(cfg, strings.ReplaceAll(typeName, TypeSep, ".")); externalType != nil {
				components.Schemas[schemaComponentNameReplacer.Replace(typeName)] = copyConfiguredSchema(externalType.OpenAPIType)
			}
		}

		// Known external types (uuid.UUID, decimal.Decimal, sql.Null*, …) are
		// resolved by the spec-layer registry/facts and inlined at their use
		// sites. They have no metadata type entry, so without this they'd be
		// mistaken for unresolved and get a bogus object placeholder.
		if s, _, ok := resolveExternalType(typeName, cfg, meta, usedTypes, map[string]bool{}); ok {
			if s != nil && !isInlineShapedSchema(s) {
				// Non-primitive resolution (rare): emit it as a real component.
				components.Schemas[schemaComponentNameReplacer.Replace(typeName)] = s
			}
			// Primitive-shaped (the common case): inlined; emit no component.
			continue
		}

		// Find the type in metadata
		typs := findTypesInMetadata(meta, typeName)
		if len(typs) == 0 || typs[typeName] == nil {
			// Belt-and-suspenders: even when the type isn't resolvable,
			// any $ref produced earlier still needs a target. Skip the
			// placeholder for primitives and container types — those are
			// emitted inline and never reach a $ref site.
			if canAddRefSchemaForType(typeName) {
				key := schemaComponentNameReplacer.Replace(typeName)
				if _, exists := components.Schemas[key]; !exists {
					components.Schemas[key] = unresolvedExternalPlaceholder(typeName)
				}
			}
			continue
		}

		// Generate schema based on type kind
		for key, typ := range typs {
			var schema *Schema
			var schemas map[string]*Schema

			if typ == nil {
				keyParts := strings.Split(key, "-")
				if len(keyParts) > 1 {
					schema, schemas = mapGoTypeToOpenAPISchema(usedTypes, keyParts[1], meta, cfg, nil)
				}
			} else {
				schema, schemas = generateSchemaFromType(usedTypes, key, typ, meta, cfg, nil)
			}
			if schema != nil {
				components.Schemas[schemaComponentNameReplacer.Replace(key)] = schema
			}
			for schemaKey, newSchema := range schemas {
				components.Schemas[schemaComponentNameReplacer.Replace(schemaKey)] = newSchema
			}

		}
	}
}

// collectUsedTypesFromRoutes collects all types used in routes
func collectUsedTypesFromRoutes(routes []*RouteInfo) map[string]*Schema {
	usedTypes := make(map[string]*Schema)

	for _, route := range routes {
		// Add request body types. A polymorphic body marks its concrete members
		// rather than the interface: the operation references the members, so
		// emitting the interface too would leave a component nothing points at
		// (issue #201).
		if route.Request != nil {
			if len(route.Request.OneOfTypes) > 0 {
				for _, ct := range route.Request.OneOfTypes {
					markUsedType(usedTypes, ct, nil)
				}
			} else if route.Request.BodyType != "" {
				markUsedType(usedTypes, route.Request.BodyType, nil)
			}
		}

		// Add response types
		for _, res := range route.Response {
			if res == nil {
				continue
			}
			if len(res.OneOfTypes) > 0 {
				for _, ct := range res.OneOfTypes {
					markUsedType(usedTypes, ct, nil)
				}
			} else if res.BodyType != "" {
				markUsedType(usedTypes, res.BodyType, nil)
			}
		}

		// Add parameter types
		for _, param := range route.Params {
			if param.Schema != nil && param.Schema.Ref != "" {
				// Extract type name from ref like "#/components/schemas/TypeName"
				refParts := strings.Split(param.Schema.Ref, "/")
				if len(refParts) > 0 {
					typeName := refParts[len(refParts)-1]
					// addTypeAndDependenciesWithMetadata(typeName, usedTypes, meta, cfg)
					markUsedType(usedTypes, typeName, nil)
				}
			}
		}

		for key, usedType := range route.UsedTypes {
			markUsedType(usedTypes, key, usedType)
		}
	}

	return usedTypes
}

// encodesAsObjectKey reports whether encoding/json writes a map with this key
// type as an object: the key is a string or an integer, is named after one, or
// implements encoding.TextMarshaler (issue #978). It refuses every other map.
func encodesAsObjectKey(keyType string, cfg *APISpecConfig, meta *metadata.Metadata) bool {
	seen := map[string]bool{}
	// A type defined over another keeps its underlying type, not its methods.
	ownMethods := true
	for !seen[keyType] {
		seen[keyType] = true
		switch keyType {
		case "string", "int", "int8", "int16", "int32", "int64", "rune",
			"uint", "uint8", "uint16", "uint32", "uint64", "uintptr", "byte":
			return true
		}

		target, trueAlias := "", false
		for _, typ := range findTypesInMetadata(meta, keyType) {
			if typ == nil {
				continue
			}
			if ownMethods && declaresTextMarshaler(meta, typ) {
				return true
			}
			if getStringFromPool(meta, typ.Kind) == "alias" {
				target = getStringFromPool(meta, typ.Target)
				trueAlias = typ.AliasOf != nil
			}
		}
		if target != "" {
			keyType = target
			ownMethods = ownMethods && trueAlias
			continue
		}
		if !ownMethods {
			if fact, ok := meta.ExternalTypes[keyType]; !ok || fact.Marshaler != metadata.MarshalerNone {
				return false
			}
		}

		// A type from outside the module: a string is one that marshals to text
		// (uuid.UUID) or is named after a string. The low-confidence string is a
		// json.Marshaler, which a key does not use.
		schema, _, ok := resolveExternalType(keyType, cfg, meta, map[string]*Schema{}, map[string]bool{})
		return ok && schema != nil && schema.Description != lowConfidenceExternalNote &&
			(schema.Type == "string" || schema.Type == "integer")
	}
	return false
}

// namedByteArray is the array behind a byte array type, declared directly
// (type Hash [32]byte) or over other named types (type Digest Hash), or nil.
// methods reports whether one of the named types behind typ, but not typ itself,
// has a marshaler: a defined type does not get those methods.
func namedByteArray(meta *metadata.Metadata, typ *metadata.Type) (array *typemodel.TypeRef, methods bool) {
	for seen := map[*metadata.Type]bool{}; typ != nil && !seen[typ]; {
		if len(seen) > 0 && declaresJSONMarshaler(meta, typ, true) {
			methods = true
		}
		seen[typ] = true
		target := meta.TypeRefOf(typ.Target)
		if target == nil {
			return nil, false
		}
		if target.Kind == typemodel.KindArray {
			if elem := target.Elem.Raw(); elem == "byte" || elem == "uint8" {
				return target, methods
			}
			return nil, false
		}
		if target.Kind != typemodel.KindNamed {
			return nil, false
		}
		typ = typeByName(cmp.Or(target.Pkg, getStringFromPool(meta, typ.Pkg)), target.Name, meta)
	}
	return nil, false
}

// marshaledByteArraySchema is the schema of a byte array type with a marshaler
// of its own, or nil. MarshalText always gives a string. What MarshalJSON writes
// is not known; for an array of bytes it is nearly always hex or base64, and the
// schema says that it is a guess, as for a type of another module. A marshaler with
// a pointer receiver counts: whether it runs depends on the value at run time.
func marshaledByteArraySchema(meta *metadata.Metadata, cfg *APISpecConfig, typ *metadata.Type) *Schema {
	if !declaresJSONMarshaler(meta, typ, true) {
		return nil
	}
	if array, _ := namedByteArray(meta, typ); array == nil {
		return nil
	}
	if typeMarshalsItself(meta, typ) {
		return &Schema{Type: "string", Description: appendConstraintNote(docComment(cfg, meta, typ.Comments), guessedMarshalerNote)}
	}
	return &Schema{Type: "string"}
}

// guessedMarshalerNote is lowConfidenceExternalNote for a type of the project.
const guessedMarshalerNote = "Custom JSON marshaler; assumed string — add a typeMapping entry to set a precise schema."

// declaresTextMarshaler reports whether typ's values have a MarshalText
// method. A pointer receiver does not count: a map key is not addressable.
func declaresTextMarshaler(meta *metadata.Metadata, typ *metadata.Type) bool {
	for i := range typ.Methods {
		if getStringFromPool(meta, typ.Methods[i].Name) == "MarshalText" &&
			!strings.HasPrefix(getStringFromPool(meta, typ.Methods[i].Receiver), "*") {
			return true
		}
	}
	return false
}

// findTypesInMetadata finds a type in metadata
func findTypesInMetadata(meta *metadata.Metadata, typeName string) map[string]*metadata.Type {
	metaTypes := map[string]*metadata.Type{}

	// Skip primitive types - they don't need to be looked up in metadata
	if metadata.IsPrimitiveType(typeName) {
		return nil
	}

	// Guard against nil metadata
	if meta == nil {
		return nil
	}

	core := typemodel.Parse(typeName).Core()
	if core == nil {
		return metaTypes
	}

	var pkgName string
	if !metadata.IsPrimitiveType(core.Pkg) && core.Pkg != "" {
		pkgName = core.Pkg + "."
	}

	// Generics
	for _, arg := range core.Args {
		if arg.Constraint == "" {
			// Concrete instantiation argument (e.g. "User" in Page[User]).
			// Don't register it here: this map has one entry per schema to
			// emit, and callers that want a single type for goType pick the
			// first non-nil entry — a second one would non-deterministically
			// shadow the parametric type itself. The concrete argument is
			// emitted as its own component through the parametric struct's
			// field resolution instead.
			continue
		}
		// Declaration form "T constraint" (e.g. "T any").
		if metadata.IsPrimitiveType(arg.Constraint) {
			metaTypes[pkgName+arg.Name+"-"+arg.Constraint] = nil
		} else if t := typeByName("", arg.Name, meta); t != nil {
			metaTypes[pkgName+arg.Name+"_"+arg.Constraint] = t
		}
	}

	if typeName != "" {
		metaTypes[typeName] = typeByName(core.Pkg, core.Name, meta)
	}

	return metaTypes
}

// typeByName looks a type up in metadata by its parsed core. Metadata keys a
// type by its bare declared name (tspec.Name.Name — a generic declaration is
// stored as "Page", its parameters in Type.TypeParams), so callers pass the
// structured core name (typemodel.Parse(...).Core().Name), never a bracketed
// form.
//
// The rule is that a package qualifier is EVIDENCE, and evidence is not
// discarded on a miss. It used to be: when the qualified lookup found nothing,
// this scanned every package in sorted order and returned the first type with
// a matching bare name. Sorting made the answer deterministic, which is what
// the old comment was about, but not right — the component kept the name of the
// package that was asked for and got the fields and doc comment of a different
// one, with nothing in the output saying so. On a real 280-path service one
// package published five components filled from three other packages: 58
// property and enum keys vanished and 5 descriptions described a different type
// (issue #447).
//
// So: the named package answers, or the qualifier is resolved as a package NAME
// (the same unique-fit rule canonicalPackageQualifier uses, because a type
// recovered by rendering an argument carries the package's name rather than its
// path — golden rule #3), or nothing. Only a caller with NO qualifier falls back
// to the bare name, and then only when it is unambiguous: with two packages
// declaring it there is nothing to choose between them, and a wrong type is
// worse than an unresolved one (golden rule #7).
func typeByName(pkgName, typeName string, meta *metadata.Metadata) *metadata.Type {
	if meta == nil || typeName == "" {
		return nil
	}

	if pkgName != "" {
		if typ := meta.TypeInPackage(pkgName, typeName); typ != nil {
			return typ
		}
		if strings.Contains(pkgName, "/") {
			return nil // an import path that does not declare it: asked and answered
		}
		return uniqueTypeInNamedPackage(pkgName, typeName, meta)
	}

	return uniqueTypeByBareName(typeName, meta)
}

// uniqueTypeInNamedPackage resolves a qualifier that is a package NAME
// ("scheduling") rather than an import path, by finding the one package that
// both fits the name and declares the type. Two candidates mean the qualifier
// does not identify a package, so nothing is returned.
func uniqueTypeInNamedPackage(pkgName, typeName string, meta *metadata.Metadata) *metadata.Type {
	var found *metadata.Type
	for _, pkg := range meta.SortedPackageNames() {
		if !packageDeclares(meta, pkg, pkgName) {
			continue
		}
		typ := meta.TypeInPackage(pkg, typeName)
		if typ == nil {
			continue
		}
		if found != nil {
			return nil
		}
		found = typ
	}
	return found
}

// uniqueTypeByBareName resolves an UNQUALIFIED name, which is the one case
// where the bare name is all the evidence there is, so a second declaration
// makes it unresolvable. Answered from metadata's whole-program index: the
// per-package scan it replaces re-fingerprinted every package per lookup, and
// the response resolvers ask this for every body argument (issue #721).
func uniqueTypeByBareName(typeName string, meta *metadata.Metadata) *metadata.Type {
	return meta.UniqueTypeAnywhere(typeName)
}

// normalizeGenericInstanceName rewrites a generic instantiation rendered in
// the go/types form (pkg.Type[pkg.Arg]) into the internal pkg-->Type[Arg]
// form with simple argument names, via the structured type model — which,
// unlike the legacy string view, also handles instantiations wrapped in
// pointer/slice constructors ([]pkg.Page[pkg.User]).
func normalizeGenericInstanceName(s string) string {
	return typemodel.Canonicalize(s)
}

const generateSchemaFromTypeKey = "generateSchemaFromType"

// generateSchemaFromType generates an OpenAPI schema from a metadata type
func generateSchemaFromType(usedTypes map[string]*Schema, key string, typ *metadata.Type, meta *metadata.Metadata, cfg *APISpecConfig, visitedTypes map[string]bool) (*Schema, map[string]*Schema) {
	schemas := map[string]*Schema{}
	if run := meta.Guard(); run != nil {
		run.At("type " + key)
		run.Check()
	}

	if visitedTypes == nil {
		visitedTypes = map[string]bool{}
	}

	derivedKey := strings.TrimPrefix(key, "*")
	if visitedTypes[key+generateSchemaFromTypeKey] && canAddRefSchemaForType(derivedKey) {
		return addRefSchemaForType(key), schemas
	}
	visitedTypes[key+generateSchemaFromTypeKey] = true

	if usedTypes[derivedKey] != nil && canAddRefSchemaForType(derivedKey) {
		schemas[derivedKey] = usedTypes[derivedKey]
		return addRefSchemaForType(derivedKey), schemas
	}

	// Check external types
	if cfg != nil {
		if externalType := lookupExternalType(cfg, strings.ReplaceAll(derivedKey, TypeSep, ".")); externalType != nil {
			schema := copyConfiguredSchema(externalType.OpenAPIType)
			markUsedType(usedTypes, derivedKey, schema)
			return schema, schemas
		}
	}

	// Get type kind from string pool
	kind := getStringFromPool(meta, typ.Kind)

	var schema *Schema
	var newSchemas map[string]*Schema

	switch kind {
	case "struct":
		if typ.PromotedMarshaler != metadata.MarshalerNone {
			schema, newSchemas = generatePromotedMarshalerSchema(usedTypes, typ, meta, cfg, visitedTypes)
			break
		}
		schema, newSchemas = generateStructSchema(usedTypes, key, typ, meta, cfg, visitedTypes)
	case "interface":
		schema = generateInterfaceSchema()
	case "alias":
		if schema = marshaledByteArraySchema(meta, cfg, typ); schema != nil {
			break
		}
		schema, newSchemas = generateAliasSchema(usedTypes, key, typ, meta, cfg, visitedTypes)
	default:
		// A named type whose underlying type is a container (type IDs []string,
		// type Point [2]int64, type Lookup map[string]int) carries that type as
		// its target and resolves to its shape, exactly as a named primitive
		// does. Only a declaration whose underlying type was not recorded falls
		// through to an opaque object (issue #333).
		if schema = marshaledByteArraySchema(meta, cfg, typ); schema != nil {
			break
		}
		if underlying := getStringFromPool(meta, typ.Target); underlying != "" {
			schema, newSchemas = generateAliasSchema(usedTypes, key, typ, meta, cfg, visitedTypes)
		} else {
			schema = &Schema{Type: "object"}
		}
	}

	// The type's doc comment, for every kind (issue #366). The struct branch
	// already applied it, because a struct has to set it BEFORE its field loop
	// so the `_` marker's cross-field validation note appends rather than
	// replaces; withDescription leaves an existing description alone, so this is
	// a no-op there and the sole source for interfaces, aliases and named
	// container types.
	//
	// Before markUsedType, so the schema registered as the component is the one
	// carrying the description.
	schema = withDescription(schema, docComment(cfg, meta, typ.Comments))
	schema = withDeprecated(schema, deprecatedDoc(meta, typ.Comments))

	markUsedType(usedTypes, key, schema)

	maps.Copy(schemas, newSchemas)

	return schema, schemas
}

// allConcreteGenericArgs reports whether every generic part is a concrete type
// argument (a single token) rather than a declaration entry ("T any"), which
// carries its constraint after a space.
func allConcreteGenericArgs(args []*typemodel.TypeRef) bool {
	for _, a := range args {
		if a == nil || a.Constraint != "" || genericArgText(a) == "" {
			return false
		}
	}
	return len(args) > 0
}

// genericArgText renders one generic argument for the substitution map,
// preferring the exact text it was parsed from (what the legacy split
// produced) and falling back to the simple rendering for programmatically
// built refs.
func genericArgText(a *typemodel.TypeRef) string {
	if a == nil {
		return ""
	}
	if r := a.Raw(); r != "" {
		return r
	}
	return a.Simple()
}

type typeParamBinding struct {
	ref *typemodel.TypeRef
	// spelling is the original component-key argument for a direct field.
	spelling string
}

// bindTypeParams captures each argument in the package where it is used.
func bindTypeParams(params []string, args []*typemodel.TypeRef, pkg string, enclosing map[string]typeParamBinding, preserveSpelling bool) map[string]typeParamBinding {
	if len(params) == 0 || !allConcreteGenericArgs(args) {
		return nil
	}
	bindings := make(map[string]typeParamBinding, len(params))
	for i, param := range params {
		if i < len(args) {
			ref, _ := resolveTypeParams(args[i], enclosing, pkg)
			binding := typeParamBinding{ref: ref}
			if preserveSpelling {
				binding.spelling = genericArgText(args[i])
			}
			bindings[param] = binding
		}
	}
	return bindings
}

// resolveTypeParams substitutes each occurrence once and qualifies the names
// written in this scope. A replacement already belongs to its original scope,
// so it is returned directly, even if its name matches another parameter.
// The boolean records whether any parameter was substituted.
func resolveTypeParams(ref *typemodel.TypeRef, bindings map[string]typeParamBinding, pkg string) (*typemodel.TypeRef, bool) {
	if ref == nil {
		return nil, false
	}
	resolved := *ref
	if ref.IsNamed() && ref.Pkg == "" && ref.Constraint == "" {
		if len(ref.Args) == 0 {
			if arg := bindings[ref.Name].ref; arg != nil {
				return arg, true
			}
		}
		if ref.Name != "" && ref.Name != "uintptr" &&
			!metadata.IsPrimitiveType(ref.Name) && !ref.IsInterfaceLiteral() {
			resolved.Pkg = pkg
		}
	}
	key, keySubstituted := resolveTypeParams(ref.Key, bindings, pkg)
	elem, elemSubstituted := resolveTypeParams(ref.Elem, bindings, pkg)
	resolved.Key, resolved.Elem = key, elem
	substituted := keySubstituted || elemSubstituted
	if len(ref.Args) > 0 {
		resolved.Args = make([]*typemodel.TypeRef, len(ref.Args))
		for i, arg := range ref.Args {
			arg, argSubstituted := resolveTypeParams(arg, bindings, pkg)
			resolved.Args[i] = arg
			substituted = substituted || argSubstituted
		}
	}
	return &resolved, substituted
}

// directTypeParam preserves the existing spelling for a bare parameter and
// for parameters wrapped only in slices and pointers.
func directTypeParam(ref *typemodel.TypeRef, bindings map[string]typeParamBinding) string {
	if ref == nil {
		return ""
	}
	switch ref.Kind {
	case typemodel.KindNamed:
		if ref.Pkg == "" && len(ref.Args) == 0 && ref.Constraint == "" {
			return bindings[ref.Name].spelling
		}
	case typemodel.KindSlice, typemodel.KindPointer:
		if elem := directTypeParam(ref.Elem, bindings); elem != "" {
			if ref.Kind == typemodel.KindSlice {
				return "[]" + elem
			}
			return "*" + elem
		}
	}
	return ""
}

func instantiatedFieldType(meta *metadata.Metadata, id int, bindings map[string]typeParamBinding, pkg string) string {
	if len(bindings) > 0 {
		original := meta.TypeRefOf(id)
		if spelling := directTypeParam(original, bindings); spelling != "" {
			return spelling
		}
		if ref, substituted := resolveTypeParams(original, bindings, pkg); substituted {
			// A type without arguments is spelled as in any other field, which is
			// what the mappings look for (time.Time).
			if leaf := namedLeaf(ref); leaf == nil || !leaf.IsGeneric() {
				return ref.String()
			}
			// Match the instantiation keys used by route bodies so recursive
			// fields reuse the same component.
			return ref.Internal()
		}
	}
	return getStringFromPool(meta, id)
}

// qualifyFieldType attaches the declaring package to an unqualified field
// type. A package qualifier belongs on a *name*, so it has to be pushed all
// the way down to the named leaf, through every container constructor. The
// regex this replaces peeled at most one "[]" and glued the package onto
// whatever remained, so a nested container came out as "[]pkg.[][]string" — a
// container wearing a package qualifier. Nothing downstream can model that:
// it parses as a named type whose name happens to contain brackets, so the
// $ref fast-paths treat it as a nameable component and emit a reference to a
// component no one ever defines (issue #259). Types that already carry a
// qualifier, primitives, and anonymous struct literals (nameless, and their
// bodies aren't a type the model can rebuild) keep their previous handling.
func qualifyFieldType(fieldType, pkgName string) string {
	if fieldType == "" || pkgName == "" {
		return fieldType
	}
	if isAnonStructLiteral(fieldType) {
		// Legacy shape: the anon-struct paths document (and ignore) a package
		// path glued on the front, so keep producing exactly that.
		if strings.Contains(fieldType, ".") {
			return fieldType
		}
		return pkgName + "." + fieldType
	}

	ref := typemodel.Parse(fieldType)
	if !qualifyTypeRef(ref, pkgName) {
		return fieldType
	}

	return ref.String()
}

// qualifyTypeRef attaches pkgName to ref's named leaf when it carries no
// package of its own, reporting whether it changed anything. Mutates ref, so
// callers holding a shared (memoized) ref must Clone first — golden rule #2.
//
// The two callers reach it differently: a struct field arrives as a string and
// parses here, while a type declaration's target is a pooled id and comes from
// the memoized Metadata.TypeRefOf. Keeping the decision in one place is what
// stops the two from drifting — a difference between them shows up as a
// duplicate component under an unqualified name.
func qualifyTypeRef(ref *typemodel.TypeRef, pkgName string) bool {
	leaf := namedLeaf(ref)
	if leaf == nil || leaf.Name == "" ||
		metadata.IsPrimitiveType(leaf.Name) || leaf.IsInterfaceLiteral() {
		return false
	}
	if leaf.Pkg == "" {
		leaf.Pkg = pkgName
		return true
	}
	if leaf.Pkg == pkgName || len(leaf.Args) == 0 {
		return false
	}
	// response.Page[User] is written in pkgName, so User is declared there and
	// not in response, where the instantiation would look for it.
	before := leaf.String()
	for i, arg := range leaf.Args {
		leaf.Args[i], _ = resolveTypeParams(arg, nil, pkgName)
	}
	return leaf.String() != before
}

// namedLeaf descends through every container constructor — including a map's
// value, which TypeRef.Core deliberately does not unwrap (a map's element is
// not "the" core type) — and returns the named type at the bottom, or nil when
// there isn't one.
func namedLeaf(t *typemodel.TypeRef) *typemodel.TypeRef {
	for t != nil {
		switch t.Kind {
		case typemodel.KindPointer, typemodel.KindSlice, typemodel.KindArray,
			typemodel.KindChan, typemodel.KindMap:
			t = t.Elem
		default:
			return t
		}
	}
	return nil
}

func isNamedInstantiation(ref *typemodel.TypeRef) bool {
	return ref.Kind == typemodel.KindNamed && len(ref.Args) > 0 && ref.Name != "map"
}

func generatePromotedMarshalerSchema(usedTypes map[string]*Schema, typ *metadata.Type, meta *metadata.Metadata, cfg *APISpecConfig, visitedTypes map[string]bool) (*Schema, map[string]*Schema) {
	if typ.PromotedMarshaler == metadata.MarshalerText {
		return &Schema{Type: "string"}, nil
	}
	embed := getStringFromPool(meta, typ.MarshalerEmbed)
	if embed == "" {
		return &Schema{}, nil
	}
	embed = strings.TrimPrefix(qualifyFieldType(embed, getStringFromPool(meta, typ.Pkg)), "*")
	schema, extra := mapGoTypeToOpenAPISchema(usedTypes, embed, meta, cfg, visitedTypes)
	if schema == nil {
		return &Schema{}, extra
	}
	if doc := docComment(cfg, meta, typ.Comments); doc != "" && schema.Description != "" {
		documented := *schema
		documented.Description = doc + "\n\n" + schema.Description
		schema = &documented
	}
	return schema, extra
}

// generateStructSchema generates a schema for a struct type
func generateStructSchema(usedTypes map[string]*Schema, key string, typ *metadata.Type, meta *metadata.Metadata, cfg *APISpecConfig, visitedTypes map[string]bool) (*Schema, map[string]*Schema) {
	return structSchemaForBinding(usedTypes, key, typ, meta, cfg, visitedTypes, StructBinding{})
}

// A request with non-JSON field names needs its own schema. Keep it inline
// so a JSON response using the same Go type still has its original component.
// Leave containers and explicit type overrides to the regular mapper.
func boundRequestSchema(route *RouteInfo, bodyType, contentType string, cfg *APISpecConfig) *Schema {
	binding := StructBinding{UntaggedByName: true}
	switch contentType {
	case contentTypeFormURLEncoded, contentTypeMultipartForm:
		binding.Tag = "form"
	case contentTypeTOML:
		binding.Tag = "toml"
	default:
		return nil
	}
	key := stripPointer(bodyType)
	ref := typemodel.Parse(key)
	if route.Metadata == nil || !ref.IsNamed() || (cfg != nil && lookupConfigSchema(cfg, key) != nil) ||
		lookupExternalType(cfg, strings.ReplaceAll(key, TypeSep, ".")) != nil {
		return nil
	}
	typ := typeByName(ref.Pkg, ref.Name, route.Metadata)
	if typ == nil || !isStructType(route.Metadata, typ) {
		return nil
	}
	// A named embed is not a promoted field. Preserve its regular layout.
	for _, idx := range typ.EmbedTags {
		if _, ok := reflect.StructTag(getStringFromPool(route.Metadata, idx)).Lookup(binding.Tag); ok {
			return nil
		}
	}
	differs := len(typ.Embeds) > 0 || slices.ContainsFunc(typ.Fields, func(field metadata.Field) bool {
		// json's ",string" quotes a number in JSON alone.
		return boundFieldName(route.Metadata, field, binding) != jsonFieldName(route.Metadata, field) ||
			jsonTagHasStringOption(getStringFromPool(route.Metadata, field.Tag))
	})
	if !differs {
		return nil
	}
	schema, nested := structSchemaForBinding(route.UsedTypes, key, typ, route.Metadata, cfg, map[string]bool{key: true}, binding)
	for name, s := range nested {
		if s != nil && route.UsedTypes[name] == nil {
			route.UsedTypes[name] = s
		}
	}
	return withDeprecated(schema, deprecatedDoc(route.Metadata, typ.Comments))
}

// declaredStruct is the project struct goType names, or nil.
func declaredStruct(meta *metadata.Metadata, goType, pkg string) *metadata.Type {
	ref := typemodel.Parse(goType)
	if !ref.IsNamed() || metadata.IsPrimitiveType(ref.Raw()) {
		return nil
	}
	typ := embeddedType(meta, ref.Raw(), pkg)
	if ref.Pkg != "" {
		typ = typeByName(ref.Pkg, ref.Name, meta)
	}
	// An empty interface declares no fields either.
	if typ == nil || getStringFromPool(meta, typ.Kind) == "interface" || !isStructType(meta, typ) {
		return nil
	}
	return typ
}

// namesProved reports whether the schema of a form or TOML body can list names:
// whether it lays out as the decoder of tag reads it. gin flattens a named struct
// field and a tagged embed of a form, which the schema would nest; a struct
// nested in a TOML body has toml names, and its schema the JSON ones.
func namesProved(meta *metadata.Metadata, goType, pkg, tag string, cfg *APISpecConfig, seen map[*metadata.Type]bool) bool {
	ref, inList := typemodel.Parse(goType), false
	for ref.Elem != nil {
		inList = inList || ref.Kind != typemodel.KindPointer
		ref = ref.Elem
	}
	typ := declaredStruct(meta, ref.Raw(), pkg)
	if typ != nil && inList && tag == "toml" {
		return false
	}
	if typ == nil || seen[typ] || (ref.IsNamed() && lookupConfigSchema(cfg, qualifyFieldType(ref.Raw(), pkg)) != nil) {
		return true
	}
	seen[typ] = true
	pkg = getStringFromPool(meta, typ.Pkg)
	for i, embed := range typ.Embeds {
		if i < len(typ.EmbedTags) {
			if _, tagged := reflect.StructTag(getStringFromPool(meta, typ.EmbedTags[i])).Lookup(tag); tagged {
				return false
			}
		}
		if !namesProved(meta, getStringFromPool(meta, embed), pkg, tag, cfg, seen) {
			return false
		}
	}
	for _, field := range typ.Fields {
		if !ast.IsExported(getStringFromPool(meta, field.Name)) ||
			reflect.StructTag(getStringFromPool(meta, field.Tag)).Get(tag) == "-" {
			continue
		}
		if field.NestedType != nil {
			return false
		}
		// A form reads the elements of a list as JSON.
		inner := typemodel.Parse(getStringFromPool(meta, field.Type))
		if inner.Kind == typemodel.KindPointer || tag == "toml" {
			for inner.Elem != nil {
				inner = inner.Elem
			}
		}
		if inner.IsNamed() && declaredStruct(meta, inner.Raw(), pkg) != nil &&
			lookupConfigSchema(cfg, qualifyFieldType(inner.Raw(), pkg)) == nil {
			return false
		}
	}
	return true
}

// plainSchema says only what is certain of a body of goType, naming no field:
// a list, an object for a struct or a YAML map, and otherwise nothing.
func plainSchema(meta *metadata.Metadata, goType, contentType string) *Schema {
	ref := typemodel.Parse(stripPointer(goType))
	switch ref.Kind {
	case typemodel.KindSlice, typemodel.KindArray:
		if elem := ref.Elem.Raw(); elem != "byte" && elem != "uint8" {
			return &Schema{Type: "array", Items: plainSchema(meta, elem, contentType)}
		}
	case typemodel.KindMap:
		if contentType == contentTypeYAML {
			return &Schema{Type: "object"}
		}
	default:
		typ := declaredStruct(meta, ref.Raw(), "")
		// A type with its own unmarshaller may read a scalar.
		if typ != nil && !slices.ContainsFunc(typ.Methods, func(m metadata.Method) bool {
			return slices.Contains([]string{"UnmarshalXML", "UnmarshalYAML", "UnmarshalText"}, getStringFromPool(meta, m.Name))
		}) {
			return withDeprecated(&Schema{Type: "object"}, deprecatedDoc(meta, typ.Comments))
		}
	}
	return &Schema{}
}

func structSchemaForBinding(usedTypes map[string]*Schema, key string, typ *metadata.Type, meta *metadata.Metadata, cfg *APISpecConfig, visitedTypes map[string]bool, binding StructBinding) (*Schema, map[string]*Schema) {
	keyCore := typemodel.Parse(key).Core()
	bindings := bindTypeParams(typ.TypeParams, keyCore.Args, getStringFromPool(meta, typ.Pkg), nil, true)

	// Preserve the stand-ins used for fields mapped from a declaration key.
	var placeholders map[string]string
	if len(bindings) == 0 && len(keyCore.Args) > 0 {
		placeholders = make(map[string]string, len(keyCore.Args))
		for _, arg := range keyCore.Args {
			placeholders[arg.Name] = strings.ReplaceAll(genericArgText(arg), " ", "-")
		}
	}

	return structSchemaWithTypeParams(usedTypes, typ, meta, cfg, visitedTypes, binding, bindings, placeholders)
}

func structSchemaWithTypeParams(usedTypes map[string]*Schema, typ *metadata.Type, meta *metadata.Metadata, cfg *APISpecConfig,
	visitedTypes map[string]bool, binding StructBinding, bindings map[string]typeParamBinding, placeholders map[string]string,
) (*Schema, map[string]*Schema) {
	schemas := map[string]*Schema{}

	schema := &Schema{
		Type:       "object",
		Properties: make(map[string]*Schema),
		Required:   []string{},
	}
	// Set before the field loop, so the `_` marker's cross-field validation note
	// (issue #166) appends to the doc comment rather than replacing it.
	schema.Description = docComment(cfg, meta, typ.Comments)

	pkgName := getStringFromPool(meta, typ.Pkg)

	// The blank marker field (`_ struct{} `validate:"gtefield=Min"`) carries
	// struct-level, cross-field validation that OpenAPI cannot express natively,
	// surfaced as a note on the description so it is not silently dropped
	// (issue #166). Read from the type's OWN fields, before the loop: it never
	// serialises, so the effective-field set below correctly excludes it, and
	// leaving the note in there is what made it vanish when that set arrived.
	for _, field := range typ.Fields {
		if getStringFromPool(meta, field.Name) != "_" {
			continue
		}
		if note := structLevelValidationNote(getStringFromPool(meta, field.Tag), validateTagsOf(cfg)...); note != "" {
			schema.Description = appendConstraintNote(schema.Description, note)
		}
	}

	// Embedded types contribute their fields, resolved the way encoding/json
	// resolves them — promotion, shadowing and all (issue #487). For a struct
	// that embeds nothing this is exactly typ.Fields.
	// A type that marshals ITSELF does not put its declared fields on the wire,
	// so nothing about those fields' tags is a statement about the document —
	// including whether they are always present (issues #516, #361). Computed
	// once: it is a property of the struct, not of each field.
	selfMarshaling := binding.Tag != "" || typeMarshalsItself(meta, typ)

	var fields []effectiveField
	if binding.Tag == "" {
		fields = effectiveJSONFieldsWithTypeParams(meta, typ, bindings)
	} else {
		for _, f := range boundFieldsWithTypeParams(meta, typ, binding, bindings) {
			fields = append(fields, effectiveField{field: f.field, owner: f.owner, depth: f.depth, bindings: f.bindings})
		}
	}
	for _, ef := range fields {
		field := ef.field
		fieldName := getStringFromPool(meta, field.Name)
		// A promoted field's type names resolve against the package that
		// DECLARES it, not the one embedding it.
		pkgName := pkgName
		if ef.owner != nil {
			if owner := getStringFromPool(meta, ef.owner.Pkg); owner != "" {
				pkgName = owner
			}
		}

		// Skip fields that encoding/json never serializes: a `json:"-"` tag,
		// or an unexported field. Mirrors the anonymous-struct path so both
		// stay consistent.
		// Fields encoding/json never serialises are already gone — the
		// effective-field set applies the `json:"-"` and unexported rules while
		// resolving embeds, so both paths cannot drift apart.

		fieldType := instantiatedFieldType(meta, field.Type, ef.bindings, pkgName)
		if ef.owner == typ {
			fieldType = cmp.Or(placeholders[fieldType], fieldType)
		}
		// The declared type, before aliases are resolved, is what decides
		// whether a json ",string" option quotes the field.
		declaredFieldType := fieldType

		// Check if fieldType is an alias/enum and resolve to underlying type
		// But don't resolve array or map types as we need the original type for enum detection.
		// A user typeMapping for the declared named type wins over its underlying
		// kind: resolving first would turn `money.Cents` into `int64` and the
		// mapping would never be consulted (issue #930).
		// Use the same qualified, pointer-stripped key as the field mapper.
		// An override it cannot select must not suppress the fallback.
		hasTypeMapping := false
		if cfg != nil && len(cfg.TypeMapping) != 0 {
			mappingKey := strings.TrimPrefix(qualifyFieldType(fieldType, pkgName), "*")
			hasTypeMapping = lookupConfigSchema(cfg, mappingKey) != nil
		}
		if !strings.HasPrefix(fieldType, "[]") && !strings.Contains(fieldType, "map[") && !hasTypeMapping {
			if resolvedType := resolveUnderlyingType(fieldType, meta); resolvedType != "" {
				fieldType = resolvedType
			}
		}

		if binding.Tag != "" {
			fieldName = boundFieldName(meta, field, binding)
		} else if jsonName := extractJSONName(getStringFromPool(meta, field.Tag)); jsonName != "" {
			fieldName = jsonName
		}

		// Extract validation constraints from struct tag
		validationConstraints := extractValidationConstraints(getStringFromPool(meta, field.Tag), validateTagsOf(cfg)...)

		// Generate schema for field type
		var fieldSchema *Schema
		var newSchemas map[string]*Schema

		if field.NestedType != nil {
			// Handle nested struct type
			fieldOriginalType := getStringFromPool(meta, field.NestedType.Name)

			if len(ef.bindings) > 0 {
				fieldSchema, newSchemas = structSchemaWithTypeParams(usedTypes, field.NestedType, meta, cfg, visitedTypes, StructBinding{}, ef.bindings, nil)
			} else {
				fieldSchema, newSchemas = generateSchemaFromType(usedTypes, fieldOriginalType, field.NestedType, meta, cfg, visitedTypes)
				if fieldSchema == nil {
					fieldSchema = newSchemas[fieldOriginalType]
				}
			}

			maps.Copy(schemas, newSchemas)
		} else {
			isPrimitive := metadata.IsPrimitiveType(fieldType)

			if !isPrimitive {
				fieldType = qualifyFieldType(fieldType, pkgName)
			}

			derivedFieldType := strings.TrimPrefix(fieldType, "*")
			// Check if this field type already exists in usedTypes. Inline
			// external types (uuid, decimal, …) are excluded: they resolve to
			// a primitive-shaped schema with no component, so a $ref to them
			// would dangle — let them fall through to inline resolution.
			if bodySchema, ok := usedTypes[derivedFieldType]; !isPrimitive && ok &&
				!isInlineExternalType(derivedFieldType, cfg, meta) {
				// Create a reference to the existing schema
				fieldSchema = addRefSchemaForType(derivedFieldType)

				if bodySchema == nil {
					var newBodySchemas map[string]*Schema

					bodySchema, newBodySchemas = mapGoTypeToOpenAPISchema(usedTypes, fieldType, meta, cfg, visitedTypes)
					maps.Copy(schemas, newBodySchemas)
				}
				schemas[derivedFieldType] = bodySchema
				markUsedType(usedTypes, derivedFieldType, bodySchema)

			} else {
				fieldSchema, newSchemas = mapGoTypeToOpenAPISchema(usedTypes, derivedFieldType, meta, cfg, visitedTypes)
				// Promote to component only for complex schemas — keep
				// primitive-shaped values (like uuid.UUID → {string,
				// format: uuid}) inline so the field renders as the
				// actual primitive, not as a $ref to a wrapper.
				if shouldPromoteToComponent(derivedFieldType, fieldSchema) {
					schemas[derivedFieldType] = fieldSchema
					fieldSchema = addRefSchemaForType(derivedFieldType)
				}

				maps.Copy(schemas, newSchemas)
			}
		}

		// A configured inline schema can be reused by several fields. Copy it
		// before applying any constraints that belong to this field alone.
		if validationConstraints != nil {
			if hasTypeMapping {
				fieldSchema = cloneSchema(fieldSchema)
			}
			component := func(ref string) *Schema {
				return cmp.Or(schemaOfReference(schemas, ref), schemaOfReference(usedTypes, ref))
			}
			applyConstraints(fieldSchema, validationConstraints, component)
			if fieldSchema != nil && fieldSchema.Ref != "" {
				named := strings.TrimPrefix(fieldType, "*")
				target := cmp.Or(schemas[named], usedTypes[named])
				// While building a recursive list (#991), only the declaration
				// is available. Its shape suffices for count limits without
				// expanding the item type again.
				if target == nil && visitedTypes[named+generateSchemaFromTypeKey] && declaresSlice(meta, named) {
					target = &Schema{Type: "array"}
				}
				fieldSchema = limitReference(fieldSchema, target, validationConstraints, component)
			}

			// Add to required fields if marked as required
			if validationConstraints.Required {
				schema.Required = append(schema.Required, fieldName)
			}
		}

		// `required` from what encoding/json does, when the project asked for
		// it. Merged with the validation tag above rather than replacing it:
		// a field can be mandatory on the way in and always present on the way
		// out, and appending twice would emit it twice (issue #516).
		//
		// Appended in declaration order, not sorted. Both sources append inside
		// THIS loop, which walks the effective fields in a fixed order, so the
		// list is already reproducible (golden rule #1) — and sorting it would
		// reorder the `required` list of every project already using
		// validate:"required", for nothing.
		if !selfMarshaling && requiredFromTags(cfg, ef, getStringFromPool(meta, field.Tag)) &&
			!slices.Contains(schema.Required, fieldName) {
			schema.Required = append(schema.Required, fieldName)
		}

		// Infer enum values only for unmapped types. Go constants can have a
		// different type from the wire schema selected by the mapping.
		if !hasTypeMapping && fieldSchema != nil && len(fieldSchema.Enum) == 0 {
			// Use the original field type before resolution for enum detection
			originalFieldType := getStringFromPool(meta, field.Type)

			// Only detect enums for custom types, not built-in types like string, int, etc.
			if !metadata.IsPrimitiveType(originalFieldType) {
				if enumValues := detectEnumFromConstants(originalFieldType, pkgName, meta); len(enumValues) > 0 {
					setElementEnum(fieldSchema, enumValues)
				}
			}
		}

		if !selfMarshaling && jsonTagHasStringOption(getStringFromPool(meta, field.Tag)) &&
			jsonStringOptionQuotes(declaredFieldType, pkgName, meta) {
			fieldSchema = stringEncodedSchema(fieldSchema)
		}

		prop := schemaOrAny(fieldSchema)
		if doc := docComment(cfg, meta, field.Comments); doc != "" {
			prop = withDescription(prop, doc)
		}
		prop = withDeprecated(prop, deprecatedDoc(meta, field.Comments))
		owner := ef.owner
		if owner == nil {
			owner = typ
		}
		// A bare type parameter is not a package declaration, even if the
		// package also defines a type of the same name.
		rawFieldType := getStringFromPool(meta, field.Type)
		if !selfMarshaling && !slices.Contains(owner.TypeParams, rawFieldType) {
			prop = nullableWhenNil(cfg, prop, rawFieldType, getStringFromPool(meta, field.Tag), pkgName, meta)
		}
		schema.Properties[fieldName] = prop
	}

	return schema, schemas
}

// docComment renders a pooled Go doc comment as schema description text, or ""
// when there is none or the config opted out (issue #366).
//
// The text is kept VERBATIM, including the leading identifier Go convention
// puts there ("Item is a catalogue item."). Stripping it would read better in
// isolation, but the convention is not reliable enough to edit automatically —
// a comment may name a different word than the type, or none at all — and a
// wrong edit is worse than a slightly redundant sentence (golden rule #7).
func docComment(cfg *APISpecConfig, meta *metadata.Metadata, idx int) string {
	if !cfg.typeCommentsEnabled() {
		return ""
	}
	return strings.TrimSpace(getStringFromPool(meta, idx))
}

// deprecatedDoc reports whether a pooled type or field doc comment marks the
// declaration deprecated (issue #358).
//
// Deliberately NOT gated by ExcludeTypeComments, unlike docComment: that switch
// keeps internal prose out of a published spec, and `deprecated: true` is not
// prose but a fact about the API's contract, which a client generator needs
// whether or not the project publishes its comments.
func deprecatedDoc(meta *metadata.Metadata, idx int) bool {
	return isDeprecatedDoc(strings.TrimSpace(getStringFromPool(meta, idx)))
}

// withDescription returns a schema carrying desc, copying rather than mutating.
//
// A field's comment describes THAT FIELD, not every use of its type, and the
// struct walk hands back a schema it does not own in at least one place: the
// nested-struct branch takes its schema straight out of the map that is then
// copied into `schemas`, so the property and the component are the same
// pointer. Writing through it would put one field's prose on a shared type.
//
// Stated honestly, the copy is insurance rather than a demonstrated fix: no
// fixture built for #366 — two fields of one component type, two of one inline
// type, an anonymous nested struct — produced a leak with in-place mutation,
// because each of those paths happens to hand back a fresh schema. The hazard
// is visible in the code rather than in the output, the copy is one small
// struct per documented field, and a shallow copy marshals identically, so it
// is kept.
//
// An existing description wins: it came from something more specific than a doc
// comment — the `_` marker's cross-field validation note, or a type mapping.
func withDescription(s *Schema, desc string) *Schema {
	if desc == "" {
		return s
	}
	if s == nil {
		return &Schema{Description: desc}
	}
	if s.Description != "" {
		return s
	}
	c := *s
	c.Description = desc
	return &c
}

// generateInterfaceSchema generates a schema for an interface type
func generateInterfaceSchema() *Schema {
	// For interfaces, we'll create a generic object schema
	// In a more sophisticated implementation, you might analyze interface methods
	return &Schema{
		Type: "object",
	}
}

// generateAliasSchema generates a schema for an alias type. key names it with its
// type arguments: List[User] for type List[T any] []Pair[string, T].
func generateAliasSchema(usedTypes map[string]*Schema, key string, typ *metadata.Type, meta *metadata.Metadata, cfg *APISpecConfig, visitedTypes map[string]bool) (*Schema, map[string]*Schema) {
	underlyingType := getStringFromPool(meta, typ.Target)

	// The target is recorded as written in the source, so a named type it
	// refers to arrives bare: `type Nested []Point` targets "[]Point", not
	// "[]pkg.Point". Qualify it with the declaring package — the same decision
	// the struct-field path makes — or the element resolves to a second,
	// duplicate component under the unqualified name. Inert for a primitive
	// target (type Count int), which is why this path never needed it before.
	//
	// The target is a pooled id, so the ref comes from the memoized parse and
	// is shared: clone before mutating, and render only here, at the boundary
	// where mapGoTypeToOpenAPISchema wants a string.
	if array, methods := namedByteArray(meta, typ); methods && typ.AliasOf == nil {
		underlyingType = array.String()
	} else if ref := meta.TypeRefOf(typ.Target); ref != nil {
		qualified := ref.Clone()
		if qualifyTypeRef(qualified, getStringFromPool(meta, typ.Pkg)) {
			underlyingType = qualified.String()
		}
	}
	if len(typ.TypeParams) > 0 {
		pkg := getStringFromPool(meta, typ.Pkg)
		bindings := bindTypeParams(typ.TypeParams, typemodel.Parse(key).Core().Args, pkg, nil, true)
		if len(bindings) > 0 {
			underlyingType = qualifyFieldType(instantiatedFieldType(meta, typ.Target, bindings, pkg), pkg)
		}
	}

	// Get the original type name for enum detection
	originalTypeName := getStringFromPool(meta, typ.Name)

	// Generate the base schema from underlying type
	schema, schemas := mapGoTypeToOpenAPISchema(usedTypes, underlyingType, meta, cfg, visitedTypes)

	// If the underlying type is a primitive (like string), try to detect enum values
	if schema != nil && metadata.IsPrimitiveType(underlyingType) {
		// Extract package name for enum detection
		pkgName := ""
		if core := typemodel.Parse(originalTypeName).Core(); core != nil && core.Pkg != "" {
			pkgName = core.Pkg
		}

		// Detect enum values for this alias type using the original type name
		if enumValues := detectEnumFromConstants(originalTypeName, pkgName, meta); len(enumValues) > 0 {
			// Apply enum values to the schema
			schema.Enum = enumValues
		}
	}

	return schema, schemas
}

// resolveUnderlyingType resolves the underlying type for alias/enum types
func resolveUnderlyingType(typeName string, meta *metadata.Metadata) string {
	if meta == nil {
		return ""
	}

	// The prefixes below don't cover [N]T, and the lookup reads through it: the
	// array would be taken for its element. The caller has a branch for arrays,
	// which comes back here with the element.
	for ref := typemodel.Parse(typeName); ref != nil; ref = ref.Elem {
		if ref.Kind == typemodel.KindArray {
			return ""
		}
	}

	var hasArrayPrefix, hasMapPrefix, hasSlicePrefix, hasStarPrefix bool

	if after, ok := strings.CutPrefix(typeName, "[]"); ok {
		typeName = after
		hasArrayPrefix = true
	}
	if after, ok := strings.CutPrefix(typeName, "map["); ok {
		typeName = after
		hasMapPrefix = true
	}
	if after, ok := strings.CutPrefix(typeName, "[]"); ok {
		typeName = after
		hasSlicePrefix = true
	}
	if after, ok := strings.CutPrefix(typeName, "*"); ok {
		typeName = after
		hasStarPrefix = true
	}

	// Find the type in metadata
	typs := findTypesInMetadata(meta, typeName)
	if len(typs) == 0 {
		return ""
	}

	for _, typ := range typs {
		if typ == nil {
			continue
		}

		kind := getStringFromPool(meta, typ.Kind)
		if kind == "alias" {
			// The target does not have the methods of typ, and a defined type does
			// not have those of its target.
			if marshaledByteArraySchema(meta, nil, typ) != nil {
				return ""
			}
			if _, methods := namedByteArray(meta, typ); methods && typ.AliasOf == nil {
				return ""
			}
			// Return the underlying type for alias types (like enums)
			underlyingType := getStringFromPool(meta, typ.Target)
			if hasArrayPrefix {
				return "[]" + underlyingType
			}
			if hasMapPrefix {
				return "map[" + underlyingType + "]" + underlyingType
			}
			if hasSlicePrefix {
				return "[]" + underlyingType
			}
			if hasStarPrefix {
				return "*" + underlyingType
			}
			return underlyingType
		}
	}

	return ""
}

func markUsedType(usedTypes map[string]*Schema, typeName string, markValue *Schema) bool {
	if usedTypes[typeName] != nil {
		return true
	}

	usedTypes[typeName] = markValue

	// Handle pointer types by dereferencing them
	if strings.HasPrefix(typeName, "*") {
		dereferencedType := strings.TrimSpace(typeName[1:])
		// Also add the dereferenced type to used types
		if usedTypes[dereferencedType] == nil {
			usedTypes[dereferencedType] = markValue
		}
	}
	return false
}

// getStringFromPool gets a string from the string pool
func getStringFromPool(meta *metadata.Metadata, idx int) string {
	if meta.StringPool == nil {
		return ""
	}
	return meta.StringPool.GetString(idx)
}

// extractJSONName extracts JSON name from a struct tag
// jsonFieldOmitted reports whether a struct field with the given tag is
// excluded from JSON serialization entirely via a `json:"-"` tag. It uses an
// exact key lookup (reflect.StructTag) so an unrelated key like `myjson:"-"`
// is not mistaken for the json tag. Note the `json:"-,"` form names a field
// literally "-" and is NOT omitted.
func jsonFieldOmitted(tag string) bool {
	v, ok := reflect.StructTag(tag).Lookup("json")
	return ok && v == "-"
}

func extractJSONName(tag string) string {
	if tag == "" {
		return ""
	}

	// Simple JSON tag extraction
	// In a more sophisticated implementation, you would use reflection or a proper parser
	if strings.Contains(tag, "json:") {
		parts := strings.Split(tag, "json:")
		if len(parts) > 1 {
			jsonPart := strings.Split(parts[1], " ")[0]
			jsonName := strings.Trim(jsonPart, "\"")
			// Remove ,omitempty and other options
			if idx := strings.Index(jsonName, ","); idx != -1 {
				jsonName = jsonName[:idx]
			}
			if jsonName != "" && jsonName != "-" {
				return jsonName
			}
		}
	}

	return ""
}

// structLevelValidationNote turns a blank marker field's validator rules into
// a human-readable schema note, or "" when there are none (issue #166). The
// rules are read like a field's: under `validate` and the framework's own keys
// (issue #600), each as a whole key rather than a substring.
func structLevelValidationNote(tag string, keys ...string) string {
	rules, _ := validatorRules(tag, keys)
	rules = strings.TrimSpace(rules)
	if rules == "" || rules == "-" {
		return ""
	}
	return "Struct-level validation: " + rules
}

// appendConstraintNote appends a note to a description on its own line.
func appendConstraintNote(desc, note string) string {
	if desc == "" {
		return note
	}
	return desc + "\n" + note
}

// receiverTypeName resolves the receiver segment of a rendered method value to
// the type name that declares the method. The segment is already a type name for
// the common `h.Method` shape (`h` is a variable, rendered as its type), but for
// a dependency-injected handler the receiver is a *field path* — `deps.Health`
// renders as `Deps.Health`, where `Deps` is the type and `Health` the field. In
// that case the declaring type is the field's own type, read through TypeRefOf
// (never by parsing the type string) and unwrapped to its named core so a
// `*HealthHandler` field resolves to `HealthHandler`.
//
// Falls back to the last segment when the path resolves to no known field: for a
// cross-package receiver (`otherpkg.Handler`) that is exactly the type name, and
// for anything else it yields a name that simply matches nothing — an empty
// summary rather than a guessed one.
func receiverTypeName(meta *metadata.Metadata, pkg, recv string) string {
	i := strings.LastIndexByte(recv, '.')
	if i < 0 {
		return recv
	}
	owner, field := recv[:i], recv[i+1:]
	if t := findType(meta, pkg, owner); t != nil {
		for _, f := range t.Fields {
			if meta.StringPool.GetString(f.Name) != field {
				continue
			}
			if core := meta.TypeRefOf(f.Type).Core(); core.IsNamed() {
				return core.Name
			}
			// An unnamed field type (a bare func type, say) declares no methods.
			// Fall through to the field name so the lookup stays receiver-scoped:
			// returning "" here would let it match on the method name alone and
			// pick an arbitrary same-named method (golden rule #7).
			break
		}
	}
	return field
}

// handlerDeclName renders a route's handler identity the way it is DECLARED:
// the package qualification stripped, and TypeSep normalised to a dot.
//
// The separator between the package and the rest is TypeSep in some render
// paths and a plain dot in others, so it is normalised before splitting; the
// package prefix can then appear twice ("pkg" + TypeSep + "pkg.Recv.Method"),
// hence the loop. What remains is "Func", "Recv.Method", "FuncLit:<position>",
// or the field path a handler value was read from.
func handlerDeclName(route *RouteInfo) string {
	if route == nil {
		return ""
	}
	name := strings.ReplaceAll(route.Function, TypeSep, ".")
	if route.Package != "" {
		for strings.HasPrefix(name, route.Package+".") {
			name = name[len(route.Package)+1:]
		}
	}
	return name
}

// handlerMethodDecl resolves a handler that names a METHOD to its declaration,
// or nil when it names something else. `name` is handlerDeclName's result, so
// its last segment is the method and what precedes it is a type name or the
// field path the value was read from.
//
// Methods are never in file.Functions (processFunctions skips any decl with a
// receiver), so every consumer that may be handed a method handler needs this
// rather than findFunctionByName.
func handlerMethodDecl(route *RouteInfo, name string) *metadata.Method {
	i := strings.LastIndexByte(name, '.')
	if route == nil || i < 0 {
		return nil
	}
	recv := receiverTypeName(route.Metadata, route.Package, name[:i])
	return findMethodByName(route.Metadata, route.Package, recv, name[i+1:])
}

// handlerComments returns the Go doc comment recorded for the route's handler,
// resolving every handler shape. RouteInfo.Function is the rendered handler
// argument, and the shapes differ (issue #168 originally handled only the first):
//
//	pkg.Handler                 — a package-level function
//	pkg-->pkg.Recv.Method       — a method value (h.Handler)
//	pkg-->Owner.Field.Method    — a method value on a struct field (deps.H.Handler)
//
// The method shapes resolve through the per-Type methods table, which
// findFunctionByName cannot reach — it indexes only receiver-less declarations.
// Returns "" for an anonymous (func-literal) or undocumented handler.
func handlerComments(route *RouteInfo, handlerMethods ...string) string {
	if d := resolveHandlerDecl(route, handlerMethods...); d != nil {
		return getStringFromPool(route.Metadata, d.comments)
	}
	return ""
}

// handlerDeclInfo is what a route's handler declaration records that the spec
// reads: its doc comment, and every return statement's values.
type handlerDeclInfo struct {
	comments int
	returns  [][]metadata.CallArgument
}

// resolveHandlerDecl finds the declaration that serves the route, for every
// handler shape handlerComments documents. One resolver for every reader, so the
// summary and the returned-sentinel responses (issue #556) cannot disagree about
// which function a route runs. Nil for an anonymous (func-literal) handler, which
// has no declaration.
func resolveHandlerDecl(route *RouteInfo, handlerMethods ...string) *handlerDeclInfo {
	if route == nil || route.Metadata == nil || route.Function == "" {
		return nil
	}
	if route.HandlerLiteral.name != "" {
		if m := handlerTypeMethodDecl(route.Metadata, handlerMethods, route.HandlerLiteral); m != nil {
			return &handlerDeclInfo{comments: m.Comments, returns: m.Returns}
		}
		return nil
	}
	name := handlerDeclName(route)
	// What remains is either "Method" / "Func" or "<recv>.Method", where <recv>
	// is a type name or a field path.
	if strings.IndexByte(name, '.') >= 0 {
		if m := handlerMethodDecl(route, name); m != nil {
			return &handlerDeclInfo{comments: m.Comments, returns: m.Returns}
		}
		return handlerValueDecl(route, name, handlerMethods...)
	}
	if fn := findFunctionByName(route.Metadata, route.Package, name); fn != nil && !route.HandlerVariable {
		return &handlerDeclInfo{comments: fn.Comments, returns: fn.Returns}
	}
	return handlerValueDecl(route, name, handlerMethods...)
}

// handlerValueDecl resolves the declaration of a handler passed as a *value*
// (issue #204): the registration names no method, so the framework's handler
// interface supplies it. `name` is the rendered handler argument with the package
// prefix already stripped — either a type name ("H", from `mux.Handle("/x", h)`)
// or a field path ("Deps.Health", from `r.Method(GET, "/health", deps.Health)`),
// both of which receiverTypeName resolves to the declaring type.
//
// This mirrors LazyTree.handlerValueKeys so the summary and the expanded body
// agree on which method serves the route. A literal (`health{}`, `&phealth{}`)
// never gets here: its rendered name keeps the full package path, so
// resolveHandlerDecl resolves it from the recorded type instead (issue #792). A value whose type declares no
// configured handler method yields nil, never a same-named method picked from
// elsewhere.
func handlerValueDecl(route *RouteInfo, name string, handlerMethods ...string) *handlerDeclInfo {
	if len(handlerMethods) == 0 || name == "" {
		return nil
	}
	// A true alias (`a := healthAlias{}`) usually declares no methods of its
	// own: the type it stands for does, as handlerMethodKeys follows it (issue
	// #794). Each name is asked in turn, because a method declared through an
	// alias receiver (`func (healthAlias) ServeHTTP`) is filed under the alias.
	var hops [maxAliasHops]aliasHop
	hops[0] = aliasHop{pkg: route.Package, name: receiverTypeName(route.Metadata, route.Package, name)}
	n := 0
	if p, t, _, _, k, ok := unaliasType(route.Metadata, hops[0].pkg, hops[0].name, false, &hops); ok {
		hops[k], n = aliasHop{pkg: p, name: t}, k
	}
	for _, hm := range handlerMethods {
		for _, hop := range hops[:n+1] {
			if m := findMethodByName(route.Metadata, hop.pkg, hop.name, hm); m != nil {
				return &handlerDeclInfo{comments: m.Comments, returns: m.Returns}
			}
		}
	}
	// The value may be interface-typed (a field declared `http.Handler`), whose
	// declaring package is outside the analyzed set. The body expansion fans out
	// to every implementer, but a summary cannot: with two implementers there are
	// two different doc comments and no basis to choose, so one is sourced only
	// when the implementer is unique (golden rule #7).
	// A variable of interface type renders as the interface itself
	// ("net/http.Handler"), so the name IS the key; a struct field renders as the
	// field path, whose type has to be looked up.
	key := valueTypeKey(route, name)
	if key == "" {
		key = name
	}
	impls := implementersOfExternal(route.Metadata, key)
	if len(impls) != 1 {
		return nil
	}
	i := strings.LastIndexByte(impls[0], '.')
	if i < 0 {
		return nil
	}
	for _, hm := range handlerMethods {
		if m := findMethodByName(route.Metadata, impls[0][:i], impls[0][i+1:], hm); m != nil {
			return &handlerDeclInfo{comments: m.Comments, returns: m.Returns}
		}
	}
	return nil
}

// valueTypeKey returns the fully-qualified type key ("net/http.Handler") of the
// handler value named by the rendered argument, or "" when it does not resolve
// to a field whose type is known. Only the field-path form carries an external
// type — a bare type name is by definition declared in the analyzed package.
func valueTypeKey(route *RouteInfo, name string) string {
	i := strings.LastIndexByte(name, '.')
	if i < 0 {
		return ""
	}
	owner, field := name[:i], name[i+1:]
	t := findType(route.Metadata, route.Package, owner)
	if t == nil {
		return ""
	}
	for _, f := range t.Fields {
		if route.Metadata.StringPool.GetString(f.Name) != field {
			continue
		}
		if core := route.Metadata.TypeRefOf(f.Type).Core(); core.IsNamed() && core.Pkg != "" {
			return core.Pkg + "." + core.Name
		}
	}
	return ""
}

// swaggoDoc extracts the operation summary/description from swaggo/swag
// annotations when the doc comment carries them:
//
//	// CreateAccount godoc
//	// @Summary      Create an account
//	// @Description  Registers a new account.
//	// @Router       /accounts [post]
//
// Only @Summary and @Description are consumed; every other annotation line is
// dropped rather than swept into the prose (they are structured directives, not
// description text, and the rest of the pipeline derives those facts from the
// code itself). A line that does not start with '@' continues the annotation
// above it, which is how multi-line descriptions are written.
//
// ok is false when the comment carries no annotations at all, so a plain Go doc
// comment keeps the first-sentence behaviour. When annotations are present but
// name no @Summary, the prose above the first annotation supplies it — that is
// where the conventional "Name godoc" line lives.
func swaggoDoc(text string) (summary, description string, ok bool) {
	var lead, summaryLines, descLines []string
	section := ""
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "@") {
			ok = true
			name := strings.Fields(trimmed)[0]
			rest := strings.TrimSpace(strings.TrimPrefix(trimmed, name))
			switch strings.ToLower(name) {
			case "@summary":
				section = "summary"
				if rest != "" {
					summaryLines = append(summaryLines, rest)
				}
			case "@description":
				section = "description"
				if rest != "" {
					descLines = append(descLines, rest)
				}
			default:
				section = ""
			}
			continue
		}
		if trimmed == "" {
			continue
		}
		switch {
		case section == "summary":
			summaryLines = append(summaryLines, trimmed)
		case section == "description":
			descLines = append(descLines, trimmed)
		case !ok:
			lead = append(lead, trimmed)
		}
	}
	if !ok {
		return "", "", false
	}
	summary = strings.Join(summaryLines, " ")
	description = strings.Join(descLines, "\n")
	if summary == "" && len(lead) > 0 {
		summary, _ = splitSynopsis(strings.Join(lead, "\n"))
	}
	return summary, description, true
}

// splitSynopsis splits a doc comment into its first sentence and the remainder.
// The split is by *sentence*, not by line: real doc comments wrap, so taking the
// first line truncates mid-sentence ("…origin publisher (admin-only). PUT").
//
// Synopsis rewrites the text as well as collapsing whitespace — Go doc markup
// turns “quoted” into curly quotes — so the synopsis is not a literal prefix
// of the comment and the remainder cannot be recovered by comparing the two
// character by character (that silently dropped the description whenever a
// rewrite occurred). Those rewrites preserve *word count*, so the split instead
// consumes that many whitespace-separated words from the original, which keeps
// the description's own formatting intact.
func splitSynopsis(text string) (summary, description string) {
	// The package-level godoc.Synopsis is deprecated; the method form on an empty
	// Package is the supported equivalent and needs no loaded package.
	summary = new(godoc.Package).Synopsis(text)
	if summary == "" {
		return "", ""
	}
	i := 0
	for n := len(strings.Fields(summary)); n > 0; n-- {
		for i < len(text) && isSpaceByte(text[i]) {
			i++
		}
		if i >= len(text) {
			break
		}
		for i < len(text) && !isSpaceByte(text[i]) {
			i++
		}
	}
	return summary, strings.TrimSpace(text[i:])
}

func isSpaceByte(b byte) bool { return b == ' ' || b == '\t' || b == '\n' || b == '\r' }

// handlerDoc resolves the handler's Go doc comment into an operation summary
// and description, per the common Go→OpenAPI convention (issue #168): swaggo
// annotations win when present, otherwise the first sentence is the summary and
// the remainder the description. Returns empty strings when the handler is
// anonymous or undocumented — callers keep whatever summary/description they
// already had.
func handlerDoc(route *RouteInfo, handlerMethods ...string) (summary, description string) {
	return docSummary(handlerComments(route, handlerMethods...))
}

// docSummary splits a resolved handler doc comment into summary and
// description, as handlerDoc documents.
func docSummary(doc string) (summary, description string) {
	if doc == "" {
		return "", ""
	}
	if s, d, ok := swaggoDoc(doc); ok {
		return s, d
	}
	if summary, description = splitSynopsis(doc); summary != "" {
		return summary, description
	}
	return doc, ""
}

// ValidationConstraints represents validation constraints extracted from struct tags
type ValidationConstraints struct {
	MinLength *int
	MaxLength *int
	Min       *float64
	Max       *float64
	// Gte and Lte hold the `gte`/`lte` rules, which count the elements of a
	// slice or map as `min`/`max` do. Only those containers read them.
	Gte *int
	Lte *int
	// Dive holds the constraints that follow a `dive` token in a validator tag;
	// they apply to the ELEMENTS of a slice/map rather than the container
	// (issue #165). Nil when the tag has no `dive`.
	Dive *ValidationConstraints

	Format  string
	Pattern string
	Enum    []interface{}

	Required bool
}

// validatorRules gathers the validator rules a field declares under `validate`
// and under each extra key, as one rule string. Each key's rules are split on
// `dive` before they are joined: concatenated whole, a second key's container
// rules would follow the first key's `dive` and be read as element rules —
// `validate:"dive,min=1" binding:"required"` would lose `required`.
func validatorRules(tag string, keys []string) (string, bool) {
	st := reflect.StructTag(tag)
	var container, elems []string
	found := false
	for _, key := range appendUniqueStrings([]string{"validate"}, keys...) {
		rules, ok := st.Lookup(key)
		if key == "" || !ok {
			continue
		}
		found = true
		before, after, dive := splitOnDive(rules)
		if before = strings.Trim(before, ", "); before != "" {
			container = append(container, before)
		}
		if after = strings.Trim(after, ", "); dive && after != "" {
			elems = append(elems, after)
		}
	}
	rules := strings.Join(container, ",")
	if len(elems) > 0 {
		rules += ",dive," + strings.Join(elems, ",")
	}
	return rules, found
}

// validateTagsOf is the framework's extra validator keys, or none without a
// config.
func validateTagsOf(cfg *APISpecConfig) []string {
	if cfg == nil {
		return nil
	}
	return cfg.Framework.ValidateTags
}

// splitOnDive splits a go-playground/validator rule string on the first `dive`
// token (comma-delimited). Rules before `dive` constrain the container; rules
// after constrain each element. found is false when there is no `dive`.
func splitOnDive(validateTag string) (before, after string, found bool) {
	parts := strings.Split(validateTag, ",")
	for i, p := range parts {
		if strings.TrimSpace(p) == "dive" {
			return strings.Join(parts[:i], ","), strings.Join(parts[i+1:], ","), true
		}
	}
	return validateTag, "", false
}

// dropKeyRules removes what stands between `keys` and `endkeys` after a map's
// `dive`: those rules constrain the map's keys, not its values (issue #979).
func dropKeyRules(rules string) string {
	var kept []string
	inKeys := false
	for _, rule := range strings.Split(rules, ",") {
		switch strings.TrimSpace(rule) {
		case "keys":
			inKeys = true
		case "endkeys":
			inKeys = false
		default:
			if !inKeys {
				kept = append(kept, rule)
			}
		}
	}
	return strings.Join(kept, ",")
}

// extractValidationConstraints extracts validation constraints from struct
// tags: the standard `validate` key plus any key the framework validates with
// (gin's `binding`, FrameworkConfig.ValidateTags).
func extractValidationConstraints(tag string, keys ...string) *ValidationConstraints {
	if tag == "" {
		return nil
	}

	constraints := &ValidationConstraints{}

	// Parse validate tag (common validation libraries like go-playground/validator).
	// Only the validate key's own value: reading on to the end of the tag
	// took every key after it as rules, so `validate:"required" json:"date"`
	// gained a date pattern from the json NAME.
	if validateTag, ok := validatorRules(tag, keys); ok {
		// Peel off post-`dive` rules: they constrain slice/map elements, not
		// the container, so parse them separately into constraints.Dive
		// (issue #165). The container rules (before `dive`) fall through to
		// the loop below.
		if before, after, found := splitOnDive(validateTag); found {
			validateTag = before
			if trimmed := strings.Trim(dropKeyRules(after), ", "); trimmed != "" {
				constraints.Dive = extractValidationConstraints(`validate:"` + trimmed + `"`)
			}
		}

		// Parse common validation rules - improved regex to handle various formats
		// Matches: required, email, min=5, max=10, len=8, regexp=^[a-z]{2,3}$, oneof=val1 val2, etc.
		// This regex captures validation rules more accurately:
		// - Simple rules: required, email, url, etc.
		// - Rules with values: min=5, max=10, len=8
		// - Rules with complex values: regexp=^[a-z]{2,3}$, oneof=val1 val2 val3
		rules := mustCachedRegex(`([a-zA-Z_][a-zA-Z0-9_]*(?:=(?:[^,{}]|{[^}]*})*)?)`).FindAllStringSubmatch(validateTag, -1)
		for _, ruleSet := range rules {
			rule := strings.TrimSpace(ruleSet[1])
			if rule == "required" {
				constraints.Required = true
			} else if strings.HasPrefix(rule, "min=") {
				if val, err := strconv.Atoi(strings.TrimPrefix(rule, "min=")); err == nil {
					// For numeric validation, use Min instead of MinLength
					constraints.Min = &[]float64{float64(val)}[0]
				}
			} else if strings.HasPrefix(rule, "max=") {
				if val, err := strconv.Atoi(strings.TrimPrefix(rule, "max=")); err == nil {
					// For numeric validation, use Max instead of MaxLength
					constraints.Max = &[]float64{float64(val)}[0]
				}
			} else if strings.HasPrefix(rule, "gte=") {
				if val, err := strconv.Atoi(strings.TrimPrefix(rule, "gte=")); err == nil {
					constraints.Gte = &val
				}
			} else if strings.HasPrefix(rule, "lte=") {
				if val, err := strconv.Atoi(strings.TrimPrefix(rule, "lte=")); err == nil {
					constraints.Lte = &val
				}
			} else if strings.HasPrefix(rule, "len=") {
				// Length validation for strings, arrays, slices
				if val, err := strconv.Atoi(strings.TrimPrefix(rule, "len=")); err == nil {
					constraints.MinLength = &val
					constraints.MaxLength = &val
				}
			} else if strings.HasPrefix(rule, "minlen=") {
				// Minimum length for strings, arrays, slices
				if val, err := strconv.Atoi(strings.TrimPrefix(rule, "minlen=")); err == nil {
					constraints.MinLength = &val
				}
			} else if strings.HasPrefix(rule, "maxlen=") {
				// Maximum length for strings, arrays, slices
				if val, err := strconv.Atoi(strings.TrimPrefix(rule, "maxlen=")); err == nil {
					constraints.MaxLength = &val
				}
			} else if strings.HasPrefix(rule, "regexp=") {
				constraints.Pattern = strings.TrimPrefix(rule, "regexp=")
			} else if strings.HasPrefix(rule, "oneof=") {
				// One of validation - creates enum values
				enumPart := strings.TrimPrefix(rule, "oneof=")
				enumValues := strings.Split(enumPart, " ")
				for _, val := range enumValues {
					constraints.Enum = append(constraints.Enum, strings.TrimSpace(val))
				}
			} else if rule == "email" {
				// Email validation - set pattern
				constraints.Format = `email`
			} else if rule == "url" {
				// URL validation - set pattern
				constraints.Format = `uri`
			} else if rule == "uuid" {
				// UUID validation - set pattern
				constraints.Format = `uuid`
			} else if rule == "alpha" {
				// Alphabetic characters only
				constraints.Pattern = `^[a-zA-Z]+$`
			} else if rule == "alphanum" {
				// Alphanumeric characters only
				constraints.Pattern = `^[a-zA-Z0-9]+$`
			} else if rule == "numeric" {
				// Numeric characters only
				constraints.Pattern = `^[0-9]+$`
			} else if rule == "alphaunicode" {
				// Unicode alphabetic characters only
				constraints.Pattern = `^\p{L}+$`
			} else if rule == "alphanumunicode" {
				// Unicode alphanumeric characters only
				constraints.Pattern = `^[\p{L}\p{N}]+$`
			} else if rule == "hexadecimal" {
				// Hexadecimal characters only
				constraints.Pattern = `^[0-9a-fA-F]+$`
			} else if rule == "hexcolor" {
				// Hex color validation
				constraints.Pattern = `^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6})$`
			} else if rule == "rgb" {
				// RGB color validation
				constraints.Pattern = `^rgb\(\s*([0-9]{1,3})\s*,\s*([0-9]{1,3})\s*,\s*([0-9]{1,3})\s*\)$`
			} else if rule == "rgba" {
				// RGBA color validation
				constraints.Pattern = `^rgba\(\s*([0-9]{1,3})\s*,\s*([0-9]{1,3})\s*,\s*([0-9]{1,3})\s*,\s*([0-9]*(?:\.[0-9]+)?)\s*\)$`
			} else if rule == "hsl" {
				// HSL color validation
				constraints.Pattern = `^hsl\(\s*([0-9]{1,3})\s*,\s*([0-9]{1,3})%\s*,\s*([0-9]{1,3})%\s*\)$`
			} else if rule == "hsla" {
				// HSLA color validation
				constraints.Pattern = `^hsla\(\s*([0-9]{1,3})\s*,\s*([0-9]{1,3})%\s*,\s*([0-9]{1,3})%\s*,\s*([0-9]*(?:\.[0-9]+)?)\s*\)$`
			} else if rule == "json" {
				// JSON validation - basic pattern
				constraints.Pattern = `^[\s\S]*$` // JSON is complex, this is a basic check
			} else if rule == "base64" {
				// Base64 validation
				constraints.Pattern = `^[A-Za-z0-9+/]*={0,2}$`
			} else if rule == "base64url" {
				// Base64URL validation
				constraints.Pattern = `^[A-Za-z0-9_-]*$`
			} else if rule == "datetime" {
				// DateTime validation (RFC3339)
				constraints.Pattern = `^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?(Z|[+-]\d{2}:\d{2})$`
			} else if rule == "date" {
				// Date validation (YYYY-MM-DD)
				constraints.Pattern = `^\d{4}-\d{2}-\d{2}$`
			} else if rule == "time" {
				// Time validation (HH:MM:SS)
				constraints.Pattern = `^\d{2}:\d{2}:\d{2}$`
			} else if rule == "ip" {
				// IP address validation
				constraints.Pattern = `^(?:(?:25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)\.){3}(?:25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)$`
			} else if rule == "ipv4" {
				// IPv4 address validation
				constraints.Pattern = `^(?:(?:25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)\.){3}(?:25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)$`
			} else if rule == "ipv6" {
				// IPv6 address validation
				constraints.Pattern = `^(?:[0-9a-fA-F]{1,4}:){7}[0-9a-fA-F]{1,4}$`
			} else if rule == "cidr" {
				// CIDR validation
				constraints.Pattern = `^(?:(?:25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)\.){3}(?:25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)\/(?:[0-9]|[1-2][0-9]|3[0-2])$`
			} else if rule == "cidrv4" {
				// CIDRv4 validation
				constraints.Pattern = `^(?:(?:25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)\.){3}(?:25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)\/(?:[0-9]|[1-2][0-9]|3[0-2])$`
			} else if rule == "cidrv6" {
				// CIDRv6 validation
				constraints.Pattern = `^(?:[0-9a-fA-F]{1,4}:){7}[0-9a-fA-F]{1,4}\/(?:[0-9]|[1-9][0-9]|1[0-2][0-8])$`
			} else if rule == "tcp_addr" {
				// TCP address validation
				constraints.Pattern = `^[a-zA-Z0-9.-]+:\d+$`
			} else if rule == "tcp4_addr" {
				// TCP4 address validation
				constraints.Pattern = `^(?:(?:25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)\.){3}(?:25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?):\d+$`
			} else if rule == "tcp6_addr" {
				// TCP6 address validation
				constraints.Pattern = `^\[(?:[0-9a-fA-F]{1,4}:){7}[0-9a-fA-F]{1,4}\]:\d+$`
			} else if rule == "udp_addr" {
				// UDP address validation
				constraints.Pattern = `^[a-zA-Z0-9.-]+:\d+$`
			} else if rule == "udp4_addr" {
				// UDP4 address validation
				constraints.Pattern = `^(?:(?:25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)\.){3}(?:25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?):\d+$`
			} else if rule == "udp6_addr" {
				// UDP6 address validation
				constraints.Pattern = `^\[(?:[0-9a-fA-F]{1,4}:){7}[0-9a-fA-F]{1,4}\]:\d+$`
			} else if rule == "unix_addr" {
				// Unix address validation
				constraints.Pattern = `^[a-zA-Z0-9._/-]+$`
			} else if rule == "mac" {
				// MAC address validation
				constraints.Pattern = `^([0-9A-Fa-f]{2}[:-]){5}([0-9A-Fa-f]{2})$`
			} else if rule == "hostname" {
				// Hostname validation
				constraints.Pattern = `^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(\.[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)*$`
			} else if rule == "fqdn" {
				// FQDN validation
				constraints.Pattern = `^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(\.[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)*\.$`
			} else if rule == "isbn" {
				// ISBN validation
				constraints.Pattern = `^(?:ISBN(?:-1[03])?:? )?(?=[0-9X]{10}$|(?=(?:[0-9]+[- ]){3})[- 0-9X]{13}$|97[89][0-9]{10}$|(?=(?:[0-9]+[- ]){4})[- 0-9]{17}$)(?:97[89][- ]?)?[0-9]{1,5}[- ]?[0-9]+[- ]?[0-9]+[- ]?[0-9X]$`
			} else if rule == "isbn10" {
				// ISBN-10 validation
				constraints.Pattern = `^(?:ISBN(?:-10)?:? )?(?=[0-9X]{10}$|(?=(?:[0-9]+[- ]){3})[- 0-9X]{13}$)[0-9]{1,5}[- ]?[0-9]+[- ]?[0-9]+[- ]?[0-9X]$`
			} else if rule == "isbn13" {
				// ISBN-13 validation
				constraints.Pattern = `^(?:ISBN(?:-13)?:? )?(?=[0-9]{13}$|(?=(?:[0-9]+[- ]){4})[- 0-9]{17}$)97[89][- ]?[0-9]{1,5}[- ]?[0-9]+[- ]?[0-9]+[- ]?[0-9]$`
			} else if rule == "issn" {
				// ISSN validation
				constraints.Pattern = `^[0-9]{4}-[0-9]{3}[0-9X]$`
			} else if rule == "uuid3" {
				// UUID v3 validation
				constraints.Pattern = `^[0-9a-f]{8}-[0-9a-f]{4}-3[0-9a-f]{3}-[0-9a-f]{4}-[0-9a-f]{12}$`
			} else if rule == "uuid4" {
				// UUID v4 validation
				constraints.Pattern = `^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`
			} else if rule == "uuid5" {
				// UUID v5 validation
				constraints.Pattern = `^[0-9a-f]{8}-[0-9a-f]{4}-5[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`
			} else if rule == "ulid" {
				// ULID validation
				constraints.Pattern = `^[0-9A-HJKMNP-TV-Z]{26}$`
			} else if rule == "ascii" {
				// ASCII validation
				constraints.Pattern = `^[\x00-\x7F]*$`
			} else if rule == "printascii" {
				// Printable ASCII validation
				constraints.Pattern = `^[\x20-\x7E]*$`
			} else if rule == "multibyte" {
				// Multibyte validation
				constraints.Pattern = `^[\x00-\x7F]*$`
			} else if rule == "datauri" {
				// Data URI validation
				constraints.Pattern = `^data:([a-z]+\/[a-z0-9\-\+]+(;[a-z0-9\-\+]+\=[a-z0-9\-\+]+)?)?(;base64)?,([a-z0-9\!\$\&\'\(\)\*\+\,\;\=\-\.\_\~\:\@\/\?\%\s]*)$`
			} else if rule == "latitude" {
				// Latitude validation
				constraints.Pattern = `^[-+]?([1-8]?\d(\.\d+)?|90(\.0+)?)$`
			} else if rule == "longitude" {
				// Longitude validation
				constraints.Pattern = `^[-+]?(180(\.0+)?|((1[0-7]\d)|([1-9]?\d))(\.\d+)?)$`
			} else if rule == "ssn" {
				// SSN validation
				constraints.Pattern = `^\d{3}-?\d{2}-?\d{4}$`
			} else if rule == "credit_card" {
				// Credit card validation
				constraints.Pattern = `^(?:4[0-9]{12}(?:[0-9]{3})?|5[1-5][0-9]{14}|3[47][0-9]{13}|3[0-9]{13}|6(?:011|5[0-9]{2})[0-9]{12})$`
			} else if rule == "mongodb" {
				// MongoDB ObjectID validation
				constraints.Pattern = `^[0-9a-fA-F]{24}$`
			} else if rule == "cron" {
				// Cron expression validation
				constraints.Pattern = `^(\*|([0-5]?\d)) (\*|([01]?\d|2[0-3])) (\*|([012]?\d|3[01])) (\*|([0]?\d|1[0-2])) (\*|([0-6]))$`
			}
		}
	}

	// Custom constraint keys, each read as its own key with its whole value.
	// A substring search matched the key inside another tag's value —
	// `example:"min:5"` set a minimum — and cut the value at the first space,
	// so `regexp:"^a b$"` became `^a` (CodeRabbit on #601).
	st := reflect.StructTag(tag)
	if value, ok := st.Lookup("min"); ok {
		if val, err := strconv.ParseFloat(value, 64); err == nil {
			constraints.Min = &val
		}
	}
	if value, ok := st.Lookup("max"); ok {
		if val, err := strconv.ParseFloat(value, 64); err == nil {
			constraints.Max = &val
		}
	}
	if value, ok := st.Lookup("regexp"); ok {
		constraints.Pattern = value
	}
	if value, ok := st.Lookup("enum"); ok {
		for _, val := range strings.Split(value, ",") {
			constraints.Enum = append(constraints.Enum, strings.TrimSpace(val))
		}
	}

	// Check if any constraints were found. Format counts: a tag like
	// validate:"email" sets only Format, and dropping it here silently lost
	// the format from the schema.
	if constraints.MinLength == nil && constraints.MaxLength == nil &&
		constraints.Min == nil && constraints.Max == nil &&
		constraints.Gte == nil && constraints.Lte == nil &&
		constraints.Pattern == "" && constraints.Format == "" &&
		!constraints.Required && len(constraints.Enum) == 0 &&
		constraints.Dive == nil {
		return nil
	}

	return constraints
}

// elementCounts is how many elements the rules allow a slice or map to hold,
// nil for no limit. Explicit length rules win over `min`/`max`, which win over
// `gte`/`lte`. A count is never negative, and a keyword that says so makes the
// schema invalid, so a negative limit is none.
func (c *ValidationConstraints) elementCounts() (minCount, maxCount *int) {
	switch {
	case c.MinLength != nil:
		minCount = intBound(*c.MinLength)
	case c.Min != nil:
		minCount = intBound(int(*c.Min))
	case c.Gte != nil:
		minCount = intBound(*c.Gte)
	}
	switch {
	case c.MaxLength != nil:
		maxCount = intBound(*c.MaxLength)
	case c.Max != nil:
		maxCount = intBound(int(*c.Max))
	case c.Lte != nil:
		maxCount = intBound(*c.Lte)
	}
	if minCount != nil && *minCount < 0 {
		minCount = nil
	}
	if maxCount != nil && *maxCount < 0 {
		maxCount = nil
	}
	return minCount, maxCount
}

func declaresSlice(meta *metadata.Metadata, name string) bool {
	decl := findTypesInMetadata(meta, name)[name]
	if decl == nil {
		return false
	}
	ref := meta.TypeRefOf(decl.Target)
	return ref != nil && ref.Kind == typemodel.KindSlice
}

// limitReference puts a field's own element limits beside a $ref to a named
// slice, array or map (issue #974). The component is shared with every other
// field of the type, so the limits wrap the reference instead:
// `allOf: [$ref]` with `maxItems` next to it. It returns ref itself when the
// rules set no such limit, or when target, the component, is something else.
func limitReference(ref, target *Schema, constraints *ValidationConstraints, component func(ref string) *Schema) *Schema {
	if target == nil {
		return ref
	}
	scratch := &Schema{Type: target.Type, Items: target.Items, AdditionalProperties: target.AdditionalProperties}
	applyConstraints(scratch, constraints, component)
	limited := &Schema{
		MinItems:      scratch.MinItems,
		MaxItems:      scratch.MaxItems,
		MinProperties: scratch.MinProperties,
		MaxProperties: scratch.MaxProperties,
	}
	// Rules after `dive` land on a copy of the items or values, kept when they
	// say more than the component already does.
	if constraints.Dive != nil {
		if !reflect.DeepEqual(scratch.Items, target.Items) {
			limited.Items = scratch.Items
		}
		if !reflect.DeepEqual(scratch.AdditionalProperties, target.AdditionalProperties) {
			limited.AdditionalProperties = scratch.AdditionalProperties
		}
	}
	if reflect.DeepEqual(limited, &Schema{}) {
		return ref
	}
	limited.AllOf = []*Schema{ref}
	return limited
}

// schemaOfReference returns the schema among schemas, keyed by Go type, that ref
// points to, or nil. Two spellings of a type can share a component name, so the
// first key in order decides.
func schemaOfReference(schemas map[string]*Schema, ref string) *Schema {
	var found string
	for goType, schema := range schemas {
		if schema != nil && (found == "" || goType < found) && addRefSchemaForType(goType).Ref == ref {
			found = goType
		}
	}
	return schemas[found]
}

// constrainElement applies the rules after `dive` to a copy of a list's items or
// a map's values, which may be shared. An element of a named list or map is a
// $ref, so its limits go beside it, as a field's own do (issue #992).
func constrainElement(elem *Schema, constraints *ValidationConstraints, component func(ref string) *Schema) *Schema {
	elem = cloneSchema(elem)
	applyConstraints(elem, constraints, component)
	if elem.Ref != "" && component != nil {
		return limitReference(elem, component(elem.Ref), constraints, component)
	}
	return elem
}

// applyValidationConstraints applies validation constraints to an OpenAPI schema
func applyValidationConstraints(schema *Schema, constraints *ValidationConstraints) {
	applyConstraints(schema, constraints, nil)
}

// applyConstraints is applyValidationConstraints for a schema whose elements may
// be references: component returns what one points to, and may be nil.
func applyConstraints(schema *Schema, constraints *ValidationConstraints, component func(ref string) *Schema) {
	if schema == nil || constraints == nil {
		return
	}

	// Apply string length constraints (only for string types). In
	// go-playground/validator, `min`/`max` on a string constrain its LENGTH, not
	// a numeric value — so route Min/Max here to minLength/maxLength (issue
	// #167). Explicit len/minlen/maxlen (MinLength/MaxLength) take precedence.
	if schema.Type == "string" {
		if constraints.MinLength != nil {
			schema.MinLength = intBound(*constraints.MinLength)
		} else if constraints.Min != nil {
			schema.MinLength = intBound(int(*constraints.Min))
		}
		if constraints.MaxLength != nil {
			schema.MaxLength = intBound(*constraints.MaxLength)
		} else if constraints.Max != nil {
			schema.MaxLength = intBound(int(*constraints.Max))
		}
	}

	// Apply numeric constraints (for integer and number types)
	if schema.Type == "integer" || schema.Type == "number" {
		if constraints.Min != nil {
			schema.Minimum = floatBound(*constraints.Min)
		}
		if constraints.Max != nil {
			schema.Maximum = floatBound(*constraints.Max)
		}
		// Also check min/max from validate tags for numeric types
		if constraints.MinLength != nil && schema.Type == "integer" {
			schema.Minimum = floatBound(float64(*constraints.MinLength))
		}
		if constraints.MaxLength != nil && schema.Type == "integer" {
			schema.Maximum = floatBound(float64(*constraints.MaxLength))
		}
	}

	minCount, maxCount := constraints.elementCounts()

	// Apply item-count constraints (for array types). `min`/`max` (and
	// len/minlen/maxlen, gte/lte) on a slice constrain the number of ELEMENTS —
	// map them to minItems/maxItems (issues #167, #973).
	// The size of a `[2]string` is already there, and it wins.
	if schema.Type == "array" {
		if minCount != nil && schema.MinItems == nil {
			schema.MinItems = minCount
		}
		if maxCount != nil && schema.MaxItems == nil {
			schema.MaxItems = maxCount
		}
		// Post-`dive` constraints apply to each element (issue #165).
		if constraints.Dive != nil && schema.Items != nil {
			schema.Items = constrainElement(schema.Items, constraints.Dive, component)
		}
	}

	// The same rules on a map constrain the number of entries (issue #973). An
	// inline struct is an object too, without additionalProperties.
	if schema.Type == "object" && schema.AdditionalProperties != nil {
		if minCount != nil {
			schema.MinProperties = minCount
		}
		if maxCount != nil {
			schema.MaxProperties = maxCount
		}
		// Rules after `dive` constrain each value, as a list's items.
		if constraints.Dive != nil {
			schema.AdditionalProperties = constrainElement(schema.AdditionalProperties, constraints.Dive, component)
		}
	}

	// Apply pattern constraint
	if constraints.Pattern != "" {
		schema.Pattern = constraints.Pattern
	}

	// Apply format constraint
	if constraints.Format != "" {
		schema.Format = constraints.Format
	}

	// An enum on the field does not belong to a shared item or value schema.
	if len(constraints.Enum) > 0 {
		switch schema.Type {
		case "array":
			if schema.Items != nil {
				schema.Items = cloneSchema(schema.Items)
				schema.Items.Enum = constraints.Enum
			}
		case "object":
			if schema.AdditionalProperties != nil {
				schema.AdditionalProperties = cloneSchema(schema.AdditionalProperties)
				schema.AdditionalProperties.Enum = constraints.Enum
			}
		default:
			schema.Enum = constraints.Enum
		}
	}
}

// setElementEnum puts the constants of a named type on the schema of that type,
// which is the innermost element of s: on the array of a map[string][]Status they
// would say that no array is valid.
func setElementEnum(s *Schema, values []interface{}) {
	for s != nil {
		switch s.Type {
		case "array":
			s = s.Items
		case "object":
			s = s.AdditionalProperties
		default:
			// A []Octet is one base64 string, which none of the numbers match.
			if len(s.Enum) == 0 && s.Format != "byte" {
				s.Enum = values
			}
			return
		}
	}
}

// detectEnumFromConstants detects if a type has associated constants that form an enum
// This is a generic implementation using enhanced metadata with types.Info
//
// The package's constants come from a per-run index and the answer is memoized
// per (package, type) — see enumCache. The returned slice is the caller's own.
func detectEnumFromConstants(goType string, pkgName string, meta *metadata.Metadata) []interface{} {
	if meta == nil {
		return nil
	}

	var goTypePkgName string

	if core := typemodel.Parse(goType).Core(); core != nil && core.Pkg != "" {
		goTypePkgName = core.Pkg
		goType = core.Name
	}

	targetPkgName := pkgName
	if goTypePkgName != "" {
		targetPkgName = goTypePkgName
	}

	pkg, exist := meta.Packages[targetPkgName]
	if !exist {
		return nil
	}

	cache := enumCacheOf(meta)
	cache.mu.Lock()
	defer cache.mu.Unlock()

	idx := cache.packageIndex(meta, targetPkgName, pkg)
	values, ok := idx.results[goType]
	if !ok {
		values = idx.enumFor(goType, meta)
		idx.results[goType] = values
	}
	// A copy, because the memo is shared and a schema owns its Enum.
	return slices.Clone(values)
}

// enumFor collects goType's enum from the package's indexed constants.
func (idx *pkgConstIndex) enumFor(goType string, meta *metadata.Metadata) []interface{} {
	// typeMatches depends only on the two type names, and a package declares far
	// fewer types than constants, so each distinct name is matched once.
	matched := make(map[string]bool)
	matches := func(constType string) bool {
		m, ok := matched[constType]
		if !ok {
			m = typeMatches(constType, goType, meta)
			matched[constType] = m
		}
		return m
	}
	// Whether a block holds a constant that declares goType — asked for every
	// untyped member of the block, answered once per block.
	blockTyped := make(map[int]bool)
	inTypedBlock := func(block int) bool {
		typed, ok := blockTyped[block]
		if !ok {
			typed = slices.ContainsFunc(idx.blockTypes[block], matches)
			blockTyped[block] = typed
		}
		return typed
	}

	// Group constants by their resolved type and group index
	constantGroups := make(map[string]map[int][]EnumConstant)

	// The index lists constants in sorted file order, then sorted name order: a
	// group index recurs across files, and map order must never reach the
	// output (golden rule #1).
	for _, c := range idx.consts {
		// For enum detection, we want to match against the declared type, not the underlying type
		// Use the declared type if available, otherwise fall back to resolved type
		targetType := c.declared
		if targetType == "" {
			targetType = c.resolved
		}

		// Check if this constant's type matches our target enum type
		// For iota constants, we also need to check if they're in the same group as a typed constant
		sameGroupAsTyped := c.declared == "" && inTypedBlock(c.block)
		if !sameGroupAsTyped && !matches(targetType) {
			continue
		}

		// Key on the type the constant BELONGS to, not on what its
		// own declaration happens to say. Only the first member of
		// an iota block carries the type (`Low Priority = iota`,
		// then Medium, High, Critical); keying those by their
		// resolved `int` split one enum across two keys, which cost
		// `Priority` the value 0 — the typed member sat alone in its
		// own group and lost the "biggest group" contest.
		groupType := targetType
		if sameGroupAsTyped {
			groupType = goType
		}

		if constantGroups[groupType] == nil {
			constantGroups[groupType] = make(map[int][]EnumConstant)
		}

		constantGroups[groupType][c.group] = append(
			constantGroups[groupType][c.group],
			EnumConstant{
				Name:     c.name,
				Type:     c.declared,
				Resolved: c.resolved,
				Value:    c.value,
				Group:    c.group,
			},
		)
	}

	// One declared type, or none. Constants of two different declared types are
	// not interchangeable, so if more than one type still qualifies here the
	// values cannot be attributed and no enum is honest — documenting one of them
	// would validate clients against the wrong value set (golden rule #7, issue
	// #229). This happens when the target is reachable through several alias
	// names; it is rare, and guessing was what produced a different enum per run.
	if len(constantGroups) > 1 {
		return nil
	}

	// EVERY group of that type, not the biggest one.
	//
	// A `const (...)` block is a way of arranging source, not a statement about
	// membership: any enum with more than a handful of values is written as
	// several blocks grouped by meaning, each under its own comment. Every
	// constant that reached this point declares the target type (typeMatches
	// demands identity, not a shared underlying type — issue #229) or sits in a
	// block with one that does, so all of them belong to it and taking one block
	// is data loss.
	//
	// It was also unstable in the worst way. The winner was the largest block with
	// ties going to the earliest, so ADDING a constant to one block could flip the
	// entire enum to a different block's values: a real 30-value type documented 6
	// creation triggers until two constants were appended to a tied block, after
	// which it documented 8 terminal transitions instead and neither set was ever
	// complete. Nothing in the source says which block is authoritative, because
	// none of them is — and the drift arrives with no source change that explains
	// it.
	//
	// Sorted keys throughout, so map order cannot reach the output (golden rule #1).
	var all []EnumConstant
	for _, declaredType := range slices.Sorted(maps.Keys(constantGroups)) {
		groups := constantGroups[declaredType]
		for _, groupIndex := range slices.Sorted(maps.Keys(groups)) {
			all = append(all, groups[groupIndex]...)
		}
	}

	return extractEnumValues(all)
}

// EnumConstant represents a constant that might be part of an enum
type EnumConstant struct {
	Value    interface{}
	Name     string
	Type     string
	Resolved string
	Group    int
}

// extractEnumValues extracts the actual values from enum constants
func extractEnumValues(constants []EnumConstant) []interface{} {
	var values []interface{}

	for _, constant := range constants {
		if constant.Value != nil {
			// Use the computed value from types.Info
			switch v := constant.Value.(type) {
			case *types.Const:
				// Handle types.Const values
				if v.Val() != nil {
					extracted := extractConstantValue(v.Val())
					values = append(values, extracted)
				}
			default:
				// The values are already in their proper form (string, int, etc.)
				// Just extract them using our helper function
				extracted := extractConstantValue(v)
				values = append(values, extracted)
			}
		}
	}

	// Sort the values to ensure consistent order
	sort.Slice(values, func(i, j int) bool {
		// Convert to strings for comparison
		valI := fmt.Sprintf("%v", values[i])
		valJ := fmt.Sprintf("%v", values[j])
		return valI < valJ
	})

	// OpenAPI requires enum members to be unique, and two constants of one type
	// may legitimately share a value (a renamed member kept as a deprecated
	// alias). Deduplicating after the sort keeps that a documentation detail
	// rather than an invalid schema.
	if len(values) > 1 {
		unique := values[:1]
		for _, v := range values[1:] {
			if fmt.Sprintf("%v", unique[len(unique)-1]) != fmt.Sprintf("%v", v) {
				unique = append(unique, v)
			}
		}
		values = unique
	}

	return values
}

// extractConstantValue extracts the actual value from a constant.Value
func extractConstantValue(val interface{}) interface{} {
	if val == nil {
		return nil
	}

	// A string constant's String() is a display form: it is quoted, keeps Go
	// escape sequences, and is truncated with "..." past about 70 characters.
	// Stripping quotes therefore leaves a truncated value with its leading
	// quote and an escaped value with its backslashes, so take the exact text
	// instead (issue #818). Other kinds keep the parsing below.
	if cv, ok := val.(goconstant.Value); ok && cv.Kind() == goconstant.String {
		return goconstant.StringVal(cv)
	}

	// Try to use the String() method if available to extract the value
	if stringer, ok := val.(interface{ String() string }); ok {
		str := stringer.String()

		// For string constants, remove quotes if they exist
		if len(str) >= 2 && str[0] == '"' && str[len(str)-1] == '"' {
			return str[1 : len(str)-1] // Remove surrounding quotes
		}

		// For numeric constants, try to parse
		if i, err := strconv.ParseInt(str, 10, 64); err == nil {
			return i
		}
		if f, err := strconv.ParseFloat(str, 64); err == nil {
			return f
		}
		if b, err := strconv.ParseBool(str); err == nil {
			return b
		}

		// Return the string representation as fallback
		return str
	}

	// If it's not a stringer, return as-is
	return val
}

// typeMatches checks if a constant type matches the target enum type
func typeMatches(constantType, targetType string, meta *metadata.Metadata) bool {
	// Direct match
	if constantType == targetType {
		return true
	}

	// Handle pointer types
	if strings.HasPrefix(constantType, "*") && constantType[1:] == targetType {
		return true
	}
	if strings.HasPrefix(targetType, "*") && targetType[1:] == constantType {
		return true
	}

	// The constant's declared type may be an alias NAME for the target: a constant
	// declared `Status` belongs to a field whose type resolves to `Status`.
	//
	// What is deliberately NOT accepted is a shared underlying type. `type Status
	// string` and `type ApiFormat = string` both resolve to `string`, but they are
	// different types and their constants are not interchangeable — accepting that
	// made every string-based type in a package a candidate for every other, so a
	// named type was documented with another type's values and the winner was
	// picked by map order (issue #229).
	if resolvedConstType := resolveUnderlyingType(constantType, meta); resolvedConstType != "" {
		if resolvedConstType == targetType {
			return true
		}
	}

	// Handle package-qualified types - extract just the type name
	constTypeParts := strings.Split(constantType, ".")
	targetTypeParts := strings.Split(targetType, ".")

	if len(constTypeParts) > 1 && len(targetTypeParts) > 1 {
		// Both are package-qualified, compare the type names
		constTypeName := constTypeParts[len(constTypeParts)-1]
		targetTypeName := targetTypeParts[len(targetTypeParts)-1]
		return constTypeName == targetTypeName
	} else if len(constTypeParts) > 1 {
		// Constant is package-qualified, target is not
		constTypeName := constTypeParts[len(constTypeParts)-1]
		return constTypeName == targetType
	} else if len(targetTypeParts) > 1 {
		// Target is package-qualified, constant is not
		targetTypeName := targetTypeParts[len(targetTypeParts)-1]
		return constantType == targetTypeName
	}

	return false
}

const mapGoTypeToOpenAPISchemaKey = "mapGoTypeToOpenAPISchema"

// mapGoTypeToOpenAPISchema maps Go types to OpenAPI schemas
func mapGoTypeToOpenAPISchema(usedTypes map[string]*Schema, goType string, meta *metadata.Metadata, cfg *APISpecConfig, visitedTypes map[string]bool) (*Schema, map[string]*Schema) {
	meta.Guard().Check()
	schemas := map[string]*Schema{}
	var schema *Schema

	if visitedTypes == nil {
		visitedTypes = map[string]bool{}
	}

	// Normalise two shapes that are not declarable before anything below reads
	// the string: an untyped constant becomes the type it defaults to, and a
	// mis-qualified container loses the package it was never in. Both otherwise
	// reach the switch below as opaque names and come out as components
	// (issue #326).
	if def, ok := untypedConstantDefault(goType); ok {
		goType = def
	}
	goType = unqualifyContainer(goType)
	goType = canonicalPackageQualifier(goType, meta)

	isPrimitive := metadata.IsPrimitiveType(goType)

	derivedGoType := strings.TrimPrefix(goType, "*")

	// Inline external types (uuid, decimal, …) are leaves with no component,
	// so they are never a real cycle and a $ref to them would dangle. Exclude
	// them from the cycle/recursion guards below so every occurrence inlines.
	inlineExternal := isInlineExternalType(derivedGoType, cfg, meta)

	// Check user typeMapping first, matched by both the full import path and
	// the short pkg-qualified name so a config entry for "uuid.UUID" matches a
	// field typed "github.com/google/uuid.UUID". Primitive-shaped mappings are
	// inlined at every use site and have no component, so they must NOT be
	// marked used — otherwise a second occurrence hits the usedTypes guard and
	// emits a $ref to a component generateSchemas never produces.
	// Checked before the cycle guards: a config mapping is a leaf, not a
	// recursive type, and a mapped named type that appears on two fields must
	// map both times instead of returning a self-$ref on the second (issue #930).
	if template := lookupConfigSchema(cfg, goType); template != nil {
		s := copyConfiguredSchema(template)
		if !isInlineShapedSchema(s) {
			markUsedType(usedTypes, goType, s)
		}
		return s, schemas
	}

	// Structured dispatch on the wrapper constructor: the pointer, fixed-size
	// array, and slice branches below switch on the parsed Kind and recurse on
	// the exact element substring (Raw), replacing the prefix-scanning they
	// used to do.
	// The map branch also accepts a legacy package qualifier.
	goTypeRef := typemodel.Parse(goType)

	// Instantiations with a map argument have historically been inlined.
	// Give them a component if a recursive field needs to refer back to one.
	inlineInstantiation := isNamedInstantiation(goTypeRef) && strings.Contains(goType, "map[")
	visitKey := goType + mapGoTypeToOpenAPISchemaKey
	const recursiveInstantiationKey = "recursiveInstantiation"
	if inlineInstantiation {
		if visitedTypes[visitKey] {
			visitedTypes[goType+recursiveInstantiationKey] = true
			return addRefSchemaForType(goType), schemas
		}
		defer delete(visitedTypes, visitKey)
		defer delete(visitedTypes, goType+recursiveInstantiationKey)
	}

	// Check for cycles using both the original type and the derived type.
	if (visitedTypes[visitKey] || visitedTypes[derivedGoType+mapGoTypeToOpenAPISchemaKey]) && canAddRefSchemaForType(derivedGoType) && !inlineExternal {
		return addRefSchemaForType(goType), schemas
	}
	visitedTypes[visitKey] = true

	// Add recursion guard - if we're already processing this type, return a reference
	if schema, exists := usedTypes[derivedGoType]; exists && schema != nil && canAddRefSchemaForType(derivedGoType) && !inlineExternal {
		return addRefSchemaForType(derivedGoType), schemas
	}

	// Check external types (emitted as named components by generateSchemas).
	if cfg != nil {
		if externalType := lookupExternalType(cfg, goType); externalType != nil {
			schemas[goType] = copyConfiguredSchema(externalType.OpenAPIType)
		}
	}

	// Resolve well-known / marshaler-based external types (uuid.UUID,
	// decimal.Decimal, sql.Null*, …) to a precise schema via the spec-layer
	// registry + metadata facts. Wrapped forms ([]T, *T, map[K]T) are not
	// matched here; they fall through to the pointer/array/map branches below
	// and re-enter this function on the element type, which is matched then.
	if s, extra, ok := resolveExternalType(goType, cfg, meta, usedTypes, visitedTypes); ok {
		maps.Copy(schemas, extra)
		// Only register non-primitive resolutions as used types. Primitive-
		// shaped results (uuid → {string,uuid}, …) are inlined at every use
		// site; marking them would make a second occurrence hit the recursion
		// guard and emit a $ref to a component that is never generated.
		if s != nil && !isInlineShapedSchema(s) {
			markUsedType(usedTypes, goType, s)
		}
		return s, schemas
	}

	// Handle pointer types
	if goTypeRef.Kind == typemodel.KindPointer {
		underlyingType := strings.TrimSpace(goTypeRef.Elem.Raw())
		// For pointer types, we generate the same schema as the underlying type
		// but we could add nullable: true if needed for OpenAPI 3.0+
		schema, newSchemas := mapGoTypeToOpenAPISchema(usedTypes, underlyingType, meta, cfg, visitedTypes)
		maps.Copy(schemas, newSchemas)
		return schema, schemas
	}

	// Handle array types (e.g., [16]byte, [N]string)
	if goTypeRef.Kind == typemodel.KindArray {
		elementType := strings.TrimSpace(goTypeRef.Elem.Raw())
		arraySize := strings.TrimSpace(goTypeRef.Len)

		var resolvedType string
		if resolvedType = resolveUnderlyingType(elementType, meta); resolvedType == "" {
			resolvedType = elementType
		}
		isPrimitiveElement := metadata.IsPrimitiveType(resolvedType)

		// A [N]byte takes the primitive branch: encoding/json writes a []byte as
		// base64, but a fixed-size array of bytes as an array of numbers.

		// For primitive types, create array schema
		if isPrimitiveElement {
			items, newSchemas := mapGoTypeToOpenAPISchema(usedTypes, resolvedType, meta, cfg, visitedTypes)
			maps.Copy(schemas, newSchemas)
			if (resolvedType == "byte" || resolvedType == "uint8") && lookupConfigSchema(cfg, resolvedType) == nil {
				items.Maximum = floatBound(255)
			}
			if !metadata.IsPrimitiveType(elementType) {
				if enumValues := detectEnumFromConstants(elementType, "", meta); len(enumValues) > 0 {
					setElementEnum(items, enumValues)
				}
			}

			schema = &Schema{
				Type:  "array",
				Items: items,
			}
			if size := parseArraySize(arraySize); size != nil {
				schema.MaxItems = intBound(*size)
				schema.MinItems = intBound(*size) // Fixed size array
			}
			return schema, schemas
		}

		// For complex types, check if already exists in usedTypes.
		// Inline external elements are excluded ($ref would dangle).
		if bodySchema, ok := usedTypes[elementType]; ok && !isInlineExternalType(elementType, cfg, meta) {
			if bodySchema == nil {
				var newBodySchemas map[string]*Schema
				bodySchema, newBodySchemas = mapGoTypeToOpenAPISchema(usedTypes, resolvedType, meta, cfg, visitedTypes)
				maps.Copy(schemas, newBodySchemas)
			}
			markUsedType(usedTypes, resolvedType, bodySchema)

			// Create a reference to the existing schema
			schema = &Schema{
				Type:  "array",
				Items: addRefSchemaForType(resolvedType),
			}
			if size := parseArraySize(arraySize); size != nil {
				schema.MaxItems = intBound(*size)
				schema.MinItems = intBound(*size) // Fixed size array
			}
			return schema, schemas
		}

		items, newSchemas := mapGoTypeToOpenAPISchema(usedTypes, resolvedType, meta, cfg, visitedTypes)
		maps.Copy(schemas, newSchemas)

		// Use reference for complex element types in arrays.
		// Skip when items is already a $ref (avoid self-references —
		// see TestSliceOfUnknownExternalType_NoSelfRef) or when items
		// is primitive-shaped (uuid.UUID → {string, format: uuid}
		// shouldn't be promoted to its own component).
		if shouldPromoteToComponent(resolvedType, items) {
			schemas[resolvedType] = items
			items = addRefSchemaForType(resolvedType)
		}

		// Apply enum detection for array elements if the element type is not primitive
		if !metadata.IsPrimitiveType(elementType) && items != nil && len(items.Enum) == 0 {
			// Extract package name for enum detection
			pkgName := ""
			if core := typemodel.Parse(elementType).Core(); core != nil && core.Pkg != "" {
				pkgName = core.Pkg
			}

			// Detect enum values for this element type
			if enumValues := detectEnumFromConstants(elementType, pkgName, meta); len(enumValues) > 0 {
				// Apply enum values to the stored schema if it exists
				if storedSchema, exists := schemas[resolvedType]; exists {
					storedSchema.Enum = enumValues
				} else {
					setElementEnum(items, enumValues)
				}
			}
		}

		schema = &Schema{
			Type:  "array",
			Items: items,
		}
		if size := parseArraySize(arraySize); size != nil {
			schema.MaxItems = intBound(*size)
			schema.MinItems = intBound(*size) // Fixed size array
		}
		return schema, schemas
	}

	// Handle map types
	if strings.Contains(goType, "map[") && !isNamedInstantiation(goTypeRef) {
		startIdx := strings.Index(goType, "map[")
		endIdx := strings.Index(goType, "]")
		var keyType, valueType string
		if goTypeRef.Kind == typemodel.KindMap {
			// A structured key can itself contain brackets, as in Key[T].
			keyType, valueType = goTypeRef.Key.Raw(), goTypeRef.Elem.Raw()
		} else if endIdx > startIdx+4 {
			keyType = goType[startIdx+4 : endIdx]
			valueType = strings.TrimSpace(goType[endIdx+1:])

			// add package name to value type — but only when the value
			// is a project-local named type that needs qualification.
			// Builtins (interface{}, any, string, …) must stay bare:
			// otherwise the recursive call sees e.g.
			// "pkg.interface{}", falls into the unresolved-external
			// branch, and emits a $ref to a component nothing
			// populates (the Redoc "Invalid reference token" error).
			if startIdx > 0 && !metadata.IsPrimitiveType(valueType) {
				valueType = goType[:startIdx] + "." + valueType
			}

			if startIdx > 0 && !metadata.IsPrimitiveType(keyType) && !strings.Contains(keyType, ".") {
				keyType = goType[:startIdx] + "." + keyType
			}
		}
		if keyType != "" {
			if encodesAsObjectKey(keyType, cfg, meta) {
				var resolvedType string
				if resolvedType = resolveUnderlyingType(valueType, meta); resolvedType == "" {
					resolvedType = valueType
				}

				additionalProperties, newSchemas := mapGoTypeToOpenAPISchema(usedTypes, resolvedType, meta, cfg, visitedTypes)
				maps.Copy(schemas, newSchemas)

				// Use reference for complex value types in maps. Skip when
				// inner returned a $ref (avoid self-references) or when
				// the schema is primitive-shaped (keep inline).
				if !metadata.IsPrimitiveType(resolvedType) && shouldPromoteToComponent(resolvedType, additionalProperties) {
					schemas[resolvedType] = additionalProperties
					additionalProperties = addRefSchemaForType(resolvedType)
				}

				// Apply enum detection for map values if the value type is not primitive
				if !metadata.IsPrimitiveType(valueType) && additionalProperties != nil && len(additionalProperties.Enum) == 0 {
					// Extract package name for enum detection
					pkgName := ""
					if core := typemodel.Parse(valueType).Core(); core != nil && core.Pkg != "" {
						pkgName = core.Pkg
					}

					// Detect enum values for this value type
					if enumValues := detectEnumFromConstants(valueType, pkgName, meta); len(enumValues) > 0 {
						// Apply enum values to the stored schema if it exists
						if storedSchema, exists := usedTypes[resolvedType]; exists && storedSchema != nil {
							storedSchema.Enum = enumValues
						} else if storedSchema, exists := schemas[resolvedType]; exists {
							storedSchema.Enum = enumValues
						} else {
							setElementEnum(additionalProperties, enumValues)
						}
					}
				}

				schema = &Schema{
					Type:                 "object",
					AdditionalProperties: additionalProperties,
				}

				return schema, schemas
			}
			// encoding/json refuses any other key, so nothing says what the
			// object would hold.
			schema = &Schema{Type: "object"}

			return schema, schemas
		}
	}

	// Handle slice types
	if goTypeRef.Kind == typemodel.KindSlice {
		elementType := strings.TrimSpace(goTypeRef.Elem.Raw())

		// encoding/json marshals []byte ([]uint8) as a base64 string, not an
		// array of integers — mirror that on the wire shape. (A "[]byte"
		// switch arm existed below but was unreachable: this branch
		// intercepts every slice first.)
		if elementType == "byte" || elementType == "uint8" {
			return &Schema{Type: "string", Format: "byte"}, schemas
		}

		var resolvedType string
		if resolvedType = resolveUnderlyingType(elementType, meta); resolvedType == "" {
			resolvedType = elementType
		}
		isPrimitiveElement := metadata.IsPrimitiveType(resolvedType)

		// Check if the element type already exists in usedTypes. Inline
		// external elements (uuid, decimal, …) are excluded: a $ref to them
		// would dangle since they have no component — fall through to inline.
		if bodySchema, ok := usedTypes[elementType]; !isPrimitiveElement && ok &&
			!isInlineExternalType(elementType, cfg, meta) {
			if bodySchema == nil {
				var newBodySchemas map[string]*Schema

				bodySchema, newBodySchemas = mapGoTypeToOpenAPISchema(usedTypes, resolvedType, meta, cfg, visitedTypes)
				maps.Copy(schemas, newBodySchemas)
			}
			markUsedType(usedTypes, resolvedType, bodySchema)

			// Create a reference to the existing schema
			schema = &Schema{
				Type:  "array",
				Items: addRefSchemaForType(resolvedType),
			}

			return schema, schemas
		}

		items, newSchemas := mapGoTypeToOpenAPISchema(usedTypes, resolvedType, meta, cfg, visitedTypes)
		maps.Copy(schemas, newSchemas)

		// Use reference for complex element types in arrays. Skip when
		// inner returned a $ref (avoid self-references) or when the
		// schema is primitive-shaped (keep inline).
		if !isPrimitiveElement && shouldPromoteToComponent(resolvedType, items) {
			schemas[resolvedType] = items
			items = addRefSchemaForType(resolvedType)
		}

		// Apply enum detection for array elements if the element type is not primitive
		if !metadata.IsPrimitiveType(elementType) && items != nil && len(items.Enum) == 0 {
			// Extract package name for enum detection
			pkgName := ""
			if core := typemodel.Parse(elementType).Core(); core != nil && core.Pkg != "" {
				pkgName = core.Pkg
			}

			// Detect enum values for this element type
			if enumValues := detectEnumFromConstants(elementType, pkgName, meta); len(enumValues) > 0 {
				// Apply enum values to the stored schema if it exists
				if storedSchema, exists := usedTypes[resolvedType]; exists && storedSchema != nil {
					storedSchema.Enum = enumValues
				} else if storedSchema, exists := schemas[resolvedType]; exists {
					storedSchema.Enum = enumValues
				} else {
					setElementEnum(items, enumValues)
				}
			}
		}

		schema = &Schema{
			Type:  "array",
			Items: items,
		}

		return schema, schemas
	}

	// Anonymous struct literal (a "struct{...}" form, possibly with a
	// package path glued on by generateStructSchema). It has no name, so it
	// must be inlined — turning it into a $ref dangles with an invalid
	// braced component name (Redoc "Invalid reference token"). Pointer,
	// slice, array and map wrappers were already peeled above, so what
	// reaches here is the scalar element.
	if isAnonStructLiteral(goType) {
		if s, extra := schemaFromAnonStructLiteral(usedTypes, goType, meta, cfg, visitedTypes); s != nil {
			maps.Copy(schemas, extra)
			return s, schemas
		}
		return &Schema{Type: "object"}, schemas
	}

	// Default mappings
	switch goType {
	case "string":
		return &Schema{Type: "string"}, schemas
	case "int", "int8", "int16", "int32", "int64", "rune",
		"uint", "uint8", "uint16", "uint32", "uint64", "byte",
		"float32", "float64":
		// rune is an alias for int32, so the mapping is exact. Without it the
		// name fell through to the default and produced no schema at all.
		return basicNumberSchema(goType), schemas
	case "bool":
		return &Schema{Type: "boolean"}, schemas
	case "time.Time":
		return &Schema{Type: "string", Format: "date-time"}, schemas
	case "interface{}", "any":
		// Without a concrete type, an empty interface admits every JSON
		// value, including scalars and arrays inside a map (#913).
		return &Schema{}, schemas
	case "struct{}", "error":
		// Keep error mapped explicitly so it never becomes a null property (#395).
		return &Schema{Type: "object"}, schemas
	case "nil":
		// A handler that answers with a literal nil — `ctx.Status(500).JSON(nil)`
		// — sends exactly `null`, and the call site says so. Without this case
		// `nil` falls through to the unmapped-primitive path and comes back as
		// the empty schema, which claims the response may be an object, an
		// array, a string or anything else (issue #404).
		//
		// `type: "null"` is the 3.1 spelling. A 3.0 target has another, which
		// lowerNullTypes writes once the document is finished.
		return &Schema{Type: "null"}, schemas
	default:
		// For custom types, check if it's a struct in metadata
		if meta != nil {
			// Try to find the type in metadata
			typs := findTypesInMetadata(meta, goType)
			for key, typ := range typs {
				if typ != nil {
					// Generate inline schema for the type
					schema, newSchemas := generateSchemaFromType(usedTypes, key, typ, meta, cfg, visitedTypes)
					if schema != nil {
						if canAddRefSchemaForType(key) || visitedTypes[key+recursiveInstantiationKey] {
							schemas[key] = schema
							schema = addRefSchemaForType(key)
						}

						maps.Copy(schemas, newSchemas)
						markUsedType(usedTypes, goType, schema)

						return schema, schemas
					}
				}
			}
		}

		if !isPrimitive && goType != "" {
			// Register a placeholder under the referenced name so we never
			// emit a $ref to a component nothing else will populate.
			// Reached when a type isn't in metadata, isn't in the
			// wellKnownExternalTypes table, isn't in externalTypes, and
			// has no primitive mapping — typical of opaque types from
			// packages that weren't part of the analyzed module.
			derivedKey := strings.TrimPrefix(goType, "*")
			if _, exists := schemas[derivedKey]; !exists {
				schemas[derivedKey] = unresolvedExternalPlaceholder(derivedKey)
			}
			return addRefSchemaForType(goType), schemas
		}

		if goType == "" {
			// No type at all is a different thing from a type that cannot be
			// mapped: there is nothing to describe, and a caller checking for
			// nil is asking exactly that. TestMapGoTypeToOpenAPISchema_EdgeCases
			// pins it.
			return schema, schemas
		}

		// A named primitive with no mapping and no $ref of its own —
		// `complex64`, `complex128`, `nil` — reaches here with nothing
		// resolved. It must still be a schema: this function is called
		// RECURSIVELY for a slice's items, a map's values and a pointer's
		// target, and those callers store what they are given, so a nil here
		// becomes `items: null` or `additionalProperties: null` one level up
		// (issue #395). The empty schema says "any JSON value", which is the
		// honest answer for a type encoding/json cannot marshal at all.
		return schemaOrAny(schema), schemas
	}
}

func canAddRefSchemaForType(key string) bool {
	if metadata.IsPrimitiveType(key) || strings.HasPrefix(key, "[]") || strings.Contains(key, "map[") {
		return false
	}

	// The prefix tests above read the whole key, which a package qualifier
	// defeats: `pkg-->[2]int64` starts with neither "[]" nor "map[". Judge the
	// parsed core instead — a container or an untyped constant has no name to
	// register a component under, whatever it is qualified with (issue #326).
	ref := typemodel.Parse(key)
	if ref.Kind == typemodel.KindArray {
		return false // [2]User: its core is the element, which has a name
	}
	if core := ref.Core(); core != nil {
		if _, untyped := untypedConstantDefault(core.Name); untyped {
			return false
		}
		if isContainerCoreName(core.Name) {
			return false
		}
	}

	// Exclude _nested types from reference schema generation
	if strings.HasSuffix(key, "_nested") {
		return false
	}

	// Anonymous (inline) structs are registered as synthetic *Type
	// entries with a fixed key prefix (see metadata.AnonStructKey).
	// They have no name in Go and so should never become a $ref
	// target — they are inlined at the use site.
	if metadata.IsAnonStructTypeName(key) {
		return false
	}

	// Some anonymous structs reach the spec layer as their raw go/types
	// String() form (e.g. a "[]struct{...}" field type, optionally with a
	// package path glued on). They are nameless too — a $ref would dangle
	// with an invalid braced component name (Redoc "Invalid reference
	// token"). Inline them rather than referencing them.
	if isAnonStructLiteral(key) {
		return false
	}

	// Allow reference schemas for custom types
	return true
}

// isAnonStructLiteral reports whether a Go type string carries an inline
// anonymous-struct literal ("struct{...}"). Such literals arrive as their
// go/types String() form, sometimes with a leading package path glued on by
// generateStructSchema (e.g. "pkg.struct{Field string ...}").
func isAnonStructLiteral(goType string) bool {
	return strings.Contains(goType, "struct{")
}

// schemaFromAnonStructLiteral converts a Go anonymous-struct string into an
// inline object schema, honoring json tags. The body is parsed from the
// "struct{" token (any leading package path is ignored). It does NOT use
// go/parser: go/types renders field types with full import paths (e.g.
// "github.com/google/uuid.UUID"), which are not valid Go expressions, so
// parser.ParseExpr would reject the whole struct and drop every field. Instead
// it splits fields itself and hands each field-type string straight to
// mapGoTypeToOpenAPISchema, which already resolves import-qualified names,
// slices, maps, pointers, and nested anonymous structs.
func schemaFromAnonStructLiteral(usedTypes map[string]*Schema, goType string, meta *metadata.Metadata, cfg *APISpecConfig, visitedTypes map[string]bool) (*Schema, map[string]*Schema) {
	schemas := map[string]*Schema{}

	body, ok := anonStructBody(goType)
	if !ok {
		return nil, schemas
	}

	schema := &Schema{Type: "object"}
	for _, raw := range splitTopLevel(body, ';') {
		name, fieldType, tag, ok := parseAnonField(raw)
		if !ok {
			// Embedded field (no name) — nothing to key a property on, as the
			// named-struct path also skips unnamed members.
			continue
		}
		// Mirror encoding/json: a `json:"-"` tag or an unexported field is
		// never serialized, so it must not appear as a property.
		if jsonFieldOmitted(tag) || !ast.IsExported(name) {
			continue
		}

		fieldSchema, newSchemas := mapGoTypeToOpenAPISchema(usedTypes, fieldType, meta, cfg, visitedTypes)
		maps.Copy(schemas, newSchemas)

		propName := name
		if jsonName := extractJSONName(tag); jsonName != "" {
			propName = jsonName
		}
		if schema.Properties == nil {
			schema.Properties = map[string]*Schema{}
		}
		prop := schemaOrAny(fieldSchema)
		if jsonTagHasStringOption(tag) && jsonStringOptionQuotes(fieldType, "", meta) {
			prop = stringEncodedSchema(prop)
		}
		schema.Properties[propName] = prop
	}
	return schema, schemas
}

// anonStructBody returns the field list inside the first "struct{...}" found in
// s (the text between the braces), tracking brace depth so nested structs don't
// terminate the scan early. ok is false when there is no balanced struct body.
func anonStructBody(s string) (string, bool) {
	idx := strings.Index(s, "struct{")
	if idx < 0 {
		return "", false
	}
	open := idx + len("struct{") - 1 // position of '{'
	depth, inQuote, escaped := 0, false, false
	for i := open; i < len(s); i++ {
		c := s[i]
		if inQuote {
			switch {
			case escaped:
				escaped = false
			case c == '\\':
				escaped = true
			case c == '"':
				inQuote = false
			}
			continue
		}
		switch c {
		case '"':
			inQuote = true
		case '{', '[', '(':
			depth++
		case '}', ']', ')':
			depth--
			if c == '}' && depth == 0 {
				return s[open+1 : i], true
			}
		}
	}
	return "", false
}

// splitTopLevel splits s on sep, but only at bracket depth 0 and never inside a
// double-quoted string (struct tags). This keeps nested "struct{a int; b int}"
// field types and "func(a, b int)" signatures intact.
func splitTopLevel(s string, sep byte) []string {
	var parts []string
	depth, inQuote, escaped, start := 0, false, false, 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inQuote {
			switch {
			case escaped:
				escaped = false
			case c == '\\':
				escaped = true
			case c == '"':
				inQuote = false
			}
			continue
		}
		switch c {
		case '"':
			inQuote = true
		case '{', '[', '(':
			depth++
		case '}', ']', ')':
			depth--
		case sep:
			if depth == 0 {
				parts = append(parts, strings.TrimSpace(s[start:i]))
				start = i + 1
			}
		}
	}
	parts = append(parts, strings.TrimSpace(s[start:]))
	return parts
}

// parseAnonField splits one go/types-rendered struct field ("Name Type" or
// "Name Type \"tag\"", or a bare "Type"/"Type \"tag\"" for embedded fields)
// into its name, type string, and unquoted tag. ok is false for embedded
// fields (no field name).
//
// The struct tag, when present, is a quoted string at brace depth 0 — but the
// field TYPE may itself contain quoted strings (a nested struct's own tags) at
// depth > 0, so the tag is the first quote seen at depth 0, not the first quote
// overall. Once the tag is stripped, the name is the leading identifier up to
// its following space (always at depth 0, since names carry no brackets).
func parseAnonField(field string) (name, fieldType, tag string, ok bool) {
	field = strings.TrimSpace(field)
	if field == "" {
		return "", "", "", false
	}

	depth := 0
	for i := 0; i < len(field); i++ {
		c := field[i]
		switch c {
		case '{', '[', '(':
			depth++
		case '}', ']', ')':
			depth--
		case '"':
			if depth == 0 {
				if unq, err := strconv.Unquote(field[i:]); err == nil {
					tag = unq
				}
				field = strings.TrimSpace(field[:i])
				i = len(field) // done scanning
				continue
			}
			// A quoted string nested inside the type (e.g. a nested struct's
			// tag). Skip to its closing quote so its spaces/braces are ignored.
			for i++; i < len(field); i++ {
				if field[i] == '\\' {
					i++
					continue
				}
				if field[i] == '"' {
					break
				}
			}
		}
	}

	sp := strings.IndexByte(field, ' ')
	if sp < 0 {
		return "", field, tag, false
	}
	return field[:sp], strings.TrimSpace(field[sp+1:]), tag, true
}

// isInlineShapedSchema reports whether a schema should be written at its use
// site rather than named as a component.
//
// Two kinds qualify. A primitive-shaped one (uuid -> {string, uuid}) is small
// enough that a component buys nothing. An UNCONSTRAINED one — no type, no
// members, no items — buys even less: it constrains nothing, so a component
// holding it would have no content at all, and `json.RawMessage` produced
// exactly that (issue #518). A description documents such a schema without
// narrowing it, so it does not make it nameable.
//
// This is the predicate every caller here actually wants; isPrimitiveShapedSchema
// is only its first half.
func isInlineShapedSchema(s *Schema) bool {
	return isPrimitiveShapedSchema(s) || isUnconstrainedSchema(s)
}

// isUnconstrainedSchema reports whether a schema permits any JSON value.
func isUnconstrainedSchema(s *Schema) bool {
	if s == nil || s.Ref != "" {
		return false
	}
	return s.Type == "" && s.Items == nil && s.Not == nil &&
		len(s.Properties) == 0 && len(s.AllOf) == 0 &&
		len(s.OneOf) == 0 && len(s.AnyOf) == 0 &&
		len(s.Enum) == 0 && s.AdditionalProperties == nil
}

// isPrimitiveShapedSchema reports whether a schema carries only scalar/array
// fields (Type/Format/Enum/Min/Max) with no structural members. Prefer
// isInlineShapedSchema unless the primitive half is specifically meant.
func isPrimitiveShapedSchema(s *Schema) bool {
	if s == nil || s.Ref != "" {
		return false
	}
	if len(s.Properties) > 0 || len(s.AllOf) > 0 || len(s.OneOf) > 0 || len(s.AnyOf) > 0 {
		return false
	}
	if s.AdditionalProperties != nil {
		return false
	}
	return s.Type != "" && s.Type != "object"
}

func addRefSchemaForType(goType string) *Schema {
	// For custom types not found in metadata, create a reference
	goType = strings.TrimPrefix(goType, "*")
	return &Schema{Ref: refComponentsSchemasPrefix + schemaComponentNameReplacer.Replace(goType)}
}

// parseArraySize parses the array size from Go array syntax
// Returns the size as an integer, or nil if parsing fails or no size constraint
func parseArraySize(sizeStr string) *int {
	if sizeStr == "" {
		return nil
	}

	// Handle "..." (variable length array)
	if sizeStr == "..." {
		return nil
	}

	// Try to parse as integer
	if size, err := strconv.Atoi(sizeStr); err == nil {
		return &size
	}

	// If it's not a number, return nil (no size constraint)
	return nil
}

// sortedKeys returns a map's keys in sorted order, so iteration that reaches
// the output cannot depend on map order (golden rule #1).
func sortedKeys[V any](m map[string]V) []string {
	if len(m) == 0 {
		return nil
	}
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// requiredFromTags reports whether a field is always on the wire, and therefore
// `required`, according to what encoding/json does with it.
//
// The rule is the encoder's, not a guess about it: a field with no
// `omitempty` and no `omitzero` is written on every encode, whatever its value
// — including a nil pointer, which is written as `null`. Nullability is a
// separate statement about the VALUE and belongs to issue #368; this is only
// about presence.
//
// Two shapes are excluded because the encoder does not guarantee them:
//
//   - a field promoted through an embedded POINTER, which contributes nothing
//     at all when that pointer is nil;
//   - every field of a type that marshals itself, where the field set is not
//     the wire shape to begin with (issue #361).
func requiredFromTags(cfg *APISpecConfig, ef effectiveField, tag string) bool {
	if cfg == nil || !cfg.Schema.RequiredFromJSONTags {
		return false
	}
	if ef.viaPointer {
		return false
	}
	return !jsonTagOmitsEmpty(tag)
}

// jsonTagHasStringOption reports whether a json struct tag carries the
// "string" option.
func jsonTagHasStringOption(tag string) bool {
	return slices.Contains(jsonTagOptions(tag), "string")
}

// stringEncodedSchema returns the schema of a field that encoding/json writes
// as a quoted string because of the json ",string" option. A fresh schema
// keeps the field's own description and deprecation but drops the numeric
// type, format and bounds, which describe the unquoted value. A field that is
// already a plain string stays as it is, enum included.
func stringEncodedSchema(s *Schema) *Schema {
	if s != nil && s.Type == "string" && s.Ref == "" {
		return s
	}
	out := &Schema{Type: "string"}
	if s != nil {
		out.Description, out.Deprecated = s.Description, s.Deprecated
	}
	return out
}

// jsonStringOptionQuotes reports whether encoding/json applies the json
// ",string" option to a field of type fieldType declared in pkgName.
//
// encoding/json follows at most one unnamed pointer, so *T qualifies but **T
// does not, and then quotes only string, integer, float and boolean kinds.
// Named types and aliases are judged by their underlying kind, except a named
// pointer type (type P *int), whose kind is pointer. A type that marshals
// itself through MarshalJSON or MarshalText ignores the option. On a value
// field only a value-receiver method is guaranteed to run, since the field is
// not addressable when the struct is encoded by value; through a pointer
// field a pointer-receiver method runs too.
func jsonStringOptionQuotes(fieldType, pkgName string, meta *metadata.Metadata) bool {
	ref := typemodel.Parse(fieldType)
	if ref == nil {
		return false
	}
	viaPointer := ref.Kind == typemodel.KindPointer
	if viaPointer {
		ref = ref.Elem
	}
	if ref == nil || ref.Kind != typemodel.KindNamed {
		return false
	}
	// checkMarshaler applies to the declared type (and any true alias chain
	// leading to it). Stepping from a defined type to its target (type Count ID)
	// only inspects the underlying kind: a defined type does not inherit methods
	// from its target.
	checkMarshaler := true
	for depth := 0; depth < 16; depth++ {
		if ref.Pkg == "" && isJSONQuotableKind(ref.Name) {
			return true
		}
		typ := typeByName(ref.Pkg, ref.Name, meta)
		if typ == nil && ref.Pkg == "" {
			typ = typeByName(pkgName, ref.Name, meta)
		}
		if typ == nil {
			return externalTypeQuoted(ref, meta)
		}
		if checkMarshaler && declaresJSONMarshaler(meta, typ, viaPointer) {
			return false
		}
		if alias := typ.AliasOf; alias != nil {
			// A true alias is the target type itself, so an alias of an
			// unnamed pointer (*int) follows that pointer like the field
			// would. An alias of a named pointer type is named, and is not
			// followed.
			if alias.Pointer {
				// The alias is itself a pointer, so a field that is already
				// a pointer to it is two levels deep and is not quoted.
				if viaPointer {
					return false
				}
				viaPointer = true
			}
			ref = &typemodel.TypeRef{Kind: typemodel.KindNamed, Pkg: getStringFromPool(meta, alias.Pkg), Name: getStringFromPool(meta, alias.Name)}
			continue
		}
		switch getStringFromPool(meta, typ.Kind) {
		case "alias":
			// A defined type over a builtin (type ID int64) or another type
			// in the same package (type Count ID).
			target := getStringFromPool(meta, typ.Target)
			if isJSONQuotableKind(target) {
				return true
			}
			if target == "" {
				return false
			}
			checkMarshaler = false
			ref = &typemodel.TypeRef{Kind: typemodel.KindNamed, Pkg: getStringFromPool(meta, typ.Pkg), Name: target}
		case "other":
			// Underlying slice, map, array, pointer or channel: not quoted.
			// A true alias of an unnamed pointer lands here too when it has
			// no named target to record, and stays unquoted (golden rule #7).
			return false
		default:
			return false
		}
	}
	return false
}

// externalTypeQuoted applies the ",string" rule to a type declared outside
// the analysed module, using the marshaler and underlying-type facts metadata
// records for it.
func externalTypeQuoted(ref *typemodel.TypeRef, meta *metadata.Metadata) bool {
	if meta == nil {
		return false
	}
	name := ref.Name
	if ref.Pkg != "" {
		name = ref.Pkg + "." + ref.Name
	}
	fact, ok := meta.ExternalTypes[name]
	if !ok || fact.Marshaler != metadata.MarshalerNone {
		return false
	}
	return isJSONQuotableKind(fact.Underlying)
}

// declaresJSONMarshaler reports whether typ has a MarshalJSON or MarshalText
// method. Pointer-receiver methods count only when includePointerReceiver is
// set.
func declaresJSONMarshaler(meta *metadata.Metadata, typ *metadata.Type, includePointerReceiver bool) bool {
	for i := range typ.Methods {
		switch getStringFromPool(meta, typ.Methods[i].Name) {
		case "MarshalJSON", "MarshalText":
		default:
			continue
		}
		if !includePointerReceiver && strings.HasPrefix(getStringFromPool(meta, typ.Methods[i].Receiver), "*") {
			continue
		}
		return true
	}
	return false
}

func isJSONQuotableKind(name string) bool {
	switch name {
	case "string", "bool",
		"int", "int8", "int16", "int32", "int64",
		"uint", "uint8", "uint16", "uint32", "uint64", "uintptr",
		"byte", "rune",
		"float32", "float64":
		return true
	}
	return false
}

// jsonTagOmitsEmpty reports whether a json struct tag carries an option that
// lets the encoder leave the field out — `omitempty`, or Go 1.24's `omitzero`.
func jsonTagOmitsEmpty(tag string) bool {
	opts := jsonTagOptions(tag)
	for _, opt := range opts {
		if opt == "omitempty" || opt == "omitzero" {
			return true
		}
	}
	return false
}

// jsonTagOptions returns the comma-separated options of a json struct tag,
// without its name.
func jsonTagOptions(tag string) []string {
	// reflect.StructTag, not a split on "json:" — that also matches a key
	// ENDING in json, so `myjson:"id,omitempty"` read as an omitempty the
	// encoder never sees, and the field was left out of `required` although it
	// is always written.
	value, ok := reflect.StructTag(tag).Lookup("json")
	if !ok {
		return nil
	}
	fields := strings.Split(value, ",")
	if len(fields) < 2 {
		return nil
	}
	return fields[1:]
}

// typeMarshalsItself reports whether a type declares MarshalJSON, in which case
// its declared fields are not the shape that reaches the wire.
func typeMarshalsItself(meta *metadata.Metadata, typ *metadata.Type) bool {
	if meta == nil || typ == nil {
		return false
	}
	for i := range typ.Methods {
		if getStringFromPool(meta, typ.Methods[i].Name) == "MarshalJSON" {
			return true
		}
	}
	return false
}

// nullableWhenNil widens a field's schema to admit null when encoding/json
// will write one.
//
// The question is what the ENCODER does, and the answer is not "pointers":
//
//	{"slice":null,"map":null,"ptrSlice":null,"str":"","arr":["",""],"iface":null}
//
// A nil slice, map or interface is written as `null` exactly as a nil pointer
// is. Only a string and a fixed-size array cannot be nil. Issue #368 scoped
// itself to pointers on the grounds that `*T` carries the INTENT to be absent
// where a nil `[]T` is usually an accident of construction — true of reading
// the Go, and irrelevant to a document that describes the wire, where the two
// are the same value. Scoping it that way fixed the rare shape (`*[]string` is
// a double indirection almost nobody writes, since a slice is already nilable)
// and missed `Items []Item`, which is on every list response there is.
//
// With `omitempty` the field is absent instead of null, so it is left alone.
//
// This composes with RequiredFromJSONTags: the same field is always PRESENT
// and sometimes NULL, and neither implies the other.
//
// Encoded as `anyOf` rather than `type: [T, "null"]` because Schema.Type is a
// single string, and because a `$ref` may carry no sibling keywords — so the
// union is the only form available there, and using one shape for both saves a
// generated client from handling two.
func nullableWhenNil(cfg *APISpecConfig, prop *Schema, fieldType, tag, pkgName string, meta *metadata.Metadata) *Schema {
	if cfg == nil || !cfg.Schema.NullableWhenNil || prop == nil {
		return prop
	}
	if !refEncodesAsNullWhenUnset(meta, typemodel.Parse(fieldType), pkgName, 0) {
		return prop
	}
	if jsonTagOmitsEmpty(tag) {
		return prop
	}
	return admitNull(prop)
}

// admitNull wraps a schema in `anyOf: [schema, {type: null}]` — the union step
// shared by a field (nullableWhenNil) and a response body (nullableBody), so a
// generated client sees one shape for both.
//
// Always the 3.1 form, whatever the target: the merges that compare schemas
// then recognise one shape, and lowerNullTypes rewrites it for a 3.0 document.
func admitNull(prop *Schema) *Schema {
	// Already a union admitting null: leave it rather than nesting one inside
	// another.
	for _, alt := range prop.AnyOf {
		if alt != nil && alt.Type == "null" {
			return prop
		}
	}
	inner := *prop
	// The description and the deprecation belong to the FIELD, not to the
	// non-null branch, or they disappear from where a reader looks for them.
	desc, deprecated := inner.Description, inner.Deprecated
	inner.Description, inner.Deprecated = "", false
	return &Schema{
		Description: desc,
		Deprecated:  deprecated,
		AnyOf:       []*Schema{&inner, {Type: "null"}},
	}
}

// refEncodesAsNullWhenUnset reports whether a parsed type's zero value is
// written as JSON null. pkgName is the package in which a bare name was used.
//
// A named type is resolved against its declaration: `type Reactions
// []Reaction` marshals a nil value to `null` exactly as `[]Reaction` does, so
// the answer is the declaration's underlying kind, not the rendered type name
// (issue #948). A named type with its own MarshalJSON stays out, because its
// encoding is its own.
func refEncodesAsNullWhenUnset(meta *metadata.Metadata, ref *typemodel.TypeRef, pkgName string, depth int) bool {
	if ref == nil {
		return false
	}
	if underlyingEncodesAsNull(ref) {
		return true
	}
	return ref.Kind == typemodel.KindNamed && namedTypeEncodesAsNullWith(meta, ref, pkgName, depth, true)
}

// namedTypeEncodesAsNullWith looks up a named type in metadata or external
// facts. An unqualified name is scoped to pkgName, never the whole module.
//
// ownEncoding is false while following a defined type (`type A B`) to B: A does
// not inherit B's methods, so B's MarshalJSON/MarshalText says nothing about
// what A writes. A true alias keeps the target's method set, so it stays true.
func namedTypeEncodesAsNullWith(meta *metadata.Metadata, ref *typemodel.TypeRef, pkgName string, depth int, ownEncoding bool) bool {
	if ref == nil {
		return false
	}
	name := ref.Name
	if meta == nil || depth > 8 {
		return false
	}
	if ref.Pkg == "" {
		// An unqualified name is resolved only in the package that used it.
		// A same-package declaration that shadows a predeclared name (such as
		// `type string []byte`) is the field's real type; a builtin like
		// `string` has no declaration here and is never matched against a
		// same-named type elsewhere in the module.
		if typ := meta.TypeInPackage(pkgName, name); typ != nil {
			return declaredTypeEncodesAsNull(meta, typ, depth, ownEncoding)
		}
		return false
	}
	typ := typeByName(ref.Pkg, name, meta)
	if typ == nil {
		return externalNamedEncodesAsNull(meta, ref, ownEncoding)
	}
	return declaredTypeEncodesAsNull(meta, typ, depth, ownEncoding)
}

// declaredTypeEncodesAsNull reads a type declaration's underlying kind: a
// struct cannot be nil, an interface can, and a defined or aliased type either
// has a nilable underlying type itself or stands for one that does. ownEncoding
// is false while following a defined type to its target, which inherits none of
// the target's methods.
func declaredTypeEncodesAsNull(meta *metadata.Metadata, typ *metadata.Type, depth int, ownEncoding bool) bool {
	if meta == nil || typ == nil || depth > 8 {
		return false
	}
	// A type with its own JSON encoding (MarshalJSON or MarshalText) decides
	// what reaches the wire.
	if ownEncoding && typeControlsEncoding(meta, typ) {
		return false
	}
	// A true alias (`type A = B`) stands for the named type go/types resolves
	// it to and keeps its methods. The target may be written bare
	// (`type A = B`) or through a selector (`type A = other.B`), and the
	// selector form is recorded with Kind "other", so the alias is followed
	// before the kind dispatch.
	if alias := typ.AliasOf; alias != nil {
		if alias.Pointer {
			return true
		}
		target := &typemodel.TypeRef{
			Kind: typemodel.KindNamed,
			Pkg:  getStringFromPool(meta, alias.Pkg),
			Name: getStringFromPool(meta, alias.Name),
		}
		if t := typeByName(target.Pkg, target.Name, meta); t != nil {
			return declaredTypeEncodesAsNull(meta, t, depth+1, ownEncoding)
		}
		return externalNamedEncodesAsNull(meta, target, ownEncoding)
	}
	switch getStringFromPool(meta, typ.Kind) {
	case "interface":
		return true
	case "struct":
		return false
	case "alias", "other":
		// A defined type (`type A B`, or `type A =` something unnamed) is not
		// an alias: its target is read as an underlying type only.
		ref := meta.TypeRefOf(typ.Target)
		if underlyingEncodesAsNull(ref) {
			return true
		}
		// A defined type does not inherit the target's methods.
		return ref != nil && ref.Kind == typemodel.KindNamed && ref.Name != "" &&
			namedTypeEncodesAsNullWith(meta, ref, getStringFromPool(meta, typ.Pkg), depth+1, false)
	}
	return false
}

// typeControlsEncoding reports whether the type declares its own JSON
// encoding. A defined type does not inherit its target's methods, so this is
// asked only of the type the value actually has.
func typeControlsEncoding(meta *metadata.Metadata, typ *metadata.Type) bool {
	if meta == nil || typ == nil {
		return false
	}
	for i := range typ.Methods {
		switch getStringFromPool(meta, typ.Methods[i].Name) {
		case "MarshalJSON", "MarshalText":
			return true
		}
	}
	return false
}

// underlyingEncodesAsNull recognizes zero values that encoding/json writes
// as null: a nil pointer, slice or map. Nil channels and functions are
// unsupported, not JSON null, and a fixed-size array like [2]T has no nil
// value and never encodes as null.
func underlyingEncodesAsNull(ref *typemodel.TypeRef) bool {
	if ref == nil {
		return false
	}
	switch ref.Kind {
	case typemodel.KindPointer, typemodel.KindSlice, typemodel.KindMap:
		return true
	case typemodel.KindNamed:
		return ref.Pkg == "" && (ref.Name == "any" || ref.Name == "interface{}" || ref.Name == "interface {}")
	}
	return false
}

// externalNamedEncodesAsNull applies the declaration rule to a named type
// declared outside the analysed module, using the marshaler and underlying
// facts metadata records for it. ownEncoding is false for a defined type that
// merely took an external type as its target: it inherits no methods.
func externalNamedEncodesAsNull(meta *metadata.Metadata, ref *typemodel.TypeRef, ownEncoding bool) bool {
	if meta == nil || ref == nil {
		return false
	}
	name := ref.Name
	if ref.Pkg != "" {
		name = ref.Pkg + "." + ref.Name
	}
	fact, ok := meta.ExternalTypes[name]
	if !ok || (ownEncoding && fact.Marshaler != metadata.MarshalerNone) {
		return false
	}
	if underlyingEncodesAsNull(typemodel.Parse(fact.Underlying)) {
		return true
	}
	// External facts may spell out an interface's method set. TypeRef treats
	// that literal as opaque. Read the leading Go token: method signatures
	// can contain import paths from go/types, which are not source syntax.
	var scan scanner.Scanner
	file := token.NewFileSet().AddFile("", -1, len(fact.Underlying))
	scan.Init(file, []byte(fact.Underlying), nil, 0)
	_, kind, _ := scan.Scan()
	return kind == token.INTERFACE
}

// labels renders refs for a report, in the order given.
func labels(refs []MiddlewareRef) string {
	names := make([]string, len(refs))
	for i, r := range refs {
		names[i] = r.Label()
	}
	return strings.Join(names, ", ")
}
