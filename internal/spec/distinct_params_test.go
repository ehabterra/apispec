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
	"reflect"
	"testing"
)

// TestAppendDistinctParamsDropsOnlyIdenticalCopies pins what the route walk may
// drop as it collects parameters (issue #742): an identical copy, and nothing
// else. Each read builds its own Schema, so identity is by value, not pointer.
func TestAppendDistinctParamsDropsOnlyIdenticalCopies(t *testing.T) {
	q := func() Parameter { return Parameter{Name: "q", In: "query", Schema: &Schema{Type: "string"}} }

	got := appendDistinctParams(nil, []Parameter{q()})
	got = appendDistinctParams(got, []Parameter{q(), q()})
	if len(got) != 1 {
		t.Fatalf("identical copies kept: %+v", got)
	}

	// Each of these differs from q in one respect and must survive.
	variants := []Parameter{
		{Name: "q", In: "header", Schema: &Schema{Type: "string"}},
		{Name: "q", In: "query", Schema: &Schema{Type: "integer"}},
		{Name: "q", In: "query", Schema: &Schema{Type: "string"}, Required: true},
		{Name: "q", In: "query", Schema: &Schema{Type: "string", Default: "x"}},
		{Name: "q", In: "query", Schema: &Schema{Type: "string"}, declared: true},
		{Name: "q", In: "query"},
		{Name: "r", In: "query", Schema: &Schema{Type: "string"}},
	}
	got = appendDistinctParams(got, variants)
	if len(got) != 1+len(variants) {
		t.Fatalf("a differing read was dropped: kept %d of %d", len(got), 1+len(variants))
	}
	for i, v := range variants {
		if !reflect.DeepEqual(got[i+1], v) {
			t.Errorf("order changed at %d: got %+v, want %+v", i+1, got[i+1], v)
		}
	}

	// Copies of the variants are dropped too, wherever they arrive.
	if again := appendDistinctParams(got, variants); len(again) != len(got) {
		t.Errorf("re-adding the same reads grew the list from %d to %d", len(got), len(again))
	}
	if none := appendDistinctParams(got, nil); len(none) != len(got) {
		t.Errorf("appending nothing changed the list")
	}
}

// TestAppendDistinctParamsKeepsMapperResult is the zero-drift argument as a
// test: whatever the mapper's deduplication made of the full list of reads, it
// makes the same of the list with identical copies dropped — including a later
// declared read displacing an earlier accessor of the same name.
func TestAppendDistinctParamsKeepsMapperResult(t *testing.T) {
	accessor := func() Parameter { return Parameter{Name: "page", In: "query", Schema: &Schema{Type: "string"}} }
	declared := func() Parameter {
		return Parameter{Name: "page", In: "query", Schema: &Schema{Type: "integer"}, declared: true}
	}
	other := func() Parameter { return Parameter{Name: "sort", In: "query", Schema: &Schema{Type: "string"}} }
	unnamed := func() Parameter { return Parameter{In: "query", Schema: &Schema{Type: "string"}} }

	for _, reads := range [][]Parameter{
		{accessor(), accessor(), other(), accessor()},
		{accessor(), declared(), accessor(), declared()},
		{declared(), accessor(), declared(), other()},
		{other(), unnamed(), other(), unnamed(), accessor()},
	} {
		var all, distinct []Parameter
		for _, p := range reads {
			all = append(all, p)
			distinct = appendDistinctParams(distinct, []Parameter{p})
		}
		if want, got := deduplicateParameters(all), deduplicateParameters(distinct); !reflect.DeepEqual(got, want) {
			t.Errorf("reads %+v:\n got %+v\nwant %+v", reads, got, want)
		}
	}
}
