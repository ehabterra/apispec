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
	"net/http"
	"slices"
	"strings"
)

// HTTPSecondaryConfig is the merge-safe subset of the net/http default config,
// meant to be layered UNDER another framework's config for mixed projects (a
// chi/gin API plus plain ServeMux ops endpoints in one binary). net/http never
// appears in go.mod and its import is near-universal, so the merge cannot be
// gated on detection — instead every contributed pattern is receiver- or
// package-scoped, making the whole config inert unless the project actually
// registers routes on net/http.
//
// Deliberately narrower than DefaultHTTPConfig:
//   - ^Handle$ is receiver-scoped here (unscoped in the primary config, where
//     it exists to catch wrapper registrars); unscoped it would double-match
//     other routers' Handle methods.
//   - the (?i)(JSON|String|XML|...) response catch-all is dropped: it reads
//     status from arg 0 and would misread status-less calls like fiber's
//     c.JSON(obj) if merged into that framework.
//   - Marshal/Encode/Decode variants use the encoder/decoder-scoped forms.
//   - FormValue/Cookie are included now that they are receiver-scoped on
//     *http.Request in the primary config (issue #211).
func HTTPSecondaryConfig() *APISpecConfig {
	serveMuxRecv := "^net/http(\\.\\*ServeMux)?$"
	return &APISpecConfig{
		Framework: FrameworkConfig{
			IgnoredHeaders: proxyHeaders(),
			RoutePatterns: []RoutePattern{
				{
					CallRegex:       `^HandleFunc$`,
					PathFromArg:     true,
					HandlerFromArg:  true,
					MethodFromPath:  true,
					PathArgIndex:    0,
					MethodArgIndex:  -1,
					HandlerArgIndex: 1,
					RecvTypeRegex:   serveMuxRecv,
				},
				{
					CallRegex:       `^Handle$`,
					PathFromArg:     true,
					HandlerFromArg:  true,
					MethodFromPath:  true,
					PathArgIndex:    0,
					MethodArgIndex:  -1,
					HandlerArgIndex: 1,
					RecvTypeRegex:   serveMuxRecv,
					// A router here is mounted, never served (issue #730).
					RouterHandlerTypeRegex: mountableRouterTypeRegex,
				},
			},
			MountPatterns: []MountPattern{
				{
					CallRegex:      `^Handle$`,
					PathFromArg:    true,
					RouterFromArg:  true,
					PathArgIndex:   0,
					RouterArgIndex: 1,
					IsMount:        true,
					RecvTypeRegex:  serveMuxRecv,
					// Only a mounted ROUTER, never an ordinary handler (issue #138),
					// and only through a strip wrapper: ServeMux never strips what
					// it matched (issue #730, see DefaultHTTPConfig).
					RouterArgTypeRegex: mountableRouterTypeRegex,
					StripWrappers:      stdlibStripWrappers(),
				},
			},
			SecurityPatterns: httpSecurityPatterns(),
			RequestContext:   netHTTPRequestContext,
			CredentialReads:  stdlibCredentialReads(),
			UpgradePatterns:  frameworkUpgradePatterns(),
			// A handler reached through the stdlib surface writes to an
			// http.ResponseWriter, so a body it writes without stating a status
			// is sent as 200 (issue #369), and it declares its media type and
			// headers through that writer's http.Header (issue #803). The
			// serializer-level transforms and sinks are left out: every
			// framework config either carries them or deliberately does not,
			// and layering them here would change how a single-framework
			// project's own handlers are read.
			ResponseContext: ResponseContextConfig{
				WriterTypeRegexes:           frameworkWriterTypes(),
				WriterCompatibleTypeRegexes: writerCompatibleTypes(),
				SinkVarRegexes:              sinkVars(),
				ContentTypeWrites:           stdlibContentTypeWrites(),
				ImplicitStatus:              http.StatusOK,
			},
			RequestBodyPatterns: []RequestBodyPattern{
				jsonDecodeRequestPattern(".*json(iter)?\\.\\*Decoder"),
				jsonUnmarshalRequestPattern("json"),
			},
			ResponsePatterns: netHTTPResponsePatterns(),
			ParamPatterns: append([]ParamPattern{
				{
					CallRegex:     "^Get$",
					ParamIn:       "header",
					ParamArgIndex: 0,
					RecvType:      "net/http.Header",
					// Response headers are not request parameters, whichever
					// framework's writer they came from, and neither are an
					// outbound exchange's (see the primary config, issue #569).
					ExcludeRecvOriginRegex: responseOriginRegex,
					RequireRequestOrigin:   true,
				},
				{
					// The repeatable twin of Get (issue #365).
					CallRegex:              "^Values$",
					ParamIn:                "header",
					ParamArgIndex:          0,
					Multi:                  true,
					RecvType:               "net/http.Header",
					ExcludeRecvOriginRegex: responseOriginRegex,
					RequireRequestOrigin:   true,
				},
				{
					// Of the REQUEST only when the Values came from it (issue #552).
					CallRegex:            "^Get$",
					ParamIn:              "query",
					ParamArgIndex:        0,
					RecvType:             "net/url.Values",
					RequireRequestOrigin: true,
				},
				{
					CallRegex:     "^PathValue$",
					ParamIn:       "path",
					ParamArgIndex: 0,
					RecvType:      "net/http.*Request",
				},
				// Now receiver-scoped in the primary config (issue #211), so
				// they are safe to merge — the omission below was conditional
				// on exactly that.
				{
					CallRegex:     "^FormValue$",
					ParamIn:       "form",
					ParamArgIndex: 0,
					RecvType:      "net/http.*Request",
				},
				{
					CallRegex:     "^Cookie$",
					ParamIn:       "cookie",
					ParamArgIndex: 0,
					RecvType:      "net/http.*Request",
				},
			}, append(requestMultipartParamPatterns(), gorillaSchemaParamPatterns()...)...),
		},
	}
}

