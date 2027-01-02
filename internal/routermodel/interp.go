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
	"go/constant"
	"go/token"
	"go/types"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/ssa"
)

// Limits on the work, all counted in total and not per depth: a chain of calls
// is short even when the number of chains is not.
const (
	maxInstrs = 30_000_000 // instructions read in one run
	// The first reading of a program ends at firstRounds, firstInstrs or
	// firstPlaces, and the program is read again with fewer loops unrolled
	// (see Analyze). Each is about three times what gitea, the largest project
	// measured, needs: 34,443 rounds, 1.7 million instructions and 15,000
	// places. firstPlaces counts the places of all routes together, since
	// maxPlaces counts per route and many routes multiply it.
	firstRounds = 100_000
	firstInstrs = 5_000_000
	firstPlaces = 100_000
	// firstRegistrations bounds the registrations read: one costs far more
	// than an instruction, and unrolled loops make them by the million.
	firstRegistrations = 100_000
	maxRounds          = 300 // rounds of one loop read one by one
	// maxUnrolled bounds the rounds of all loops read one by one in the second
	// reading, in all the programs.
	maxUnrolled = 200_000
	// shortRounds are read one by one even then. Read as a whole, a loop is
	// passed over until nothing changes, so short loops inside each other would
	// cost far more than their rounds do.
	shortRounds   = 4
	maxDepth      = 120  // calls inside calls
	maxHelperSize = 400  // instructions of a helper that has no routing in it
	maxHelperNest = 8    // such helpers inside each other
	maxHelperCost = 4000 // instructions read for one call of such a helper, with all it calls
	maxWrappers   = 30   // handlers around each other
	maxArms       = 3    // branches followed one arm at a time in a function
	maxElements   = 1024 // elements of a slice kept apart
)

type interp struct {
	*store
	sl  *slicer
	tab *table

	st     *node
	stack  []*ssa.Function
	rounds int // the loops being read, in every function of stack
	// cutShort is set when something was read with less care because the run
	// had spent its rounds.
	cutShort bool
	own      uint32    // see node
	rec      *recorder // watches the innermost helper
	memos    map[memoKey][]*memo
	memoLog  []memoKey // the order in which memos was filled
	handed   [][]value // the arguments of each call in stack
	helpers  int
	instrs   int
	seen     map[*types.Func]bool
	before   map[*types.Func]bool // functions an earlier reading of the program reached
	waited   map[*types.Func]bool // writers for which a value was not known, because they had not run
	inited   map[*ssa.Package]bool
	limit    int  // where the helper being read must have ended; 0: no limit
	over     bool // it did not
	costly   map[*ssa.Function]bool
	marked   []*types.Func // the order in which seen was filled
	loops    map[*ssa.Function]*shape
	smeared  map[types.Object]bool // fields written through an address not known

	objects   map[objectKey]*object
	regs      map[regKey]*registration
	regList   []*registration
	mounts    map[*object][]link
	mountedAt []token.Pos // calls that look like a route and mount a router
	served    map[*object]bool
	anyServed bool
	hidden    bool                 // a server runs a handler that was not read
	late      []aFn                // functions that code outside the project will call
	outer     map[*object][]handed // what is wrapped around a served router
	sites     []token.Pos

	collect     *[]handed // set while a handler is run to see where it goes
	collectFrom int       // the part of the stack that belongs to that run
	tracing     int
	traces      traces                 // what the walk through handlers has found
	dead        bool                   // the last call never returns (log.Fatal)
	deep        *ssa.Function          // the one that calls itself for the last time it is read
	recursed    map[*ssa.Function]bool // those that would go on
	notes       map[Note]bool
	exhausted   bool
	cut         string // the first limit that left something out
}

type frame struct {
	fn     *ssa.Function
	env    []value // by the numbers in shape.slots
	pend   map[ssa.Value]value
	in     []*node // these three by block number
	live   []bool
	open   []bool // its condition was not decided
	arms   map[ssa.Value]bool
	bind   *cell
	ctx    int32
	rets   []value
	retSt  *node
	done   bool     // some path returned
	defers []func() // deferred calls, run where the function ends
	shape  *shape
	inside []*round // the loops being read, outermost first
}

// wait keeps what a phi gets until its block is read.
func (f *frame) wait(p *ssa.Phi, v value) {
	if f.pend == nil {
		f.pend = map[ssa.Value]value{}
	}
	f.pend[p] = v
}

// round is one reading of a loop's body.
type round struct {
	l    *loop
	left bool // some path went from the body to the code after the loop
}

// shape is what the interpreter needs to know about a function's blocks.
type shape struct {
	order []*ssa.BasicBlock
	loops map[*ssa.BasicBlock]*loop
	split []ssa.Value // conditions worth following one arm at a time
	size  int
	// slots numbers the values of the function: every call has its own set.
	slots map[ssa.Value]int32
}

type loop struct {
	body map[*ssa.BasicBlock]bool
	out  []ssa.Value // values made inside and read outside
}

func newInterp(sl *slicer, before map[*types.Func]bool) *interp {
	return &interp{
		store: newStore(sl.meter), sl: sl, tab: sl.tab, before: before,
		seen: map[*types.Func]bool{}, loops: map[*ssa.Function]*shape{}, inited: map[*ssa.Package]bool{}, costly: map[*ssa.Function]bool{},
		smeared: map[types.Object]bool{}, waited: map[*types.Func]bool{}, memos: map[memoKey][]*memo{}, objects: map[objectKey]*object{}, regs: map[regKey]*registration{},
		mounts: map[*object][]link{}, served: map[*object]bool{}, notes: map[Note]bool{}, outer: map[*object][]handed{},
	}
}

// ---- functions, blocks, loops ----

func (in *interp) shapeOf(fn *ssa.Function) *shape {
	if s := in.loops[fn]; s != nil {
		return s
	}
	s := &shape{loops: map[*ssa.BasicBlock]*loop{}, slots: map[ssa.Value]int32{}}
	in.loops[fn] = s
	for _, p := range fn.Params {
		s.slots[p] = int32(len(s.slots))
	}
	for _, b := range fn.Blocks {
		for _, ins := range b.Instrs {
			if v, ok := ins.(ssa.Value); ok {
				s.slots[v] = int32(len(s.slots))
			}
		}
	}
	seen := make([]bool, len(fn.Blocks))
	var walk func(b *ssa.BasicBlock)
	walk = func(b *ssa.BasicBlock) {
		seen[b.Index] = true
		for i := len(b.Succs) - 1; i >= 0; i-- {
			if !seen[b.Succs[i].Index] {
				walk(b.Succs[i])
			}
		}
		s.order = append(s.order, b)
	}
	walk(fn.Blocks[0])
	slices.Reverse(s.order)
	for _, b := range s.order {
		s.size += len(b.Instrs)
		for _, h := range b.Succs {
			if !h.Dominates(b) {
				continue
			}
			l := s.loops[h]
			if l == nil {
				l = &loop{body: map[*ssa.BasicBlock]bool{h: true}}
				s.loops[h] = l
			}
			for work := []*ssa.BasicBlock{b}; len(work) > 0; {
				x := work[len(work)-1]
				work = work[:len(work)-1]
				if !l.body[x] {
					l.body[x] = true
					work = append(work, x.Preds...)
				}
			}
		}
	}
	for _, l := range s.loops {
		for _, b := range s.order {
			if !l.body[b] {
				continue
			}
			for _, ins := range b.Instrs {
				v, ok := ins.(ssa.Value)
				if !ok || v.Referrers() == nil {
					continue
				}
				if slices.ContainsFunc(*v.Referrers(), func(r ssa.Instruction) bool { return !l.body[r.Block()] }) {
					l.out = append(l.out, v)
				}
			}
		}
	}
	s.split = in.armsWorthFollowing(s)
	return s
}

