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
	"go/token"
	"go/types"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/ssa"
)

// An atom is one thing a value can be. Every atom is comparable, so two atoms
// are the same thing exactly when they are ==.
type atom interface{}

type (
	aStr  struct{ s string } // text; a part that is not known is a hole
	aNum  struct{ n int64 }
	aBool struct{ b bool }
	aNull struct{}
	// aUnk is "not known". It is a value like any other, so it survives a join.
	aUnk struct{ label string }
	// aRef is the address of a cell, or (byval) the struct stored in it.
	aRef struct {
		c     *cell
		byval bool
	}
	// aSeq is a slice: n elements of c from off on; n is -1 when not known.
	aSeq struct {
		c      *cell
		off, n int
	}
	// aFn is a function; c holds a closure's captured values.
	aFn struct {
		f *ssa.Function
		c *cell
	}
	// aBox is a value inside an interface, with its dynamic type.
	aBox struct {
		t types.Type
		v *tuple
	}
	// aExt is a handler that code outside the project wrapped around v.
	aExt struct {
		name  string
		strip string // the prefix http.StripPrefix takes away
		v     *tuple
	}
	aObj struct{ o *object }
	aTup struct{ t *tuple }
)

// object is one router value: where it was made, in which chain of calls and
// loop rounds, and from which other router. Two calls of one helper make two.
type object struct {
	id     int32
	fw     *Framework
	kind   string
	parent *object
	path   string
	pos    token.Pos
	cell   *cell // carries the state that changes: middleware, verbs
	depth  int
	// unknown marks a router that arrived from a place that was not read; its
	// own prefix is not known.
	unknown bool
	why     string
	// open marks a route that takes every path below its own (PathPrefix).
	open bool
	// temp marks a router that a handler makes for one request.
	temp bool
}

func (o *object) root() *object {
	for o.parent != nil {
		o = o.parent
	}
	return o
}

type tuple struct{ vs []value }

// cell is a place in memory: a variable, a field, an element.
type cell struct {
	id     int32
	parent *cell
	sel    string
	typ    types.Type
	kids   []*cell
	base   *cell // the variable or allocation it belongs to
	// field is the declared field or variable, to find its other writers.
	field types.Object
}

// anyIndex names the element whose index is not known.
const anyIndex = "[*]"

type cellKey struct {
	parent *cell
	pos    token.Pos
	name   string
	ctx    int32
}

type value []int32 // sorted atom numbers

// store numbers atoms, cells, tuples and contexts. Numbers are handed out in the
// order the program is read, which is fixed, so results are too.
type store struct {
	atoms  []atom
	ids    map[atom]int32
	cells  map[cellKey]*cell
	byID   []*cell // by cell number; numbers start at 1
	tuples map[string]*tuple
	ctxs   map[[3]int64]int32
	typs   []types.Type
}

func newStore() *store {
	return &store{byID: []*cell{nil}, ids: map[atom]int32{}, cells: map[cellKey]*cell{}, tuples: map[string]*tuple{}, ctxs: map[[3]int64]int32{}}
}

func (s *store) one(a atom) value {
	id, ok := s.ids[a]
	if !ok {
		id = int32(len(s.atoms))
		s.ids[a] = id
		s.atoms = append(s.atoms, a)
	}
	return value{id}
}

func (s *store) unk(label string) value { return s.one(aUnk{label}) }
func (s *store) str(t string) value     { return s.one(aStr{t}) }

// maxAtoms bounds how many things one value can be.
const maxAtoms = 48

func (s *store) join(vs ...value) value {
	var out value
	for _, v := range vs {
		if len(v) == 0 {
			continue
		}
		if len(out) == 0 {
			out = v
			continue
		}
		if slices.Equal(out, v) {
			continue
		}
		m := make(value, 0, len(out)+len(v))
		i, j := 0, 0
		for i < len(out) || j < len(v) {
			switch {
			case j == len(v) || i < len(out) && out[i] < v[j]:
				m = append(m, out[i])
				i++
			case i == len(out) || v[j] < out[i]:
				m = append(m, v[j])
				j++
			default:
				m = append(m, out[i])
				i, j = i+1, j+1
			}
		}
		out = m
	}
	if len(out) > maxAtoms {
		return s.unk("too many values")
	}
	return out
}

func (s *store) tup(vs ...value) *tuple {
	var b strings.Builder
	for _, v := range vs {
		for _, id := range v {
			b.WriteString(strconv.Itoa(int(id)))
			b.WriteByte(',')
		}
		b.WriteByte(';')
	}
	k := b.String()
	t := s.tuples[k]
	if t == nil {
		t = &tuple{vs: slices.Clone(vs)}
		s.tuples[k] = t
	}
	return t
}

// ctx numbers a chain of calls: the chain before it, the call, the loop round.
func (s *store) ctx(up int32, pos token.Pos, round int) int32 {
	k := [3]int64{int64(up), int64(pos), int64(round)}
	id, ok := s.ctxs[k]
	if !ok {
		id = int32(len(s.ctxs) + 1)
		s.ctxs[k] = id
	}
	return id
}

