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

package metadata

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"testing"
)

func TestKeepsIntegerValue(t *testing.T) {
	const src = `package p
type Code int
type Text string
var (
	c Code; i int; u uint; i8 int8; i16 int16; i32 int32; i64 int64; u16 uint16; u32 uint32; f float64; s string
)
var (
	_ = int(c); _ = Code(i); _ = int(i32); _ = int(u16); _ = int64(i); _ = int64(u32); _ = uint(u32); _ = int(int8(7)); _ = int(201)
	_ = int8(i); _ = int16(u16); _ = int(i64); _ = int(u32); _ = int(u); _ = uint(i); _ = uint(i8); _ = int32(i); _ = int(f); _ = Text(s); _ = float64(i)
)`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "p.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}}
	if _, err := (&types.Config{Importer: importer.Default()}).Check("p", fset, []*ast.File{file}, info); err != nil {
		t.Fatal(err)
	}
	keeps := map[string]bool{
		"int(c)": true, "Code(i)": true, "int(i32)": true, "int(u16)": true, "int64(i)": true,
		"int64(u32)": true, "uint(u32)": true, "int(int8(7))": true, "int(201)": true, "int8(7)": true,
		"int8(i)": false, "int16(u16)": false, "int(i64)": false, "int(u32)": false, "int(u)": false,
		"uint(i)": false, "uint(i8)": false, "int32(i)": false, "int(f)": false, "Text(s)": false, "float64(i)": false,
	}
	seen := 0
	ast.Inspect(file, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			seen++
			if name := types.ExprString(call); keepsIntegerValue(call, info) != keeps[name] {
				t.Errorf("%s: keeps = %v, want %v", name, !keeps[name], keeps[name])
			}
		}
		return true
	})
	if seen != len(keeps) {
		t.Errorf("%d conversions, want %d", seen, len(keeps))
	}
}