// armsWorthFollowing lists conditions whose two arms must not be mixed: the same
// condition is asked twice, or one branch chooses two values that belong
// together (a prefix and a router). Joining those would invent a path.
func (in *interp) armsWorthFollowing(s *shape) (out []ssa.Value) {
	asked := map[ssa.Value]int{}
	chosen := map[ssa.Value]int{}
	for _, b := range s.order {
		if i, ok := b.Instrs[len(b.Instrs)-1].(*ssa.If); ok && s.loops[b] == nil {
			asked[i.Cond]++
		}
		d := b.Idom()
		if d == nil || s.loops[b] != nil {
			continue
		}
		i, ok := d.Instrs[len(d.Instrs)-1].(*ssa.If)
		if !ok || s.loops[d] != nil {
			continue
		}
		for _, p := range phis(b) {
			if in.matters(p.Type()) {
				chosen[i.Cond]++
			}
		}
	}
	for _, b := range s.order {
		i, ok := b.Instrs[len(b.Instrs)-1].(*ssa.If)
		if !ok || slices.Contains(out, i.Cond) || len(out) == maxArms {
			continue
		}
		if n := chosen[i.Cond]; n > 1 || n == 1 && asked[i.Cond] > 1 {
			out = append(out, i.Cond)
		}
	}
	return out
}

// matters reports types that decide where a route is: routers, text, handlers.
func (in *interp) matters(t types.Type) bool {
	if _, ok := in.tab.kindOf(t); ok {
		return true
	}
	return isString(t) || in.sl.isHandler(t)
}

func phis(b *ssa.BasicBlock) (r []*ssa.Phi) {
	for _, i := range b.Instrs {
		p, ok := i.(*ssa.Phi)
		if !ok {
			break
		}
		r = append(r, p)
	}
	return r
}

func outermost(fn *ssa.Function) *types.Func {
	for fn.Parent() != nil {
		fn = fn.Parent()
	}
	if fn.Origin() != nil {
		fn = fn.Origin()
	}
	o, _ := fn.Object().(*types.Func)
	return o
}

// closures lists the functions among the arguments.
func (in *interp) closures(args []value) (out []*ssa.Function) {
	for _, v := range args {
		for _, id := range v {
			if a, ok := in.atoms[id].(aFn); ok {
				out = append(out, a.f)
			}
		}
	}
	return out
}

// run reads a function once for one call of it.
func (in *interp) run(fn *ssa.Function, args []value, bind *cell, ctx int32) []value {
	n := 0
	passed := in.closures(args)
	fresh := len(passed) > 0
	for i, s := range in.stack {
		if s != fn {
			continue
		}
		n++
		// Group(path, func() { Group(path, func() { ... }) }) is nesting, not a
		// function that calls itself: each level hands over another closure,
		// and a program has only so many.
		if slices.Equal(in.closures(in.handed[i]), passed) {
			fresh = false
		}
	}
	if len(in.stack) > maxDepth {
		in.stop("too many calls inside each other")
	}
	if n > 2 && !fresh || len(in.stack) > maxDepth || in.exhausted {
		in.once()
		in.note(fn.Pos(), "a function that calls itself, or too many calls inside each other; not followed further")
		if in.recursed == nil {
			in.recursed = map[*ssa.Function]bool{}
		}
		in.recursed[fn] = true
		in.unfollowed(fn, args)
		return in.unknownResults(fn.Signature, fn.Name())
	}
	in.stack, in.handed = append(in.stack, fn), append(in.handed, args)
	deep := in.deep
	if n >= 2 {
		in.deep = fn
	}
	defer func() {
		in.stack, in.handed, in.deep = in.stack[:len(in.stack)-1], in.handed[:len(in.handed)-1], deep
	}()
	if o := outermost(fn); o != nil && !in.seen[o] {
		in.seen[o] = true
		in.marked = append(in.marked, o)
	}
	s := in.shapeOf(fn)
	split := s.split
	if in.helpers > 0 && !in.givesRouter(fn.Signature) {
		split = nil // only text, or less: joining is good enough
	}
	start := in.share()
	var rets []value
	var end *node
	done := false
	for bits := 0; bits < 1<<len(split); bits++ {
		in.st = start
		f := &frame{
			fn: fn, env: make([]value, len(s.slots)), in: make([]*node, len(fn.Blocks)), bind: bind, ctx: ctx, shape: s,
		}
		marks := make([]bool, 2*len(fn.Blocks))
		f.live, f.open = marks[:len(fn.Blocks)], marks[len(fn.Blocks):]
		if len(split) > 0 {
			f.arms = make(map[ssa.Value]bool, len(split))
		}
		for i, c := range split {
			f.arms[c] = bits>>i&1 == 0
		}
		for i, p := range fn.Params {
			if i < len(args) {
				f.env[s.slots[p]] = args[i]
			} else {
				f.env[s.slots[p]] = in.unk(p.Name())
			}
		}
		f.live[0], f.in[0] = true, in.share()
		in.region(f, nil, nil)
		if in.over {
			return in.unknownResults(fn.Signature, fn.Name())
		}
		if !f.done {
			continue
		}
		for i, v := range f.rets {
			if i >= len(rets) {
				rets = append(rets, nil)
			}
			rets[i] = in.join(rets[i], v)
		}
		if done {
			end = in.joinStates(end, f.retSt)
		} else {
			end, done = f.retSt, true
		}
	}
	if !done { // it never returns; keep what it did before it stopped
		in.dead = true
		return in.unknownResults(fn.Signature, fn.Name())
	}
	in.st = end
	return rets
}

func (in *interp) region(f *frame, l *loop, head *ssa.BasicBlock) {
	for _, b := range f.shape.order {
		if in.over {
			return
		}
		if l != nil && !l.body[b] || !f.live[b.Index] {
			continue
		}
		if inner := f.shape.loops[b]; inner != nil && b != head {
			in.loop(f, b, inner)
			continue
		}
		in.block(f, b)
	}
}

// loop reads each round on its own while what ends the loop is known, so the
// values of one row stay together. Otherwise it joins until nothing changes.
func (in *interp) loop(f *frame, h *ssa.BasicBlock, l *loop) {
	// Only in the second reading, since what leaves such a loop is then not
	// known, and a route can be named or chosen by it. Not in a helper that is
	// read up to a cost: what it returns after more work than that is not known.
	if in.sl.whole && in.limit == 0 && l.onlyCounts() {
		in.count(f, h, l)
		return
	}
	base := f.ctx
	at := token.Pos(-1 - h.Index)
	exits := map[ssa.Value]value{}
	joined := false
	// for { ... } is ended by a break, which can be under any condition in it.
	_, counted := h.Instrs[len(h.Instrs)-1].(*ssa.If)
	for b := range l.body {
		f.open[b.Index] = false
	}
	var prev *node
	was := map[ssa.Value]value{}
	for n := 0; ; n++ {
		if joined {
			f.ctx = in.ctx(base, at, -1)
			next := in.joinStates(prev, f.in[h.Index])
			changed := !sameState(prev, next)
			f.in[h.Index] = next
			for _, p := range phis(h) {
				v := in.widen(in.join(was[p], f.pend[p]))
				changed = changed || !slices.Equal(v, was[p])
				f.wait(p, v)
			}
			if !changed || n > maxRounds+20 {
				f.live[h.Index] = false
				break
			}
		} else {
			f.ctx = in.ctx(base, at, n)
		}
		prev = f.in[h.Index]
		for _, p := range phis(h) {
			was[p] = f.pend[p]
		}
		f.open[h.Index] = false
		this := &round{l: l}
		f.inside = append(f.inside, this)
		in.rounds++
		if !joined {
			in.sl.unroll()
		}
		in.region(f, l, h)
		in.rounds--
		f.inside = f.inside[:len(f.inside)-1]
		if in.over {
			break
		}
		// What a round that goes on had made is not seen after the loop.
		if this.left {
			for _, v := range l.out {
				exits[v] = in.join(exits[v], f.env[f.shape.slots[v]])
			}
		}
		if !f.live[h.Index] {
			break
		}
		if !joined {
			known := f.open[h.Index] || !counted && !f.decides(l) || n >= maxRounds || in.exhausted
			spent := !known && n+1 >= shortRounds && in.sl.spent()
			in.cutShort = in.cutShort || spent
			joined = known || spent
			// In the second reading rounds that would multiply are not unrolled:
			// those of a function that calls itself, and those that cannot differ.
			joined = joined || in.sl.whole && (in.sl.recursive(f.fn) || l.alike(h))
		}
	}
	for v, w := range exits {
		f.env[f.shape.slots[v]] = w
	}
	f.ctx = base
}

