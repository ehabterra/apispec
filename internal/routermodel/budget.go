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

package routermodel

import (
	"fmt"
	"go/ast"

	"golang.org/x/tools/go/packages"
)

// The work the model may do on a program: budgetBase steps, and budgetPerNode
// for each node of its syntax. A step is an instruction read, a value made or
// looked through, or an element of a set handled. It is work and not time, so a
// program gets the same document on every machine, and it grows with the values
// made, so a model that grows instead of going round ends too.
//
// It bounds the work, as the guard bounds time and memory: it is not a limit on
// what is copied or kept, nothing is cut in part, and a run that goes over it
// says so. Both numbers come from measuring. A small program that is read a
// second time, because its loops multiply, needs 12 million steps, most of them
// in the reading that is given up: the base is above that. The largest real
// service measured needs 70 million, under a third of what its size allows. A
// step costs about a third of a microsecond, so a small program that would not
// end is left after some five seconds.
const (
	budgetBase    = 15_000_000
	budgetPerNode = 150
)

// meter counts the steps of one run, all readings of the program together.
// Nothing is read outside it, whatever shape a program has that no other limit
// was made for (issue #1342).
type meter struct{ spent, limit int }

// overBudget ends the model of a program that needs more than it is allowed.
type overBudget struct{ limit int }

func (o overBudget) why() string {
	return fmt.Sprintf("the model of the routers needed more than the %d steps allowed for a program of this size, so none of it is used and routes are documented from the call graph alone", o.limit)
}

// spend counts n steps. A nil meter counts nothing.
func (m *meter) spend(n int) {
	if m == nil {
		return
	}
	if m.spent += n; m.spent > m.limit {
		panic(overBudget{m.limit})
	}
}

// budget is the meter of a run over pkgs.
func budget(pkgs []*packages.Package) *meter {
	nodes := 0
	for _, p := range pkgs {
		for _, f := range p.Syntax {
			ast.Inspect(f, func(n ast.Node) bool {
				switch n.(type) {
				case nil:
					return false
				case *ast.CommentGroup: // words about the program are not a size of it
					return false
				}
				nodes++
				return true
			})
		}
	}
	return &meter{limit: budgetBase + budgetPerNode*nodes}
}