// SecondaryView filters a framework config down to its merge-safe subset:
// only patterns carrying a receiver or package constraint (RecvType or
// RecvTypeRegex) survive. The rule is mechanical on purpose — a scoped
// pattern cannot claim another framework's calls, while an unscoped one
// (the generic Marshal/Encode/FormValue helpers every config repeats, or a
// catch-all like net/http's JSON responder) can misfire when transplanted.
// The primary config keeps its own copies of the shared unscoped patterns,
// so dropping them from secondaries loses nothing that was safe to merge.
// Known cost: a secondary framework's unscoped Mount-style patterns are
// dropped too, so mounts wired through a *secondary* framework's router may
// not be traced — scoping those patterns in their home config is the
// eventual fix (tracked with cross-framework mount composition in issue
// #138). The receiving config is untouched; a filtered copy is returned.
//
// The response context follows the same rule. Writer types are
// fully-qualified type names, scoped like ExternalTypes below; a Content-Type
// write needs its receiver constraint and a body transform or buffer sink its
// package one, or it is dropped. The writer types travel even though they gate
// which encodes count as responses: every framework's list starts from
// frameworkWriterTypes, so the union is a superset of each side's gate and can
// only keep an encode one side alone would have kept. A side whose list is
// empty has the gate OFF, and the merge keeps it off (see
// MergeFrameworkConfigs) — the empty list travels as itself (issue #803).
//
// ExternalTypes survive unfiltered: they are keyed by a fully-qualified type
// name (`github.com/gin-gonic/gin.H`), which is a scope no weaker than a
// receiver constraint — the entry can only ever claim its own framework's
// type. Dropping them was the last thing that still made the *output* depend
// on which framework happened to be primary (issue #212): a gin.H body
// documented as a config-mapped object when gin led, and as the generic
// "External or unresolved type" fallback when it did not.
func SecondaryView(cfg *APISpecConfig) *APISpecConfig {
	if cfg == nil {
		return nil
	}
	out := &APISpecConfig{Framework: FrameworkConfig{
		RequestContext:  cfg.Framework.RequestContext,
		ResponseContext: secondaryResponseContext(cfg.Framework.ResponseContext),
	}}
	// Copied rather than aliased so an append by a later caller cannot reach
	// the source config's backing array.
	out.ExternalTypes = append(out.ExternalTypes, cfg.ExternalTypes...)
	// Error sentinels are scoped by the package that declares them, so like
	// ExternalTypes they can only ever claim their own framework's values.
	out.Framework.ErrorSentinels = append(out.Framework.ErrorSentinels, cfg.Framework.ErrorSentinels...)
	// A validator key is scoped by the struct tag itself: it can only ever
	// claim a field that carries it, and a field carries gin's `binding`
	// because gin validates that type (issue #600).
	out.Framework.ValidateTags = append(out.Framework.ValidateTags, cfg.Framework.ValidateTags...)
	for _, p := range cfg.Framework.RoutePatterns {
		if p.RecvType != "" || p.RecvTypeRegex != "" {
			out.Framework.RoutePatterns = append(out.Framework.RoutePatterns, p)
		}
	}
	for _, p := range cfg.Framework.RequestBodyPatterns {
		if p.RecvType != "" || p.RecvTypeRegex != "" {
			out.Framework.RequestBodyPatterns = append(out.Framework.RequestBodyPatterns, p)
		}
	}
	for _, p := range cfg.Framework.ResponsePatterns {
		if p.RecvType != "" || p.RecvTypeRegex != "" {
			out.Framework.ResponsePatterns = append(out.Framework.ResponsePatterns, p)
		}
	}
	for _, p := range cfg.Framework.ParamPatterns {
		if p.RecvType != "" || p.RecvTypeRegex != "" {
			out.Framework.ParamPatterns = append(out.Framework.ParamPatterns, p)
		}
	}
	for _, p := range cfg.Framework.MountPatterns {
		if p.RecvType != "" || p.RecvTypeRegex != "" {
			out.Framework.MountPatterns = append(out.Framework.MountPatterns, p)
		}
	}
	for _, p := range cfg.Framework.SecurityPatterns {
		if p.RecvType != "" || p.RecvTypeRegex != "" {
			out.Framework.SecurityPatterns = append(out.Framework.SecurityPatterns, p)
		}
	}
	// An upgrade pattern scoped by package is as safe as one scoped by
	// receiver: a package function claims only its own package's calls. An
	// unscoped one matches nothing anyway (matchUpgrade).
	for _, p := range cfg.Framework.UpgradePatterns {
		if p.PkgRegex != "" || p.RecvTypeRegex != "" {
			out.Framework.UpgradePatterns = append(out.Framework.UpgradePatterns, p)
		}
	}
	return out
}