func (s *store) baseCell(ctx int32, pos token.Pos, name string, t types.Type) *cell {
	k := cellKey{pos: pos, name: name, ctx: ctx}
	c := s.cells[k]
	if c == nil {
		c = &cell{id: int32(len(s.byID)), typ: t}
		c.base = c
		s.byID = append(s.byID, c)
		s.cells[k] = c
	}
	return c
}

func (s *store) sub(c *cell, sel string, t types.Type) *cell {
	k := cellKey{parent: c, name: sel}
	d := s.cells[k]
	if d == nil {
		d = &cell{id: int32(len(s.byID)), parent: c, sel: sel, typ: t, base: c.base}
		s.byID = append(s.byID, d)
		s.cells[k] = d
		c.kids = append(c.kids, d)
	}
	return d
}

func index(i int) string { return "[" + strconv.Itoa(i) + "]" }

// canon gives identical types one representative, so aBox stays comparable.
func (s *store) canon(t types.Type) types.Type {
	for _, u := range s.typs {
		if u == t || types.Identical(u, t) {
			return u
		}
	}
	s.typs = append(s.typs, t)
	return t
}

// ---- text with holes ----

const holeMark = "\x00"

// hole is a piece of text that is not known, named after the expression.
func hole(label string) string {
	if label == "" {
		label = "unknown"
	}
	return holeMark + label + holeMark
}

func hasHole(s string) bool { return strings.Contains(s, holeMark) }

func render(s string) string {
	parts := strings.Split(s, holeMark)
	for i := 1; i < len(parts); i += 2 {
		parts[i] = "{" + parts[i] + "}"
	}
	return strings.Join(parts, "")
}

// ---- state: a persistent map from cell to value ----
//
// Every branch of the program needs its own copy, so copies must be free: the
// state is a treap whose nodes never change. Two states made from one share all
// they did not touch, and joining them costs only the difference.

type node struct {
	key  int32
	pri  uint32
	val  value
	l, r *node
}

func priority(k int32) uint32 {
	x := uint32(k) * 2654435769
	x ^= x >> 15
	x *= 2246822519
	return x ^ x>>13
}

func (n *node) get(k int32) (value, bool) {
	for n != nil {
		switch {
		case k < n.key:
			n = n.l
		case k > n.key:
			n = n.r
		default:
			return n.val, true
		}
	}
	return nil, false
}

func above(a, b *node) bool { return a.pri > b.pri || a.pri == b.pri && a.key < b.key }

func split(n *node, k int32) (l, m, r *node) {
	switch {
	case n == nil:
		return nil, nil, nil
	case k < n.key:
		l, m, r = split(n.l, k)
		return l, m, &node{n.key, n.pri, n.val, r, n.r}
	case k > n.key:
		l, m, r = split(n.r, k)
		return &node{n.key, n.pri, n.val, n.l, l}, m, r
	}
	return n.l, n, n.r
}

func (n *node) set(k int32, v value) *node {
	if n == nil {
		return &node{key: k, pri: priority(k), val: v}
	}
	if k == n.key {
		if slices.Equal(n.val, v) {
			return n
		}
		return &node{k, n.pri, v, n.l, n.r}
	}
	x := &node{key: k, pri: priority(k), val: v}
	if above(x, n) {
		x.l, _, x.r = split(n, k)
		return x
	}
	if k < n.key {
		l := n.l.set(k, v)
		if l == n.l {
			return n
		}
		return &node{n.key, n.pri, n.val, l, n.r}
	}
	r := n.r.set(k, v)
	if r == n.r {
		return n
	}
	return &node{n.key, n.pri, n.val, n.l, r}
}

// merge joins two states. both joins a key they share; only is asked about a key
// that one of them lacks (left says it is in a).
func merge(a, b *node, both func(x, y value) value, only func(k int32, v value, left bool) value) *node {
	if a == b {
		return a
	}
	if a == nil || b == nil {
		n, left := a, true
		if a == nil {
			n, left = b, false
		}
		v := only(n.key, n.val, left)
		var l, r *node
		if left {
			l, r = merge(n.l, nil, both, only), merge(n.r, nil, both, only)
		} else {
			l, r = merge(nil, n.l, both, only), merge(nil, n.r, both, only)
		}
		if l == n.l && r == n.r && slices.Equal(v, n.val) {
			return n
		}
		return &node{n.key, n.pri, v, l, r}
	}
	if a.key == b.key {
		v := both(a.val, b.val)
		l, r := merge(a.l, b.l, both, only), merge(a.r, b.r, both, only)
		if l == a.l && r == a.r && slices.Equal(v, a.val) {
			return a
		}
		return &node{a.key, a.pri, v, l, r}
	}
	if above(a, b) {
		bl, _, br := split(b, a.key)
		v := only(a.key, a.val, true)
		l, r := merge(a.l, bl, both, only), merge(a.r, br, both, only)
		if l == a.l && r == a.r && slices.Equal(v, a.val) {
			return a
		}
		return &node{a.key, a.pri, v, l, r}
	}
	al, _, ar := split(a, b.key)
	return &node{b.key, b.pri, only(b.key, b.val, false), merge(al, b.l, both, only), merge(ar, b.r, both, only)}
}

func sameState(a, b *node) bool {
	if a == b {
		return true
	}
	if a == nil || b == nil || a.key != b.key || !slices.Equal(a.val, b.val) {
		return false
	}
	return sameState(a.l, b.l) && sameState(a.r, b.r)
}
