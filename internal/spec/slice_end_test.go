// Copyright 2026 Ehab Terra
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package spec

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
)

// sliceEndMeta wraps bodies, by name, in functions and methods that hand a
// slice to reg. Both are read: metadata keeps a method's record apart, and
// leaves its `var` declarations out of the assignments.
func sliceEndMeta(t *testing.T, bodies map[string]string) *metadata.Metadata {
	t.Helper()
	var src strings.Builder
	src.WriteString(`package main

type H func()
type chain []H

func reg(p string, hs ...H) {}
func pick() []H             { return nil }
func wrap(h H) H            { return h }
func set(hs *[]H)           {}
func each(f func())         {}
func eachOf(f func(H))      {}
func f()                    {}
func g()                    {}
func nth(i int) H           { return f }
func fill(n int) []H        { return nil }
func two() (H, H)           { return f, g }

var chains = map[string][]H{}

type logger struct{}
type guards struct{ f H }

var shared guards
var r = &R{} // a method's receiver hides it

func build(hs []H, n any) []H { return hs }
func join(hs ...[]H) []H      { return nil }
func with(l *logger, h H) H   { return h }

type R struct {
	mws []H
	own H
	log *logger
}

`)
	for name, body := range bodies {
		fmt.Fprintf(&src, "func F%s(p string, b bool, h H, ms ...H) {\n%s\n}\n", name, body)
		fmt.Fprintf(&src, "func (r *R) M%s(p string, b bool, h H, ms ...H) {\n%s\n}\n", name, body)
	}
	src.WriteString("func main() {}\n")
	return typedMeta(t, src.String())
}

// regIn returns the calls to reg written in a function or method, literals in
// it included, in source order.
func regIn(meta *metadata.Metadata, caller string) []*metadata.CallGraphEdge {
	var out []*metadata.CallGraphEdge
	for i := range meta.CallGraph {
		e := &meta.CallGraph[i]
		in := getString(meta, e.Caller.Name)
		if e.ParentFunction != nil {
			in = getString(meta, e.ParentFunction.Name)
		}
		if in == caller && getString(meta, e.Callee.Name) == "reg" {
			out = append(out, e)
		}
	}
	return out
}

// showEnd renders a sliceEnd: "h", "ms" for the parameter's elements, "ms|h"
// for those with h before them, "[]" for an empty slice, "?" for unknown.
func showEnd(e *sliceEnd) string {
	switch {
	case e == nil:
		return "?"
	case e.param != "":
		out := e.param
		if e.skip > 0 {
			out += fmt.Sprintf("[%d:]", e.skip)
		}
		return out + "|" + showEnd(e.before)
	case len(e.elems) == 0:
		return "[]"
	}
	if fun := e.last().Fun; fun != nil {
		return fun.GetName() + "()"
	}
	return e.last().GetName()
}

