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
	"sort"

	"github.com/ehabterra/apispec/internal/metadata"
)

// Control-flow queries over the block ranges metadata records (Function.Blocks
// and Method.Blocks).
//
// The question this answers is "if execution reached B, must it have passed
// through A?" — which is what decides whether a status write can claim a body
// write. Source order alone says only that A is written above B, and that is a
// different thing:
//
//	if err != nil {
//	    w.WriteHeader(400)          // A
//	    return
//	}
//	json.NewEncoder(w).Encode(user) // B — reached only when A did NOT run
//
// A is written first, so an order-based pairing gives B a 400 it can never
// carry. A cannot dominate B because A sits inside a region B is outside of,
// which is exactly what block ranges make visible.
//
// The rule is deliberately one-directional: it rejects a pairing, never invents
// one. Where the facts are missing (no block recorded, a position that will not
// parse) it answers "dominates", leaving the existing behaviour in place —
// missing facts must not silently change a spec (golden rule #7).

// codePos is a source position: the file plus a (line, column) point in it.
type codePos struct {
	file string
	line int
	col  int
}

func (p codePos) valid() bool { return p.file != "" && p.line > 0 }

// beforeOrAt reports whether p is at or ahead of q within the same file.
func (p codePos) beforeOrAt(q codePos) bool {
	if p.line != q.line {
		return p.line < q.line
	}
	return p.col <= q.col
}

// blockIndex holds every recorded control-flow region of a file, from every
// function and method declared in it.
//
// Keyed by FILE rather than by function on purpose: a function literal has no
// Function record of its own, so its regions are recorded inside the enclosing
// declaration, and a caller identified as `pkg.FuncLit:pos` could not look
// itself up. Positions are absolute, so containment answers the question
// without needing to know which declaration a statement belongs to.
//
// What containment cannot answer is any rule that relates two regions, or a
// region and a point outside it — and both exclusivity rules do. So each entry
// keeps its declaration's identity: groups are renumbered to be unique per
// file, and the declaration's line span travels with every block.
type blockIndex struct {
	byFile map[string][]indexedBlock
	// decls holds the line span of every declaration in a file, including
	// those that record no block: a function with no branch is still a
	// function, and sameDecl must be able to say so.
	decls map[string][]declSpan
}

// declSpan is the line span of one function or method declaration.
type declSpan struct{ start, end int }

// indexedBlock is a recorded region plus the line span of the declaration it
// was recorded in. Zero span lines mean the span is unknown (no parsable
// Position, or a declaration with no recorded EndLine), and every rule that
// needs the span then answers in its conservative direction.
type indexedBlock struct {
	metadata.Block
	declStart, declEnd int
	// leaves is the region Block.Leaves names: the rest of it is skipped when
	// control leaves this one. Nil when the block names none.
	leaves *metadata.Block
}

// skips reports whether leaving the block by its `break` or `continue` skips
// pos: pos lies after the block, inside the region the branch leaves. Code
// past that region still runs — a break lands after it, and a continue's
// loop goes on to exit normally.
func (b indexedBlock) skips(pos codePos) bool {
	return b.leaves != nil && blockContains(*b.leaves, pos) && afterBlock(b.Block, pos)
}

// inDecl reports whether a position lies within the block's declaration. An
// unknown span answers false.
func (b indexedBlock) inDecl(pos codePos) bool {
	return b.declStart > 0 && b.declEnd >= b.declStart &&
		pos.line >= b.declStart && pos.line <= b.declEnd
}

