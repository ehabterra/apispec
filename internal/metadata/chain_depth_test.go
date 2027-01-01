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

package metadata

import (
	"fmt"
	"strings"
	"testing"
)

func TestChainDepthIncreasesAcrossLongChain(t *testing.T) {
	meta := metadataFor(t, `package p

type Router struct{}

func (r *Router) Group(p string) *Router { return r }

func api(r *Router) *Router {
	return r.Group("/g0").Group("/g1").Group("/g2").Group("/g3").Group("/g4").Group("/g5").Group("/g6").Group("/g7").Group("/g8").Group("/g9").Group("/g10").Group("/g11")
}
`)
	groups := groupEdgesByArg(t, meta)
	if len(groups) != 12 {
		t.Fatalf("got %d Group edges, want 12", len(groups))
	}
	for i := 0; i < 12; i++ {
		wantArg := fmt.Sprintf("/g%d", i)
		e := groups[wantArg]
		if e == nil {
			t.Fatalf("missing Group(%q) edge", wantArg)
		}
		if e.ChainDepth != i {
			t.Errorf("Group(%q): ChainDepth = %d, want %d", wantArg, e.ChainDepth, i)
		}
		if e.ChainRoot != "r" {
			t.Errorf("Group(%q): ChainRoot = %q, want %q", wantArg, e.ChainRoot, "r")
		}
	}
}

func TestChainDepthIncreasesFromSelectorRoot(t *testing.T) {
	meta := metadataFor(t, `package p

type Router struct{}
type Server struct{ r *Router }

func (r *Router) Group(p string) *Router { return r }

func api(s *Server) *Router {
	return s.r.Group("/g0").Group("/g1").Group("/g2").Group("/g3")
}
`)
	groups := groupEdgesByArg(t, meta)
	if len(groups) != 4 {
		t.Fatalf("got %d Group edges, want 4", len(groups))
	}
	for i := 0; i < 4; i++ {
		wantArg := fmt.Sprintf("/g%d", i)
		e := groups[wantArg]
		if e == nil {
			t.Fatalf("missing Group(%q) edge", wantArg)
		}
		if e.ChainDepth != i {
			t.Errorf("Group(%q): ChainDepth = %d, want %d", wantArg, e.ChainDepth, i)
		}
	}
}

func groupEdgesByArg(t *testing.T, meta *Metadata) map[string]*CallGraphEdge {
	t.Helper()
	out := make(map[string]*CallGraphEdge)
	for i := range meta.CallGraph {
		e := &meta.CallGraph[i]
		if meta.StringPool.GetString(e.Callee.Name) != "Group" || len(e.Args) == 0 {
			continue
		}
		val := strings.Trim(e.Args[0].GetValue(), `"`)
		out[val] = e
	}
	return out
}
