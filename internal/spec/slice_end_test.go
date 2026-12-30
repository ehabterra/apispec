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
func at() int               { return 0 }
func two() (H, H)           { return f, g }
func try(h H) (H, error)    { return g, nil }
func turned(hs []H) []H     { return hs }
func post(p string, h H, hs ...H) {}
func change(hs []H)         { hs[0] = g }
func relay(n int, hs []H)   { change(hs) }
func edit(hs ...H)          { hs[0] = g }
func look(hs []H) int       { { hs := []H{f}; hs[0] = g }; return len(hs) }
func show(v any)            {}
func changeAny(v any)       { v.([]H)[0] = g }
func odd(hs []H, n int)     { if n > 0 { even(hs, n-1) } }
func even(hs []H, n int)    { if n > 0 { odd(hs, n-1) } }
func ping(hs []H, n int)    { if n > 0 { pong(hs, n-1) } }
func pong(hs []H, n int)    { if n > 0 { ping(hs, n-1) }; hs[0] = g }
func (c *chain) reset()     { *c = chain{f} }
func (c *chain) grow()      { *c = make(chain, 1, 2) }
func (c chain) size() int   { return len(c) }
func (c chain) swap()       { c[0] = g }

type sink interface {
	put(hs []H)
	add(hs ...H)
}

var out sink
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

func (r *R) fieldHeld(ms ...H) { reg("", append(r.mws, ms...)...) }

