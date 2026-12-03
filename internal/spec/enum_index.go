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
	"maps"
	"slices"
	"sync"

	"github.com/ehabterra/apispec/internal/metadata"
)

// enumCacheKey is the Metadata.Memo key of the run's enumCache.
type enumCacheKey struct{}

// enumCache is the per-run reuse behind detectEnumFromConstants (issue #688).
//
// Enum detection is asked once per schema or field that may carry an enum, and
// it used to rescan the target package on every ask: every file, every file's
// variables sorted, and for each untyped constant every variable of its file
// again — O(files × vars²) per call, recomputing facts that do not depend on
// the queried type. On a large service that was 5-10% of the run. The package's
// constants are now indexed once, and each (package, type) answer is kept.
//
// It hangs on the Metadata (Metadata.Memo) so it lives exactly as long as the
// facts it was derived from. The mutex is for safety, not contention: mapping
// is single-threaded today, and a lock nobody else holds costs nothing next to
// the work it guards.
type enumCache struct {
	mu   sync.Mutex
	pkgs map[string]*pkgConstIndex
}

// enumCacheOf returns meta's enumCache, creating it on first use.
func enumCacheOf(meta *metadata.Metadata) *enumCache {
	return meta.Memo(enumCacheKey{}, func() any {
		return &enumCache{pkgs: make(map[string]*pkgConstIndex)}
	}).(*enumCache)
}

// constShape fingerprints what a pkgConstIndex was built from, so an index
// over a package that has since gained files or variables is rebuilt rather
// than trusted. Spec mapping runs on finished metadata, so in a real run this
// never trips; it keeps a caller that extends the facts between two questions
// (TestDetectEnumIsStableWhenABlockGrows does exactly that) from being answered
// from before the change. The same reasoning as metadata's pkgShape guard.
type constShape struct{ files, vars int }

func constShapeOf(pkg *metadata.Package) constShape {
	var shape constShape
	if pkg == nil {
		return shape
	}
	shape.files = len(pkg.Files)
	for _, f := range pkg.Files {
		if f != nil {
			shape.vars += len(f.Variables)
		}
	}
	return shape
}

// pkgConstIndex is one package's constants, read once.
type pkgConstIndex struct {
	shape constShape
	// consts in the order the old scan visited them — sorted file names, then
	// sorted variable names — so every group's membership order, and with it
	// the output, is what it was (golden rule #1).
	consts []indexedConst
	// blockTypes holds, per `const (...)` block, the declared type of each of
	// its members (deduplicated; "" for an untyped member). A block is
	// identified by its file AND its GroupIndex: GroupIndex restarts in every
	// file (metadata's processVariables), so it never joins blocks across files.
	blockTypes [][]string
	// results memoizes detection per queried type name. A nil value is a
	// remembered "no enum", which is the common answer.
	results map[string][]interface{}
}

// indexedConst is a constant with its pooled strings resolved once.
type indexedConst struct {
	name     string
	declared string // the declaration's own type; "" for an untyped constant
	resolved string
	value    interface{}
	group    int // metadata GroupIndex, per file
	block    int // index into pkgConstIndex.blockTypes
}

// packageIndex returns the index of pkgName, building it on first use or when
// the package's shape has changed since. Callers hold c.mu.
func (c *enumCache) packageIndex(meta *metadata.Metadata, pkgName string, pkg *metadata.Package) *pkgConstIndex {
	shape := constShapeOf(pkg)
	if idx, ok := c.pkgs[pkgName]; ok && idx.shape == shape {
		return idx
	}
	idx := buildPkgConstIndex(meta, pkgName, shape)
	c.pkgs[pkgName] = idx
	return idx
}

func buildPkgConstIndex(meta *metadata.Metadata, pkgName string, shape constShape) *pkgConstIndex {
	idx := &pkgConstIndex{shape: shape, results: make(map[string][]interface{})}
	for _, file := range meta.SortedFiles(pkgName) {
		blockOf := map[int]int{} // GroupIndex -> blockTypes slot, this file only
		for _, name := range slices.Sorted(maps.Keys(file.Variables)) {
			v := file.Variables[name]
			if v == nil || getStringFromPool(meta, v.Tok) != "const" {
				continue
			}
			declared := getStringFromPool(meta, v.Type)
			block, ok := blockOf[v.GroupIndex]
			if !ok {
				block = len(idx.blockTypes)
				blockOf[v.GroupIndex] = block
				idx.blockTypes = append(idx.blockTypes, nil)
			}
			if !slices.Contains(idx.blockTypes[block], declared) {
				idx.blockTypes[block] = append(idx.blockTypes[block], declared)
			}
			idx.consts = append(idx.consts, indexedConst{
				name:     getStringFromPool(meta, v.Name),
				declared: declared,
				resolved: getStringFromPool(meta, v.ResolvedType),
				value:    v.ComputedValue,
				group:    v.GroupIndex,
				block:    block,
			})
		}
	}
	return idx
}