// newBlockIndex collects the blocks of every function and method into
// per-file buckets.
//
// A method is filed under the file its Position names, not the file its type
// is declared in: Type.Methods gathers every method of the package onto the
// type, wherever each is written. A method is listed once, on the type entry of
// the file declaring the type, so nothing is indexed twice.
//
// Block.Group is numbered per declaration, so every file with two
// conditionals in two declarations holds two "group 1"s. The index appends
// copies whose groups are shifted past every group already in the file's
// bucket: left alone, an arm of one handler would read as a sibling arm of a
// conditional in the next, and two bodies that can both run would be paired as
// alternatives. (Block.Parent is left as recorded — it indexes the
// declaration's own slice, and no query here reads it. Block.Leaves indexes it
// too, so the region it names is resolved here, while that slice is at hand.)
func newBlockIndex(meta *metadata.Metadata) *blockIndex {
	idx := &blockIndex{byFile: map[string][]indexedBlock{}, decls: map[string][]declSpan{}}
	if meta == nil {
		return idx
	}
	groupBase := map[string]int{}
	add := func(position, endLine int, blocks []metadata.Block) {
		at, line, _ := parsePosition(meta.StringPool.GetString(position))
		if at == "" {
			return
		}
		if endLine < line {
			// A span that cannot be trusted is recorded as unknown.
			line, endLine = 0, 0
		}
		if line > 0 {
			idx.decls[at] = append(idx.decls[at], declSpan{start: line, end: endLine})
		}
		if len(blocks) == 0 {
			return
		}
		base, top := groupBase[at], 0
		bucket := idx.byFile[at]
		for _, b := range blocks {
			if b.Group != 0 {
				top = max(top, b.Group)
				b.Group += base
			}
			entry := indexedBlock{Block: b, declStart: line, declEnd: endLine}
			if b.Leaves > 0 && b.Leaves <= len(blocks) {
				entry.leaves = &blocks[b.Leaves-1]
			}
			bucket = append(bucket, entry)
		}
		idx.byFile[at] = bucket
		groupBase[at] = base + top
	}
	for _, pkgName := range meta.SortedPackageNames() {
		pkg := meta.Packages[pkgName]
		if pkg == nil {
			continue
		}
		for _, fileName := range meta.SortedFileNames(pkgName) {
			file := pkg.Files[fileName]
			if file == nil {
				continue
			}
			for _, fnName := range sortedFunctionNames(file) {
				if fn := file.Functions[fnName]; fn != nil {
					add(fn.Position, fn.EndLine, fn.Blocks)
				}
			}
			for _, typ := range meta.SortedTypes(pkgName, fileName) {
				for i := range typ.Methods {
					// An interface method has no body and so no blocks.
					m := &typ.Methods[i]
					add(m.Position, m.EndLine, m.Blocks)
				}
			}
		}
	}
	return idx
}

