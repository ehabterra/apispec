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

package routermodel

import (
	"math/rand"
	"slices"
	"testing"
)

// The state must behave like a plain map that is copied at every share, also
// when nodes are changed in place between two copies.
func TestStateIsAMapThatCanBeCopied(t *testing.T) {
	rnd := rand.New(rand.NewSource(1))
	type pair struct {
		tree *node
		want map[int32]int32
	}
	clone := func(m map[int32]int32) map[int32]int32 {
		c := map[int32]int32{}
		for k, v := range m {
			c[k] = v
		}
		return c
	}
	check := func(p pair, step int) {
		t.Helper()
		for k := int32(-40); k < 40; k++ {
			v, ok := p.tree.get(k)
			w, has := p.want[k]
			if ok != has || ok && v[0] != w {
				t.Fatalf("step %d, key %d: got %v %v, want %v %v", step, k, v, ok, w, has)
			}
		}
	}
	larger := func(x, y value) value { return value{max(x[0], y[0])} }
	keep := func(_ int32, v value, _ bool) value { return v }

	cur := pair{want: map[int32]int32{}}
	var kept []pair
	own := uint32(1)
	for step := range 20000 {
		switch rnd.Intn(12) {
		case 0: // keep a copy
			own++
			kept = append(kept, pair{cur.tree, clone(cur.want)})
			if len(kept) > 8 {
				kept = kept[1:]
			}
		case 1: // go on from an earlier copy
			if len(kept) > 0 {
				p := kept[rnd.Intn(len(kept))]
				own++
				cur = pair{p.tree, clone(p.want)}
			}
		case 2: // join with an earlier copy
			if len(kept) > 0 {
				p := kept[rnd.Intn(len(kept))]
				own++
				cur.tree = merge(cur.tree, p.tree, larger, keep)
				for k, v := range p.want {
					if old, ok := cur.want[k]; !ok || v > old {
						cur.want[k] = v
					}
				}
			}
		default:
			k, v := int32(rnd.Intn(80)-40), rnd.Int31n(9)
			cur.tree = cur.tree.set(k, value{v}, own)
			cur.want[k] = v
		}
		check(cur, step)
		if step%50 == 0 {
			for _, p := range kept {
				check(p, step)
			}
		}
	}
}

// One set of keys has one shape, however it was built; that is what makes a
// comparison of two states cheap and exact.
func TestSameStateDoesNotDependOnTheOrderOfWrites(t *testing.T) {
	var a, b *node
	for k := int32(0); k < 200; k++ {
		a = a.set(k, value{k}, 1)
		b = b.set(199-k, value{199 - k}, 1)
	}
	if !sameState(a, b) {
		t.Error("two states with the same contents differ")
	}
	if sameState(a, b.set(7, value{8}, 2)) {
		t.Error("a changed state counts as the same")
	}
}

func TestJoin(t *testing.T) {
	s := newStore(nil)
	for _, c := range []struct{ a, b, want value }{
		{nil, value{1}, value{1}},
		{value{1, 3}, value{3}, value{1, 3}},
		{value{3}, value{1, 3}, value{1, 3}},
		{value{1, 4}, value{2, 4, 6}, value{1, 2, 4, 6}},
	} {
		if got := s.join(c.a, c.b); !slices.Equal(got, c.want) {
			t.Errorf("join(%v, %v) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
	var many value
	for i := range maxAtoms + 1 {
		many = append(many, int32(i))
	}
	if got := s.join(many[:maxAtoms], many[1:]); len(got) != 1 || s.atoms[got[0]] != (aUnk{"too many values"}) {
		t.Errorf("a value with too many parts must become not known, got %v", got)
	}
}

func TestRenderNamesHoles(t *testing.T) {
	if got := render("/a" + hole("prefix") + "/b"); got != "/a{prefix}/b" {
		t.Error(got)
	}
}