// secondaryResponseContext is SecondaryView's filter over a response context.
// Copied rather than aliased, like the pattern lists.
//
// Without it a secondary framework lost its whole response side but the
// implicit status: on a gin API next to a gorilla/mux router, with mux
// primary, gin's c.Header writes and gin.ResponseWriter were absent from the
// effective config, so a gin handler's declared media type and response
// headers went undocumented (issue #803) — the very dependence on which
// framework sorts first that issue #212 removed everywhere else.
func secondaryResponseContext(rc ResponseContextConfig) ResponseContextConfig {
	out := ResponseContextConfig{
		WriterTypeRegexes:           append([]string(nil), rc.WriterTypeRegexes...),
		WriterCompatibleTypeRegexes: append([]string(nil), rc.WriterCompatibleTypeRegexes...),
		// It describes what the SERVER sends when a handler states no status,
		// so it is true of a secondary framework's handlers too (issue #369).
		ImplicitStatus: rc.ImplicitStatus,
	}
	for _, w := range rc.ContentTypeWrites {
		if w.RecvTypeRegex != "" {
			out.ContentTypeWrites = append(out.ContentTypeWrites, w)
		}
	}
	for _, t := range rc.BodyTransforms {
		if t.PkgRegex != "" {
			out.BodyTransforms = append(out.BodyTransforms, t)
		}
	}
	for _, b := range rc.BufferSinks {
		if b.PkgRegex != "" {
			out.BufferSinks = append(out.BufferSinks, b)
		}
	}
	return out
}