// count reads a loop that only counts in one pass. Nothing but numbers leaves
// it, and those are not kept apart round by round anyway (see widen), so the
// rounds would only cost: nested ones multiply, without a route to show for it.
func (in *interp) count(f *frame, h *ssa.BasicBlock, l *loop) {
	base := f.ctx
	f.ctx = in.ctx(base, token.Pos(-1-h.Index), -1)
	// With what goes in unknown, every condition is too: the body and the way
	// out are both read.
	for _, p := range phis(h) {
		f.wait(p, in.unk("number"))
	}
	this := &round{l: l}
	f.inside = append(f.inside, this)
	in.rounds++
	in.region(f, l, h)
	in.rounds--
	f.inside = f.inside[:len(f.inside)-1]
	f.live[h.Index] = false
	for _, v := range l.out {
		f.env[f.shape.slots[v]] = in.unk("number")
	}
	f.ctx = base
}

// alike reports that the rounds of the loop cannot differ: what is carried into
// the next round only counts the rounds, and nothing made before the loop is
// stored into.
func (l *loop) alike(h *ssa.BasicBlock) bool {
	seen := map[ssa.Value]bool{}
	var counts func(v ssa.Value) bool
	counts = func(v ssa.Value) bool {
		if seen[v] {
			return true
		}
		seen[v] = true
		for _, r := range *v.Referrers() {
			switch x := r.(type) {
			case *ssa.If, *ssa.DebugRef:
			case *ssa.BinOp:
				if !counts(x) {
					return false
				}
			case *ssa.Phi:
				if !counts(x) {
					return false
				}
			default:
				if l.body[r.Block()] {
					return false
				}
			}
		}
		return true
	}
	if slices.ContainsFunc(phis(h), func(p *ssa.Phi) bool { return !counts(p) }) {
		return false
	}
	for b := range l.body {
		for _, ins := range b.Instrs {
			var to ssa.Value
			switch x := ins.(type) {
			case *ssa.Store:
				to = x.Addr
			case *ssa.MapUpdate:
				to = x.Map
			default:
				continue
			}
			if made, ok := holder(to).(ssa.Instruction); !ok || !l.body[made.Block()] {
				return false
			}
		}
	}
	return true
}

// holder is the value whose element or field is at addr.
func holder(addr ssa.Value) ssa.Value {
	for {
		switch a := addr.(type) {
		case *ssa.IndexAddr:
			addr = a.X
		case *ssa.FieldAddr:
			addr = a.X
		default:
			return addr
		}
	}
}

// onlyCounts reports that nothing but numbers leaves the loop: it calls
// nothing and stores nothing, so read as a whole it loses no route. One that
// takes its values from a map, a string or a channel does not count: where it
// ends is not among what one pass reads.
func (l *loop) onlyCounts() bool {
	for b := range l.body {
		for _, ins := range b.Instrs {
			switch x := ins.(type) {
			case ssa.CallInstruction, *ssa.Store, *ssa.MapUpdate, *ssa.Send, *ssa.Next, *ssa.Select:
				return false
			case *ssa.UnOp:
				if x.Op == token.ARROW {
					return false
				}
			}
		}
	}
	return !slices.ContainsFunc(l.out, func(v ssa.Value) bool {
		t, ok := v.Type().Underlying().(*types.Basic)
		return !ok || t.Info()&(types.IsNumeric|types.IsBoolean) == 0
	})
}

// decides reports that the loop has a way out and that every condition in it was
// known in the rounds read so far.
func (f *frame) decides(l *loop) bool {
	leaves := false
	for b := range l.body {
		if f.open[b.Index] {
			return false
		}
		leaves = leaves || slices.ContainsFunc(b.Succs, func(s *ssa.BasicBlock) bool { return !l.body[s] })
	}
	return leaves
}

func (in *interp) widen(v value) value {
	n := 0
	var rest value
	for _, id := range v {
		if _, ok := in.atoms[id].(aNum); ok {
			n++
		} else {
			rest = append(rest, id)
		}
	}
	if n < 3 {
		return v
	}
	return in.join(rest, in.unk("number"))
}

