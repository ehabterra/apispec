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
	"go/constant"
	"reflect"
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
)

// constMetaBuilder assembles metadata for the enum-index tests: packages of
// files holding constants, declared one call at a time.
type constMetaBuilder struct {
	sp   *metadata.StringPool
	meta *metadata.Metadata
}

func newConstMeta() *constMetaBuilder {
	sp := metadata.NewStringPool()
	return &constMetaBuilder{sp: sp, meta: &metadata.Metadata{StringPool: sp, Packages: map[string]*metadata.Package{}}}
}

func (b *constMetaBuilder) file(pkg, name string) *metadata.File {
	p := b.meta.Packages[pkg]
	if p == nil {
		p = &metadata.Package{Files: map[string]*metadata.File{}}
		b.meta.Packages[pkg] = p
	}
	f := p.Files[name]
	if f == nil {
		f = &metadata.File{Types: map[string]*metadata.Type{}, Variables: map[string]*metadata.Variable{}}
		p.Files[name] = f
	}
	return f
}

// typ declares a named type; kind "alias" with a target makes it an alias name.
func (b *constMetaBuilder) typ(pkg, file, name, kind, target string) {
	b.file(pkg, file).Types[name] = &metadata.Type{Name: b.sp.Get(name), Kind: b.sp.Get(kind), Target: b.sp.Get(target)}
}

// konst declares a constant; an empty declaredType is an untyped iota member.
func (b *constMetaBuilder) konst(pkg, file, name, declaredType, resolved string, value constant.Value, group int) {
	b.file(pkg, file).Variables[name] = &metadata.Variable{
		Name:          b.sp.Get(name),
		Type:          b.sp.Get(declaredType),
		ResolvedType:  b.sp.Get(resolved),
		Tok:           b.sp.Get("const"),
		ComputedValue: value,
		GroupIndex:    group,
	}
}

func str(s string) constant.Value { return constant.MakeString(s) }
func num(n int64) constant.Value  { return constant.MakeInt64(n) }

// TestDetectEnumMemoIsPerTypeAndPackage pins the memo key: repeat calls agree,
// two types in one package keep their own values, and one bare name declared in
// two packages is two enums — a key on the bare name alone would hand `b.Status`
// whatever `a.Status` resolved to first.
func TestDetectEnumMemoIsPerTypeAndPackage(t *testing.T) {
	b := newConstMeta()
	b.typ("a", "a.go", "Status", "string", "")
	b.konst("a", "a.go", "StatusOn", "Status", "string", str("on"), 1)
	b.konst("a", "a.go", "StatusOff", "Status", "string", str("off"), 1)
	b.typ("a", "a.go", "Kind", "string", "")
	b.konst("a", "a.go", "KindX", "Kind", "string", str("x"), 2)
	b.typ("b", "b.go", "Status", "string", "")
	b.konst("b", "b.go", "StatusOpen", "Status", "string", str("open"), 1)
	meta := b.meta

	cases := []struct {
		goType, pkg string
		want        []interface{}
	}{
		{"Status", "a", []interface{}{"off", "on"}},
		{"Kind", "a", []interface{}{"x"}},
		{"b.Status", "a", []interface{}{"open"}},
		{"a.Status", "b", []interface{}{"off", "on"}},
		{"Status", "b", []interface{}{"open"}},
		{"Missing", "a", nil},
	}
	for round := 0; round < 2; round++ { // round 1 is answered from the memo
		for _, tc := range cases {
			if got := detectEnumFromConstants(tc.goType, tc.pkg, meta); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("round %d: %s (from %s) = %v, want %v", round, tc.goType, tc.pkg, got, tc.want)
			}
		}
	}

	// The memo is shared; what a caller gets is its own.
	got := detectEnumFromConstants("Status", "a", meta)
	got[0] = "mutated"
	if again := detectEnumFromConstants("Status", "a", meta); !reflect.DeepEqual(again, []interface{}{"off", "on"}) {
		t.Errorf("a caller's write reached the memo: %v", again)
	}
}

// TestDetectEnumIndexesAPackageOnce pins the point of #688: asking about more
// types does not rescan the package. The index is built once and reused.
func TestDetectEnumIndexesAPackageOnce(t *testing.T) {
	meta := enumMeta()
	detectEnumFromConstants("Status", "app", meta)
	first := enumCacheOf(meta).pkgs["app"]
	if first == nil {
		t.Fatal("no index was built for app")
	}
	detectEnumFromConstants("ApiFormat", "app", meta)
	detectEnumFromConstants("Role", "app", meta)
	if enumCacheOf(meta).pkgs["app"] != first {
		t.Error("the package was re-indexed for a different type")
	}
	if len(first.consts) != 5 {
		t.Errorf("index holds %d constants, want 5", len(first.consts))
	}
}