// TestSliceEndAt covers what a spread slice ends with, read from what its
// function writes (issue #868). An answer is a fact; every shape whose end
// depends on the path taken, or is written somewhere the facts do not show, has
// none (golden rule #7).
func TestSliceEndAt(t *testing.T) {
	cases := map[string]struct{ body, want string }{
		"Param":       {`reg(p, ms...)`, "ms|[]"},
		"Append":      {`reg(p, append(ms, h)...)`, "h"},
		"AppendTail":  {`reg(p, append([]H{h}, ms...)...)`, "ms|h"},
		"Nested":      {`reg(p, append([]H{f}, append([]H{h}, ms...)...)...)`, "ms|h"},
		"Empty":       {`reg(p, append([]H{h}, []H{}...)...)`, "h"},
		"Keyed":       {`reg(p, []H{1: h, 0: f}...)`, "h"},
		"Named":       {`reg(p, chain(append(ms, h))...)`, "h"},
		"Local":       {`hs := append(ms, h); reg(p, hs...)`, "h"},
		"Var":         {`var hs = append(ms, h); reg(p, hs...)`, "h"},
		"VarEmpty":    {`var hs []H; hs = append(hs, ms...); reg(p, hs...)`, "ms|[]"},
		"Alias":       {`a := append(ms, h); hs := a; reg(p, hs...)`, "h"},
		"Steps":       {`hs := []H{f}; hs = append(hs, ms...); hs = append(hs, h); reg(p, hs...)`, "h"},
		"Over":        {`hs := append(ms, h); hs = append(hs, f); reg(p, hs...)`, "f"},
		"Self":        {`ms = append(ms, h); reg(p, ms...)`, "h"},
		"Later":       {`hs := append(ms, h); reg(p, hs...); hs = append(hs, f); _ = hs`, "h"},
		"Reslice":     {`hs := ms[1:]; reg(p, hs...)`, "ms[1:]|[]"},
		"ResliceOver": {`reg(p, append([]H{h}, ms[1:]...)...)`, "ms[1:]|h"},
		"ResliceLed":  {`hs := append([]H{f}, ms...)[1:]; reg(p, hs...)`, "ms[1:]|?"},
		"ResliceLit":  {`reg(p, []H{f, h}[1:]...)`, "h"},

		// Paths that agree.
		"Optional": {`hs := []H{}; if b { hs = append(hs, f) }; hs = append(hs, h); reg(p, hs...)`, "h"},
		"Prefixed": {`hs := append(ms, h); if b { hs = append([]H{f}, hs...) }; reg(p, hs...)`, "h"},
		"ParamPre": {`if b { ms = append([]H{f}, ms...) }; reg(p, ms...)`, "ms|?"},
		"Returned": {`hs := append(ms, h); if b { hs = []H{f}; _ = hs; return }; reg(p, hs...)`, "h"},
		"Loop":     {`hs := append(ms, h); for range 2 { hs = append([]H{f}, hs...) }; reg(p, hs...)`, "h"},
		"InLit":    {`hs := append(ms, h); each(func() { reg(p, hs...) })`, "h"},

		// Paths that name the same value twice.
		"Guard":      {`hs := []H{h}; if b { hs = []H{f, h} }; reg(p, hs...)`, "h"},
		"GuardFirst": {`hs := []H{f, h}; if b { hs = []H{h} }; reg(p, hs[1:]...)`, "?"}, // b: empty
		"GuardChain": {`hs := []H{h}; if len(ms) > 0 { hs = append(ms, h) }; reg(p, hs...)`, "h"},
		"GuardCase":  {`hs := []H{h}; switch len(p) { case 1: hs = []H{f, h}; case 2: hs = []H{f, f, h} }; reg(p, hs...)`, "h"},
		"GuardElse":  {`var hs []H; if b { hs = []H{f, h} } else { hs = []H{h} }; reg(p, hs...)`, "h"},
		"GuardOnly":  {`hs := []H{}; if b { hs = append(ms, h) }; reg(p, hs...)`, "h"},
		"GuardAlias": {`var a []H; if b { a = []H{f, h} } else { a = []H{h} }; hs := a; reg(p, hs...)`, "h"},
		"GuardFunc":  {`hs := []H{f}; if b { hs = []H{g, f} }; reg(p, hs...)`, "f"},
		"GuardTail":  {`hs := append([]H{h}, ms...); if b { hs = append([]H{f, h}, ms...) }; reg(p, hs...)`, "ms|h"},
		"GuardTails": {`hs := append([]H{h}, ms...); if b { hs = append([]H{f}, ms...) }; reg(p, hs...)`, "ms|?"},
		// Written, but not between the two.
		"GuardBefore": {`h = wrap(h); hs := []H{h}; if b { hs = []H{f, h} }; reg(p, hs...)`, "h"},
		"GuardAfter":  {`hs := []H{h}; if b { hs = []H{f, h} }; reg(p, hs...); h = f`, "h"},

		// An element is what its variable held when it was put in the slice.
		"Clobbered":     {`h = f; hs := append(ms, h); reg(p, hs...)`, "f"},
		"ClobberedLit":  {`h = f; hs := []H{g, h}; reg(p, hs...)`, "f"},
		"ClobberedCall": {`h = f; reg(p, append(ms, h)...)`, "f"},
		"ClobberedIf":   {`if b { h = f }; hs := append(ms, h); reg(p, hs...)`, "?"},
		"ClobberedElse": {`if b { h = f } else { h = g }; hs := append(ms, h); reg(p, hs...)`, "?"},
		"ClobberedLate": {`hs := append(ms, h); h = f; reg(p, hs...)`, "h"},
		"ClobberedLoop": {`for range 2 { reg(p, append(ms, h)...); h = f }`, "?"},
		"ClobberedPair": {`h, _ = two(); hs := append(ms, h); reg(p, hs...)`, "?"},
		"ClobberedEach": {`for _, h = range ms { _ = h }; hs := append(ms, h); reg(p, hs...)`, "?"},
		"ClobberedPtr":  {`q := &h; *q = f; hs := append(ms, h); reg(p, hs...)`, "?"},
		"ClobberedIn":   {`h = f; hs := append(ms, wrap(h)); reg(p, hs...)`, "?"},
		"ClobberedText": {`p = p + "x"; n := func(p string, h H) H { return h }; p = ""; hs := append(ms, n(p, h)); reg(p, hs...)`, "n()"},
		"Wrapped":       {`h = wrap(h); hs := append(ms, h); reg(p, hs...)`, "h"},
		"WrappedIf":     {`if b { h = wrap(h) }; hs := append(ms, h); reg(p, hs...)`, "h"},
		"WrappedOwn":    {`h = f; h = wrap(h); hs := append(ms, h); reg(p, hs...)`, "f"},
		"HeldLocal":     {`e := h; hs := append(ms, e); e = f; reg(p, hs...)`, "h"},
		"HeldLast":      {`e := f; e = h; hs := append(ms, e); reg(p, hs...)`, "h"},
		"HeldWrapped":   {`e := h; if b { e = wrap(e) }; hs := append(ms, e); reg(p, hs...)`, "h"},
		"HeldEither":    {`e := h; if b { e = f }; hs := append(ms, e); reg(p, hs...)`, "?"},
		"HeldPair":      {`e, _ := two(); hs := append(ms, e); reg(p, hs...)`, "e"},

		// Another variable of the same name.
		"InnerDecl":  {`hs := append(ms, h); { hs := []H{f}; _ = hs }; reg(p, hs...)`, "h"},
		"InnerRead":  {`hs := append(ms, h); { hs := []H{f}; reg(p, hs...) }; _ = hs`, "f"},
		"InnerVar":   {`hs := append(ms, h); { var hs = []H{f}; reg(p, hs...) }; _ = hs`, "f"},
		"Shadowing":  {`{ ms := append(ms, h); reg(p, ms...) }`, "h"},
		"ShadowTail": {`{ ms := append([]H{f}, ms...); reg(p, ms...) }`, "ms|f"},

		// The name is the same, what it holds need not be.
		"Rewritten":     {`hs := []H{h}; h = f; if b { hs = []H{g, h} }; reg(p, hs...)`, "?"},
		"RewrittenIn":   {`hs := []H{h}; if b { h = f; hs = []H{g, h} }; reg(p, hs...)`, "?"},
		"RewrittenWith": {`var hs []H; hs, h = []H{h}, f; if b { hs = []H{g, h} }; reg(p, hs...)`, "?"},
		"RewrittenPair": {`hs := []H{h}; h, _ = two(); if b { hs = []H{g, h} }; reg(p, hs...)`, "?"},
		"RewrittenLoop": {`hs := []H{h}; for range 2 { if b { hs = []H{g, h} }; reg(p, hs...); h = f }`, "?"},
		"RewrittenEach": {`hs := []H{h}; for _, h = range ms { _ = h }; if b { hs = []H{g, h} }; reg(p, hs...)`, "?"},
		"RewrittenLit":  {`hs := []H{h}; each(func() { h = f }); if b { hs = []H{g, h} }; reg(p, hs...)`, "?"},
		"RewrittenPtr":  {`hs := []H{h}; q := &h; *q = f; if b { hs = []H{g, h} }; reg(p, hs...)`, "?"},
		"OtherParam":    {`hs := []H{h}; eachOf(func(h H) { if b { hs = []H{g, h} }; reg(p, hs...) })`, "?"},
		"OtherLocal":    {`hs := []H{h}; if h := f; b { hs = []H{g, h} }; reg(p, hs...)`, "?"},
		"FieldNamed":    {`hs := []H{shared.f}; shared = guards{}; if b { hs = []H{f, shared.f} }; reg(p, hs...)`, "?"},

		// An empty path counts where the slice is part of a longer one.
		"EmptyPart": {`var hs []H; if b { hs = []H{h} }; reg(p, append([]H{f}, hs...)...)`, "?"},
		"EmptyBoth": {`var hs []H; if b { hs = []H{} }; reg(p, hs...)`, "[]"},
		"VarGrown":  {`var hs []H; for _, m := range ms { hs = append(hs, m) }; reg(p, hs...)`, "?"},

		// Not known.
		"Branch":      {`hs := []H{h}; if b { hs = []H{f} }; reg(p, hs...)`, "?"},
		"BranchOnly":  {`var hs []H; if b { hs = []H{h} } else { hs = []H{f} }; reg(p, hs...)`, "?"},
		"ParamBranch": {`if b { ms = []H{f} }; reg(p, ms...)`, "?"},
		"LoopBack":    {`hs := []H{h}; for range 2 { reg(p, hs...); hs = []H{f} }`, "?"},
		"LoopGrown":   {`hs := []H{f}; for _, m := range ms { hs = append(hs, m) }; reg(p, hs...)`, "?"},
		"Call":        {`hs := pick(); reg(p, hs...)`, "?"},
		"Map":         {`hs := chains[p]; reg(p, hs...)`, "?"},
		"Capped":      {`hs := append(ms, h)[:1]; reg(p, hs...)`, "?"},
		"Computed":    {`n := len(ms); hs := append(ms, h)[n:]; reg(p, hs...)`, "?"},
		"Short":       {`reg(p, []H{h}[1:]...)`, "?"},
		"Range":       {`hs := append(ms, h); for _, hs := range chains { reg(p, hs...) }; _ = hs`, "?"},
		"RangeSet":    {`hs := append(ms, h); for _, hs = range chains { _ = hs }; reg(p, hs...)`, "?"},
		"Stored":      {`hs := append(ms, h); hs[0] = f; reg(p, hs...)`, "?"},
		"Copied":      {`hs := []H{h}; copy(hs, ms); reg(p, hs...)`, "?"},
		"CopiedView":  {`hs := []H{h}; copy(hs[:], ms); reg(p, hs...)`, "?"},
		"StoredView":  {`hs := []H{h}; hs[:][0] = f; reg(p, hs...)`, "?"},
		"StoredEach":  {`hs := []H{h}; for _, hs[0] = range ms { }; reg(p, hs...)`, "?"},
		"StoredAlias": {`hs := []H{h}; a := hs; a[0] = f; reg(p, hs...)`, "?"},
		"StoredBase":  {`a := []H{h}; hs := a[:]; a[0] = f; reg(p, hs...)`, "?"},
		"StoredUnder": {`for i := range ms { ms[i] = wrap(ms[i]) }; hs := append(ms, h); reg(p, hs...)`, "h"},
		"Array":       {`a := [2]H{h}; a[1] = f; reg(p, a[:]...)`, "?"},
		"ArrayPtr":    {`a := &[2]H{h}; hs := a[0:]; reg(p, hs...)`, "?"},
		"Goto":        {`hs := []H{f}; if b { goto end }; hs = []H{h}; end: reg(p, hs...)`, "?"},
		"GotoElem":    {`if b { goto end }; h = f; end: reg(p, append(ms, h)...)`, "?"},
		"GotoParam":   {`if b { goto end }; _ = f; end: reg(p, append(ms, h)...)`, "h"},
		"Addressed":   {`hs := append(ms, h); set(&hs); reg(p, hs...)`, "?"},
		"SetInLit":    {`hs := append(ms, h); each(func() { hs = []H{f} }); reg(p, hs...)`, "?"},
		"SetAfterLit": {`hs := append(ms, h); run := func() { reg(p, hs...) }; hs = []H{f}; run()`, "?"},
		"NotBuiltin":  {`append := func(a []H, b H) []H { return a }; hs := append(ms, h); reg(p, hs...)`, "?"},
	}
	bodies := map[string]string{}
	for name, tc := range cases {
		bodies[name] = tc.body
	}
	meta := sliceEndMeta(t, bodies)
	cp := NewContextProvider(meta)
	for name, tc := range cases {
		for _, caller := range []string{"F" + name, "M" + name} {
			calls := regIn(meta, caller)
			if len(calls) != 1 {
				t.Errorf("%s: %d calls to reg, want 1", caller, len(calls))
				continue
			}
			if got := showEnd(sliceEndAt(cp, calls[0])); got != tc.want {
				t.Errorf("%s: ends with %s, want %s\n\t%s", caller, got, tc.want, tc.body)
			}
		}
	}
}

