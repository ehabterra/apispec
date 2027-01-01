// Copyright 2027 Ehab Terra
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
	"context"
	"go/token"
	"testing"

	"github.com/ehabterra/apispec/internal/guard"
	"github.com/ehabterra/apispec/internal/metadata"
)

// The loops that can run long without reading anything new poll the guard
// themselves, and the metadata's readers poll it for the rest (#1298).
func TestLoopsPollTheGuard(t *testing.T) {
	run := guard.Start(context.Background(), guard.Limits{})
	defer run.Close()
	meta := metadata.GenerateMetadataGuarded(nil, nil, nil, token.NewFileSet(), nil, "", "", run)
	run.Halt()
	stops := func(name string, loop func()) {
		t.Helper()
		defer func() {
			if r := recover(); !guard.Is(r) {
				t.Errorf("%s: recovered %v", name, r)
			}
		}()
		loop()
		t.Errorf("%s went on", name)
	}

	stops("pool read", func() { meta.StringPool.GetString(0) })
	stops("pool write", func() { meta.StringPool.Get("a") })
	e := &Extractor{run: run}
	stops("pairing", func() {
		e.pairAndFillResponses(&RouteInfo{Method: "GET", Path: "/x"}, []responseCandidate{{}})
	})
	tree := &LazyTree{meta: &metadata.Metadata{}}
	node := &LazyNode{tree: tree}
	stops("type parameters", func() {
		tree.meta = meta
		node.GetTypeParamMap()
	})
	stops("schema", func() { mapGoTypeToOpenAPISchema(map[string]*Schema{}, "int", meta, nil, nil) })
	stops("schema of a type", func() { generateSchemaFromType(map[string]*Schema{}, "T", &metadata.Type{}, meta, nil, nil) })
}

// A node that has not been expanded says what it would have read.
func TestStoppedTreeNamesTheCall(t *testing.T) {
	run := guard.Start(context.Background(), guard.Limits{})
	defer run.Close()
	meta := metadata.GenerateMetadataGuarded(nil, nil, nil, token.NewFileSet(), nil, "", "", run)
	tree := &LazyTree{meta: meta}
	node := &LazyNode{tree: tree, key: tree.internKey("pkg.f")}
	run.Halt()
	var err error
	func() {
		defer run.Recover(&err)
		node.GetChildren()
	}()
	if err == nil || err.(*guard.Error).Place != "calls under pkg.f" {
		t.Errorf("got %v", err)
	}
}