// TestDetectEnumIotaBlockTypedOnlyOnFirst keeps the Priority-0 case through the
// index: only `Low Priority = iota` declares the type, its siblings are untyped
// members of the same block, and all four values are the enum.
func TestDetectEnumIotaBlockTypedOnlyOnFirst(t *testing.T) {
	b := newConstMeta()
	b.typ("app", "p.go", "Priority", "int", "")
	b.konst("app", "p.go", "Low", "Priority", "int", num(0), 1)
	b.konst("app", "p.go", "Medium", "", "int", num(1), 1)
	b.konst("app", "p.go", "High", "", "int", num(2), 1)
	b.konst("app", "p.go", "Critical", "", "int", num(3), 1)
	// An untyped block of its own: never Priority's.
	b.konst("app", "p.go", "MaxRetries", "", "int", num(7), 2)

	got := detectEnumFromConstants("Priority", "app", b.meta)
	want := []interface{}{int64(0), int64(1), int64(2), int64(3)}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Priority enum = %v, want %v", got, want)
	}
}

// TestDetectEnumBlocksDoNotSpanFiles pins the block scope the index preserves:
// GroupIndex restarts in every file, so an untyped constant joins a typed one
// only when they share the file as well as the index.
func TestDetectEnumBlocksDoNotSpanFiles(t *testing.T) {
	b := newConstMeta()
	b.typ("app", "a.go", "Level", "int", "")
	b.konst("app", "a.go", "LevelLow", "Level", "int", num(0), 1)
	b.konst("app", "a.go", "LevelHigh", "", "int", num(1), 1)
	// Same GroupIndex, other file, no typed member: not Level's.
	b.konst("app", "b.go", "Unrelated", "", "int", num(42), 1)

	got := detectEnumFromConstants("Level", "app", b.meta)
	if want := []interface{}{int64(0), int64(1)}; !reflect.DeepEqual(got, want) {
		t.Errorf("Level enum = %v, want %v — another file's block leaked in", got, want)
	}
}

// TestDetectEnumRefusesTwoDeclaredTypes keeps the #229 refusal: constants
// declared under the target and under an alias name for it are two declared
// types, and documenting either set would be a guess.
func TestDetectEnumRefusesTwoDeclaredTypes(t *testing.T) {
	b := newConstMeta()
	b.typ("app", "s.go", "Status", "string", "")
	b.typ("app", "s.go", "LegacyStatus", "alias", "Status")
	b.konst("app", "s.go", "StatusOn", "Status", "string", str("on"), 1)
	b.konst("app", "s.go", "LegacyOn", "LegacyStatus", "string", str("legacy_on"), 2)

	if got := detectEnumFromConstants("Status", "app", b.meta); got != nil {
		t.Errorf("Status enum = %v, want none — two declared types qualify", got)
	}
	// And the refusal is what the memo remembers.
	if got := detectEnumFromConstants("Status", "app", b.meta); got != nil {
		t.Errorf("second call = %v, want none", got)
	}
}

// TestDetectEnumCacheDoesNotOutliveMetadata: the cache hangs on the Metadata, so
// a second run over a project with the same package and type names answers from
// its own facts, not from the first run's memo.
func TestDetectEnumCacheDoesNotOutliveMetadata(t *testing.T) {
	build := func(values ...string) *metadata.Metadata {
		b := newConstMeta()
		b.typ("app", "s.go", "Status", "string", "")
		for _, v := range values {
			b.konst("app", "s.go", "Status_"+v, "Status", "string", str(v), 1)
		}
		return b.meta
	}

	if got := detectEnumFromConstants("Status", "app", build("a", "b")); !reflect.DeepEqual(got, []interface{}{"a", "b"}) {
		t.Fatalf("first run = %v", got)
	}
	if got := detectEnumFromConstants("Status", "app", build("x")); !reflect.DeepEqual(got, []interface{}{"x"}) {
		t.Errorf("second run = %v, want [x] — the first run's answer leaked", got)
	}
}

// TestMetadataMemo covers the slot itself: built once per key, kept per
// Metadata, and usable on a nil Metadata (no caching, no panic).
func TestMetadataMemo(t *testing.T) {
	type keyA struct{}
	type keyB struct{}
	meta := &metadata.Metadata{}
	builds := 0
	build := func() any { builds++; return builds }

	if v := meta.Memo(keyA{}, build); v != 1 {
		t.Errorf("first build = %v", v)
	}
	if v := meta.Memo(keyA{}, build); v != 1 || builds != 1 {
		t.Errorf("second ask = %v after %d builds, want the stored 1", v, builds)
	}
	if v := meta.Memo(keyB{}, build); v != 2 {
		t.Errorf("a distinct key type shared a slot: %v", v)
	}
	if v := (*metadata.Metadata)(nil).Memo(keyA{}, build); v != 3 {
		t.Errorf("nil Metadata = %v, want a fresh build", v)
	}
}