// TestHandlerIndexOf covers the wrapper's side of the same question: which of
// its parameters the caller's handler is, and whether it is counted from the
// end (issue #868). The parameters are p, b, h and ms, at 0 to 3.
func TestHandlerIndexOf(t *testing.T) {
	const none = -1
	cases := map[string]struct {
		body    string
		want    int
		fromEnd bool
	}{
		"Chain":     {`reg(p, ms...)`, 3, true},
		"Single":    {`hs := append(ms, h); reg(p, hs...)`, 2, false},
		"Wrapped":   {`hs := append(ms, wrap(h)); reg(p, hs...)`, 2, false},
		"Prefixed":  {`reg(p, append([]H{f}, ms...)...)`, none, false}, // f when ms is empty
		"Unknown":   {`reg(p, append(r.mws, ms...)...)`, 3, true},
		"Guarded":   {`hs := []H{h}; if b { hs = []H{f, h} }; reg(p, hs...)`, 2, false},
		"First":     {`hs := append([]H{h}, ms...); reg(p, hs...)`, 2, true},
		"Dropped":   {`hs := ms[1:]; reg(p, hs...)`, none, false},
		"DroppedTo": {`reg(p, append([]H{h}, ms[1:]...)...)`, none, false},
		"Clobbered": {`h = f; hs := []H{h}; reg(p, hs...)`, none, false},
		"Closed":    {`next := h; h = func() { next() }; hs := append(ms, h); reg(p, hs...)`, 2, false},
		"Replaced":  {`h = func() { f() }; hs := append(ms, h); reg(p, hs...)`, none, false},
		"Own":       {`hs := append(ms, f); reg(p, hs...)`, none, false},
		"Empty":     {`hs := []H{}; reg(p, hs...)`, none, false},
		"Branch":    {`hs := []H{h}; if b { hs = []H{f} }; reg(p, hs...)`, none, false},
		"NoSpread":  {`reg(p, h)`, 2, false},
		"InlineArg": {`reg(p, wrap(h))`, 2, false},

		// The chain, converted element by element.
		"Adapted":  {`var hs []H; for _, m := range ms { hs = append(hs, wrap(m)) }; reg(p, hs...)`, 3, true},
		"Stored":   {`hs := make([]H, len(ms)); for i, m := range ms { hs[i] = wrap(m) }; reg(p, hs...)`, 3, true},
		"Literals": {`hs := make([]H, len(ms)); for i, m := range ms { hs[i] = func() { m() } }; reg(p, hs...)`, 3, true},
		"InPlace":  {`for i := range ms { ms[i] = wrap(ms[i]) }; reg(p, ms...)`, 3, true},
		"Copied":   {`hs := make([]H, len(ms)); copy(hs, ms); reg(p, hs...)`, 3, true},
		"Indexed":  {`hs := make([]H, len(ms)); for i := range ms { hs[i] = func() { ms[i]() } }; reg(p, hs...)`, 3, true},
		"Detour":   {`hs := make([]H, len(ms)); for i, m := range ms { next := wrap(m); hs[i] = func() { next() } }; reg(p, hs...)`, 3, true},
		"Filtered": {`hs := ms[:0]; for _, m := range ms { if m != nil { hs = append(hs, m) } }; reg(p, hs...)`, 3, true},
		// As long as the chain, and nothing of it inside.
		"Sized":        {`hs := make([]H, len(ms)); for i := range ms { hs[i] = func() { f() } }; reg(p, hs...)`, none, false},
		"SizedCount":   {`hs := make([]H, len(ms)); for i := range ms { hs[i] = func() { if i < len(ms) { f() } } }; reg(p, hs...)`, none, false},
		"SizedPick":    {`hs := make([]H, len(ms)); for i := range ms { hs[i] = nth(i) }; reg(p, hs...)`, none, false},
		"SizedCall":    {`hs := fill(len(ms)); reg(p, hs...)`, none, false},
		"SizedOnly":    {`hs := make([]H, len(ms)); reg(p, hs...)`, none, false},
		"CopiedOther":  {`hs := make([]H, len(ms)); copy(hs, r.mws); reg(p, hs...)`, none, false},
		"StoredAlias":  {`hs := make([]H, len(ms)); copy(hs, ms); a := hs; a[0] = f; reg(p, hs...)`, none, false},
		"CutShort":     {`hs := ms; if b { hs = ms[:1] }; reg(p, hs...)`, none, false},
		"CutShortLoop": {`var hs []H; for _, m := range ms { hs = append(hs, wrap(m)) }; hs = hs[:1]; reg(p, hs...)`, none, false},
		// With something else in it.
		"AdaptedOwn":   {`var hs []H; for _, m := range ms { hs = append(hs, wrap(m)) }; if b { hs = append(hs, f) }; reg(p, hs...)`, none, false},
		"AdaptedOther": {`var hs []H; for _, m := range ms { hs = append(hs, m) }; if b { hs = append(hs, h) }; reg(p, hs...)`, none, false},
		"StoredOwn":    {`hs := make([]H, len(ms)); hs[0] = f; reg(p, hs...)`, none, false},
		"LiteralOnce":  {`hs := make([]H, len(ms)); hs[0] = func() {}; reg(p, hs...)`, none, false},
		"Longer":       {`hs := make([]H, len(ms)+1); copy(hs, ms); reg(p, hs...)`, none, false},
		"ParamBranch":  {`if b { ms = []H{f} }; reg(p, ms...)`, none, false},
		"Map":          {`hs := chains[p]; reg(p, hs...)`, none, false},
		// A call is handed the mixed slice, with an argument that passes.
		"MixedStored": {`n := 3; gs := make([]H, 4); gs[0] = f; for i := range ms { gs[i] = ms[i] }; hs := build(gs, n); reg(p, hs...)`, none, false},
		"MixedField":  {`n := 3; gs := make(chain, 4); gs[0] = r.own; for i := range ms { gs[i] = ms[i] }; hs := build(gs, n); reg(p, hs...)`, none, false},
		"MixedTail":   {`tail := []H{f}; hs := join(ms, tail); reg(p, hs...)`, none, false},
		"MixedOne":    {`last := f; hs := build(ms, last); reg(p, hs...)`, none, false},
		"MixedArg":    {`hs := build(ms, f); reg(p, hs...)`, none, false},
		"MixedList":   {`tail := r.mws; hs := join(ms, tail); reg(p, hs...)`, none, false},
		// An argument that is no handler is the adapter's own business.
		"AdaptedWith": {`log := r.log; var hs []H; for _, m := range ms { hs = append(hs, with(log, m)) }; reg(p, hs...)`, 3, true},
	}
	bodies := map[string]string{}
	for name, tc := range cases {
		bodies[name] = tc.body
	}
	meta := sliceEndMeta(t, bodies)
	cp := NewContextProvider(meta)
	params := newParamIndex(meta)
	matcher := newDerivedMatcher(cp, RoutePattern{HandlerFromArg: true, HandlerArgIndex: 1, HandlerArgFromEnd: true})
	for name, tc := range cases {
		calls := regIn(meta, "M"+name)
		if len(calls) != 1 {
			t.Errorf("%s: %d calls to reg, want 1", name, len(calls))
			continue
		}
		w := &wrapperMethod{pkg: "main", recvType: "*R", name: "M" + name}
		// Assignments are kept in a map; the answer must not follow its order.
		for range 20 {
			idx, fromEnd, ok := params.handlerIndexOf(cp, w, routePart{matcher: matcher, edge: calls[0]})
			if !ok {
				idx, fromEnd = none, false
			}
			if idx != tc.want || fromEnd != tc.fromEnd {
				t.Errorf("%s: handler at %d (from the end: %v), want %d (%v)\n\t%s", name, idx, fromEnd, tc.want, tc.fromEnd, tc.body)
				break
			}
		}
	}
}

