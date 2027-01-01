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

import "strings"

// headerOrder answers which responses a header write goes with, and whether it
// is set too late to be sent.
//
// Every node copy of a statement is its own fragment: on a real service a
// shared responder's header arrives once per path to it, against as many copies
// of the responses. Asked pair by pair that is quadratic in the copies — one
// route of miniflux holds 45,713 header writes and 15,017 responses, and the run
// never ended (issue #1079).
//
// Whether one statement runs before another is decided in the innermost frame
// both are reached through, by the two calls that frame makes to reach them, and
// by whether the frames below always go on to the statement. So the responses
// are indexed by frame and call, and a header write asks each of its own frames
// once; copies that run through the same call of a frame share the answer.
//
// A frame further out than the innermost common one cannot answer wrongly: both
// statements run through the same call there, and a call never precedes itself.
type headerOrder struct {
	flow *blockIndex
	// reaches is pairAndFillResponses' reachesVia.
	reaches func(chain string, earlier, later codePos, post bool) bool

	// The frames, as a trie over the calls of the chains: 0 is the handler's
	// own frame. A frame's chain and the position of the call that opens it are
	// kept, so neither is composed or parsed per question.
	frames   map[frameEdge]int
	chains   []string
	openedAt []codePos
	byChain  map[string][]int // chain -> its frames, outermost first

	runs map[framePoint]bool // whether a frame always gets to a point of its own

	responses map[int]*frameResponses
	commits   map[int]*frameCommits
	slotsAt   map[framePoint]map[string]bool
	deadAt    map[framePoint]bool
}

// frameEdge is a call made from a frame: a step of the trie.
type frameEdge struct {
	parent int
	call   string
}

// framePoint is a position in a frame's own function.
type framePoint struct {
	frame int
	pos   codePos
}

// orderedPoint is a statement and the frames it was reached through.
type orderedPoint struct {
	frames []int // outermost first; the last is the statement's own frame
	at     stmtPos
	// from is the outermost depth whose frames below all always go on to the
	// statement, or -1 before it is asked (see runsFrom).
	from int
}

// responseAt is a response as a frame sees it: where the frame goes on to it,
// the slot it is stored in, and whether it leaves the headers open until the
// handler returns.
type responseAt struct {
	at     stmtPos
	slot   string
	defers bool
}

// frameResponses holds the responses reached through a frame: below, by the call
// that leads to them, and own, written in the frame itself.
type frameResponses struct {
	below, own []responseAt
	seen       map[responseAt]bool
}

// commitWrite is a write that puts the headers on the wire. detached reports
// whether it went to another writer, which closes nothing.
type commitWrite struct {
	*orderedPoint
	detached func() bool
}

type commitCall struct {
	pos    codePos
	writes []commitWrite
}

type frameCommits struct {
	below  []*commitCall
	byCall map[codePos]*commitCall
	own    []commitWrite
}

func newHeaderOrder(flow *blockIndex, reaches func(chain string, earlier, later codePos, post bool) bool) *headerOrder {
	return &headerOrder{
		flow: flow, reaches: reaches,
		frames: map[frameEdge]int{}, chains: []string{""}, openedAt: []codePos{{}},
		byChain: map[string][]int{"": {0}},
		runs:    map[framePoint]bool{},

		responses: map[int]*frameResponses{},
		commits:   map[int]*frameCommits{},
		slotsAt:   map[framePoint]map[string]bool{},
		deadAt:    map[framePoint]bool{},
	}
}

func (o *headerOrder) framesOf(chain string) []int {
	if frames, ok := o.byChain[chain]; ok {
		return frames
	}
	frames := []int{0}
	for start := 0; start <= len(chain); {
		end := len(chain)
		if i := strings.Index(chain[start:], chainSep); i >= 0 {
			end = start + i
		}
		edge := frameEdge{frames[len(frames)-1], chain[start:end]}
		id, ok := o.frames[edge]
		if !ok {
			id = len(o.chains)
			o.frames[edge] = id
			o.chains = append(o.chains, chain[:end])
			file, line, col := positionOfInstanceID(edge.call)
			o.openedAt = append(o.openedAt, codePos{file: file, line: line, col: col})
		}
		frames = append(frames, id)
		start = end + len(chainSep)
	}
	o.byChain[chain] = frames
	return frames
}

func (o *headerOrder) point(chain string, at stmtPos) *orderedPoint {
	return &orderedPoint{frames: o.framesOf(chain), at: at, from: -1}
}

// in returns where the frame at depth runs p: at p itself in p's own frame, else
// at the call it makes to enter the next one.
func (o *headerOrder) in(p *orderedPoint, depth int) codePos {
	if depth == len(p.frames)-1 {
		return p.at.at
	}
	return o.openedAt[p.frames[depth+1]]
}

// runsFrom returns the outermost depth from which p always runs: at it and at
// every frame further in, the frames below always go on to p.
func (o *headerOrder) runsFrom(p *orderedPoint) int {
	if p.from < 0 {
		p.from = len(p.frames) - 1
		for p.from > 0 && o.alwaysRuns(framePoint{p.frames[p.from], o.in(p, p.from)}) {
			p.from--
		}
	}
	return p.from
}

// alwaysRuns reports whether a frame gets to a point of its own on every path
// in.
func (o *headerOrder) alwaysRuns(k framePoint) bool {
	r, ok := o.runs[k]
	if !ok {
		entry := o.flow.declEntry(k.pos)
		r = entry.valid() && o.reaches(o.chains[k.frame], entry, k.pos, false)
		o.runs[k] = r
	}
	return r
}