func (r *R) change(hs []H) { hs[0] = g }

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
// for those with h before them, "ms!" where they are cleared, "[]" for an empty slice, "?" for unknown.
func showEnd(e *sliceEnd) string {
	switch {
	case e == nil:
		return "?"
	case e.param != "":
		out := e.param
		if e.skip > 0 {
			out += fmt.Sprintf("[%d:]", e.skip)
		}
		if e.cleared {
			out += "!"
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
		"ResliceLit":  {`reg(p, []H{f, h}[1:]...)`, "h"},
		// What is cut off comes out of what is in front of the parameter first.
		"ResliceLed":   {`hs := append([]H{f}, ms...)[1:]; reg(p, hs...)`, "ms|[]"},
		"ResliceLeft":  {`hs := append([]H{f, h}, ms...)[1:]; reg(p, hs...)`, "ms|h"},
		"ResliceInto":  {`hs := append([]H{f}, ms...)[2:]; reg(p, hs...)`, "ms[1:]|[]"},
		"ResliceNone":  {`hs := append([]H{h}, ms...)[0:]; reg(p, hs...)`, "ms|h"},
		"ResliceSteps": {`hs := []H{f}; hs = append(hs, h); hs = append(hs, ms...); hs = hs[1:]; reg(p, hs...)`, "ms|h"},
		"ResliceTwice": {`hs := append([]H{f, g, h}, ms...)[1:][1:]; reg(p, hs...)`, "ms|h"},
		"ResliceCut":   {`hs := append([]H{f}, ms[1:]...)[1:]; reg(p, hs...)`, "ms[1:]|[]"},
		"ResliceAdded": {`hs := append([]H{f}, h)[1:]; reg(p, hs...)`, "h"},
		"ResliceOver2": {`hs := append(append([]H{f}, ms...), h)[1:]; reg(p, hs...)`, "h"},
		// How much is in front is not known: more than the cut is the caller's.
		"FieldAppend":  {`hs := append(r.mws, ms...); reg(p, hs...)`, "ms|?"},
		"FieldInline":  {`reg(p, append(r.mws, ms...)...)`, "ms|?"},
		"ResliceField": {`hs := append(r.mws, ms...)[1:]; reg(p, hs...)`, "ms[1:]|?"},
		"ResliceIf":    {`hs := []H{f}; if b { hs = append(hs, g) }; hs = append(hs, ms...); hs = hs[1:]; reg(p, hs...)`, "ms[1:]|?"},
		"ResliceLoop":  {`hs := []H{f}; for range 2 { hs = append(hs, g) }; hs = append(hs, ms...); hs = hs[1:]; reg(p, hs...)`, "ms[1:]|?"},
		// Known to leave nothing.
		"Short":        {`reg(p, []H{h}[1:]...)`, "[]"},
		"ShortAny":     {`hs := []H{f}; if b { hs[0] = g }; hs = hs[1:]; reg(p, hs...)`, "[]"},
		"ShortOver":    {`reg(p, append([]H{h}, []H{f}[1:]...)...)`, "h"},
		"ShortEither":  {`hs := []H{f}; if b { hs = []H{g, h} }; reg(p, hs[1:]...)`, "?"},
		"ResliceShort": {`hs := append(ms, h)[1:]; reg(p, hs...)`, "?"}, // empty without any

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
		"ClobberedTry":  {`h, _ = try(h); hs := append(ms, h); reg(p, hs...)`, "?"},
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
		"HeldPairOf":    {`e := h; e, _ = try(e); hs := append(ms, e); reg(p, hs...)`, "?"},
		"HeldInner":     {`{ h, _ := try(h); hs := append(ms, h); reg(p, hs...) }`, "?"},
		"HeldPtr":       {`e := f; q := &e; *q = h; hs := []H{e}; reg(p, hs...)`, "?"},
		"HeldPtrOther":  {`e, o := h, f; q := &o; *q = g; hs := []H{e}; reg(p, hs...)`, "h"},
		"HeldEach":      {`e := h; for _, e = range pick() { _ = e }; hs := append(ms, e); reg(p, hs...)`, "?"},
		"HeldRange":     {`e := h; _ = e; for _, e := range pick() { hs := append(ms, e); reg(p, hs...) }`, "e"},
		"HeldLitParam":  {`e := h; _ = e; eachOf(func(e H) { hs := append(ms, e); reg(p, hs...) })`, "e"},
		"HeldVar":       {`e := f; { var e = h; hs := append(ms, e); reg(p, hs...) }; _ = e`, "h"},
		"HeldVarNone":   {`e := f; { var e H; hs := append(ms, e); reg(p, hs...) }; _ = e`, "e"},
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
		// An append to a part of a slice writes over the rest of it.
		"Overwrite":       {`hs := []H{f}; _ = append(hs[:0], h); reg(p, hs...)`, "?"},
		"OverwriteAll":    {`hs := []H{f}; _ = append(hs[:0], ms...); reg(p, hs...)`, "?"},
		"OverwriteVar":    {`hs := []H{f}; a := hs[:0]; a = append(a, h); reg(p, hs...)`, "?"},
		"OverwriteSelf":   {`hs := []H{f}; a := hs; hs = hs[:0]; hs = append(hs, h); reg(p, a...)`, "?"},
		"OverwriteTwice":  {`hs := []H{f}; d := append(hs[:0], h); _ = append(hs[:0], g); reg(p, d...)`, "?"},
		"OverwriteUnder":  {`hs := []H{f}; d := append(hs[:0], f); hs[0] = h; reg(p, d...)`, "?"},
		"OverwriteNested": {`hs := []H{f, f}; _ = append(append(hs[:0], g), h); reg(p, hs...)`, "?"},
		// The result itself holds what it was given, and so does one with an
		// array of its own.
		"ResetSelf":     {`hs := []H{f}; hs = append(hs[:0], h); reg(p, hs...)`, "h"},
		"ResetOther":    {`hs := []H{f}; d := append(hs[:0], h); reg(p, d...)`, "h"},
		"OverwriteCall": {`hs := []H{h}; _ = append(hs[:at():at()], g); reg(p, hs...)`, "?"},
		"OverwriteChan": {`hs, c := []H{h}, make(chan int); _ = append(hs[:<-c:<-c], g); reg(p, hs...)`, "?"},
		"Cleared":       {`hs := []H{h}; clear(hs); reg(p, hs...)`, "?"},
		"ClearedAlias":  {`hs := []H{h}; a := hs[:1]; clear(a); reg(p, hs...)`, "?"},
		"ClearedAfter":  {`hs := []H{h}; reg(p, hs...); clear(hs)`, "h"},
		"ClearedBefore": {`hs := []H{f}; clear(hs); hs = append(hs, h); reg(p, hs...)`, "h"},
		"ClearedOther":  {`clear := func([]H) {}; hs := []H{h}; clear(hs); reg(p, hs...)`, "?"}, // as any function value
		// The caller's are then gone, and what is in front of them is not.
		"ClearedParam":       {`clear(ms); hs := append([]H{h}, ms...); reg(p, hs...)`, "ms!|h"},
		"ClearedParamIf":     {`if b { clear(ms) }; reg(p, append([]H{f, h}, ms...)[1:]...)`, "ms!|h"},
		"ClearedParamCut":    {`clear(ms); reg(p, append([]H{h}, ms[1:]...)...)`, "ms[1:]!|h"},
		"ClearedParamView":   {`a := ms[:]; clear(a); reg(p, ms...)`, "ms!|[]"},
		"ClearedParamEither": {`hs := ms; if b { clear(ms); hs = append([]H{}, ms...) }; reg(p, hs...)`, "?"},
		"ClearedParamGrown":  {`ms = append(ms, h); clear(ms); reg(p, ms...)`, "?"},
		"ClearedParamFirst":  {`clear(ms); ms = append(ms, h); reg(p, ms...)`, "h"},
		"ClearedParamAfter":  {`hs := append([]H{h}, ms...); reg(p, hs...); clear(ms)`, "ms|h"},
		"ClearedParamInner":  {`{ ms := []H{f}; clear(ms) }; reg(p, ms...)`, "ms|[]"},
		// A function the slice is passed to may store in it.
		"Handed":         {`hs := []H{h}; change(hs); reg(p, hs...)`, "?"},
		"HandedOn":       {`hs := []H{h}; relay(1, hs); reg(p, hs...)`, "?"},
		"HandedSpread":   {`hs := []H{h}; edit(hs...); reg(p, hs...)`, "?"},
		"HandedMethod":   {`hs := []H{h}; r.change(hs); reg(p, hs...)`, "?"},
		"HandedOf":       {`hs := chain{h}; hs.swap(); reg(p, hs...)`, "?"},
		"HandedAlias":    {`hs := []H{h}; a := hs; change(a); reg(p, hs...)`, "?"},
		"HandedPart":     {`hs := []H{f, h}; change(hs[1:]); reg(p, hs...)`, "?"},
		"HandedRound":    {`hs := []H{h}; ping(hs, 2); reg(p, hs...)`, "?"},
		"HandedRoundTo":  {`hs := []H{h}; pong(hs, 2); reg(p, hs...)`, "?"},
		"HandedFunc":     {`hs := []H{h}; v := look; v(hs); reg(p, hs...)`, "?"},
		"HandedIface":    {`hs := []H{h}; out.put(hs); reg(p, hs...)`, "?"},
		"HandedRead":     {`hs := []H{h}; look(hs); reg(p, hs...)`, "h"},
		"HandedReadOn":   {`hs := []H{h}; odd(hs, 2); reg(p, hs...)`, "h"},
		"HandedReadAll":  {`hs := []H{h}; post(p, f, hs...); reg(p, hs...)`, "h"},
		"HandedRegister": {`hs := []H{h}; out.add(hs...); reg(p, hs...)`, "h"},
		"HandedAny":      {`hs := []H{h}; show(hs); reg(p, hs...)`, "h"},
		"HandedAnySet":   {`hs := []H{h}; changeAny(hs); reg(p, hs...)`, "?"},
		"HandedAfter":    {`hs := []H{h}; reg(p, hs...); change(hs)`, "h"},
		"HandedBefore":   {`hs := []H{f}; change(hs); hs = append(hs, h); reg(p, hs...)`, "h"},
		"HandedOwn":      {`hs := []H{h}; change([]H{f}); reg(p, hs...)`, "h"},
		// A method with a pointer receiver can give it another array.
		"Reset":        {`hs := chain{h}; hs.reset(); reg(p, hs...)`, "?"},
		"ResetNot":     {`hs := chain{h}; hs.size(); reg(p, hs...)`, "h"},
		"ClippedReset": {`a := []H{f, f}; e := chain(a[:1:1]); e.grow(); d := append(e, h); if cap(e) > 1 { e[:2][1] = g }; reg(p, d...)`, "?"},
		"ClippedStill": {`a := []H{f, f}; e := chain(a[:1:1]); e.size(); d := append(e, h); if cap(e) > 1 { e[:2][1] = g }; reg(p, d...)`, "h"},
		// Nor is its length then known.
		"ShortSet":     {`hs := []H{f}; set(&hs); reg(p, append([]H{h}, hs[1:]...)...)`, "?"},
		"ShortReset":   {`hs := chain{f}; hs.reset(); reg(p, append([]H{h}, hs[1:]...)...)`, "?"},
		"ShortElem":    {`hs := []H{f}; q := &hs[0]; *q = g; reg(p, append([]H{h}, hs[1:]...)...)`, "h"},
		"ShortChanged": {`hs := []H{f}; change(hs); reg(p, append([]H{h}, hs[1:]...)...)`, "h"},
		"Clipped":      {`hs := []H{f}; d := append(hs[:1:1], h); _ = append(hs[:1:1], g); reg(p, d...)`, "h"},
		"ClippedVar":   {`hs := []H{f}; a := hs[:1:1]; d := append(a, h); _ = append(a, g); reg(p, d...)`, "h"},
		"ClippedUnder": {`hs := []H{h}; _ = append(hs[:len(hs):len(hs)], g); reg(p, hs...)`, "h"},
		// make leaves room, which both appends write to.
		"Room":         {`a := make([]H, 0, 4); d := append(a, h); _ = append(a, g); reg(p, d...)`, "?"},
		"RoomGrown":    {`a := append(make([]H, 0, 4), f); d := append(a, h); a = append(a, g); reg(p, d...)`, "?"},
		"RoomOnce":     {`a := make([]H, 0, 4); a = append(a, f); d := append(a, h); reg(p, d...)`, "h"},
		"RoomLater":    {`a := make([]H, 0, 4); d := append(a, h); reg(p, d...); d = append(a, g); _ = d`, "h"},
		"RoomSteps":    {`hs := make([]H, 0, 4); hs = append(hs, ms...); hs = append(hs, h); reg(p, hs...)`, "h"},
		"RoomNone":     {`a := make([]H, 0); d := append(a, h); _ = append(a, g); reg(p, d...)`, "h"},
		"RoomStored":   {`a := make([]H, 0, 1); hs := append(a, h); a[:1][0] = f; reg(p, hs...)`, "?"},
		"RoomView":     {`a := make([]H, 0, 1); hs := append(a, h); v := a[:1]; v[0] = f; reg(p, hs...)`, "?"},
		"RoomCopied":   {`a := make([]H, 0, 1); hs := append(a, h); copy(a[:1], []H{f}); reg(p, hs...)`, "?"},
		"RoomSelf":     {`a := make([]H, 0, 1); hs := append(a, h); a = a[:1]; a[0] = f; reg(p, hs...)`, "?"},
		"RoomVar":      {`var a = make([]H, 0, 1); var hs = append(a, h); (a[:1])[0] = f; reg(p, hs...)`, "?"},
		"RoomAfter":    {`a := make([]H, 0, 1); hs := append(a, h); reg(p, hs...); a[:1][0] = f`, "h"},
		"RoomBefore":   {`a := make([]H, 0, 1); a[:1][0] = f; hs := append(a, h); reg(p, hs...)`, "h"},
		"PastEnd":      {`hs := append(ms, h); ms[:len(ms)+1][len(ms)] = f; reg(p, hs...)`, "?"},
		"PastEndNone":  {`c := ms[:len(ms):len(ms)]; hs := append(c, h); c[0] = f; reg(p, hs...)`, "h"},
		"PastEndVar":   {`hs := append(ms, h); v := ms[:cap(ms)]; v[len(ms)] = f; reg(p, hs...)`, "?"},
		"StoreLater":   {`hs := []H{h}; reg(p, hs...); hs[0] = f`, "h"},
		"StoreAfterIf": {`hs := []H{h}; if b { reg(p, hs...); return }; hs[0] = f`, "h"},
		"StoreElse":    {`hs := []H{h}; if b { hs[0] = f } else { reg(p, hs...) }`, "h"},
		"StoreExit":    {`hs := []H{h}; if b { hs[0] = f; return }; reg(p, hs...)`, "h"},
		"StoreElseIn":  {`hs := []H{h}; for range 2 { if b { hs[0] = f } else { reg(p, hs...) } }`, "?"},
		"StoreAlong":   {`hs := []H{h}; if b { hs[0] = f }; reg(p, hs...)`, "?"},
		"StoreLit":     {`hs := []H{h}; put := func() { hs[0] = f }; put(); reg(p, hs...)`, "?"},
		"StoreFirst":   {`hs := []H{f}; hs[0] = g; hs = append(hs, h); reg(p, hs...)`, "h"},
		"StoreLoop":    {`hs := []H{h}; for range 2 { reg(p, hs...); hs[0] = f }`, "?"},
		"GrownTwice":   {`d := append(ms, h); _ = append(ms, g); reg(p, d...)`, "h"},
		"Array":        {`a := [2]H{h}; a[1] = f; reg(p, a[:]...)`, "?"},
		"ArrayPtr":     {`a := &[2]H{h}; hs := a[0:]; reg(p, hs...)`, "?"},
		"Goto":         {`hs := []H{f}; if b { goto end }; hs = []H{h}; end: reg(p, hs...)`, "?"},
		"GotoElem":     {`if b { goto end }; h = f; end: reg(p, append(ms, h)...)`, "?"},
		"GotoParam":    {`if b { goto end }; _ = f; end: reg(p, append(ms, h)...)`, "h"},
		"Addressed":    {`hs := append(ms, h); set(&hs); reg(p, hs...)`, "?"},
		"ParamSet":     {`set(&ms); reg(p, append([]H{h}, ms...)...)`, "?"},
		"ParamSetElem": {`q := &ms[0]; *q = f; reg(p, append([]H{h}, ms...)...)`, "ms|h"},
		"SetInLit":     {`hs := append(ms, h); each(func() { hs = []H{f} }); reg(p, hs...)`, "?"},
		"SetAfterLit":  {`hs := append(ms, h); run := func() { reg(p, hs...) }; hs = []H{f}; run()`, "?"},
		"NotBuiltin":   {`append := func(a []H, b H) []H { return a }; hs := append(ms, h); reg(p, hs...)`, "?"},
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
			if got := showEnd(sliceEndAt(cp, calls[0], chainView{})); got != tc.want {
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
		// The literal runs when h holds it, and next what it was last given.
		"ClosedSelf":  {`h = func() { _ = h; f() }; hs := append(ms, h); reg(p, hs...)`, none, false},
		"ClosedLater": {`next := h; h = func() { next() }; next = f; hs := append(ms, h); reg(p, hs...)`, none, false},
		"ClosedPtr":   {`next := h; h = func() { next() }; q := &next; *q = f; hs := append(ms, h); reg(p, hs...)`, none, false},
		"LedLeft":     {`hs := append([]H{f, h}, ms...)[1:]; reg(p, hs...)`, 2, true},
		"LedCut":      {`hs := append([]H{h}, ms...)[1:]; reg(p, hs...)`, 3, true},
		"Own":         {`hs := append(ms, f); reg(p, hs...)`, none, false},
		"Empty":       {`hs := []H{}; reg(p, hs...)`, none, false},
		"Branch":      {`hs := []H{h}; if b { hs = []H{f} }; reg(p, hs...)`, none, false},
		"NoSpread":    {`reg(p, h)`, 2, false},
		"InlineArg":   {`reg(p, wrap(h))`, 2, false},

		// The chain, converted element by element.
		"Adapted":     {`var hs []H; for _, m := range ms { hs = append(hs, wrap(m)) }; reg(p, hs...)`, 3, true},
		"Stored":      {`hs := make([]H, len(ms)); for i, m := range ms { hs[i] = wrap(m) }; reg(p, hs...)`, 3, true},
		"Literals":    {`hs := make([]H, len(ms)); for i, m := range ms { hs[i] = func() { m() } }; reg(p, hs...)`, 3, true},
		"InPlace":     {`for i := range ms { ms[i] = wrap(ms[i]) }; reg(p, ms...)`, 3, true},
		"Copied":      {`hs := make([]H, len(ms)); copy(hs, ms); reg(p, hs...)`, 3, true},
		"Indexed":     {`hs := make([]H, len(ms)); for i := range ms { hs[i] = func() { ms[i]() } }; reg(p, hs...)`, 3, true},
		"Detour":      {`hs := make([]H, len(ms)); for i, m := range ms { next := wrap(m); hs[i] = func() { next() } }; reg(p, hs...)`, 3, true},
		"AdaptedIf":   {`var hs []H; for _, m := range ms { next := m; if b { next = wrap(m) }; hs = append(hs, next) }; reg(p, hs...)`, 3, true},
		"Classic":     {`hs := make([]H, len(ms)); for i := 0; i < len(ms); i++ { hs[i] = wrap(ms[i]) }; reg(p, hs...)`, 3, true},
		"ClassicGrow": {`var hs []H; for i := 0; i < len(ms); i++ { hs = append(hs, wrap(ms[i])) }; reg(p, hs...)`, 3, true},
		"IndexedGrow": {`var hs []H; for i := range ms { hs = append(hs, wrap(ms[i])) }; reg(p, hs...)`, 3, true},
		"InCopy":      {`hs := make([]H, len(ms)); copy(hs, ms); for i := range hs { hs[i] = wrap(hs[i]) }; reg(p, hs...)`, 3, true},
		"Pairs":       {`var hs []H; for _, m := range ms { hs = append(hs, []H{m, wrap(m)}...) }; reg(p, hs...)`, 3, true},
		// All of the chain, and in another order than the caller's.
		"Reversed":        {`hs := make([]H, len(ms)); for i := range ms { hs[len(ms)-1-i] = ms[i] }; reg(p, hs...)`, none, false},
		"ReversedRead":    {`hs := make([]H, len(ms)); for i := range ms { hs[i] = ms[len(ms)-1-i] }; reg(p, hs...)`, none, false},
		"ReversedValue":   {`hs := make([]H, len(ms)); for i, m := range ms { hs[len(ms)-1-i] = wrap(m) }; reg(p, hs...)`, none, false},
		"ReversedVar":     {`hs := make([]H, len(ms)); for i, m := range ms { j := len(ms)-1-i; hs[j] = m }; reg(p, hs...)`, none, false},
		"ReversedLit":     {`hs := make([]H, len(ms)); for i := range ms { hs[i] = func() { ms[len(ms)-1-i]() } }; reg(p, hs...)`, none, false},
		"ReversedLitAt":   {`hs := make([]H, len(ms)); for i, m := range ms { hs[len(ms)-1-i] = func() { m() } }; reg(p, hs...)`, none, false},
		"ReversedVia":     {`hs := make([]H, len(ms)); for i, m := range ms { next := wrap(m); hs[len(ms)-1-i] = next }; reg(p, hs...)`, none, false},
		"ReversedPut":     {`var hs []H; for _, m := range ms { hs = append([]H{wrap(m)}, hs...) }; reg(p, hs...)`, none, false},
		"ReversedGrow":    {`var hs []H; for i := range ms { hs = append(hs, ms[len(ms)-1-i]) }; reg(p, hs...)`, none, false},
		"ReversedClassic": {`var hs []H; for i := len(ms) - 1; i >= 0; i-- { hs = append(hs, ms[i]) }; reg(p, hs...)`, none, false},
		"Moved":           {`hs := make([]H, len(ms)); copy(hs[1:], ms); reg(p, hs...)`, none, false},
		"MovedView":       {`hs := make([]H, len(ms)); tail := hs[1:]; for i, m := range ms { tail[i] = m }; reg(p, hs...)`, none, false},
		"Picked":          {`var hs []H; if b { hs = append(hs, ms[0]) } else { hs = append(hs, ms[1]) }; reg(p, hs...)`, none, false},
		"Unplaced":        {`hs := make([]H, len(ms)); for _, m := range ms { hs[0] = m }; reg(p, hs...)`, none, false},
		"ReversedRange":   {`var hs []H; for _, m := range turned(ms) { hs = append(hs, m) }; reg(p, hs...)`, none, false},
		"ReversedPick":    {`hs := make([]H, len(ms)); for i := range ms { m := ms[len(ms)-1-i]; hs[i] = wrap(m) }; reg(p, hs...)`, none, false},
		"CopiedTail":      {`hs := make([]H, len(ms)); copy(hs, ms[1:]); reg(p, hs...)`, none, false},
		// Not up to the caller's last.
		"Stopped":       {`var hs []H; for _, m := range ms { hs = append(hs, m); break }; reg(p, hs...)`, none, false},
		"StoppedIf":     {`var hs []H; for _, m := range ms { if b { break }; hs = append(hs, wrap(m)) }; reg(p, hs...)`, none, false},
		"StoppedStore":  {`hs := make([]H, len(ms)); for i, m := range ms { hs[i] = m; if b { break } }; reg(p, hs...)`, none, false},
		"StoppedLabel":  {`var hs []H; all: for _, m := range ms { switch { case b: break all }; hs = append(hs, m) }; reg(p, hs...)`, none, false},
		"StoppedOuter":  {`var hs []H; all: for range 2 { for _, m := range ms { hs = append(hs, m); continue all } }; reg(p, hs...)`, none, false},
		"StoppedGoto":   {`var hs []H; for _, m := range ms { hs = append(hs, m); goto end }; end: reg(p, hs...)`, none, false},
		"StoppedReturn": {`var hs []H; for _, m := range ms { hs = append(hs, m); if b { reg(p, hs...); return } }`, none, false},
		// Some are left out, and the last can be one.
		"Filtered":      {`hs := ms[:0]; for _, m := range ms { if m != nil { hs = append(hs, m) } }; reg(p, hs...)`, none, false},
		"Skipped":       {`var hs []H; for _, m := range ms { if m == nil { continue }; hs = append(hs, m) }; reg(p, hs...)`, none, false},
		"SkippedLast":   {`var hs []H; for i, m := range ms { if i == len(ms)-1 { continue }; hs = append(hs, m) }; reg(p, hs...)`, none, false},
		"SkippedCase":   {`var hs []H; for i, m := range ms { switch i { case 0: hs = append(hs, m) } }; reg(p, hs...)`, none, false},
		"SkippedStore":  {`hs := make([]H, len(ms)); for i, m := range ms { if b { hs[i] = m } }; reg(p, hs...)`, none, false},
		"SkippedLabel":  {`var hs []H; all: for _, m := range ms { for range 2 { if b { continue all } }; hs = append(hs, m) }; reg(p, hs...)`, none, false},
		"SkippedNested": {`var hs []H; for _, m := range ms { for range len(p) { hs = append(hs, m) } }; reg(p, hs...)`, none, false},
		"SkippedLit":    {`var hs []H; for _, m := range ms { each(func() { hs = append(hs, m) }) }; reg(p, hs...)`, none, false},
		// A turn adds what the turn before set: the caller's last is left out.
		"Carried":     {`var next H; var hs []H; for _, m := range ms { hs = append(hs, next); next = m }; reg(p, hs...)`, none, false},
		"CarriedWrap": {`var next H; var hs []H; for _, m := range ms { hs = append(hs, wrap(next)); next = m }; reg(p, hs...)`, none, false},
		// Any later write in the turn counts so, even one the next turn never reads.
		"CarriedLate":  {`var hs []H; for _, m := range ms { next := m; hs = append(hs, next); next = nil; _ = next }; reg(p, hs...)`, none, false},
		"SetAhead":     {`var hs []H; for _, m := range ms { var next H; next = wrap(m); hs = append(hs, next) }; reg(p, hs...)`, 3, true},
		"SkippingNot":  {`var hs []H; for _, m := range ms { hs = append(hs, m); if b { continue }; f() }; reg(p, hs...)`, 3, true},
		"SkippingWalk": {`var hs []H; for _, m := range ms { for range 2 { if b { continue }; f() }; hs = append(hs, m) }; reg(p, hs...)`, 3, true},
		// Registered while the loop is at it, with those before.
		"Within":       {`var hs []H; for i, m := range ms { if i == 1 { reg(p, hs...) }; hs = append(hs, m) }`, none, false},
		"WithinAfter":  {`var hs []H; for _, m := range ms { hs = append(hs, m); reg(p, hs...) }`, none, false},
		"WithinStore":  {`hs := make([]H, len(ms)); for i := range ms { hs[i] = wrap(ms[i]); reg(p, hs...) }`, none, false},
		"WithinLit":    {`var hs []H; for _, m := range ms { hs = append(hs, m); each(func() { reg(p, hs...) }) }`, none, false},
		"WithinOther":  {`for range 2 { var hs []H; for _, m := range ms { hs = append(hs, m) }; reg(p, hs...) }`, 3, true},
		"WithinNext":   {`var hs []H; for _, m := range ms { hs = append(hs, m) }; for range 2 { reg(p, hs...) }`, 3, true},
		"WithinSecond": {`gs := make([]H, len(ms)); copy(gs, ms); var hs []H; for _, g := range gs { hs = append(hs, g); reg(p, hs...) }`, none, false},
		// Or before any of it is there, where nothing written later counts.
		"Ahead":      {`hs := make([]H, len(ms)); reg(p, hs...); copy(hs, ms)`, none, false},
		"AheadOwn":   {`var hs []H; for _, m := range ms { hs = append(hs, m) }; reg(p, hs...); hs = append(hs, f); _ = hs`, 3, true},
		"AheadStore": {`hs := make([]H, len(ms)); copy(hs, ms); reg(p, hs...); hs[0] = f`, 3, true},
		// What it is passed to may change it.
		"Handed":        {`var hs []H; for _, m := range ms { hs = append(hs, m) }; change(hs); reg(p, hs...)`, none, false},
		"HandedRead":    {`var hs []H; for _, m := range ms { hs = append(hs, m) }; look(hs); reg(p, hs...)`, 3, true},
		"HandedAfter":   {`var hs []H; for _, m := range ms { hs = append(hs, m) }; reg(p, hs...); change(hs)`, 3, true},
		"ClearedParam":  {`clear(ms); hs := append([]H{h}, ms...); reg(p, hs...)`, none, false},
		"SkippingCase":  {`var hs []H; for _, m := range ms { switch { case b: break }; hs = append(hs, m) }; reg(p, hs...)`, 3, true},
		"SkippingInner": {`var hs []H; for _, m := range ms { for range 2 { break }; hs = append(hs, m) }; reg(p, hs...)`, 3, true},
		"SkippingLit":   {`var hs []H; for _, m := range ms { hs = append(hs, func() { if b { return }; m() }) }; reg(p, hs...)`, 3, true},
		"StoppedOther":  {`for range 2 { break }; var hs []H; for _, m := range ms { hs = append(hs, m) }; reg(p, hs...)`, 3, true},
		"CopiedShort":   {`hs := make([]H, 1); copy(hs, ms); reg(p, hs...)`, none, false},
		"CopiedCount":   {`n := 1; hs := make([]H, n); copy(hs, ms); reg(p, hs...)`, none, false},
		"CopiedRoom":    {`hs := make([]H, 0, len(ms)); copy(hs, ms); reg(p, hs...)`, none, false},
		"CopiedInto":    {`hs := make([]H, len(ms)); copy(hs[:1], ms); reg(p, hs...)`, none, false},
		"CopiedEither":  {`hs := make([]H, len(ms)); if b { hs = make([]H, 1) }; copy(hs, ms); reg(p, hs...)`, none, false},
		"CopiedCut":     {`hs := make([]H, len(ms)); hs = hs[1:]; copy(hs, ms); reg(p, hs...)`, none, false},
		"CopiedLonger":  {`hs := make([]H, len(ms)); ms = append(ms, ms...); copy(hs, ms); reg(p, hs...)`, none, false},
		"CopiedVar":     {`var hs []H; hs = make([]H, len(ms)); copy(hs[:], ms[:]); reg(p, hs...)`, 3, true},
		"CopiedLen":     {`n := len(ms); hs := make([]H, n); copy(hs, ms); reg(p, hs...)`, 3, true},
		"CopiedLess":    {`n := len(ms); n -= 1; hs := make([]H, n); copy(hs, ms); reg(p, hs...)`, none, false},
		"CopiedDec":     {`n := len(ms); n--; hs := make([]H, n); copy(hs, ms); reg(p, hs...)`, none, false},
		"CopiedPtr":     {`n := len(ms); q := &n; *q = 1; hs := make([]H, n); copy(hs, ms); reg(p, hs...)`, none, false},
		"CopiedEach":    {`n := len(ms); for n = range 2 { }; hs := make([]H, n); copy(hs, ms); reg(p, hs...)`, none, false},
		"CopiedBeside":  {`n, k := len(ms), 0; k++; hs := make([]H, n); copy(hs, ms); reg(p, hs...)`, 3, true},
		"CopiedLenIf":   {`n := len(ms); if b { n = 1 }; hs := make([]H, n); copy(hs, ms); reg(p, hs...)`, none, false},
		"CopiedOn":      {`gs := make([]H, len(ms)); copy(gs, ms); hs := make(chain, len(gs)); copy(hs, gs); reg(p, hs...)`, 3, true},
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
		"Cleared": {`clear(ms); reg(p, ms...)`, false},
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
		if _, got := forwardedChain(cp, regIn(meta, "F"+name)[0], inv, chainView{}); got != tc.want {
			t.Errorf("%s: the chain is followed = %v, want %v\n\t%s", name, got, tc.want, tc.body)
		}
	}
}

// TestHandlerIndexOfHeaded covers a wrapper around a registrar that takes a
// handler of its own in front of the chain (`post(p, h, ms...)`): that one is
// registered when the chain is empty, and so is a parameter passed for it.
func TestHandlerIndexOfHeaded(t *testing.T) {
	const none = -1
	cases := map[string]struct {
		body    string
		want    int
		fromEnd bool
	}{
		"Forwarded": {`post(p, h, ms...)`, 2, true},
		"Own":       {`post(p, f, ms...)`, none, false}, // f, without any
		"Empty":     {`post(p, h, []H{}...)`, 2, false},
		"Ended":     {`post(p, f, []H{h}...)`, 2, false},
		"Maybe":     {`var hs []H; if b { hs = []H{h} }; post(p, f, hs...)`, none, false},
		"Adapted":   {`var hs []H; for _, m := range ms { hs = append(hs, wrap(m)) }; post(p, h, hs...)`, 2, true},
		"Listed":    {`post(p, f, h)`, 2, false},
		// What h holds at the call.
		"Clobbered":   {`h = f; post(p, h, ms...)`, none, false},
		"ClobberedIf": {`if b { h = f }; post(p, h, ms...)`, none, false},
		"ClobberedNo": {`h = f; post(p, h, []H{}...)`, none, false},
		"Unused":      {`h = f; hs := []H{g, r.own}; post(p, h, append(hs, ms[0])...)`, 3, true},
		"Wrapped":     {`h = wrap(h); post(p, h, ms...)`, 2, true},
		"Held":        {`e := h; post(p, e, ms...)`, 2, true},
		"After":       {`post(p, h, ms...); h = f`, 2, true},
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
		w := &wrapperMethod{pkg: "main", recvType: "*R", name: "M" + name}
		for i := range meta.CallGraph {
			e := &meta.CallGraph[i]
			if getString(meta, e.Caller.Name) != w.name || getString(meta, e.Callee.Name) != "post" {
				continue
			}
			idx, fromEnd, ok := params.handlerIndexOf(cp, w, routePart{matcher: matcher, edge: e})
			if !ok {
				idx, fromEnd = none, false
			}
			if idx != tc.want || fromEnd != tc.fromEnd {
				t.Errorf("%s: handler at %d (from the end: %v), want %d (%v)\n\t%s", name, idx, fromEnd, tc.want, tc.fromEnd, tc.body)
			}
			delete(cases, name)
		}
	}
	for name := range cases {
		t.Errorf("%s: no call to post found", name)
	}
}

// pathFrame is a tracker node for chainSiteOf, which asks for its call alone.
type pathFrame struct {
	TrackerNodeInterface
	edge *metadata.CallGraphEdge
	up   *pathFrame
}

func (f *pathFrame) GetEdge() *metadata.CallGraphEdge { return f.edge }

// TestChainSiteOf covers which function's elements end a chain that others pass
// on as a slice: the outermost that has any, and what is in front of an empty
// one is its caller's (issue #868).
func TestChainSiteOf(t *testing.T) {
	const helpers = `package main

type H func()

type R struct {
	mws []H
}

func (r *R) fieldHeld(ms ...H) { reg("", append(r.mws, ms...)...) }

var routeR = &R{}

func reg(p string, hs ...H) {}
func f()                    {}
func g()                    {}
func pick() []H             { return nil }

func bare(ms ...H)      { reg("", ms...) }
func head(h H, ms ...H) { reg("", append([]H{h}, ms...)...) }
func tail(h H, ms ...H) { reg("", append(ms, h)...) }
func pass(h H, ms ...H) { head(h, ms...) }
func some(b bool, h H)  { var hs []H; if b { hs = []H{g} }; head(h, hs...) }
func only(b bool)       { var hs []H; if b { hs = []H{g} }; bare(hs...) }
func all(h H)           { head(h, pick()...) }
func wipe(h H, ms ...H) { clear(ms); reg("", append([]H{h}, ms...)...) }

func sl(hs []H)               { reg("", hs...) }
func slHead(hs []H)           { reg("", append([]H{f}, hs...)...) }
func slAddr(hs []H)           { p := &hs; _ = p; reg("", hs...) }
func slOut(ms ...H)           { sl(ms) }
func slOutHead(ms ...H)       { slHead(ms) }
func slOwn(h H, ms ...H)      { sl(append(ms, h)) }
func slLit(h H)               { sl([]H{g, h}) }
func slMaybe(b bool, ms ...H) { if b { ms = append(ms, g) }; sl(ms) }
func slOn(hs []H)             { sl(hs) }
func slOnOut(ms ...H)         { slOn(ms) }
func slCut(ms ...H)           { sl(ms[1:]) }
func slSet(hs []H)            { hs[len(hs)-1] = g; reg("", hs...) }
func slSetFirst(hs []H)       { hs[0] = g; reg("", hs...) }
func slSetAfter(hs []H)       { reg("", hs...); hs[0] = g }
func slChanged(hs []H)        { change(hs); reg("", hs...) }
func slRead(hs []H)           { look(hs); reg("", hs...) }
func change(hs []H)           { hs[0] = g }
func look(hs []H)             { _ = hs[0] }
func headSet(h H, ms ...H)    { set(&ms); reg("", append([]H{h}, ms...)...) }
func set(hs *[]H)             { *hs = []H{g} }

`
	cases := []struct{ call, want string }{
		{`bare(f, g)`, "g"},
		{`bare()`, "[]"},
		{`bare([]H{}...)`, "[]"},
		{`bare([]H{f}...)`, "f"},
		{`head(f)`, "h"},
		{`head(f, g)`, "g"},
		{`head(f, []H{g}...)`, "g"},
		{`head(f, []H{}...)`, "h"},
		{`tail(f, []H{}...)`, "h"},
		{`pass(f)`, "h"},
		{`pass(f, g)`, "g"},
		{`pass(f, []H{}...)`, "h"},
		{`pass(f, []H{g}...)`, "g"},
		// Empty on one path: the whole chain, and then there is no route, or
		// the end of a longer one.
		{`only(true)`, "g"},
		{`some(true, f)`, "?"},
		{`all(f)`, "?"},
		{`wipe(f)`, "h"},
		{`wipe(f, g)`, "?"},
		{`wipe(f, []H{g}...)`, "?"},
		{`routeR.fieldHeld()`, "?"},
		{`routeR.fieldHeld(f)`, "f"},
		// A chain passed as a plain slice is what the caller passes for it.
		{`sl([]H{f, g})`, "g"},
		{`sl([]H{})`, "[]"},
		{`slAddr([]H{f})`, "?"},
		{`slOut(f, g)`, "g"},
		{`slOut()`, "[]"},
		{`slOutHead(g)`, "g"},
		{`slOutHead()`, "f"},
		{`slOwn(f, g)`, "h"},
		{`slLit(f)`, "h"},
		{`slMaybe(true, f)`, "?"},
		{`slOnOut(f, g)`, "g"},
		{`slCut(f, g)`, "g"},
		{`slCut(f)`, "[]"},
		// Stored in, a plain slice is no longer known to be what was passed.
		{`slSet([]H{f})`, "?"},
		{`slSetFirst([]H{f, f})`, "?"},
		{`slSetAfter([]H{f})`, "f"},
		{`slChanged([]H{f})`, "?"},
		{`slRead([]H{f})`, "f"},
		// Nor is the variadic one once it can be given another slice.
		{`headSet(f)`, "?"},
	}
	src := helpers
	for i, tc := range cases {
		src += fmt.Sprintf("func call%d() { %s }\n", i, tc.call)
	}
	meta := typedMeta(t, src+"func main() {}\n")
	cp := NewContextProvider(meta)
	var toReg func(e *metadata.CallGraphEdge, up *pathFrame) *pathFrame
	toReg = func(e *metadata.CallGraphEdge, up *pathFrame) *pathFrame {
		at := &pathFrame{edge: e, up: up}
		if getString(meta, e.Callee.Name) == "reg" {
			return at
		}
		for i := range meta.CallGraph {
			next := &meta.CallGraph[i]
			if callee := getString(meta, next.Callee.Name); next.Caller.BaseID() == e.Callee.BaseID() && (spreadArgOf(next) != nil || strings.HasPrefix(callee, "sl")) {
				return toReg(next, at)
			}
		}
		return nil
	}
	for i, tc := range cases {
		var reg *pathFrame
		for j := range meta.CallGraph {
			if e := &meta.CallGraph[j]; getString(meta, e.Caller.Name) == fmt.Sprintf("call%d", i) && getString(meta, e.Callee.Name) != "pick" {
				reg = toReg(e, nil)
			}
		}
		if reg == nil {
			t.Errorf("%s: registers nothing", tc.call)
			continue
		}
		at, empty := chainSiteOf(cp, reg, func(n TrackerNodeInterface) TrackerNodeInterface {
			if up := n.(*pathFrame).up; up != nil {
				return up
			}
			return nil
		}, chainView{}, 0)
		got := "?"
		if elem, _ := lastSpreadElement(cp, at.node.GetEdge(), at.inv, at.view); elem != nil {
			got = elem.GetName()
		} else if empty {
			got = "[]"
		}
		if got != tc.want {
			t.Errorf("%s: ends with %s, want %s", tc.call, got, tc.want)
		}
	}
}