// MergeFrameworkConfigs layers secondary framework configs under the primary:
// pattern lists are appended in order with first-occurrence-wins dedupe (the
// primary's variant of a pattern always beats a secondary's), and the request
// context accumulates unique type regexes and body accessors. ExternalTypes
// merge the same way, keyed by type name (issue #212) — every other framework
// preset carries only its own types, so the union is what "both frameworks are
// present" means. Error sentinels are package-scoped and union likewise, as do
// the validator tag keys and the upgrade patterns. The response context's
// lists union the same way (see mergeResponseContext). Info, Defaults,
// overrides and mappings stay the primary's alone. The primary is mutated and
// returned; a nil primary returns nil (mirroring SecondaryView's guard, since
// both are exported through the public spec package).
func MergeFrameworkConfigs(primary *APISpecConfig, secondaries ...*APISpecConfig) *APISpecConfig {
	if primary == nil {
		return nil
	}
	// Before the dedupe indexes are built: the rewrite can turn the primary's
	// content-type pattern into one a secondary also carries, and the index
	// must see the rewritten key or that copy is appended as a duplicate.
	mergeResponseContext(primary, secondaries)
	seenRoute := map[string]bool{}
	for _, p := range primary.Framework.RoutePatterns {
		seenRoute[routePatternKey(p)] = true
	}
	seenReq := map[string]bool{}
	for _, p := range primary.Framework.RequestBodyPatterns {
		seenReq[patternKey(p.CallRegex, p.RecvTypeRegex, "")] = true
	}
	seenResp := map[string]bool{}
	for _, p := range primary.Framework.ResponsePatterns {
		seenResp[patternKey(p.CallRegex, p.RecvTypeRegex, "")] = true
	}
	seenParam := map[string]bool{}
	for _, p := range primary.Framework.ParamPatterns {
		seenParam[patternKey(p.CallRegex, p.RecvTypeRegex+"\x00"+p.RecvType, p.ParamIn)] = true
	}
	seenMount := map[string]bool{}
	for _, p := range primary.Framework.MountPatterns {
		seenMount[patternKey(p.CallRegex, p.RecvTypeRegex, "")] = true
	}
	seenSec := map[string]bool{}
	for _, p := range primary.Framework.SecurityPatterns {
		seenSec[patternKey(p.CallRegex, p.RecvTypeRegex, string(p.Scope))] = true
	}
	seenExt := map[string]bool{}
	for _, e := range primary.ExternalTypes {
		seenExt[e.Name] = true
	}
	seenSentinel := map[string]bool{}
	for _, e := range primary.Framework.ErrorSentinels {
		seenSentinel[sentinelKey(e)] = true
	}
	seenUpgrade := map[UpgradePattern]bool{}
	for _, p := range primary.Framework.UpgradePatterns {
		seenUpgrade[p] = true
	}

	for _, sec := range secondaries {
		if sec == nil {
			continue
		}
		for _, p := range sec.Framework.RoutePatterns {
			if k := routePatternKey(p); !seenRoute[k] {
				seenRoute[k] = true
				primary.Framework.RoutePatterns = append(primary.Framework.RoutePatterns, p)
			}
		}
		for _, p := range sec.Framework.RequestBodyPatterns {
			if k := patternKey(p.CallRegex, p.RecvTypeRegex, ""); !seenReq[k] {
				seenReq[k] = true
				primary.Framework.RequestBodyPatterns = append(primary.Framework.RequestBodyPatterns, p)
			}
		}
		for _, p := range sec.Framework.ResponsePatterns {
			if k := patternKey(p.CallRegex, p.RecvTypeRegex, ""); !seenResp[k] {
				seenResp[k] = true
				primary.Framework.ResponsePatterns = append(primary.Framework.ResponsePatterns, p)
			}
		}
		for _, p := range sec.Framework.ParamPatterns {
			if k := patternKey(p.CallRegex, p.RecvTypeRegex+"\x00"+p.RecvType, p.ParamIn); !seenParam[k] {
				seenParam[k] = true
				primary.Framework.ParamPatterns = append(primary.Framework.ParamPatterns, p)
			}
		}
		for _, p := range sec.Framework.MountPatterns {
			if k := patternKey(p.CallRegex, p.RecvTypeRegex, ""); !seenMount[k] {
				seenMount[k] = true
				primary.Framework.MountPatterns = append(primary.Framework.MountPatterns, p)
			}
		}
		for _, p := range sec.Framework.SecurityPatterns {
			if k := patternKey(p.CallRegex, p.RecvTypeRegex, string(p.Scope)); !seenSec[k] {
				seenSec[k] = true
				primary.Framework.SecurityPatterns = append(primary.Framework.SecurityPatterns, p)
			}
		}
		// Type-name-keyed, so a secondary's entry cannot shadow a type it does
		// not own; the primary's entry still wins a genuine name collision.
		for _, e := range sec.ExternalTypes {
			if !seenExt[e.Name] {
				seenExt[e.Name] = true
				primary.ExternalTypes = append(primary.ExternalTypes, e)
			}
		}
		for _, e := range sec.Framework.ErrorSentinels {
			if k := sentinelKey(e); !seenSentinel[k] {
				seenSentinel[k] = true
				primary.Framework.ErrorSentinels = append(primary.Framework.ErrorSentinels, e)
			}
		}
		// Every shipped config carries the same seed, so this is mostly a
		// dedupe; it is what keeps a project's own entry on a secondary's side.
		for _, p := range sec.Framework.UpgradePatterns {
			if !seenUpgrade[p] {
				seenUpgrade[p] = true
				primary.Framework.UpgradePatterns = append(primary.Framework.UpgradePatterns, p)
			}
		}
		primary.Framework.ValidateTags = appendUniqueStrings(
			primary.Framework.ValidateTags, sec.Framework.ValidateTags...)
		primary.Framework.RequestContext.TypeRegexes = appendUniqueStrings(
			primary.Framework.RequestContext.TypeRegexes, sec.Framework.RequestContext.TypeRegexes...)
		primary.Framework.RequestContext.BodyAccessors = appendUniqueStrings(
			primary.Framework.RequestContext.BodyAccessors, sec.Framework.RequestContext.BodyAccessors...)
	}
	return primary
}

