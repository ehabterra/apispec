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
	"slices"

	"github.com/ehabterra/apispec/internal/metadata"
)

// verbReach is the answer to "may a request of this verb get here?", as far as
// the request's method decides it.
type verbReach int

const (
	// reachUnknown: a method test bears on the position and cannot be read, or
	// the facts to answer are missing. Nothing may be added or removed on it.
	reachUnknown verbReach = iota
	// reachNo: the source proves the verb cannot get there.
	reachNo
	// reachYes: no method test keeps the verb out.
	reachYes
)

// verbReaches asks it of one position, for the function the position is written
// in. It knows nothing of what stands there: a chain of calls is asked about one
// call site at a time. See metadata.VerbSpan.
func verbReaches(meta *metadata.Metadata, pos codePos, verb string) verbReach {
	// A program that rewrites a request's method runs arms its verb does not
	// name.
	if meta == nil || meta.RequestMethodWritten || !pos.valid() || pos.col <= 0 {
		return reachUnknown
	}
	answer := reachYes
	for _, span := range meta.VerbSpans[pos.file] {
		if pos.line < span.StartLine || pos.line == span.StartLine && pos.col < span.StartCol ||
			pos.line > span.EndLine || pos.line == span.EndLine && pos.col >= span.EndCol {
			continue
		}
		if slices.Contains(span.Never, verb) {
			return reachNo
		}
		if slices.Contains(span.Unsure, verb) {
			answer = reachUnknown
		}
	}
	return answer
}