// sortedFunctionNames orders a file's functions so the index is built the same
// way on every run. Nothing here reaches the spec by iteration order — the
// queries are conjunctions over the matching blocks — but a map range that can
// grow into an output path is the bug golden rule #1 exists for.
func sortedFunctionNames(file *metadata.File) []string {
	names := make([]string, 0, len(file.Functions))
	for name := range file.Functions {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// blockContains reports whether a block's range covers the position. Columns are
// compared, not just lines: a one-line `if` shares every line with the code
// around it, which is the case this exists to get right.
func blockContains(b metadata.Block, pos codePos) bool {
	afterStart := pos.line > b.StartLine || (pos.line == b.StartLine && pos.col >= b.StartCol)
	beforeEnd := pos.line < b.EndLine || (pos.line == b.EndLine && pos.col <= b.EndCol)
	skipped := b.SkipFrom.Line > 0 &&
		(pos.line > b.SkipFrom.Line || (pos.line == b.SkipFrom.Line && pos.col >= b.SkipFrom.Col)) &&
		(pos.line < b.SkipTo.Line || (pos.line == b.SkipTo.Line && pos.col < b.SkipTo.Col))
	return afterStart && beforeEnd && !skipped
}

// dominates reports whether every execution that reaches later must first have
// passed through earlier: they are in the same file, earlier is written first,
// and no region encloses earlier without also enclosing later.
//
// Conservative in one direction only. Unknown positions, an unindexed file, or
// a pair the block facts cannot separate all answer true, so a caller that used
// to pair them still does.
func (idx *blockIndex) dominates(earlier, later codePos) bool {
	if idx == nil || !earlier.valid() || !later.valid() {
		return true
	}
	if earlier.file != later.file {
		// Different files means different functions, and pairing is per
		// invocation, so this is not a case the caller can produce. Answer
		// permissively rather than inventing a rule for it.
		return true
	}
	if !earlier.beforeOrAt(later) {
		return false
	}
	for _, b := range idx.byFile[earlier.file] {
		if b.Kind == metadata.BlockScope {
			continue // a scope is not a branch: the init it opens always runs
		}
		if blockContains(b.Block, earlier) && !blockContains(b.Block, later) {
			// earlier is inside a region later escaped: an `if` arm, a loop, a
			// switch case. Reaching later does not imply earlier ran.
			return false
		}
	}
	return true
}

// sameDecl reports whether two positions lie in one function or method
// declaration — a function literal counts as part of the declaration it is
// written in.
//
// Dominance alone cannot answer this: it compares positions within a file and
// answers permissively for a pair no region separates, which two functions
// written one above the other are. Unlike the queries above, missing facts
// answer false: it gates a pairing the caller would otherwise not make.
func (idx *blockIndex) sameDecl(a, b codePos) bool {
	if idx == nil || !a.valid() || !b.valid() || a.file != b.file {
		return false
	}
	for _, d := range idx.decls[a.file] {
		if a.line >= d.start && a.line <= d.end {
			return b.line >= d.start && b.line <= d.end
		}
	}
	return false
}

// declEntry returns where the declaration holding pos begins, as a position
// every path through it runs from: alwaysFollows and exitsBetween then answer
// whether pos runs whenever the function is called. The zero position when no
// declaration span holds pos.
func (idx *blockIndex) declEntry(pos codePos) codePos {
	if idx == nil || !pos.valid() {
		return codePos{}
	}
	for _, d := range idx.decls[pos.file] {
		if pos.line >= d.start && pos.line <= d.end {
			return codePos{file: pos.file, line: d.start, col: 1}
		}
	}
	return codePos{}
}

// branchArms finds the conditional whose arms hold the positions: the
// outermost `if` chain, switch or select that encloses each of them and not at.
// arms counts those holding one directly or further in, covered those holding
// one on every path through the arm, required how many of its arms go on to at,
// and exhaustive is whether one of its arms runs whatever the
// condition (`else`, `default`). ok is false when the positions are not in arms
// of one conditional.
func (idx *blockIndex) branchArms(positions []codePos, at codePos) (arms, covered, required int, exhaustive, ok bool) {
	if idx == nil || !at.valid() || len(positions) == 0 {
		return 0, 0, 0, false, false
	}
	blocks := idx.byFile[at.file]
	group := 0
	holding, always := map[int]bool{}, map[int]bool{}
	for _, pos := range positions {
		outer, arm := 0, -1
		for i, b := range blocks {
			if b.Group != 0 && blockContains(b.Block, pos) && !blockContains(b.Block, at) &&
				(arm < 0 || blockContains(b.Block, codePos{file: at.file, line: blocks[arm].StartLine, col: blocks[arm].StartCol})) {
				outer, arm = b.Group, i
			}
		}
		if arm < 0 || group != 0 && outer != group {
			return 0, 0, 0, false, false
		}
		group = outer
		holding[arm] = true
		if !slices.ContainsFunc(blocks, func(b indexedBlock) bool {
			start := codePos{file: at.file, line: b.StartLine, col: b.StartCol}
			own := b.StartLine == blocks[arm].StartLine && b.StartCol == blocks[arm].StartCol
			return !own && (b.Group != 0 || b.Kind == metadata.BlockLoop) &&
				blockContains(blocks[arm].Block, start) && blockContains(b.Block, pos)
		}) {
			always[arm] = true
		}
	}
	for _, b := range blocks {
		if b.Group != group {
			continue
		}
		if b.Kind == metadata.BlockElse || b.Kind == metadata.BlockDefault {
			exhaustive = true
		}
		if !b.Terminates {
			required++
		}
	}
	return len(holding), len(always), required, exhaustive, true
}

// exclusive reports whether two positions sit in arms of one conditional and so
// can never both run.
//
// It is what tells `if full { A } else { B }` — two bodies under one status
// write, of which exactly one is sent — apart from `A; …; B`, two bodies on the
// same path where the second is a different response entirely. Both are
// dominated by the write; only the first pair are alternatives (issue #391).
// Switch cases a `fallthrough` joins are not: both run on one path.
//
// Conservative in the direction that preserves behaviour: unknown positions or
// an unindexed file answer false, so nothing is treated as an alternative on
// missing facts.
func (idx *blockIndex) exclusive(a, b codePos) bool {
	if idx == nil || !a.valid() || !b.valid() || a.file != b.file {
		return false
	}
	blocks := idx.byFile[a.file]
	for i, armA := range blocks {
		if armA.Group == 0 || !blockContains(armA.Block, a) || blockContains(armA.Block, b) {
			continue
		}
		// a is in an arm b is outside of. Two ways that makes them exclusive:
		for j, armB := range blocks {
			// b is in a sibling arm of the same conditional. Groups are unique
			// per file in the index, so a sibling is in the same declaration.
			// Switch cases a `fallthrough` chain joins are one path, not
			// alternatives — from where the earlier case runs on to its
			// `fallthrough`.
			if i != j && armB.Group == armA.Group && blockContains(armB.Block, b) &&
				!joinedByFallthrough(blocks, armA.Block, a, armB.Block, b) {
				return true
			}
		}
		// Or a's arm exits, so nothing after that conditional runs when a did.
		// This is the early-return idiom — `if bad { …; return }` above the
		// success path — which is how most Go handlers are written and would
		// otherwise read as sequential code.
		//
		// "After" means after it in the SAME function: the arm's return
		// leaves its own function, which says nothing about a function
		// written below it in the file. Without a known span, no answer.
		// The innermost function may be a literal, whose return ends only
		// the literal — code after it in the enclosing declaration still
		// runs once the literal has returned.
		if armA.Terminates && afterBlock(armA.Block, b) && armA.inDecl(b) &&
			!literalEnds(blocks, armA.Block, b) {
			return true
		}
	}
	return false
}

// literalEnds reports whether a function literal encloses the arm but not pos:
// the arm's return then leaves that literal, and pos can still run after it.
// A literal nested INSIDE the arm is not one — the arm's own return is not in
// it.
func literalEnds(blocks []indexedBlock, arm metadata.Block, pos codePos) bool {
	armStart := codePos{line: arm.StartLine, col: arm.StartCol}
	for _, lit := range blocks {
		if lit.Kind == metadata.BlockFuncLit && blockContains(lit.Block, armStart) && !blockContains(lit.Block, pos) {
			return true
		}
	}
	return false
}

// rewrittenBefore reports whether the value a variable holds at from is gone by
// the time control reaches read, because a conditional between the two leaves no
// path that keeps it: it has an `else` or a `default`, and each of its arms
// writes the variable again or does not go on to read.
//
//	g := r.Group("/api")                                        // from
//	if beta { g = g.Group("/v2") } else { g = g.Group("/v1") }  // writes
//	g.GET("/users", list)                                       // read
//
// No single write dominates read there, so dominance alone keeps the first one.
// Missing facts, and any path that may miss the conditional, answer false: the
// value is then still one the variable can hold. A `select` without a `default`
// is recorded as a switch without one is, and answers false too.
func (idx *blockIndex) rewrittenBefore(from codePos, writes []codePos, read codePos) bool {
	if idx == nil || !from.valid() || !read.valid() || from.file != read.file {
		return false
	}
	return idx.armsRewrite(from, writes, read, read)
}

// armsRewrite is rewrittenBefore for the stretch from one position to another
// on the way to read: the whole way, or one arm of a conditional on it.
func (idx *blockIndex) armsRewrite(from codePos, writes []codePos, to, read codePos) bool {
	blocks := idx.byFile[from.file]
	for _, last := range blocks {
		if last.Kind != metadata.BlockElse && last.Kind != metadata.BlockDefault {
			continue
		}
		var arms []indexedBlock // in source order, as recorded
		for _, b := range blocks {
			if b.Group == last.Group {
				arms = append(arms, b)
			}
		}
		// Just ahead of the first arm: the conditional itself, which is in none.
		start, end := blockStart(from.file, arms[0].Block), arms[len(arms)-1].Block
		start.col--
		if start.beforeOrAt(from) || !afterBlock(end, to) || !idx.onEveryPath(from, start, to, read) {
			continue
		}
		rewrites := true
		for i := len(arms) - 1; i >= 0 && rewrites; i-- {
			arm := arms[i]
			armFrom := blockStart(from.file, arm.Block)
			armTo := codePos{file: from.file, line: arm.EndLine, col: arm.EndCol + 1}
			if arm.Terminates || arm.skips(read) || (arm.FallsThrough && i+1 < len(arms)) {
				// It never gets to read, or gets there by the next arm, unless
				// a `break` ahead of its last statement goes there first.
				last := codePos{file: from.file, line: arm.EndLine, col: arm.EndCol}
				rewrites = idx.onEveryPath(armFrom, last, armTo, read)
				continue
			}
			rewrites = slices.ContainsFunc(writes, func(w codePos) bool {
				return w.file == from.file && blockContains(arm.Block, w) && idx.onEveryPath(armFrom, w, armTo, read)
			}) || idx.armsRewrite(armFrom, writes, armTo, read)
		}
		if rewrites {
			return true
		}
	}
	return false
}

// onEveryPath reports whether control going from one position to another passes
// mid, written between them, unless it never gets to read: mid is in no branch,
// loop or literal that holds neither end, and no `break` or `continue` jumps
// over it to a place read can still be reached from.
func (idx *blockIndex) onEveryPath(from, mid, to, read codePos) bool {
	for _, b := range idx.byFile[from.file] {
		if b.Kind == metadata.BlockScope {
			continue
		}
		if blockContains(b.Block, mid) && !blockContains(b.Block, to) &&
			(b.Kind == metadata.BlockFuncLit || (b.Kind != metadata.BlockPlain && !blockContains(b.Block, from))) {
			return false
		}
		if b.skips(mid) && !afterBlock(b.Block, from) && !blockContains(*b.leaves, read) {
			return false
		}
	}
	return true
}

// blockStart is the position a block starts at.
func blockStart(file string, b metadata.Block) codePos {
	return codePos{file: file, line: b.StartLine, col: b.StartCol}
}

// inScope reports whether a name bound at earlier is still visible at later: no
// initializer scope holds earlier without also holding later.
//
// Dominance cannot answer this. An init statement runs unconditionally, so it
// dominates everything after its statement — and the name it declared is gone
// there (`if h := func…; h != nil {}` then `register(h)` names another `h`).
// Missing facts answer true, as dominates does.
func (idx *blockIndex) inScope(earlier, later codePos) bool {
	if idx == nil || !earlier.valid() || !later.valid() || earlier.file != later.file {
		return true
	}
	for _, b := range idx.byFile[earlier.file] {
		if b.Kind == metadata.BlockScope && blockContains(b.Block, earlier) && !blockContains(b.Block, later) {
			return false
		}
	}
	return true
}

// alwaysFollows reports whether later runs whenever earlier does: earlier
// dominates it, and no region holds later without also holding earlier — so
// later sits in no branch, loop or case that earlier's path can skip. Missing
// facts answer true, as dominates does.
func (idx *blockIndex) alwaysFollows(earlier, later codePos) bool {
	if !idx.dominates(earlier, later) {
		return false
	}
	if idx == nil || !earlier.valid() || !later.valid() || earlier.file != later.file {
		return true
	}
	for _, b := range idx.byFile[later.file] {
		if b.Kind != metadata.BlockScope && blockContains(b.Block, later) && !blockContains(b.Block, earlier) {
			return false
		}
	}
	return true
}

// fallsInto reports whether a `fallthrough` chain joins two arms of one
// switch: every clause from the earlier of the two up to the later ends in
// `fallthrough`, so the later runs after the earlier. Clauses of a group are
// disjoint and fall through in source order, so the clauses between are the
// group's arms starting at or after the earlier one and before the later.
func fallsInto(blocks []indexedBlock, x, y metadata.Block) bool {
	first, second := x, y
	if blockStartsBefore(y, x) {
		first, second = y, x
	}
	if !first.FallsThrough {
		return false
	}
	for _, arm := range blocks {
		if arm.Group == first.Group && !blockStartsBefore(arm.Block, first) &&
			blockStartsBefore(arm.Block, second) && !arm.FallsThrough {
			return false
		}
	}
	return true
}

// fallsPast reports whether control at first, in a switch case, is taken by
// `fallthrough` on to second in a later case and runs it: every case between
// ends in `fallthrough`, second is not under a further condition in its case,
// and no `break` between the two leaves the switch first.
func (idx *blockIndex) fallsPast(first, second codePos) bool {
	if idx == nil || !first.valid() || !second.valid() || first.file != second.file {
		return false
	}
	blocks := idx.byFile[first.file]
	holds := func(b indexedBlock) bool {
		return b.Group != 0 && blockContains(b.Block, first) != blockContains(b.Block, second)
	}
	for _, from := range blocks {
		if !holds(from) || !from.FallsThrough || !blockContains(from.Block, first) {
			continue
		}
		for _, to := range blocks {
			if to.Group != from.Group || !holds(to) || !blockContains(to.Block, second) ||
				!blockStartsBefore(from.Block, to.Block) || !fallsInto(blocks, from.Block, to.Block) {
				continue
			}
			return !slices.ContainsFunc(blocks, func(b indexedBlock) bool {
				start := blockStart(first.file, b.Block)
				nested := (b.Group != 0 || b.Kind == metadata.BlockLoop) && start != blockStart(first.file, to.Block) &&
					blockContains(to.Block, start) && blockContains(b.Block, second)
				end := codePos{file: first.file, line: b.EndLine, col: b.EndCol}
				// A `break` leaves the case holding one of the two.
				jumps := b.leaves != nil && (blockContains(*b.leaves, first) || blockContains(*b.leaves, second)) &&
					first.beforeOrAt(end) && end.beforeOrAt(second)
				return nested || jumps
			})
		}
	}
	return false
}

// joinedByFallthrough reports whether a `fallthrough` chain runs one position
// into the other's case: the cases are joined (fallsInto), and the position in
// the earlier case reaches that case's end, where the chain starts.
func joinedByFallthrough(blocks []indexedBlock, x metadata.Block, posX codePos, y metadata.Block, posY codePos) bool {
	if !fallsInto(blocks, x, y) {
		return false
	}
	clause, pos := x, posX
	if blockStartsBefore(y, x) {
		clause, pos = y, posY
	}
	return reachesEnd(blocks, clause, pos)
}

// reachesEnd reports whether control at pos can run on to the end of the
// clause holding it. It cannot when a region inside the clause holds pos and
// returns, or ends in a `break` or `continue` that leaves the clause — the
// clause itself, or a loop around the switch. A break that ends a loop nested
// in the clause lands back inside it, and a return inside a function literal
// ends only the literal, so neither stops it.
func reachesEnd(blocks []indexedBlock, clause metadata.Block, pos codePos) bool {
	clauseStart := codePos{line: clause.StartLine, col: clause.StartCol}
	for _, b := range blocks {
		if !blockContains(clause, codePos{line: b.StartLine, col: b.StartCol}) || !blockContains(b.Block, pos) {
			continue
		}
		if b.leaves != nil && blockContains(*b.leaves, clauseStart) {
			return false
		}
		if b.Terminates && !literalEnds(blocks, b.Block, clauseStart) {
			return false
		}
	}
	return true
}

// blockStartsBefore reports whether a starts before b does.
func blockStartsBefore(a, b metadata.Block) bool {
	return a.StartLine < b.StartLine || (a.StartLine == b.StartLine && a.StartCol < b.StartCol)
}

// postFollows reports whether later runs whenever earlier does, where earlier
// may sit in a branch later is past: `if ok { render() }; set()`. It is
// alwaysFollows without dominance, which asks the other question — that
// earlier is on every path TO later.
//
// later sits in no region earlier's path can skip, and earlier sits in no
// region that ends the function (a `return` on its own arm) or the literal it
// is written in before later is reached, or that leaves by a `break` or
// `continue` skipping later. Early exits between the two are exitsBetween's to
// answer. Missing facts answer true, as dominates does.
func (idx *blockIndex) postFollows(earlier, later codePos) bool {
	if idx == nil || !earlier.valid() || !later.valid() || earlier.file != later.file {
		return true
	}
	if !earlier.beforeOrAt(later) {
		return false
	}
	for _, b := range idx.byFile[later.file] {
		if b.Kind == metadata.BlockScope {
			continue
		}
		inEarlier, inLater := blockContains(b.Block, earlier), blockContains(b.Block, later)
		switch {
		case inLater && !inEarlier:
			return false
		case inEarlier && !inLater && (b.Terminates || b.Kind == metadata.BlockFuncLit || b.skips(later)):
			return false
		}
	}
	return true
}

// exitsBetween returns the regions written between earlier and later, in the
// function holding both, whose control leaves that function or skips later:
// the early-return arms a path from earlier can take without ever reaching
// later, and the arms a `break` or `continue` takes past it. A region holding
// either position is not one — it is a branch, which alwaysFollows already
// answers, or it ends neither path. Nor is a region exclusive with earlier: an
// exit on the other arm of earlier's conditional — `if ok { render() } else {
// continue }` — never runs after earlier, so it is no path from it. nil on
// missing facts.
func (idx *blockIndex) exitsBetween(earlier, later codePos) []metadata.Block {
	if idx == nil || !earlier.valid() || !later.valid() || earlier.file != later.file {
		return nil
	}
	blocks := idx.byFile[later.file]
	var exits []metadata.Block
	for _, b := range blocks {
		if (!b.Terminates && !b.skips(later)) || blockContains(b.Block, earlier) || blockContains(b.Block, later) {
			continue
		}
		start := codePos{file: later.file, line: b.StartLine, col: b.StartCol}
		if !start.beforeOrAt(earlier) && afterBlock(b.Block, later) && b.inDecl(earlier) && b.inDecl(later) &&
			!literalEnds(blocks, b.Block, later) && !idx.exclusive(earlier, start) {
			exits = append(exits, b.Block)
		}
	}
	return exits
}

func (idx *blockIndex) onReturningBranch(path, other []codePos) bool {
	if idx == nil {
		return false
	}
	for _, p := range path {
		for _, b := range idx.byFile[p.file] {
			if !b.Terminates || b.Kind == metadata.BlockFuncLit || b.Kind == metadata.BlockPlain ||
				!blockContains(b.Block, p) {
				continue
			}
			if !slices.ContainsFunc(other, func(q codePos) bool { return q.file == p.file && blockContains(b.Block, q) }) {
				return true
			}
		}
	}
	return false
}

// sharesRegion reports whether some recorded region contains both positions.
//
// Used to decide whether a write BELOW a call can still be the value at it: in
// a loop body, code after the call runs before the call's next iteration, so
// "later in the source" is not "cannot reach" (issue #436). Any enclosing
// region counts, not only a loop: an `if` arm holding both is a region entered
// as a unit, and answering yes there keeps the conservative behaviour.
//
// Missing facts answer false, which drops the write — so callers must only ask
// about a position they already know is below the call.
func (idx *blockIndex) sharesRegion(a, b codePos) bool {
	if idx == nil || !a.valid() || !b.valid() || a.file != b.file {
		return false
	}
	for _, block := range idx.byFile[a.file] {
		if block.Kind != metadata.BlockScope && blockContains(block.Block, a) && blockContains(block.Block, b) {
			return true
		}
	}
	return false
}

// runsAgain reports whether a loop or a function literal holds both positions:
// either may then run before the other, whichever is written first.
func (idx *blockIndex) runsAgain(a, b codePos) bool {
	if idx == nil {
		return false
	}
	for _, block := range idx.byFile[a.file] {
		if (block.Kind == metadata.BlockLoop || block.Kind == metadata.BlockFuncLit) &&
			blockContains(block.Block, a) && blockContains(block.Block, b) {
			return true
		}
	}
	return false
}

// loops reports whether a loop body holds pos and not outside, which is the
// zero position when any loop will do.
func (idx *blockIndex) loops(pos, outside codePos) bool {
	return idx != nil && pos.valid() && slices.ContainsFunc(idx.byFile[pos.file], func(b indexedBlock) bool {
		return b.Kind == metadata.BlockLoop && blockContains(b.Block, pos) && !blockContains(b.Block, outside)
	})
}

// stopsEarly reports whether pos is in a loop that need not get to its last
// turn (Block.StopsEarly).
func (idx *blockIndex) stopsEarly(pos codePos) bool {
	return idx != nil && pos.valid() && slices.ContainsFunc(idx.byFile[pos.file], func(b indexedBlock) bool {
		return b.StopsEarly && blockContains(b.Block, pos)
	})
}

// loopHolds reports whether one loop body holds both positions and not outside:
// what a turn of it does at the one is then not all done at the other.
func (idx *blockIndex) loopHolds(a, b, outside codePos) bool {
	return idx != nil && slices.ContainsFunc(idx.byFile[a.file], func(l indexedBlock) bool {
		return l.Kind == metadata.BlockLoop && blockContains(l.Block, a) && blockContains(l.Block, b) && !blockContains(l.Block, outside)
	})
}

// everyTurn reports whether a statement at pos runs once in every turn of the
// loop over what is declared at from, as far as that loop goes on: it is in no
// branch, literal or further loop in it, and behind no `continue`. False where
// no such loop holds pos.
func (idx *blockIndex) everyTurn(pos, from codePos) bool {
	if idx == nil || !pos.valid() || !from.valid() || pos.file != from.file {
		return false
	}
	loops := 0
	for _, b := range idx.byFile[pos.file] {
		switch in := blockContains(b.Block, pos); {
		case in && !blockContains(b.Block, from):
			if b.Kind == metadata.BlockLoop {
				loops++
			}
			if b.Group != 0 || b.Kind == metadata.BlockFuncLit {
				return false
			}
		case !in && b.skips(pos) && !blockContains(*b.leaves, from):
			return false
		}
	}
	return loops == 1
}

// declaredAway reports whether a name declared at decl is not the one read at
// reader: some region holds the declaration and not the reader.
func (idx *blockIndex) declaredAway(decl, reader codePos) bool {
	if idx == nil {
		return false
	}
	for _, block := range idx.byFile[decl.file] {
		if blockContains(block.Block, decl) && !blockContains(block.Block, reader) {
			return true
		}
	}
	return false
}

// sameLiteral reports whether two positions sit in the same innermost function
// literal, or both in none: only then does source order say which runs first.
func (idx *blockIndex) sameLiteral(a, b codePos) bool {
	if idx == nil || a.file != b.file {
		return false
	}
	for _, block := range idx.byFile[a.file] {
		if block.Kind == metadata.BlockFuncLit && blockContains(block.Block, a) != blockContains(block.Block, b) {
			return false
		}
	}
	return true
}

// repeatedRegion returns the innermost region holding both positions whose
// code can run again — a loop body, or a function literal, which may be called
// more than once — so what the first run leaves at one is there when the next
// reaches the other. A `for` statement's condition and post statement run again
// with its body, so its region starts at the first of them (Block.Head). ok is
// false when there is none.
func (idx *blockIndex) repeatedRegion(a, b codePos) (region metadata.Block, ok bool) {
	if idx == nil || a.file != b.file {
		return metadata.Block{}, false
	}
	for _, block := range idx.byFile[a.file] {
		if block.Kind != metadata.BlockLoop && block.Kind != metadata.BlockFuncLit {
			continue
		}
		again := block.Block
		if again.Head.Line > 0 {
			again.StartLine, again.StartCol = again.Head.Line, again.Head.Col
		}
		if !blockContains(again, a) || !blockContains(again, b) {
			continue
		}
		// Regions nest, so of two holding both positions the one that starts
		// later is the inner one.
		if !ok || blockStartsBefore(region, again) {
			region, ok = again, true
		}
	}
	return region, ok
}

// afterBlock reports whether a position lies beyond a block's end.
func afterBlock(b metadata.Block, pos codePos) bool {
	return pos.line > b.EndLine || (pos.line == b.EndLine && pos.col > b.EndCol)
}

// controlFlow returns the block index, built on first use.
//
// Held on the context provider rather than per asker: the provider is created
// once per run and handed to every matcher, and building the index walks every
// function of every package — so this is the one place that cost is paid.
func (e *Extractor) controlFlow() *blockIndex {
	if impl, ok := e.contextProvider.(*ContextProviderImpl); ok {
		return impl.controlFlow()
	}
	if e.blocks == nil {
		e.blocks = newBlockIndex(e.metadata())
	}
	return e.blocks
}

// controlFlow returns the provider's block index, built on first use.
func (c *ContextProviderImpl) controlFlow() *blockIndex {
	if c == nil {
		return nil
	}
	if c.blocks == nil {
		c.blocks = newBlockIndex(c.meta)
	}
	return c.blocks
}