// TestForwardedChain covers when the chain a caller passes on as a slice is the
// one to read: only where the function registers all of it.
func TestForwardedChain(t *testing.T) {
	cases := map[string]struct {
		body string
		want bool
	}{
		"Whole":   {`reg(p, ms...)`, true},
		"Headed":  {`hs := append([]H{f}, ms...); reg(p, hs...)`, true},
		"Trimmed": {`reg(p, append([]H{f}, ms[1:]...)...)`, false}, // f, for a chain of one
		"Ended":   {`reg(p, append(ms, f)...)`, false},
	}
	bodies := map[string]string{}
	for name, tc := range cases {
		bodies[name] = tc.body
		bodies["To"+name] = fmt.Sprintf(`F%s(p, b, h, []H{g}...)`, name)
	}
	meta := sliceEndMeta(t, bodies)
	cp := NewContextProvider(meta)
	for name, tc := range cases {
		var inv *metadata.CallGraphEdge
		for i := range meta.CallGraph {
			if e := &meta.CallGraph[i]; getString(meta, e.Caller.Name) == "FTo"+name && getString(meta, e.Callee.Name) == "F"+name {
				inv = e
			}
		}
		if inv == nil {
			t.Errorf("%s: no call found", name)
			continue
		}
		if got := forwardedChain(cp, regIn(meta, "F"+name)[0], inv) != nil; got != tc.want {
			t.Errorf("%s: the chain is followed = %v, want %v\n\t%s", name, got, tc.want, tc.body)
		}
	}
}
