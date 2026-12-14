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
	"slices"
	"testing"
)

func TestMergeFrameworkConfigs(t *testing.T) {
	t.Run("secondary patterns append, identical surfaces dedupe to primary's", func(t *testing.T) {
		primary := DefaultChiConfig()
		routesBefore := len(primary.Framework.RoutePatterns)

		// The primary's variant of a shared pattern must win: give chi's Get
		// verb pattern an http-secondary doppelganger with different hints.
		sec := HTTPSecondaryConfig()
		sec.Framework.RoutePatterns = append(sec.Framework.RoutePatterns, RoutePattern{
			CallRegex:       `(?i)(GET|POST|PUT|DELETE|PATCH|OPTIONS|HEAD)$`,
			RecvTypeRegex:   "^github.com/go-chi/chi(/v\\d)?\\.\\*?(Router|Mux)$",
			PathArgIndex:    7, // conflicting hint that must NOT survive
			HandlerArgIndex: 8,
		})

		merged := MergeFrameworkConfigs(primary, sec)
		if merged != primary {
			t.Fatalf("merge must mutate and return the primary")
		}

		gotHTTP := 0
		for _, p := range merged.Framework.RoutePatterns {
			if p.RecvTypeRegex == "^net/http(\\.\\*ServeMux)?$" {
				gotHTTP++
			}
			if p.CallRegex == `(?i)(GET|POST|PUT|DELETE|PATCH|OPTIONS|HEAD)$` && p.PathArgIndex == 7 {
				t.Errorf("secondary's conflicting duplicate replaced the primary's pattern")
			}
		}
		if gotHTTP != 2 {
			t.Errorf("expected 2 net/http route patterns appended, got %d", gotHTTP)
		}
		if len(merged.Framework.RoutePatterns) != routesBefore+2 {
			t.Errorf("route patterns: got %d, want %d (dedupe must drop the doppelganger)",
				len(merged.Framework.RoutePatterns), routesBefore+2)
		}
	})

	t.Run("request context accumulates unique regexes", func(t *testing.T) {
		// Synthetic primary without the net/http regex (the shipped framework
		// configs all carry it already, which is itself part of the design).
		primary := &APISpecConfig{Framework: FrameworkConfig{
			RequestContext: RequestContextConfig{TypeRegexes: []string{`^myfw\.Ctx$`}},
		}}
		MergeFrameworkConfigs(primary, HTTPSecondaryConfig())
		after := primary.Framework.RequestContext.TypeRegexes
		if len(after) != 2 {
			t.Fatalf("expected exactly the net/http request regex appended, got %v", after)
		}
		// Merging twice must not duplicate.
		MergeFrameworkConfigs(primary, HTTPSecondaryConfig())
		if len(primary.Framework.RequestContext.TypeRegexes) != 2 {
			t.Errorf("second merge duplicated request-context regexes: %v",
				primary.Framework.RequestContext.TypeRegexes)
		}

		// Shipped configs already carry the regex — merge must add nothing.
		gin := DefaultGinConfig()
		before := len(gin.Framework.RequestContext.TypeRegexes)
		MergeFrameworkConfigs(gin, HTTPSecondaryConfig())
		if got := len(gin.Framework.RequestContext.TypeRegexes); got != before {
			t.Errorf("gin request-context regexes grew %d -> %d; net/http regex must dedupe", before, got)
		}
	})

	t.Run("chi already shares net/http response patterns — merge adds none", func(t *testing.T) {
		primary := DefaultChiConfig()
		before := len(primary.Framework.ResponsePatterns)
		MergeFrameworkConfigs(primary, HTTPSecondaryConfig())
		if got := len(primary.Framework.ResponsePatterns); got != before {
			t.Errorf("response patterns grew %d -> %d; netHTTPResponsePatterns must dedupe", before, got)
		}
	})

	t.Run("SecondaryView keeps only receiver-scoped patterns", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			cfg  *APISpecConfig
		}{
			{"gin", DefaultGinConfig()},
			{"chi", DefaultChiConfig()},
			{"echo", DefaultEchoConfig()},
			{"fiber", DefaultFiberConfig()},
			{"mux", DefaultMuxConfig()},
			{"http", DefaultHTTPConfig()},
		} {
			view := SecondaryView(tc.cfg)
			for _, p := range view.Framework.RoutePatterns {
				if p.RecvType == "" && p.RecvTypeRegex == "" {
					t.Errorf("%s: unscoped route pattern %q survived", tc.name, p.CallRegex)
				}
			}
			for _, p := range view.Framework.ResponsePatterns {
				if p.RecvType == "" && p.RecvTypeRegex == "" {
					t.Errorf("%s: unscoped response pattern %q survived", tc.name, p.CallRegex)
				}
			}
			// Every framework's verb route pattern is scoped, so a view must
			// never come back route-less — that would mean the secondary
			// framework's registrations silently stop being traced.
			if len(view.Framework.RoutePatterns) == 0 {
				t.Errorf("%s: SecondaryView dropped every route pattern", tc.name)
			}
		}
		if SecondaryView(nil) != nil {
			t.Errorf("SecondaryView(nil) must be nil")
		}

		// The known-dangerous unscoped patterns must be filtered: net/http's
		// JSON/status catch-all (misreads fiber's status-less c.JSON) and the
		// unscoped Handle route pattern.
		httpView := SecondaryView(DefaultHTTPConfig())
		for _, p := range httpView.Framework.ResponsePatterns {
			if p.CallRegex == `^(?i)(JSON|String|XML|YAML|ProtoBuf|Data|File|Redirect)$` {
				t.Errorf("http catch-all response pattern survived SecondaryView")
			}
		}
	})

	t.Run("framework ExternalTypes survive and merge by name (#212)", func(t *testing.T) {
		// gin.H and fiber.Map are known only to their own framework's preset. A
		// secondary that loses them documents its map bodies as the generic
		// "External or unresolved type" placeholder, which made the output
		// depend on which framework the detector happened to see first.
		if got := SecondaryView(DefaultGinConfig()).ExternalTypes; len(got) == 0 {
			t.Error("gin: SecondaryView dropped ExternalTypes (gin.H)")
		}
		if got := SecondaryView(DefaultFiberConfig()).ExternalTypes; len(got) == 0 {
			t.Error("fiber: SecondaryView dropped ExternalTypes (fiber.Map)")
		}

		// A chi-primary project that also imports gin must end up knowing gin.H.
		primary := DefaultChiConfig()
		MergeFrameworkConfigs(primary, SecondaryView(DefaultGinConfig()))
		var foundGinH bool
		for _, e := range primary.ExternalTypes {
			if e.Name == "github.com/gin-gonic/gin.H" {
				foundGinH = true
			}
		}
		if !foundGinH {
			t.Errorf("gin.H missing after merge into a chi primary; have %v", primary.ExternalTypes)
		}

		// Merging twice must not duplicate, and the primary's own entry wins a
		// genuine name collision.
		before := len(primary.ExternalTypes)
		MergeFrameworkConfigs(primary, SecondaryView(DefaultGinConfig()))
		if got := len(primary.ExternalTypes); got != before {
			t.Errorf("ExternalTypes grew %d -> %d on a repeat merge; must dedupe by name", before, got)
		}
		primary.ExternalTypes = []ExternalType{{
			Name:        "github.com/gin-gonic/gin.H",
			Description: "primary's own entry",
		}}
		MergeFrameworkConfigs(primary, SecondaryView(DefaultGinConfig()))
		if len(primary.ExternalTypes) != 1 || primary.ExternalTypes[0].Description != "primary's own entry" {
			t.Errorf("secondary's entry overrode the primary's for the same type name: %v", primary.ExternalTypes)
		}

		// The view holds a copy, not an alias. Spare capacity in the source is
		// what makes aliasing observable at all: an append through an aliased
		// view would write into the source's backing array.
		src := &APISpecConfig{ExternalTypes: make([]ExternalType, 1, 4)}
		src.ExternalTypes[0] = ExternalType{Name: "own"}
		//nolint:gocritic // appendAssign: writing through the view's slice is the test.
		_ = append(SecondaryView(src).ExternalTypes, ExternalType{Name: "clobber"})
		if spare := src.ExternalTypes[:2]; spare[1].Name == "clobber" {
			t.Error("SecondaryView aliased the source config's ExternalTypes backing array")
		}
	})

	t.Run("every framework can see a multipart body (#207)", func(t *testing.T) {
		// Detection has to be framework-agnostic (golden rule #5), and only
		// net/http and gin have an end-to-end multipart fixture. This is what
		// covers the rest: each framework's effective config — its own preset
		// plus the always-on net/http scoped merge the engine applies — must be
		// able to recognise a file part and a multipart marker, and both patterns
		// must be receiver-scoped so they survive SecondaryView (#211).
		for _, tc := range []struct {
			name string
			cfg  *APISpecConfig
		}{
			{"gin", DefaultGinConfig()},
			{"chi", DefaultChiConfig()},
			{"echo", DefaultEchoConfig()},
			{"fiber", DefaultFiberConfig()},
			{"mux", DefaultMuxConfig()},
			{"http", DefaultHTTPConfig()},
		} {
			effective := MergeFrameworkConfigs(tc.cfg, HTTPSecondaryConfig())
			var file, marker int
			for _, p := range effective.Framework.ParamPatterns {
				switch p.ParamIn {
				case paramInFormFile:
					file++
				case paramInMultipart:
					marker++
				default:
					continue
				}
				if p.RecvType == "" && p.RecvTypeRegex == "" {
					t.Errorf("%s: multipart pattern %q is unscoped; it would be dropped from a secondary view",
						tc.name, p.CallRegex)
				}
			}
			if file == 0 {
				t.Errorf("%s: no formFile pattern — file uploads cannot be documented", tc.name)
			}
			if marker == 0 {
				t.Errorf("%s: no multipart marker pattern — a parsed multipart form with no named part reads as urlencoded", tc.name)
			}
			// Every framework also needs a form-value read, or a multipart body's
			// text fields are invisible even when the file part resolves.
			var form int
			for _, p := range effective.Framework.ParamPatterns {
				if p.ParamIn == paramInForm {
					form++
				}
			}
			if form == 0 {
				t.Errorf("%s: no form-value pattern — text parts of a form body cannot be documented", tc.name)
			}
		}
	})

	t.Run("net/http FormValue and Cookie reach a non-http primary", func(t *testing.T) {
		// The two patterns HTTPSecondaryConfig gained with this scoping. They are
		// only useful through the merge — the net/http surface is layered under
		// every other framework — so all three steps are checked: the secondary
		// config declares them scoped, SecondaryView keeps them (an unscoped
		// pattern would be filtered), and they land in a primary that has neither.
		const requestRecv = "net/http.*Request"
		want := map[string]string{"^FormValue$": "form", "^Cookie$": "cookie"}

		found := map[string]bool{}
		for _, p := range HTTPSecondaryConfig().Framework.ParamPatterns {
			if in, ok := want[p.CallRegex]; ok && p.ParamIn == in {
				found[p.CallRegex] = true
				if p.RecvType != requestRecv {
					t.Errorf("%s pattern recvType = %q, want %q — an unscoped pattern is dropped from a secondary view",
						p.CallRegex, p.RecvType, requestRecv)
				}
			}
		}
		for regex, in := range want {
			if !found[regex] {
				t.Errorf("HTTPSecondaryConfig is missing the %s -> in:%s pattern", regex, in)
			}
		}

		// Both must survive the view and land in a primary. The primary here is
		// empty on purpose: a framework preset that happens to declare its own
		// form or cookie read would mask the merged pattern, and which presets do
		// that changes as configs grow — so isolation comes from the primary
		// carrying nothing, not from picking today's framework that happens to.
		merged := MergeFrameworkConfigs(&APISpecConfig{}, SecondaryView(HTTPSecondaryConfig()))
		got := map[string]string{}
		for _, p := range merged.Framework.ParamPatterns {
			if p.ParamIn == "form" || p.ParamIn == "cookie" {
				got[p.CallRegex] = p.ParamIn
			}
		}
		for regex, in := range want {
			if got[regex] != in {
				t.Errorf("after merge into an empty primary: %s -> in:%q, want %q; have %v", regex, got[regex], in, got)
			}
		}

		// And through the composition the engine actually performs: a gin
		// primary with the net/http surface layered under it. gin declares no
		// cookie read of its own, so a cookie pattern here came from the merge.
		ginMerged := MergeFrameworkConfigs(DefaultGinConfig(), SecondaryView(HTTPSecondaryConfig()))
		var cookieFromMerge bool
		for _, p := range ginMerged.Framework.ParamPatterns {
			if p.CallRegex == "^Cookie$" && p.ParamIn == "cookie" && p.RecvType == requestRecv {
				cookieFromMerge = true
			}
		}
		if !cookieFromMerge {
			t.Error("gin primary + net/http secondary: the *http.Request Cookie pattern did not survive the merge")
		}
	})

	t.Run("nil secondaries are ignored", func(t *testing.T) {
		primary := DefaultMuxConfig()
		before := len(primary.Framework.RoutePatterns)
		MergeFrameworkConfigs(primary, nil)
		if len(primary.Framework.RoutePatterns) != before {
			t.Errorf("nil secondary changed the primary")
		}
	})

	t.Run("nil primary returns nil instead of panicking", func(t *testing.T) {
		if got := MergeFrameworkConfigs(nil, HTTPSecondaryConfig()); got != nil {
			t.Errorf("MergeFrameworkConfigs(nil, ...) = %v, want nil", got)
		}
	})
}