func (in *interp) block(f *frame, b *ssa.BasicBlock) {
	if in.sl.run.Stopped() {
		in.sl.run.Abort("function " + f.fn.String())
	}
	in.st = f.in[b.Index]
	f.live[b.Index] = false
	for _, p := range phis(b) {
		f.env[f.shape.slots[p]] = f.pend[p]
		delete(f.pend, p)
	}
	in.instrs += len(b.Instrs)
	in.meter.spend(len(b.Instrs))
	if in.limit > 0 && in.instrs > in.limit {
		in.over = true
		return
	}
	if in.sl.first && (in.instrs > firstInstrs || len(in.regList) > firstRegistrations) {
		panic(overLimit{})
	}
	if in.instrs > maxInstrs && !in.exhausted {
		in.exhausted = true
		in.stop("the program is too large")
		in.note(f.fn.Pos(), "the work limit was reached; what follows was not read")
	}
	for _, ins := range b.Instrs {
		switch x := ins.(type) {
		case *ssa.Phi:
		case *ssa.Return:
			for i, r := range x.Results {
				if i >= len(f.rets) {
					f.rets = append(f.rets, nil)
				}
				f.rets[i] = in.join(f.rets[i], in.val(f, r))
			}
			if f.done {
				f.retSt = in.joinStates(f.retSt, in.share())
			} else {
				f.retSt, f.done = in.share(), true
			}
		case *ssa.If:
			c := in.val(f, x.Cond)
			if len(c) == 1 {
				if k, ok := in.atoms[c[0]].(aBool); ok {
					in.flow(f, b, b2i(!k.b))
					continue
				}
			}
			if arm, ok := f.arms[x.Cond]; ok {
				in.flow(f, b, b2i(!arm))
				continue
			}
			f.open[b.Index] = true
			in.flow(f, b, 0)
			in.flow(f, b, 1)
		case *ssa.Jump:
			in.flow(f, b, 0)
		default:
			in.step(f, ins)
			if in.over {
				return
			}
			if in.dead {
				in.dead = false
				if _, ok := ins.(*ssa.Go); !ok {
					return
				}
			}
		}
	}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (in *interp) flow(f *frame, from *ssa.BasicBlock, arm int) {
	to := from.Succs[arm]
	for _, r := range f.inside {
		r.left = r.left || !r.l.body[to]
	}
	// Both arms may lead to one block; count which of the edges this one is.
	nth := 0
	for _, s := range from.Succs[:arm] {
		if s == to {
			nth++
		}
	}
	edge := -1
	for i, p := range to.Preds {
		if p == from {
			if nth == 0 {
				edge = i
				break
			}
			nth--
		}
	}
	ps := phis(to)
	vs := make([]value, len(ps))
	for i, p := range ps {
		vs[i] = in.val(f, p.Edges[edge])
	}
	for i, p := range ps {
		if f.live[to.Index] {
			vs[i] = in.join(f.pend[p], vs[i])
		}
		f.wait(p, vs[i])
	}
	if f.live[to.Index] {
		f.in[to.Index] = in.joinStates(f.in[to.Index], in.share())
	} else {
		f.in[to.Index], f.live[to.Index] = in.share(), true
	}
}

// ---- memory ----

// joinStates joins two states. A cell only one side wrote still holds its first
// value on the other, if the variable exists there. In a list that grows, the
// element is not there at all on the other side.
func (in *interp) joinStates(a, b *node) *node {
	return merge(a, b, func(x, y value) value { in.meter.spend(1); return in.join(x, y) }, func(k int32, v value, left bool) value {
		in.meter.spend(1)
		if k < 0 {
			return v
		}
		c := in.byID[k]
		other := b
		if !left {
			other = a
		}
		if _, born := other.get(-c.base.id); !born || c.base.name == appended {
			return v
		}
		return in.join(v, in.zero(c.typ))
	})
}

func (in *interp) born(c *cell) { in.put(-c.id, in.one(aBool{true})) }

// written is born for a cell that may have been written before: what was noted of
// it then, that code outside the project writes it too, still holds.
func (in *interp) written(c *cell) {
	if _, ok := in.get(-c.id); !ok {
		in.born(c)
	}
}

func (in *interp) zero(t types.Type) value {
	if t == nil {
		return in.unk("")
	}
	switch u := t.Underlying().(type) {
	case *types.Basic:
		switch {
		case u.Info()&types.IsString != 0:
			return in.str("")
		case u.Info()&types.IsInteger != 0:
			return in.one(aNum{0})
		case u.Info()&types.IsBoolean != 0:
			return in.one(aBool{false})
		case u.Kind() == types.UntypedNil:
			return in.one(aNull{})
		}
		return in.unk("number")
	case *types.Struct, *types.Array:
		return in.one(aRef{in.baseCell(0, token.NoPos, "zero "+t.String(), t), true})
	}
	return in.one(aNull{})
}

func aggregate(t types.Type) bool {
	if t == nil {
		return false
	}
	switch t.Underlying().(type) {
	case *types.Struct, *types.Array:
		return true
	}
	return false
}

// load reads a cell. One that was never written holds its zero value, unless a
// function that was not read may write it.
func (in *interp) load(c *cell) value {
	if k, ok := in.tab.kindOf(c.typ); ok && aggregate(c.typ) {
		return in.routerAt(c, k)
	}
	if in.escaped(c) {
		v, _ := in.get(c.id)
		if aggregate(c.typ) && slices.ContainsFunc(in.parts(c), in.present) {
			v = in.join(v, in.one(aRef{c, true})) // what the project wrote of it
		}
		return in.join(v, in.setting(c.field, in.holeName(c)))
	}
	if aggregate(c.typ) {
		if rest := in.inAnyEntry(c); rest != nil && !in.present(c) {
			return in.load(rest)
		}
		return in.one(aRef{c, true})
	}
	v, ok := in.get(c.id)
	if !ok {
		if c.field != nil {
			if rest := in.inAnyEntry(c); rest != nil {
				return in.load(rest)
			}
		}
		if c.parent != nil && strings.HasPrefix(c.sel, "[") && c.sel != anyIndex {
			for _, k := range in.parts(c.parent) {
				if w, any := in.get(k.id); any && k.sel == anyIndex {
					v = in.join(w, in.unk("element"))
				}
			}
		}
		if len(v) == 0 {
			v = in.zero(c.typ)
		}
	}
	if in.writtenElsewhere(c) {
		v = in.join(v, in.setting(c.field, in.holeName(c)))
	}
	return v
}

// inAnyEntry finds what a cell of one entry is in the cell that stands for every
// entry, where a list keeps what it was made with when its length is not known.
// It is nil when the entry was written itself.
func (in *interp) inAnyEntry(c *cell) *cell {
	if _, written := in.get(-c.id); written || c.parent == nil {
		return nil
	}
	if strings.HasPrefix(c.sel, "[") {
		if c.sel != anyIndex {
			for _, k := range in.parts(c.parent) {
				if k.sel == anyIndex && in.present(k) {
					return k
				}
			}
		}
		return nil
	}
	if up := in.inAnyEntry(c.parent); up != nil && c.field != nil {
		d := in.sub(up, c.sel, c.typ)
		d.field = c.field
		return d
	}
	return nil
}

// ownEntry gives an entry its own copy of what every entry can be, before one of
// its fields is written: the others keep what they were.
func (in *interp) ownEntry(c *cell) {
	if c.field == nil || c.parent == nil {
		return
	}
	in.ownEntry(c.parent)
	rest := in.inAnyEntry(c.parent)
	if rest == nil {
		return
	}
	st, ok := c.parent.typ.Underlying().(*types.Struct)
	if !ok {
		return
	}
	for f := range st.Fields() {
		if !aggregate(f.Type()) {
			if d := in.fieldOf(c.parent, f); !in.present(d) {
				in.put(d.id, in.load(in.fieldOf(rest, f)))
			}
		}
	}
}

func (c *cell) label() string {
	for d := c; d != nil; d = d.parent {
		if d.field != nil {
			return d.field.Name()
		}
	}
	return ""
}

// holeName is the label of a cell that is not known.
func (in *interp) holeName(c *cell) string {
	if in.inEntry(c) {
		return entryMark + c.label()
	}
	return c.label()
}

// entryOf says what an index that is not followed gives: one entry of the list,
// or any. A number in a loop may be the one of its first round.
func (in *interp) entryOf(f *frame, index ssa.Value) string {
	if _, written := index.(*ssa.Const); written {
		return "value"
	}
	if _, known := in.number(in.val(f, index)); known {
		in.once() // the same call means another thing in a loop
		if in.rounds == 0 {
			return "value"
		}
	}
	return "element"
}

// inEntry reports whether a cell is in an entry of a list, or in a copy of one.
func (in *interp) inEntry(c *cell) bool {
	for d := c; d != nil; d = d.parent {
		if d.sel == anyIndex {
			return true
		}
		if v, ok := in.get(-d.id); ok && slices.Contains(v, in.unk("element")[0]) {
			return true
		}
	}
	return false
}

// escaped reports that code outside the project was handed the address.
func (in *interp) escaped(c *cell) bool {
	for d := c; d != nil; d = d.parent {
		// Another package cannot write a field that is not exported.
		if d != c && c.field != nil && d.typ != nil && !c.field.Exported() && aggregate(d.typ) {
			return false
		}
		if v, ok := in.get(-d.id); ok && slices.Contains(v, in.unk("escaped")[0]) {
			return true
		}
	}
	return false
}

func (in *interp) escape(c *cell) { in.put(-c.id, in.unk("escaped")) }

// escapeEntry is escape for what is a copy of an entry that is not known.
func (in *interp) escapeEntry(c *cell) {
	in.put(-c.id, in.join(in.unk("escaped"), in.unk("element")))
}

func (in *interp) writtenElsewhere(c *cell) bool {
	if c.field == nil {
		return false
	}
	if in.smeared[c.field] {
		return true
	}
	// Who takes the address of a whole struct can write each part of it.
	for p := c; p != nil; p = p.parent {
		if p.field != nil && in.unread(in.sl.writers[p.field]) {
			return true
		}
	}
	if c.parent != nil && c.parent.typ != nil {
		if n, ok := types.Unalias(c.parent.typ).(*types.Named); ok {
			return in.unread(in.sl.extWriters[n.Obj()])
		}
	}
	return false
}

func (in *interp) unread(fns []*types.Func) bool {
	for _, fn := range fns {
		if in.seen[fn] || in.before[fn] {
			continue
		}
		// A function of a package that was read, and that nothing calls, does
		// not run.
		if p := in.sl.module[fn.Pkg()]; p != nil && in.sl.scanned[p] {
			g := in.sl.prog.FuncValue(fn)
			if g != nil && len(in.sl.callers[g]) == 0 && len(in.sl.through[g]) == 0 && !in.isMethodOfInterest(fn) {
				continue
			}
		}
		in.waited[fn] = true
		return true
	}
	return false
}

// isMethodOfInterest keeps methods nobody calls by name: an interface may.
func (in *interp) isMethodOfInterest(fn *types.Func) bool {
	if fn.Type().(*types.Signature).Recv() == nil {
		return fn.Name() == "init" || fn.Name() == "main"
	}
	return slices.ContainsFunc(in.sl.invokes, func(i invoke) bool { return i.name == fn.Name() })
}

// assign writes a cell. strong replaces what it held; otherwise the write may or
// may not have happened.
func (in *interp) assign(c *cell, v value, strong bool) {
	if c.typ != nil && aggregate(c.typ) {
		if k, ok := in.tab.kindOf(c.typ); ok {
			// g = *r.Group("/x"): a copy registers where the original does.
			v = slices.DeleteFunc(slices.Clone(v), func(id int32) bool { _, router := in.atoms[id].(aObj); return !router })
			if len(v) > 0 {
				if !strong {
					v = in.join(v, in.routerAt(c, k))
				}
				in.put(c.id, v)
			}
			return
		}
		if strong {
			in.born(c)
		} else {
			in.written(c)
		}
		from := in.share()
		merged := map[*cell]value{}
		var kids []*cell
		sources, self := 0, false
		holding := map[*cell]int{} // how many of the sources have the field
		for _, id := range v {
			a, ok := in.atoms[id].(aRef)
			if !ok {
				if u, unknown := in.atoms[id].(aUnk); unknown && inEntry(u) {
					in.escapeEntry(c)
				} else {
					in.escape(c)
				}
				continue
			}
			if a.c == c {
				self = true
				continue
			}
			sources++
			if in.escaped(a.c) {
				if in.inEntry(a.c) {
					in.escapeEntry(c)
				} else {
					in.escape(c)
				}
			}
			one, fields := map[*cell]value{}, []*cell(nil)
			in.copyKids(from, a.c, c, one, &fields)
			for _, k := range fields {
				if holding[k]++; holding[k] == 1 {
					kids = append(kids, k)
				}
				merged[k] = in.join(merged[k], one[k])
			}
		}
		replaced := strong && !self
		if !self && sources > 0 && sources == len(v) {
			in.clear(c, merged, replaced)
		}
		for _, k := range kids {
			w := merged[k]
			if !replaced {
				old, ok := in.getFrom(from, k.id)
				if !ok && !in.escaped(k) { // what is not known is no zero value
					old = in.zero(k.typ)
				}
				w = in.join(w, old)
			}
			if holding[k] < sources {
				w = in.join(w, in.zero(k.typ))
			}
			in.put(k.id, w)
		}
		return
	}
	if !strong {
		old, ok := in.get(c.id)
		if !ok && c.sel != anyIndex {
			old = in.zero(c.typ)
		}
		v = in.join(v, old)
	}
	in.put(c.id, v)
}

// clear gives the fields of c that a value written over it leaves out their zero
// value: *c = Config{}. When c may also be another one, they keep the old value
// beside it.
func (in *interp) clear(c *cell, but map[*cell]value, replaced bool) {
	for _, k := range in.parts(c) {
		if aggregate(k.typ) {
			if _, router := in.tab.kindOf(k.typ); !router {
				in.clear(k, but, replaced)
			}
			continue
		}
		if _, written := but[k]; !written {
			if old, held := in.get(k.id); held {
				w := in.zero(k.typ)
				if !replaced {
					w = in.join(w, old)
				}
				in.put(k.id, w)
			}
		}
	}
}

func (in *interp) copyKids(from *node, src, dst *cell, merged map[*cell]value, kids *[]*cell) {
	for _, k := range slices.Clone(in.parts(src)) {
		d := in.sub(dst, k.sel, k.typ)
		d.field = k.field
		v, ok := in.getFrom(from, k.id)
		mark, born := in.getFrom(from, -k.id)
		if born && !aggregate(k.typ) && slices.Contains(mark, in.unk("escaped")[0]) {
			// Code outside the project may have written it before the copy.
			if !ok {
				v = in.zero(k.typ)
			}
			v, ok = in.join(v, in.unk(in.holeName(k))), true
		}
		if ok {
			if _, had := merged[d]; !had {
				*kids = append(*kids, d)
			}
			merged[d] = in.join(merged[d], v)
		}
		if born && aggregate(k.typ) {
			in.put(-d.id, mark)
		} else if born {
			in.born(d)
		}
		in.copyKids(from, k, d, merged, kids)
	}
}

func (in *interp) fieldOf(c *cell, f *types.Var) *cell {
	d := in.sub(c, "."+f.Name(), f.Type())
	d.field = f.Origin()
	return d
}

// element is one element of a slice, array or map; every element when the index
// is not known.
func (in *interp) element(c *cell, el types.Type, idx value, off, n int) []*cell {
	if len(idx) == 1 {
		switch i := in.atoms[idx[0]].(type) {
		case aNum:
			if i.n >= 0 && i.n < maxElements && (n < 0 || int(i.n) < n) {
				return []*cell{in.sub(c, index(off+int(i.n)), el)}
			}
		case aStr:
			if !hasHole(i.s) {
				return []*cell{in.sub(c, "[:"+i.s+"]", el)}
			}
		case aBool:
			return []*cell{in.sub(c, boolKey(i.b), el)}
		}
	}
	return in.elements(c, el)
}

func (in *interp) elements(c *cell, el types.Type) []*cell {
	rest := in.sub(c, anyIndex, el)
	parts := in.parts(c)
	out := append(make([]*cell, 0, len(parts)+1), rest)
	for _, k := range parts {
		if strings.HasPrefix(k.sel, "[") && k.sel != anyIndex && in.present(k) {
			out = append(out, k)
		}
	}
	return out
}

// present reports that an element was written on this path.
func (in *interp) present(c *cell) bool {
	if _, ok := in.get(c.id); ok {
		return true
	}
	_, ok := in.get(-c.id)
	return ok || slices.ContainsFunc(in.parts(c), in.present)
}

func (in *interp) loadAll(cs []*cell) (v value) {
	for _, c := range cs {
		if c.sel == anyIndex && !in.present(c) {
			if len(cs) > 1 {
				continue
			}
			return in.join(in.unk("element"), in.zero(c.typ))
		}
		v = in.join(v, in.load(c))
	}
	return v
}

// ---- values ----

func (in *interp) val(f *frame, v ssa.Value) value {
	switch x := v.(type) {
	case *ssa.Const:
		return in.constant(x)
	case *ssa.Function:
		return in.one(aFn{x, nil})
	case *ssa.Global:
		return in.global(x)
	case *ssa.FreeVar:
		for i, fv := range f.fn.FreeVars {
			if fv == x && f.bind != nil {
				w, _ := in.get(in.sub(f.bind, index(i), x.Type()).id)
				if len(w) > 0 {
					return w
				}
			}
		}
		return in.unk(x.Name())
	case *ssa.Builtin:
		return nil
	}
	if i, ok := f.shape.slots[v]; ok {
		return f.env[i]
	}
	return nil
}

func (in *interp) constant(x *ssa.Const) value {
	if x.Value == nil {
		return in.zero(x.Type())
	}
	switch x.Value.Kind() {
	case constant.String:
		return in.str(constant.StringVal(x.Value))
	case constant.Bool:
		return in.one(aBool{constant.BoolVal(x.Value)})
	case constant.Int:
		if n, ok := constant.Int64Val(x.Value); ok {
			return in.one(aNum{n})
		}
	}
	return in.unk("number")
}

func (in *interp) global(g *ssa.Global) value {
	t := g.Type().(*types.Pointer).Elem()
	if in.sl.module[g.Pkg.Pkg] == nil { // another module's variable
		if k, ok := in.tab.kindOf(t); ok && !aggregate(t) && in.tab.framework(g.Pkg.Pkg) == k.fw {
			c := in.baseCell(0, g.Pos(), g.Pkg.Pkg.Path()+"."+g.Name(), t)
			in.born(c)
			in.put(c.id, in.one(aObj{in.ownRouter(k)}))
			return in.one(aRef{c, false})
		}
		if _, isFunc := t.Underlying().(*types.Signature); isFunc || in.sl.isHandler(t) {
			c := in.baseCell(0, g.Pos(), g.Pkg.Pkg.Path()+"."+g.Name(), t)
			in.born(c)
			in.put(c.id, in.one(aExt{name: g.Pkg.Pkg.Path() + "." + g.Name(), v: in.tup(nil)}))
			return in.one(aRef{c, false})
		}
		return in.setting(g.Object(), g.Name())
	}
	in.initialise(g.Pkg)
	c := in.baseCell(0, g.Pos(), g.Pkg.Pkg.Path()+"."+g.Name(), t)
	c.field = g.Object()
	if k, ok := in.tab.kindOf(t); ok && aggregate(t) {
		return in.routerAt(c, k)
	}
	return in.one(aRef{c, false})
}

// initialise runs a package's variable declarations and init functions, once,
// before the first use of one of its variables.
func (in *interp) initialise(p *ssa.Package) {
	if in.inited[p] || in.sl.module[p.Pkg] == nil {
		return
	}
	in.inited[p] = true
	in.once() // it happens in the call that is running now, never again
	in.sl.build(p)
	if !in.sl.scanned[p] {
		return
	}
	if fn := p.Func("init"); fn != nil && len(fn.Blocks) > 0 {
		for _, ip := range p.Pkg.Imports() {
			if q := in.sl.module[ip]; q != nil && in.sl.scanned[q] {
				in.initialise(q)
			}
		}
		in.run(fn, nil, nil, 0)
	}
}

func isString(t types.Type) bool {
	b, ok := t.Underlying().(*types.Basic)
	return ok && b.Info()&types.IsString != 0
}

func (in *interp) step(f *frame, ins ssa.Instruction) {
	var out value
	switch x := ins.(type) {
	case *ssa.Alloc:
		t := x.Type().(*types.Pointer).Elem()
		c := in.newCell(cellKey{at: x, ctx: f.ctx}, t)
		in.born(c)
		if k, ok := in.tab.kindOf(t); ok && aggregate(t) {
			out = in.routerAt(c, k)
		} else {
			out = in.one(aRef{c, false})
		}
	case *ssa.Store:
		in.storeTo(f, x)
		return
	case *ssa.UnOp:
		out = in.unary(f, x)
	case *ssa.FieldAddr:
		out = in.field(in.val(f, x.X), x.X.Type(), x.Field, true)
	case *ssa.Field:
		out = in.field(in.val(f, x.X), x.X.Type(), x.Field, false)
	case *ssa.IndexAddr:
		el := x.Type().(*types.Pointer).Elem()
		for _, id := range in.val(f, x.X) {
			c, off, n, ok := in.sequence(in.atoms[id])
			if !ok {
				out = in.join(out, in.unk(in.entryOf(f, x.Index)))
				continue
			}
			if n == 0 {
				continue
			}
			all := in.gather(out)
			for _, e := range in.element(c, el, in.val(f, x.Index), off, n) {
				all.add(in.address(e))
			}
			out = all.value()
		}
	case *ssa.Index:
		for _, id := range in.val(f, x.X) {
			if c, off, n, ok := in.sequence(in.atoms[id]); ok {
				out = in.join(out, in.loadAll(in.element(c, x.Type(), in.val(f, x.Index), off, n)))
			}
		}
	case *ssa.Slice:
		out = in.slice(f, x)
	case *ssa.MakeSlice:
		c := in.newCell(cellKey{at: x, ctx: f.ctx}, nil)
		in.born(c)
		n := -1
		if k, ok := in.number(in.val(f, x.Len)); ok && k < maxElements {
			n = int(k)
		}
		out = in.one(aSeq{c, 0, n})
	case *ssa.MakeMap:
		c := in.newCell(cellKey{at: x, ctx: f.ctx}, nil)
		in.born(c)
		out = in.one(aRef{c, false})
	case *ssa.MapUpdate:
		in.mapUpdate(f, x)
		return
	case *ssa.Lookup:
		out = in.lookup(f, x)
	case *ssa.Range:
		c := in.newCell(cellKey{at: x, ctx: f.ctx}, nil)
		in.put(c.id, in.one(aNum{0}))
		out = in.one(aRef{c, false})
	case *ssa.Next:
		out = in.next(f, x)
	case *ssa.MakeInterface:
		out = in.box(x.X.Type(), in.val(f, x.X))
	case *ssa.ChangeInterface:
		out = in.val(f, x.X)
	case *ssa.ChangeType:
		out = in.val(f, x.X)
	case *ssa.Convert:
		if isString(x.Type()) && isString(x.X.Type()) || !isString(x.Type()) && !isString(x.X.Type()) {
			out = in.sized(in.val(f, x.X), x.Type())
		}
	case *ssa.TypeAssert:
		out = in.assert(f, x)
	case *ssa.MakeClosure:
		c := in.newCell(cellKey{at: x, ctx: f.ctx}, nil)
		for i, b := range x.Bindings {
			in.put(in.sub(c, index(i), b.Type()).id, in.val(f, b))
		}
		out = in.one(aFn{x.Fn.(*ssa.Function), c})
	case *ssa.Extract:
		for _, id := range in.val(f, x.Tuple) {
			switch t := in.atoms[id].(type) {
			case aTup:
				if x.Index < len(t.t.vs) {
					out = in.join(out, t.t.vs[x.Index])
				}
			case aUnk:
				out = in.join(out, in.one(t))
			}
		}
	case *ssa.BinOp:
		l, r := in.val(f, x.X), in.val(f, x.Y)
		if x.Op == token.ADD && isString(x.Type()) {
			out = in.text([][]string{in.texts(x.X, l), in.texts(x.Y, r)}, func(p []string) string { return p[0] + p[1] })
		} else {
			out = in.sized(in.fold(x.Op, l, r), x.Type())
		}
	case *ssa.Defer: // the arguments are read now, the call is made at the end
		f.defers = append(f.defers, in.prepare(f, x))
		return
	case *ssa.RunDefers:
		for _, d := range slices.Backward(f.defers) {
			d()
		}
		return
	case ssa.CallInstruction:
		out = in.dispatch(f, x)
	}
	if v, ok := ins.(ssa.Value); ok {
		if len(out) == 0 { // never lose "not known"
			out = in.unk(label(v))
		}
		f.env[f.shape.slots[v]] = out
	}
}

// address is what a pointer to c is: a router stored by value is the router.
func (in *interp) address(c *cell) value {
	if c.typ != nil {
		if k, ok := in.tab.kindOf(c.typ); ok && aggregate(c.typ) {
			return in.routerAt(c, k)
		}
	}
	return in.one(aRef{c, false})
}

func (in *interp) storeTo(f *frame, x *ssa.Store) {
	v := in.val(f, x.Val)
	at := in.val(f, x.Addr)
	if fa, ok := x.Addr.(*ssa.FieldAddr); ok && in.sl.isExternalStruct(fa.X.Type()) {
		// http.Server{Handler: r}, cobra.Command{Run: serve}: code outside the
		// project will use it.
		in.handOver(v)
	}
	for _, id := range at {
		switch a := in.atoms[id].(type) {
		case aRef:
			in.ownEntry(a.c)
			in.assign(a.c, v, len(at) == 1 && a.c.sel != anyIndex)
		case aObj:
			if a.o.held != nil {
				in.assign(a.o.held, v, len(at) == 1)
			}
		case aUnk:
			if fa, ok := x.Addr.(*ssa.FieldAddr); ok {
				st := fa.X.Type().Underlying().(*types.Pointer).Elem().Underlying().(*types.Struct)
				in.smeared[st.Field(fa.Field).Origin()] = true
			}
		}
	}
}

// overtaken reports whether another struct is stored between a load and its use:
// *a, *b = *b, *a. The value is then a copy, where it mostly can be the place it
// was loaded from.
func overtaken(x *ssa.UnOp) bool {
	stored := false
	for _, ins := range x.Block().Instrs[slices.Index(x.Block().Instrs, ssa.Instruction(x))+1:] {
		st, ok := ins.(*ssa.Store)
		if !ok {
			continue
		}
		if st.Val == ssa.Value(x) {
			return stored
		}
		stored = stored || types.Identical(st.Val.Type(), x.Type())
	}
	return false
}

func (in *interp) unary(f *frame, x *ssa.UnOp) (out value) {
	v := in.val(f, x.X)
	switch x.Op {
	case token.MUL:
		for _, id := range v {
			switch a := in.atoms[id].(type) {
			case aRef:
				if len(v) > 1 && a.c.sel == anyIndex && !in.present(a.c) {
					continue // it stands for elements that nothing wrote
				}
				w := in.load(a.c)
				if _, router := in.tab.kindOf(x.Type()); !router && aggregate(x.Type()) && overtaken(x) {
					c := in.newCell(cellKey{at: x, ctx: f.ctx, name: strconv.Itoa(int(a.c.id))}, x.Type()) // one for each it can be
					in.assign(c, w, true)
					w = in.one(aRef{c, true})
				}
				out = in.join(out, w)
			case aObj:
				out = in.join(out, in.one(a))
			case aUnk:
				if fa, ok := x.X.(*ssa.FieldAddr); ok {
					fld := fa.X.Type().Underlying().(*types.Pointer).Elem().Underlying().(*types.Struct).Field(fa.Field)
					if part, ok := entryPart(a, fld.Name()); ok {
						out = in.join(out, in.unk(part))
						continue
					}
					out = in.join(out, in.setting(fld, fld.Name()))
					continue
				}
				name := label(x.X)
				if part, ok := entryPart(a, name); ok {
					name = part
				}
				out = in.join(out, in.unk(name))
			}
		}
	case token.NOT:
		for _, id := range v {
			if b, ok := in.atoms[id].(aBool); ok {
				out = in.join(out, in.one(aBool{!b.b}))
			} else {
				out = in.join(out, in.unk(""))
			}
		}
	case token.SUB:
		if n, ok := in.number(v); ok {
			out = in.sized(in.one(aNum{-n}), x.Type())
		}
	}
	return out
}

func (in *interp) field(v value, t types.Type, i int, addr bool) (out value) {
	if p, ok := t.Underlying().(*types.Pointer); ok {
		t = p.Elem()
	}
	fld := t.Underlying().(*types.Struct).Field(i)
	for _, id := range v {
		switch a := in.atoms[id].(type) {
		case aRef:
			if a.c.typ == nil {
				a.c.typ = t
			}
			c := in.fieldOf(a.c, fld)
			if addr {
				out = in.join(out, in.address(c))
			} else {
				out = in.join(out, in.load(c))
			}
		case aObj: // the RouterGroup inside a gin Engine is the engine
			if _, ok := in.tab.kindOf(fld.Type()); ok {
				out = in.join(out, in.one(a))
			} else {
				out = in.join(out, in.unk(fld.Name()))
			}
		case aUnk:
			if part, ok := entryPart(a, fld.Name()); ok {
				out = in.join(out, in.unk(part))
			} else {
				out = in.join(out, in.setting(fld, fld.Name()))
			}
		}
	}
	return out
}

// sequence is the storage behind a slice value or an array's address.
func (in *interp) sequence(a atom) (c *cell, off, n int, ok bool) {
	switch a := a.(type) {
	case aSeq:
		return a.c, a.off, a.n, true
	case aRef:
		if a.c.typ != nil {
			if arr, ok := a.c.typ.Underlying().(*types.Array); ok {
				return a.c, 0, int(arr.Len()), true
			}
		}
	}
	return nil, 0, 0, false
}

func (in *interp) slice(f *frame, x *ssa.Slice) (out value) {
	if isString(x.X.Type()) {
		return in.unk(label(x.X))
	}
	lo, hi := int64(0), int64(-1)
	exact := true
	if x.Low != nil {
		var ok bool
		lo, ok = in.number(in.val(f, x.Low))
		exact = exact && ok
	}
	if x.High != nil {
		var ok bool
		hi, ok = in.number(in.val(f, x.High))
		exact = exact && ok
	}
	for _, id := range in.val(f, x.X) {
		a := in.atoms[id]
		c, off, n, ok := in.sequence(a)
		switch {
		case ok && exact && n >= 0:
			end := int64(n)
			if hi >= 0 {
				end = hi
			}
			if lo <= end {
				out = in.join(out, in.one(aSeq{c, off + int(lo), int(end - lo)}))
			}
		case ok:
			out = in.join(out, in.one(aSeq{c, off, -1}))
		default:
			out = in.join(out, in.one(a))
		}
	}
	return out
}

func (in *interp) mapUpdate(f *frame, x *ssa.MapUpdate) {
	ms, ks := in.val(f, x.Map), in.val(f, x.Key)
	el := x.Map.Type().Underlying().(*types.Map).Elem()
	for _, id := range ms {
		m, ok := in.atoms[id].(aRef)
		if !ok {
			continue
		}
		for _, kid := range ks {
			sel, strong := anyIndex, false
			switch k := in.atoms[kid].(type) {
			case aStr:
				if !hasHole(k.s) {
					sel, strong = "[:"+k.s+"]", len(ks) == 1 && len(ms) == 1
				}
			case aNum:
				sel, strong = index(int(k.n)), len(ks) == 1 && len(ms) == 1
			case aBool:
				sel, strong = boolKey(k.b), len(ks) == 1 && len(ms) == 1
			}
			c := in.sub(m.c, sel, el)
			in.assign(c, in.val(f, x.Value), strong)
			in.born(c)
		}
	}
}

func (in *interp) lookup(f *frame, x *ssa.Lookup) (out value) {
	m, ok := x.X.Type().Underlying().(*types.Map)
	if !ok {
		return nil
	}
	var found value
	for _, id := range in.val(f, x.X) {
		if a, ok := in.atoms[id].(aRef); ok && !in.escaped(a.c) {
			at := in.element(a.c, m.Elem(), in.val(f, x.Index), 0, -1)
			v := in.loadAll(at)
			out, found = in.join(out, v), in.join(found, in.found(at, v))
		} else {
			out, found = in.join(out, in.unk("value")), in.join(found, in.unk("found"))
		}
	}
	if x.CommaOk {
		out = in.one(aTup{in.tup(out, found)})
	}
	return out
}

// found says whether a map holds the key whose elements are at, with v read from
// them. A key that only some paths wrote reads as the zero value too, and one
// that code not read may write as "not known": neither is decided.
func (in *interp) found(at []*cell, v value) value {
	if len(at) == 1 && at[0].sel != anyIndex && !aggregate(at[0].typ) {
		zero := in.zero(at[0].typ)
		if !in.present(at[0]) {
			if slices.Equal(v, zero) {
				return in.one(aBool{false})
			}
		} else if len(v) > 0 && !slices.ContainsFunc(v, func(id int32) bool {
			_, unknown := in.atoms[id].(aUnk)
			return unknown || slices.Contains(zero, id)
		}) {
			return in.one(aBool{true})
		}
	}
	return in.unk("found")
}

// boolKey names the element of a map with a bool key.
func boolKey(b bool) string { return "[=" + strconv.FormatBool(b) + "]" }

func (in *interp) next(f *frame, x *ssa.Next) value {
	r := x.Iter.(*ssa.Range)
	m, ok := r.X.Type().Underlying().(*types.Map)
	u := in.unk("element")
	if !ok {
		return in.one(aTup{in.tup(in.unk("more"), u, u)})
	}
	it := in.atoms[in.val(f, r)[0]].(aRef).c
	at, _ := in.get(it.id)
	n, known := in.number(at)
	ms := in.val(f, r.X)
	if len(ms) == 1 && known {
		switch a := in.atoms[ms[0]].(type) {
		case aNull:
			return in.one(aTup{in.tup(in.one(aBool{false}), u, u)})
		case aRef:
			var ks []*cell
			exact := !in.escaped(a.c)
			for _, k := range in.parts(a.c) {
				if in.present(k) {
					ks = append(ks, k)
					exact = exact && k.sel != anyIndex
				}
			}
			if !exact {
				break
			}
			slices.SortFunc(ks, func(a, b *cell) int { return strings.Compare(a.sel, b.sel) })
			in.put(it.id, in.one(aNum{n + 1}))
			if int(n) >= len(ks) {
				return in.one(aTup{in.tup(in.one(aBool{false}), u, u)})
			}
			key := u
			if strings.HasPrefix(ks[n].sel, "[:") {
				key = in.str(ks[n].sel[2 : len(ks[n].sel)-1])
			}
			return in.one(aTup{in.tup(in.one(aBool{true}), key, in.load(ks[n]))})
		}
	}
	all := u
	for _, id := range ms {
		if a, ok := in.atoms[id].(aRef); ok {
			all = in.join(all, in.loadAll(in.elements(a.c, m.Elem())))
		}
	}
	return in.one(aTup{in.tup(in.unk("more"), u, all)})
}

// box puts a value into an interface. Routers stay themselves.
func (in *interp) box(t types.Type, v value) (out value) {
	for _, id := range v {
		switch a := in.atoms[id].(type) {
		case aObj, aBox, aExt:
			out = in.join(out, in.one(a))
		default:
			out = in.join(out, in.one(aBox{in.canon(t), in.tup(value{id})}))
		}
	}
	return out
}

func (in *interp) unbox(v value) (out value) {
	for _, id := range v {
		if b, ok := in.atoms[id].(aBox); ok {
			out = in.join(out, in.unbox(b.v.vs[0]))
		} else {
			out = in.join(out, value{id})
		}
	}
	return out
}

func (in *interp) assert(f *frame, x *ssa.TypeAssert) value {
	var out value
	yes, no := false, false
	ifc, toIfc := x.AssertedType.Underlying().(*types.Interface)
	for _, id := range in.val(f, x.X) {
		switch a := in.atoms[id].(type) {
		case aBox:
			if types.IsInterface(a.t) { // the type in it is not known
				if toIfc && types.Implements(a.t, ifc) {
					out, yes = in.join(out, in.one(a)), true
				} else {
					out, yes, no = in.join(out, in.unk("asserted")), true, true
				}
				continue
			}
			switch {
			case toIfc && types.Implements(a.t, ifc):
				out, yes = in.join(out, in.one(a)), true
			case !toIfc && types.Identical(a.t, x.AssertedType):
				out, yes = in.join(out, a.v.vs[0]), true
			default:
				no = true
			}
		case aNull:
			no = true
		case aObj:
			_, router := in.tab.kindOf(x.AssertedType)
			if router || toIfc {
				out = in.join(out, in.one(a))
			}
			yes, no = true, true // which router type it was is not kept
		default:
			out, yes, no = in.join(out, in.one(a)), true, true
		}
	}
	if len(out) == 0 {
		out = in.zero(x.AssertedType)
	}
	if !x.CommaOk {
		return out
	}
	ok := in.unk("ok")
	if yes != no {
		ok = in.one(aBool{yes})
	}
	return in.one(aTup{in.tup(out, ok)})
}

func (in *interp) number(v value) (int64, bool) {
	if len(v) != 1 {
		return 0, false
	}
	n, ok := in.atoms[v[0]].(aNum)
	return n.n, ok
}

// sized is v as a t has it: uint8(255) + 1 is 0. nil when one of the numbers is
// not known to fit.
func (in *interp) sized(v value, t types.Type) (out value) {
	b, ok := t.Underlying().(*types.Basic)
	if !ok {
		return v
	}
	for _, id := range v {
		a, ok := in.atoms[id].(aNum)
		if !ok {
			out = in.join(out, value{id})
			continue
		}
		switch n := a.n; b.Kind() {
		case types.Int8:
			a.n = int64(int8(n))
		case types.Int16:
			a.n = int64(int16(n))
		case types.Int32:
			a.n = int64(int32(n))
		case types.Uint8:
			a.n = int64(uint8(n))
		case types.Uint16:
			a.n = int64(uint16(n))
		case types.Uint32:
			a.n = int64(uint32(n))
		case types.Uint, types.Uint64, types.Uintptr:
			if n < 0 {
				return nil
			}
		case types.Float32, types.Float64, types.Complex64, types.Complex128:
			return nil
		}
		out = in.join(out, in.one(a))
	}
	return out
}

func (in *interp) fold(op token.Token, l, r value) value {
	if a, ok := in.number(l); ok {
		if b, ok := in.number(r); ok {
			switch op {
			case token.ADD:
				return in.one(aNum{a + b})
			case token.SUB:
				return in.one(aNum{a - b})
			case token.LSS:
				return in.one(aBool{a < b})
			case token.LEQ:
				return in.one(aBool{a <= b})
			case token.GTR:
				return in.one(aBool{a > b})
			case token.GEQ:
				return in.one(aBool{a >= b})
			}
		}
	}
	if op != token.EQL && op != token.NEQ {
		return nil
	}
	eq, ne := false, false
	for _, i := range l {
		for _, j := range r {
			switch in.equal(in.atoms[i], in.atoms[j]) {
			case 1:
				eq = true
			case -1:
				ne = true
			default:
				return nil
			}
		}
	}
	if eq == ne {
		return nil
	}
	return in.one(aBool{eq == (op == token.EQL)})
}

// equal is 1 for equal, -1 for different, 0 for not known.
func (in *interp) equal(a, b atom) int {
	if x, ok := a.(aBox); ok {
		if y, ok := b.(aBox); ok && !types.Identical(x.t, y.t) && !types.IsInterface(x.t) && !types.IsInterface(y.t) {
			return -1 // interfaces that hold two types
		}
	}
	if x, ok := a.(aBox); ok {
		a = in.atoms[x.v.vs[0][0]]
		if _, null := b.(aNull); null {
			return -1 // an interface with a type in it is not nil
		}
	}
	if x, ok := b.(aBox); ok {
		b = in.atoms[x.v.vs[0][0]]
		if _, null := a.(aNull); null {
			return -1
		}
	}
	switch x := a.(type) {
	case aStr:
		y, ok := b.(aStr)
		if !ok || hasHole(x.s) || hasHole(y.s) {
			return 0
		}
		return sign(x == y)
	case aNum:
		if y, ok := b.(aNum); ok {
			return sign(x == y)
		}
	case aBool:
		if y, ok := b.(aBool); ok {
			return sign(x == y)
		}
	case aNull:
		switch b.(type) {
		case aNull:
			return 1
		case aObj, aFn, aRef, aSeq, aExt, aIter:
			return -1
		}
	case aObj, aFn, aRef, aSeq, aExt, aIter:
		if _, ok := b.(aNull); ok {
			return -1
		}
	}
	return 0
}

func sign(b bool) int {
	if b {
		return 1
	}
	return -1
}

// ---- text ----

// texts lists every text a value can be. "Not known" is one of the answers,
// written as a hole named after the expression.
func (in *interp) texts(e ssa.Value, v value) (out []string) {
	unknown, entry := len(v) == 0, false
	name := ""
	for _, id := range v {
		switch a := in.atoms[id].(type) {
		case aStr:
			out = append(out, a.s)
		case aNum:
			out = append(out, index(int(a.n))[1:len(index(int(a.n)))-1])
		case aBox:
			out = append(out, in.texts(e, a.v.vs[0])...)
		case aUnk:
			unknown = true
			switch a.label {
			case "element":
				entry = true
			case "value", "number":
			default:
				name = a.label
			}
		default:
			unknown = true
		}
	}
	if unknown {
		if name == "" && e != nil {
			name = label(e)
		}
		if entry && name == bare(name) {
			name = entryMark + name
		}
		out = append(out, hole(name))
	}
	return out
}

// label names an expression for a hole, or "".
func label(e ssa.Value) string {
	switch x := e.(type) {
	case *ssa.UnOp:
		return label(x.X)
	case *ssa.Global, *ssa.Parameter, *ssa.FreeVar:
		return x.Name()
	case *ssa.Alloc:
		return x.Comment
	case *ssa.FieldAddr:
		return x.X.Type().Underlying().(*types.Pointer).Elem().Underlying().(*types.Struct).Field(x.Field).Name()
	case *ssa.Field:
		return x.X.Type().Underlying().(*types.Struct).Field(x.Field).Name()
	case *ssa.MakeInterface:
		return label(x.X)
	case *ssa.ChangeType:
		return label(x.X)
	case *ssa.Phi:
		return x.Comment
	case *ssa.Call:
		if x.Call.IsInvoke() {
			return x.Call.Method.Name()
		}
		if g := x.Call.StaticCallee(); g != nil {
			return g.Name()
		}
	}
	return ""
}

// maxTexts bounds how many texts one expression can make.
const maxTexts = 24

func (in *interp) text(parts [][]string, fn func([]string) string) value {
	combos := [][]string{nil}
	for _, p := range parts {
		var next [][]string
		for _, c := range combos {
			for _, x := range p {
				next = append(next, append(slices.Clone(c), x))
			}
		}
		if len(next) > maxTexts {
			return in.unk("too many texts")
		}
		combos = next
	}
	var out value
	for _, c := range combos {
		out = in.join(out, in.str(fn(c)))
	}
	return out
}
