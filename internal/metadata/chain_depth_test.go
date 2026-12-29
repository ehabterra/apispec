package metadata

import (
	"slices"
	"testing"
)

// The depth of a call is its position in the chain, however long the chain is.
// It used to start again at 1 on every other call from the third on (#1213).
func TestChainDepthCountsEveryCall(t *testing.T) {
	const decls = `package p

type Router struct{}

func (r *Router) Group(p string) *Router { return r }
func newRouter() *Router { return &Router{} }

`
	tests := []struct {
		name string
		body string
		root string // ChainRoot of every call named Group
		want []int
	}{
		{
			name: "variable",
			body: `func main() {
	r := &Router{}
	r.Group("/0").Group("/1").Group("/2").Group("/3").Group("/4")
}`,
			root: "r",
			want: []int{0, 1, 2, 3, 4},
		},
		{
			name: "assigned",
			body: `func main() {
	r := &Router{}
	g := r.Group("/0").Group("/1").Group("/2").Group("/3")
	_ = g
}`,
			root: "r",
			want: []int{0, 1, 2, 3},
		},
		{
			// newRouter() is the call at depth 0.
			name: "function call",
			body: `func main() {
	newRouter().Group("/1").Group("/2").Group("/3")
}`,
			root: "",
			want: []int{1, 2, 3},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			meta := metadataFor(t, decls+tt.body)
			var got []int
			for i := range meta.CallGraph {
				e := &meta.CallGraph[i]
				if meta.StringPool.GetString(e.Callee.Name) != "Group" {
					continue
				}
				got = append(got, e.ChainDepth)
				if e.ChainRoot != tt.root {
					t.Errorf("ChainRoot = %q at depth %d, want %q", e.ChainRoot, e.ChainDepth, tt.root)
				}
			}
			slices.Sort(got)
			if !slices.Equal(got, tt.want) {
				t.Errorf("chain depths = %v, want %v", got, tt.want)
			}
		})
	}
}
