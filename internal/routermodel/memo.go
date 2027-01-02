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
	"slices"

	"golang.org/x/tools/go/ssa"
)

// A program calls the same small functions again and again with the same
// arguments: the middleware of a group is wrapped anew for each of its routes.
// What such a call gives and writes is remembered. It is used again only while
// everything the call read still holds the same values, and the new memory it
// leaves behind is made anew each time, so two calls never share it.

type (
	memoKey struct {
		fn      *ssa.Function
		args    *tuple
		bind    *cell
		helpers int
		smeared int
	}
	memo struct {
		reads  []read
		shapes map[*cell]int
		out    value
		cells  []kept // the new memory that out and writes lead to
		writes []kept // what it wrote elsewhere
	}
	read struct {
		id int32
		v  value
		ok bool
	}
	kept struct {
		c           *cell
		v, born     value
		has, isBorn bool
	}

	// recorder watches one call.
	recorder struct {
		up     *recorder
		first  int32          // cells from this number on are new
		had    map[int32]bool // what is in reads
		reads  []read
		wrote  map[int32]bool
		writes []int32
		shapes map[*cell]int // how many parts a cell had when they were listed
		no     bool          // the call did something that cannot be repeated
	}
)

const (
	maxReads = 256 // things one remembered call may depend on
	maxMemos = 4   // remembered calls for the same arguments
	maxKept  = 128 // new cells one remembered call may return
	// maxWalk bounds the values looked through to remember one call. A call
	// that needs more is not remembered, and is read again the next time.
	maxWalk = 100_000
)

// visit is what one walk over values has been through. Values refer to each
// other, and one is reached by many paths: walking it again for each takes time
// that doubles with every level (issue #1342).
type visit struct {
	cells map[*cell]bool
	atoms map[int32]bool
}

// look counts one value a walk looks through, and stops the run when it must.
func (in *interp) look() {
	in.meter.spend(1)
	in.sl.run.Check()
}

func (r *recorder) isNew(c *cell) bool { return c.base.id >= r.first && c.base.ctx != 0 }

// get reads the state.
func (in *interp) get(id int32) (value, bool) {
	v, ok := in.st.get(id)
	if r := in.rec; r != nil && !r.no {
		k := id
		if k < 0 {
			k = -k
		}
		if !r.isNew(in.byID[k]) {
			r.read(read{id, v, ok})
		}
	}
	return v, ok
}

// getFrom reads an earlier state of the same call.
func (in *interp) getFrom(st *node, id int32) (value, bool) {
	now := in.share()
	in.st = st
	v, ok := in.get(id)
	in.st = now
	return v, ok
}

func (r *recorder) read(x read) {
	if r.had[x.id] || r.wrote[x.id] {
		return
	}
	if len(r.reads) == maxReads {
		r.no = true
		return
	}
	r.had[x.id] = true
	r.reads = append(r.reads, x)
}

// put writes the state.
func (in *interp) put(id int32, v value) {
	if r := in.rec; r != nil && !r.no {
		if !r.isNew(in.byID[max(id, -id)]) && !r.wrote[id] {
			// On a path that does not write, the value from before stays: the
			// result depends on it.
			old, ok := in.st.get(id)
			r.read(read{id, old, ok})
			r.wrote[id] = true
			r.writes = append(r.writes, id)
			r.no = r.no || len(r.writes) > maxReads
		}
	}
	in.st = in.st.set(id, v, in.own)
}

// share gives the state to keep: from here on it does not change.
func (in *interp) share() *node {
	in.own++
	return in.st
}

// parts lists the parts of a cell.
func (in *interp) parts(c *cell) []*cell {
	if r := in.rec; r != nil && !r.no && !r.isNew(c) {
		if _, had := r.shapes[c]; !had {
			r.shapes[c] = len(c.kids)
		}
	}
	return c.kids
}

// once marks the running calls as ones that cannot be remembered.
func (in *interp) once() {
	for r := in.rec; r != nil; r = r.up {
		r.no = true
	}
}