// dominates reports whether x always ran by the time y runs, two points of one
// frame.
func (o *headerOrder) dominates(x, y codePos) bool {
	return x.valid() && x.file == y.file && x != y && o.flow.dominates(x, y)
}

// follows reports whether the frame always goes on from x to y. x may sit in a
// branch y is past — `if ok { render() }; set()` — since what is asked is that y
// follows x, not that x precedes y on every path (blockIndex.postFollows).
func (o *headerOrder) follows(frame int, x, y codePos) bool {
	return x.valid() && x.file == y.file && x != y && o.reaches(o.chains[frame], x, y, true)
}

// addResponse indexes a response under each frame it is reached through.
func (o *headerOrder) addResponse(p *orderedPoint, slot string, defers bool) {
	last := len(p.frames) - 1
	for depth, frame := range p.frames {
		fr := o.responses[frame]
		if fr == nil {
			fr = &frameResponses{seen: map[responseAt]bool{}}
			o.responses[frame] = fr
		}
		r := responseAt{at: stmtPos{at: o.in(p, depth)}, slot: slot, defers: defers}
		if depth == last {
			// Kept whole: its own statements are told apart by framePositions.
			// inner is always set there, so the key is never one of below's.
			r.at = p.at
		}
		if fr.seen[r] {
			continue
		}
		fr.seen[r] = true
		if depth == last {
			fr.own = append(fr.own, r)
		} else {
			fr.below = append(fr.below, r)
		}
	}
}

// addCommit indexes a write that puts the headers on the wire.
func (o *headerOrder) addCommit(p *orderedPoint, detached func() bool) {
	w := commitWrite{p, detached}
	last := len(p.frames) - 1
	for depth, frame := range p.frames {
		fc := o.commits[frame]
		if fc == nil {
			fc = &frameCommits{byCall: map[codePos]*commitCall{}}
			o.commits[frame] = fc
		}
		if depth == last {
			fc.own = append(fc.own, w)
			continue
		}
		pos := o.in(p, depth)
		c := fc.byCall[pos]
		if c == nil {
			c = &commitCall{pos: pos}
			fc.byCall[pos] = c
			fc.below = append(fc.below, c)
		}
		c.writes = append(c.writes, w)
	}
}

// slotsOf adds to slots those of the responses the header write h goes with:
// the ones it always precedes, and, of the ones that leave the headers open
// until the handler returns, the ones it always follows. Either way the frames
// below the common one always go on to h, so a frame further out than runsFrom
// has no answer.
func (o *headerOrder) slotsOf(h *orderedPoint, slots map[string]bool) {
	last := len(h.frames) - 1
	for depth := last; depth >= o.runsFrom(h); depth-- {
		frame := h.frames[depth]
		fr := o.responses[frame]
		if fr == nil {
			continue
		}
		if depth == last {
			for _, r := range fr.own {
				x, y := framePositions(h.at, r.at)
				if slots[r.slot] {
					continue
				}
				if x.file == y.file && x != y && o.flow.dominates(x, y) || r.defers && o.follows(frame, y, x) {
					slots[r.slot] = true
				}
			}
			o.collect(slots, fr.below, frame, h.at.at)
			continue
		}
		at := framePoint{frame, o.in(h, depth)}
		found, ok := o.slotsAt[at]
		if !ok {
			found = map[string]bool{}
			o.collect(found, fr.own, frame, at.pos)
			o.collect(found, fr.below, frame, at.pos)
			o.slotsAt[at] = found
		}
		for slot := range found {
			slots[slot] = true
		}
	}
}

func (o *headerOrder) collect(slots map[string]bool, responses []responseAt, frame int, at codePos) {
	for _, r := range responses {
		if !slots[r.slot] && (o.dominates(at, r.at.at) || r.defers && o.follows(frame, r.at.at, at)) {
			slots[r.slot] = true
		}
	}
}

// dead reports whether the headers always went out before h, so that it is never
// sent.
func (o *headerOrder) dead(h *orderedPoint) bool {
	last := len(h.frames) - 1
	for depth := last; depth >= 0; depth-- {
		fc := o.commits[h.frames[depth]]
		if fc == nil {
			continue
		}
		if depth == last {
			for _, w := range fc.own {
				x, y := framePositions(w.at, h.at)
				if x.file == y.file && x != y && o.flow.dominates(x, y) && !w.detached() {
					return true
				}
			}
			if o.committedBelow(fc, depth, h.at.at) {
				return true
			}
			continue
		}
		at := framePoint{h.frames[depth], o.in(h, depth)}
		d, ok := o.deadAt[at]
		if !ok {
			d = o.committedBelow(fc, depth, at.pos)
			for i := 0; i < len(fc.own) && !d; i++ {
				d = o.dominates(fc.own[i].at.at, at.pos) && !fc.own[i].detached()
			}
			o.deadAt[at] = d
		}
		if d {
			return true
		}
	}
	return false
}

// committedBelow reports whether a call the frame at depth makes ahead of at
// always puts the headers on the wire. Whether the write went to another writer
// is asked last, of one that would close them.
func (o *headerOrder) committedBelow(fc *frameCommits, depth int, at codePos) bool {
	for _, c := range fc.below {
		if !o.dominates(c.pos, at) {
			continue
		}
		for _, w := range c.writes {
			if o.runsFrom(w.orderedPoint) <= depth && !w.detached() {
				return true
			}
		}
	}
	return false
}
