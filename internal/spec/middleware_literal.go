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
	"strings"

	"github.com/ehabterra/apispec/internal/metadata"
)

const literalKeyPrefix = "literal@"

func (e *Extractor) middlewareEdges(key string, meta *metadata.Metadata) []*metadata.CallGraphEdge {
	position, ok := strings.CutPrefix(key, literalKeyPrefix)
	if !ok {
		return slices.Concat(meta.Callers[key], e.parentFnIndex[key])
	}
	file, line, col := parsePosition(position)
	body, ok := e.controlFlow().literalBody(codePos{file: file, line: line, col: col})
	if !ok {
		return nil
	}
	var edges []*metadata.CallGraphEdge
	for _, edge := range e.fileEdges(meta)[file] {
		_, line, col := parsePosition(e.contextProvider.GetString(edge.Position))
		if blockContains(body, codePos{file: file, line: line, col: col}) {
			edges = append(edges, edge)
		}
	}
	return edges
}

func (e *Extractor) fileEdges(meta *metadata.Metadata) map[string][]*metadata.CallGraphEdge {
	if e.edgesByFile != nil {
		return e.edgesByFile
	}
	e.edgesByFile = map[string][]*metadata.CallGraphEdge{}
	for i := range meta.CallGraph {
		edge := &meta.CallGraph[i]
		file, _, _ := parsePosition(e.contextProvider.GetString(edge.Position))
		e.edgesByFile[file] = append(e.edgesByFile[file], edge)
	}
	return e.edgesByFile
}

func (e *Extractor) guardsInside(key string, edge *metadata.CallGraphEdge, callee MiddlewareRef) bool {
	if !strings.HasPrefix(key, literalKeyPrefix) || callee.Pkg != e.contextProvider.GetString(edge.Caller.Pkg) {
		return anyMappingMatches(callee, e.cfg.SecurityMappings)
	}
	return slices.ContainsFunc(e.cfg.SecurityMappings, func(m SecurityMapping) bool {
		return m.FunctionNameRegex != "" && m.matches(callee)
	})
}

func (idx *blockIndex) literalBody(at codePos) (metadata.Block, bool) {
	var body metadata.Block
	found := false
	if idx == nil || !at.valid() {
		return body, false
	}
	for _, b := range idx.byFile[at.file] {
		if b.Kind != metadata.BlockFuncLit || !b.inDecl(at) {
			continue
		}
		if b.StartLine < at.line || (b.StartLine == at.line && b.StartCol < at.col) {
			continue
		}
		if !found || b.StartLine < body.StartLine || (b.StartLine == body.StartLine && b.StartCol < body.StartCol) {
			body, found = b.Block, true
		}
	}
	return body, found
}