// remember runs a helper, or repeats what it gave before.
func (in *interp) remember(g *ssa.Function, args []value, bind *cell, ctx int32) value {
	if in.collect != nil {
		in.once()
		return pack(in, in.run(g, args, bind, ctx))
	}
	k := memoKey{g, in.tup(args...), bind, in.helpers, len(in.smeared)}
	for _, m := range in.memos[k] {
		if in.holds(m) {
			return in.repeat(m, ctx)
		}
	}
	start := in.share()
	r := &recorder{up: in.rec, first: int32(len(in.byID)), had: map[int32]bool{}, wrote: map[int32]bool{}, shapes: map[*cell]int{}}
	in.rec = r
	out := pack(in, in.run(g, args, bind, ctx))
	in.rec = r.up
	if r.no || in.over || in.dead {
		if r.up != nil {
			r.up.no = true
		}
		return out
	}
	if up := r.up; up != nil && !up.no {
		for _, x := range r.reads {
			if !up.isNew(in.byID[max(x.id, -x.id)]) {
				up.read(x)
			}
		}
		for c, n := range r.shapes {
			if _, had := up.shapes[c]; !had && !up.isNew(c) {
				up.shapes[c] = n
			}
		}
	}
	m := &memo{reads: r.reads, shapes: r.shapes, out: out}
	made := &visit{map[*cell]bool{}, map[int32]bool{}}
	if !in.keep(m, r, out, made) {
		return in.unkept(r, out)
	}
	for _, id := range r.writes {
		x := kept{c: in.byID[max(id, -id)]}
		if v, _ := in.st.get(id); id < 0 {
			x.born, x.isBorn = v, true
		} else {
			x.v, x.has = v, true
		}
		if !in.keep(m, r, x.v, made) {
			return in.unkept(r, out)
		}
		m.writes = append(m.writes, x)
	}
	// What the call made and nobody can reach is gone.
	in.st = start
	for _, x := range m.writes {
		in.restore(x.c, x)
	}
	for _, x := range m.cells {
		in.restore(x.c, x)
	}
	if len(in.memos[k]) < maxMemos {
		in.memos[k] = append(in.memos[k], m)
		in.memoLog = append(in.memoLog, k)
	}
	return out
}

// unkept leaves the state as the call left it.
func (in *interp) unkept(r *recorder, out value) value {
	for _, id := range r.writes {
		v, _ := in.st.get(id)
		in.put(id, v)
	}
	return out
}

func (in *interp) restore(c *cell, x kept) {
	if x.isBorn {
		in.put(-c.id, x.born)
	}
	if x.has {
		in.put(c.id, x.v)
	}
}

// keep collects the new memory a value leads to.
func (in *interp) keep(m *memo, r *recorder, v value, seen *visit) bool {
	return in.cellsOf(v, seen.atoms, func(c *cell) bool {
		c = c.base
		if !r.isNew(c) || seen.cells[c] {
			return true
		}
		seen.cells[c] = true
		var walk func(c *cell) bool
		walk = func(c *cell) bool {
			if len(m.cells) == maxKept {
				return false
			}
			x := kept{c: c}
			x.v, x.has = in.st.get(c.id)
			x.born, x.isBorn = in.st.get(-c.id)
			m.cells = append(m.cells, x)
			if !in.keep(m, r, x.v, seen) {
				return false
			}
			for _, k := range c.kids {
				if !walk(k) {
					return false
				}
			}
			return true
		}
		return walk(c)
	})
}