// A validator key is scoped by the struct tag itself, so both merge paths carry
// it: a chi API that also binds gin requests still reads gin's `binding` rules
// on gin's types, and the key is listed once however many configs carry it
// (issue #600).
func TestValidateTagsMerge(t *testing.T) {
	if got := DefaultGinConfig().Framework.ValidateTags; !slices.Equal(got, []string{"binding"}) {
		t.Fatalf("gin's validator keys = %v, want [binding]", got)
	}
	if got := DefaultChiConfig().Framework.ValidateTags; len(got) != 0 {
		t.Errorf("chi validates with no key of its own, got %v", got)
	}
	if got := SecondaryView(DefaultGinConfig()).Framework.ValidateTags; !slices.Equal(got, []string{"binding"}) {
		t.Errorf("SecondaryView dropped gin's validator key: %v", got)
	}
	merged := MergeFrameworkConfigs(DefaultChiConfig(), SecondaryView(DefaultGinConfig()), DefaultGinConfig())
	if got := merged.Framework.ValidateTags; !slices.Equal(got, []string{"binding"}) {
		t.Errorf("merged validator keys = %v, want [binding] once", got)
	}
}

// TestMergeResponseContext covers issue #803: with gorilla/mux primary and gin
// secondary, gin's writer type and its c.Header write must reach the merged
// config, or a gin handler's declared media type and response headers go
// undocumented only because mux sorted first.
func TestMergeResponseContext(t *testing.T) {
	ginCtx := `^\*?(github\.com/gin-gonic/gin\.)?Context$`
	ginWriter := `^\*?(github\.com/gin-gonic/gin\.)?ResponseWriter$`

	t.Run("every shipped config gates on writer types", func(t *testing.T) {
		// The union is safe only because no shipped side has the gate off; a
		// config that ships with none would switch the merged gate off.
		names := make([]string, 0, len(frameworkConfigs))
		for name := range frameworkConfigs {
			names = append(names, name)
		}
		slices.Sort(names)
		for _, name := range names {
			rc := frameworkConfigs[name]().Framework.ResponseContext
			if !slices.Contains(rc.WriterTypeRegexes, `^net/http\.ResponseWriter$`) {
				t.Errorf("%s: writer types %v lack net/http.ResponseWriter", name, rc.WriterTypeRegexes)
			}
		}
		if rc := HTTPSecondaryConfig().Framework.ResponseContext; len(rc.WriterTypeRegexes) == 0 {
			t.Errorf("HTTPSecondaryConfig has the gate off; merging it would disable every primary's gate")
		}
	})

	t.Run("SecondaryView keeps the scoped response context only", func(t *testing.T) {
		src := DefaultMuxConfig()
		src.Framework.ResponseContext.ContentTypeWrites = append(src.Framework.ResponseContext.ContentTypeWrites,
			ContentTypeWrite{CallRegex: `^SetHeader$`, NameArgIndex: 0, ValueArgIndex: 1})
		view := SecondaryView(src).Framework.ResponseContext
		for _, w := range view.ContentTypeWrites {
			if w.RecvTypeRegex == "" {
				t.Errorf("unscoped content-type write %+v travelled", w)
			}
		}
		if len(view.ContentTypeWrites) != 1 {
			t.Errorf("content-type writes = %+v, want the stdlib Header().Set alone", view.ContentTypeWrites)
		}
		// json.Marshal is package-scoped; buf.WriteTo(w) is not, io.Copy is.
		if len(view.BodyTransforms) != 2 {
			t.Errorf("body transforms = %+v, want both encoding/json ones", view.BodyTransforms)
		}
		if len(view.BufferSinks) != 1 || view.BufferSinks[0].PkgRegex != `^io$` {
			t.Errorf("buffer sinks = %+v, want io.Copy alone", view.BufferSinks)
		}
		if !slices.Equal(view.WriterTypeRegexes, src.Framework.ResponseContext.WriterTypeRegexes) {
			t.Errorf("writer types = %v, want the source's %v", view.WriterTypeRegexes,
				src.Framework.ResponseContext.WriterTypeRegexes)
		}
		// A copy, not an alias.
		view.WriterTypeRegexes[0] = "mutated"
		if src.Framework.ResponseContext.WriterTypeRegexes[0] == "mutated" {
			t.Errorf("SecondaryView aliased the source's writer types")
		}
	})

	t.Run("mux primary, gin secondary unions both sides, primary first", func(t *testing.T) {
		merged := MergeFrameworkConfigs(DefaultMuxConfig(), SecondaryView(DefaultGinConfig()), HTTPSecondaryConfig())
		rc := merged.Framework.ResponseContext
		if want := []string{`^net/http\.ResponseWriter$`, ginWriter}; !slices.Equal(rc.WriterTypeRegexes, want) {
			t.Errorf("writer types = %v, want %v", rc.WriterTypeRegexes, want)
		}
		if want := writerCompatibleTypes(); !slices.Equal(rc.WriterCompatibleTypeRegexes, want) {
			t.Errorf("compatible types = %v, want %v deduplicated", rc.WriterCompatibleTypeRegexes, want)
		}
		want := frameworkContentTypeWrites(ginCtx, `^Header$`)
		if !slices.Equal(rc.ContentTypeWrites, want) {
			t.Errorf("content-type writes = %+v, want %+v", rc.ContentTypeWrites, want)
		}
		if len(rc.BodyTransforms) != 2 || len(rc.BufferSinks) != 2 {
			t.Errorf("transforms %+v / sinks %+v: the primary's own must stand, deduplicated",
				rc.BodyTransforms, rc.BufferSinks)
		}

		// The primary's content-type pattern must now admit gin's c.Header, and
		// there is still exactly one such pattern.
		var ct []ResponsePattern
		for _, p := range merged.Framework.ResponsePatterns {
			if p.ContentTypeFromHeaderWrite {
				ct = append(ct, p)
			}
		}
		if len(ct) != 1 {
			t.Fatalf("content-type response patterns = %d, want 1", len(ct))
		}
		if got, want := ct[0].CallRegex, anyCallRegex(want); got != want {
			t.Errorf("content-type pattern CallRegex = %q, want %q", got, want)
		}
	})

	t.Run("a full secondary's identical content-type pattern is not appended", func(t *testing.T) {
		// Unfiltered, gin's own content-type pattern travels; once the
		// primary's is re-derived over the merged writes the two are the same
		// pattern, and first-occurrence-wins must keep only the primary's.
		merged := MergeFrameworkConfigs(DefaultMuxConfig(), DefaultGinConfig())
		var ct []ResponsePattern
		for _, p := range merged.Framework.ResponsePatterns {
			if p.ContentTypeFromHeaderWrite {
				ct = append(ct, p)
			}
		}
		if len(ct) != 1 {
			t.Fatalf("content-type response patterns = %+v, want exactly one", ct)
		}
		if got, want := ct[0].CallRegex, anyCallRegex(merged.Framework.ResponseContext.ContentTypeWrites); got != want {
			t.Errorf("content-type pattern CallRegex = %q, want %q", got, want)
		}
	})

	t.Run("gin primary gains mux's serializer-level transforms and sinks", func(t *testing.T) {
		merged := MergeFrameworkConfigs(DefaultGinConfig(), SecondaryView(DefaultMuxConfig()))
		rc := merged.Framework.ResponseContext
		if want := []string{`^net/http\.ResponseWriter$`, ginWriter}; !slices.Equal(rc.WriterTypeRegexes, want) {
			t.Errorf("writer types = %v, want %v (nothing new from mux)", rc.WriterTypeRegexes, want)
		}
		if want := frameworkContentTypeWrites(ginCtx, `^Header$`); !slices.Equal(rc.ContentTypeWrites, want) {
			t.Errorf("content-type writes = %+v, want gin's own %+v", rc.ContentTypeWrites, want)
		}
		if len(rc.BodyTransforms) != 2 || len(rc.BufferSinks) != 1 {
			t.Errorf("transforms %+v / sinks %+v: want mux's scoped ones", rc.BodyTransforms, rc.BufferSinks)
		}
		// Nothing new to match, so the pattern is the one gin derived.
		for _, p := range merged.Framework.ResponsePatterns {
			if p.ContentTypeFromHeaderWrite && p.CallRegex != anyCallRegex(rc.ContentTypeWrites) {
				t.Errorf("content-type pattern CallRegex = %q, want gin's own", p.CallRegex)
			}
		}
	})

	t.Run("an empty writer list on either side keeps the gate off", func(t *testing.T) {
		gateless := func() *APISpecConfig {
			return &APISpecConfig{Framework: FrameworkConfig{ResponseContext: ResponseContextConfig{
				ContentTypeWrites: stdlibContentTypeWrites(),
			}}}
		}
		if got := MergeFrameworkConfigs(gateless(), SecondaryView(DefaultGinConfig())).
			Framework.ResponseContext.WriterTypeRegexes; len(got) != 0 {
			t.Errorf("a secondary switched on a gateless primary's gate: %v", got)
		}
		if got := MergeFrameworkConfigs(DefaultMuxConfig(), gateless()).
			Framework.ResponseContext.WriterTypeRegexes; len(got) != 0 {
			t.Errorf("a gateless secondary's handlers were put behind the primary's gate: %v", got)
		}
	})

	t.Run("a hand-written content-type pattern is left as it stands", func(t *testing.T) {
		primary := DefaultMuxConfig()
		for i := range primary.Framework.ResponsePatterns {
			if primary.Framework.ResponsePatterns[i].ContentTypeFromHeaderWrite {
				primary.Framework.ResponsePatterns[i].CallRegex = `^SetContentType$`
			}
		}
		merged := MergeFrameworkConfigs(primary, SecondaryView(DefaultGinConfig()))
		for _, p := range merged.Framework.ResponsePatterns {
			if p.ContentTypeFromHeaderWrite && p.CallRegex != `^SetContentType$` {
				t.Errorf("hand-written CallRegex rewritten to %q", p.CallRegex)
			}
		}
	})
}
