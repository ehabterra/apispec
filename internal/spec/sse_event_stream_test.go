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
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
)

// ginMatchingResponsePatterns returns every gin response pattern that matches
// the call, so a test can say both "this pattern" and "no other".
func ginMatchingResponsePatterns(meta *metadata.Metadata, edge *metadata.CallGraphEdge) []ResponsePattern {
	cfg := DefaultGinConfig()
	cp := NewContextProvider(meta)
	var out []ResponsePattern
	for _, p := range cfg.Framework.ResponsePatterns {
		if NewResponsePatternMatcher(p, cfg, cp).MatchNode(sweepNode(edge)) {
			out = append(out, p)
		}
	}
	return out
}

// TestGinSSEventPattern pins gin's SSE helper as a response (issue #374):
// c.SSEvent on gin's Context is an event-stream body of text with no status of
// its own, and a method of the same name on any other type is not.
func TestGinSSEventPattern(t *testing.T) {
	meta := exSweepMeta()
	call := func(name, pkg, recv string) *metadata.CallGraphEdge {
		return sweepEdge(meta, "handler", "example.com/app", name, pkg, recv, "")
	}

	t.Run("SSEvent on gin's Context", func(t *testing.T) {
		got := ginMatchingResponsePatterns(meta, call("SSEvent", "github.com/gin-gonic/gin", "*Context"))
		if len(got) != 1 {
			t.Fatalf("matched %d patterns, want exactly the SSEvent one: %+v", len(got), got)
		}
		p := got[0]
		if p.DefaultContentType != contentTypeEventStream || !p.TextBody || p.TypeFromArg {
			t.Errorf("pattern = %+v, want a text event-stream body that types no argument", p)
		}
		// Status -1: SSEvent writes none, so a c.Status ahead of it wins.
		if p.StatusFromArg || p.DefaultStatus != 0 || p.ImplicitStatus != http.StatusOK {
			t.Errorf("status = (fromArg %v, default %d, implicit %d), want implicit 200 only",
				p.StatusFromArg, p.DefaultStatus, p.ImplicitStatus)
		}
		if !p.SetsContentType {
			t.Error("sse.Event sets its Content-Type unconditionally; the pattern must say so")
		}
	})

	t.Run("SSEvent on another type", func(t *testing.T) {
		if got := ginMatchingResponsePatterns(meta, call("SSEvent", "example.com/app", "bus")); len(got) != 0 {
			t.Errorf("a non-gin SSEvent matched %+v", got)
		}
	})

	t.Run("Stream is no response by itself", func(t *testing.T) {
		// c.Stream loops a step closure and flushes; it declares nothing. The
		// events are the SSEvent calls inside the closure.
		if got := ginMatchingResponsePatterns(meta, call("Stream", "github.com/gin-gonic/gin", "*Context")); len(got) != 0 {
			t.Errorf("c.Stream matched %+v", got)
		}
	})

	t.Run("extracted body", func(t *testing.T) {
		cfg := DefaultGinConfig()
		var sse ResponsePattern
		for _, p := range cfg.Framework.ResponsePatterns {
			if p.CallRegex == `^SSEvent$` {
				sse = p
			}
		}
		m := NewResponsePatternMatcher(sse, cfg, NewContextProvider(meta))
		name := metadata.NewCallArgument(meta)
		name.SetKind(metadata.KindLiteral)
		name.SetValue(`"message"`)
		edge := call("SSEvent", "github.com/gin-gonic/gin", "*Context")
		edge.Args = []*metadata.CallArgument{name, mkIdent(meta, "ev", "Event")}
		got := m.ExtractResponse(sweepNode(edge), &RouteInfo{Response: map[string]*ResponseInfo{}})
		if len(got) != 1 {
			t.Fatalf("got %d responses, want 1", len(got))
		}
		r := got[0]
		if r.ContentType != contentTypeEventStream || r.BodyType != "" ||
			r.Schema == nil || r.Schema.Type != "string" || r.Schema.Format != "" {
			t.Errorf("response = (ct %q, body %q, schema %+v), want text/event-stream {type: string}",
				r.ContentType, r.BodyType, r.Schema)
		}
		if r.ImplicitStatus != http.StatusOK {
			t.Errorf("implicit status = %d, want 200", r.ImplicitStatus)
		}
	})
}

// TestMediaTypeSchemaEventStream pins the media-type boundary: bytes documented
// under text/event-stream are text, whatever wrote them; other media types and
// typed bodies keep their schema, and the shared schema is never mutated.
func TestMediaTypeSchemaEventStream(t *testing.T) {
	binary := func() *Schema { return &Schema{Type: "string", Format: "binary"} }

	for _, ct := range []string{"text/event-stream", "text/event-stream; charset=utf-8", "Text/Event-Stream"} {
		in := binary()
		got := mediaTypeSchema(ct, in)
		if got.Type != "string" || got.Format != "" {
			t.Errorf("%s: schema = %+v, want {type: string}", ct, got)
		}
		if in.Format != "binary" {
			t.Errorf("%s: the input schema was mutated", ct)
		}
	}

	in := binary()
	if got := mediaTypeSchema("text/csv", in); got != in {
		t.Errorf("text/csv schema = %+v, want it unchanged", got)
	}
	typed := &Schema{Ref: "#/components/schemas/Event"}
	if got := mediaTypeSchema("text/event-stream", typed); got != typed {
		t.Errorf("a typed event-stream schema was replaced: %+v", got)
	}
	if got := mediaTypeSchema("text/event-stream", nil); got != nil {
		t.Errorf("a nil schema became %+v", got)
	}
}

// TestConstantValueReadsEvaluatedConstant: an identifier or selector go/types
// evaluated as a string constant carries its value, which is the only way to
// read a constant declared outside the analysed packages — echo's
// HeaderContentType (issue #374).
func TestConstantValueReadsEvaluatedConstant(t *testing.T) {
	meta := exSweepMeta()
	cp := NewContextProvider(meta)

	sel := metadata.NewCallArgument(meta)
	sel.SetKind(metadata.KindSelector)
	sel.X = mkIdent(meta, "echo", "")
	sel.Sel = mkIdent(meta, "HeaderContentType", "string")
	sel.SetValue(`"Content-Type"`)
	if got, ok := cp.ConstantValue(sel); !ok || got != "Content-Type" {
		t.Errorf("evaluated selector = (%q, %v), want (Content-Type, true)", got, ok)
	}

	id := mkIdent(meta, "mediaType", "string")
	id.SetValue(`"text/event-stream"`)
	if got, ok := cp.ConstantValue(id); !ok || got != "text/event-stream" {
		t.Errorf("evaluated ident = (%q, %v), want (text/event-stream, true)", got, ok)
	}

	// Without the evaluated value an external constant is still unknowable.
	bare := metadata.NewCallArgument(meta)
	bare.SetKind(metadata.KindSelector)
	bare.X = mkIdent(meta, "echo", "")
	bare.Sel = mkIdent(meta, "HeaderContentType", "string")
	if got, ok := cp.ConstantValue(bare); ok {
		t.Errorf("an unevaluated external constant resolved to %q", got)
	}
}