// cellsOf calls do for each cell a value points to, looking through each value
// once. It gives up on a router, and when there is too much to look through.
func (in *interp) cellsOf(v value, seen map[int32]bool, do func(*cell) bool) bool {
	for _, id := range v {
		if seen[id] {
			continue
		}
		seen[id] = true
		in.look()
		if len(seen) > maxWalk {
			return false
		}
		ok := true
		switch a := in.atoms[id].(type) {
		case aRef:
			ok = do(a.c)
		case aSeq:
			ok = do(a.c)
		case aFn:
			ok = a.c == nil || do(a.c)
		case aBox:
			ok = in.cellsIn(a.v, seen, do)
		case aExt:
			ok = in.cellsIn(a.v, seen, do)
		case aIter:
			ok = in.cellsIn(a.v, seen, do)
		case aTup:
			ok = in.cellsIn(a.t, seen, do)
		case aObj:
			ok = false
		}
		if !ok {
			return false
		}
	}
	return true
}

func (in *interp) cellsIn(t *tuple, seen map[int32]bool, do func(*cell) bool) bool {
	for _, v := range t.vs {
		if !in.cellsOf(v, seen, do) {
			return false
		}
	}
	return true
}

func (in *interp) holds(m *memo) bool {
	for _, x := range m.reads {
		if v, ok := in.st.get(x.id); ok != x.ok || !slices.Equal(v, x.v) {
			return false
		}
	}
	for c, n := range m.shapes {
		if len(c.kids) != n {
			return false
		}
	}
	return true
}

func (in *interp) repeat(m *memo, ctx int32) value {
	for _, x := range m.reads {
		in.get(x.id) // the call around this one depends on it too
	}
	for c := range m.shapes {
		in.parts(c)
	}
	if len(m.cells) == 0 {
		for _, x := range m.writes {
			in.restore(x.c, x)
		}
		return m.out
	}
	to := map[*cell]*cell{}
	for _, x := range m.cells {
		c := x.c
		var d *cell
		if c.parent == nil {
			d = in.newCell(cellKey{at: c.at, pos: c.pos, name: c.name, ctx: in.ctx(ctx, token.Pos(-2), int(c.ctx))}, c.typ)
		} else {
			d = in.sub(to[c.parent], c.sel, c.typ)
		}
		d.field = c.field
		to[c] = d
	}
	done := map[int32]value{}
	for _, x := range m.cells {
		x.v, x.born = in.moved(x.v, to, done), in.moved(x.born, to, done)
		in.restore(to[x.c], x)
	}
	for _, x := range m.writes {
		x.v = in.moved(x.v, to, done)
		in.restore(x.c, x)
	}
	return in.moved(m.out, to, done)
}

// moved is a value with the cells of one call exchanged for those of another.
// done holds what each value looked through has become.
func (in *interp) moved(v value, to map[*cell]*cell, done map[int32]value) value {
	if len(v) == 0 {
		return v
	}
	changed := false
	tup := func(t *tuple) *tuple {
		vs := make([]value, len(t.vs))
		for i, w := range t.vs {
			vs[i] = in.moved(w, to, done)
		}
		return in.tup(vs...)
	}
	// The values of the parts are moved first: they use the same buffer.
	ids := make([]value, len(v))
	for i, id := range v {
		if w, ok := done[id]; ok {
			ids[i] = w
			changed = changed || w[0] != id
			continue
		}
		in.look()
		a := in.atoms[id]
		switch x := a.(type) {
		case aRef:
			if d := to[x.c]; d != nil {
				a = aRef{d, x.byval}
			}
		case aSeq:
			if d := to[x.c]; d != nil {
				a = aSeq{d, x.off, x.n}
			}
		case aFn:
			if d := to[x.c]; x.c != nil && d != nil {
				a = aFn{x.f, d}
			}
		case aBox:
			a = aBox{x.t, tup(x.v)}
		case aExt:
			a = aExt{x.name, x.fn, x.strip, tup(x.v)}
		case aIter:
			a = aIter{tup(x.v), x.pairs}
		case aTup:
			a = aTup{tup(x.t)}
		}
		ids[i] = in.one(a)
		done[id] = ids[i]
		changed = changed || ids[i][0] != id
	}
	if !changed {
		return v
	}
	all := in.gather(nil)
	for _, w := range ids {
		all.add(w)
	}
	return all.value()
}