// mergeResponseContext unions the secondaries' response-context lists into the
// primary's, primary first and each secondary in order, first occurrence wins.
//
// The writer types are the one list a union could hurt, because they GATE
// which encodes count as responses: a config that lists none has the gate off,
// and turning it on for that side's handlers could drop encodes it never meant
// to judge. So an empty list on any side — the primary or a secondary — leaves
// the merged gate off rather than letting the other side switch it on (golden
// rule #7). No shipped framework config is in that state; the rule is for
// project configs layered through the public merge.
//
// The content-type response pattern's CallRegex is derived from the
// ContentTypeWrites (contentTypeResponsePattern), and the secondary's copy of
// that pattern carries no receiver constraint, so SecondaryView drops it. The
// primary's copy is therefore re-derived over the merged writes, or a
// secondary's shorthand — gin's c.Header — would be configured and never
// matched. A pattern whose CallRegex is not the derived one was written by
// hand and is left as it stands.
func mergeResponseContext(primary *APISpecConfig, secondaries []*APISpecConfig) {
	rc := &primary.Framework.ResponseContext
	derivedCallRegex := anyCallRegex(rc.ContentTypeWrites)
	gateOff := len(rc.WriterTypeRegexes) == 0

	seenCT := map[ContentTypeWrite]bool{}
	for _, w := range rc.ContentTypeWrites {
		seenCT[w] = true
	}
	seenTransform := map[BodyTransform]bool{}
	for _, t := range rc.BodyTransforms {
		seenTransform[t] = true
	}
	seenSink := map[BufferSink]bool{}
	for _, b := range rc.BufferSinks {
		seenSink[b] = true
	}
	ctAdded := false
	for _, sec := range secondaries {
		if sec == nil {
			continue
		}
		src := sec.Framework.ResponseContext
		if len(src.WriterTypeRegexes) == 0 {
			gateOff = true
		}
		rc.WriterTypeRegexes = appendUniqueStrings(rc.WriterTypeRegexes, src.WriterTypeRegexes...)
		rc.WriterCompatibleTypeRegexes = appendUniqueStrings(
			rc.WriterCompatibleTypeRegexes, src.WriterCompatibleTypeRegexes...)
		rc.SinkVarRegexes = appendUniqueStrings(rc.SinkVarRegexes, src.SinkVarRegexes...)
		for _, w := range src.ContentTypeWrites {
			if !seenCT[w] {
				seenCT[w] = true
				rc.ContentTypeWrites = append(rc.ContentTypeWrites, w)
				ctAdded = true
			}
		}
		for _, t := range src.BodyTransforms {
			if !seenTransform[t] {
				seenTransform[t] = true
				rc.BodyTransforms = append(rc.BodyTransforms, t)
			}
		}
		for _, b := range src.BufferSinks {
			if !seenSink[b] {
				seenSink[b] = true
				rc.BufferSinks = append(rc.BufferSinks, b)
			}
		}
		// The implicit status is a property of HTTP, not of the framework that
		// happened to sort first: a chi handler writing a body without stating a
		// status still sends 200 when gin is primary. Only the ABSENCE is filled
		// — a primary that declares one keeps it (issue #369, under #212's rule
		// that being secondary costs a framework nothing).
		if rc.ImplicitStatus == 0 {
			rc.ImplicitStatus = src.ImplicitStatus
		}
	}
	if gateOff {
		rc.WriterTypeRegexes = nil
	}
	if !ctAdded {
		return
	}
	merged := anyCallRegex(rc.ContentTypeWrites)
	if merged == derivedCallRegex {
		return
	}
	// Cloned before the element write: the primary owns its slice, but not
	// necessarily the backing array it was built on.
	patterns := slices.Clone(primary.Framework.ResponsePatterns)
	for i := range patterns {
		if patterns[i].ContentTypeFromHeaderWrite && patterns[i].CallRegex == derivedCallRegex {
			patterns[i].CallRegex = merged
		}
	}
	primary.Framework.ResponsePatterns = patterns
}

// routePatternKey identifies a route pattern by its matching surface — the
// regex fields that decide WHICH calls it claims. Two patterns with the same
// surface but different extraction hints are conflicting configurations; the
// primary's wins.
func routePatternKey(p RoutePattern) string {
	return strings.Join([]string{p.CallRegex, p.FunctionNameRegex, p.RecvType, p.RecvTypeRegex}, "\x00")
}

// sentinelKey identifies an error sentinel by the values it claims.
func sentinelKey(e ErrorSentinel) string {
	return patternKey(e.PkgRegex, e.TypeRegex, e.NameRegex)
}

func patternKey(parts ...string) string {
	return strings.Join(parts, "\x00")
}
