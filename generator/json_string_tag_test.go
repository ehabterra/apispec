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

package generator

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	intspec "github.com/ehabterra/apispec/internal/spec"
)

// jsonStringTagSource is the project under test. Struct tags are written
// with single quotes and restored to backticks before it is written out.
const jsonStringTagSource = `package main

import (
	"encoding/json"
	"net/http"
)

type ID int64
type AliasID = int64
type PtrID = *ID

type JSONInt int

func (j JSONInt) MarshalJSON() ([]byte, error) { return []byte("1"), nil }

type TextInt int

func (t TextInt) MarshalText() ([]byte, error) { return []byte("x"), nil }

type PtrTextInt int

func (t *PtrTextInt) MarshalText() ([]byte, error) { return []byte("x"), nil }

type Big struct {
	ID      int64       'json:"id"'
	Str     int64       'json:"str,string"'
	Float   float64     'json:"float,string"'
	Bool    bool        'json:"bool,string"'
	Ptr     *int        'json:"ptr,string"'
	PtrPtr  **int       'json:"ptrptr,string"'
	Named   ID          'json:"named,string"'
	Alias   AliasID     'json:"alias,string"'
	PtrAlias    PtrID   'json:"ptralias,string"'
	PtrPtrAlias *PtrID  'json:"ptrptralias,string"'
	Marshal JSONInt     'json:"marshal,string"'
	Text    TextInt     'json:"text,string"'
	PtrText *PtrTextInt 'json:"ptrtext,string"'
	Slice   []int       'json:"slice,string"'
	NoName  int         'json:",string"'
	Omit    int         'json:"omit,omitempty,string"'
	Inner   struct {
		N int 'json:"n,string"'
	} 'json:"inner"'
}

type Outer struct {
	Big
}

func big(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Big{})
}

func outer(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Outer{})
}

func anon(w http.ResponseWriter, r *http.Request) {
	var v struct {
		N     int 'json:"n,string"'
		Named ID  'json:"named,string"'
		Plain int 'json:"plain"'
	}
	_ = json.NewEncoder(w).Encode(v)
}

func decode(w http.ResponseWriter, r *http.Request) {
	var v Big
	_ = json.NewDecoder(r.Body).Decode(&v)
	w.WriteHeader(http.StatusNoContent)
}

func main() {
	http.HandleFunc("GET /big", big)
	http.HandleFunc("GET /outer", outer)
	http.HandleFunc("GET /anon", anon)
	http.HandleFunc("POST /decode", decode)
	_ = http.ListenAndServe(":8080", nil)
}
`

// TestJSONStringTagDocumentsString pins that a field carrying the json
// ",string" option is documented as a string when encoding/json quotes it,
// and keeps its own type when the option has no effect (issue #912).
func TestJSONStringTagDocumentsString(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module jsonstringtag\n\ngo 1.26\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(strings.ReplaceAll(jsonStringTagSource, "'", "`")), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := NewGenerator(intspec.DefaultHTTPConfig()).GenerateFromDirectory(dir)
	if err != nil {
		t.Fatalf("GenerateFromDirectory: %v", err)
	}

	for _, name := range []string{"_Big", "_Outer"} {
		s := schemaBySuffix(out.Components.Schemas, name)
		if s == nil {
			t.Fatalf("%s schema missing; have %v", name, mapSchemaKeys(out.Components.Schemas))
		}
		checkPropTypes(t, name, out.Components.Schemas, s.Properties, map[string]string{
			"id":          "integer",
			"str":         "string",
			"float":       "string",
			"bool":        "string",
			"ptr":         "string",
			"ptrptr":      "integer",
			"named":       "string",
			"alias":       "string",
			"ptralias":    "string",
			"ptrptralias": "integer",
			"marshal":     "integer",
			"text":        "integer",
			"ptrtext":     "integer",
			"slice":       "array",
			"NoName":      "string",
			"omit":        "string",
		})
		if inner := s.Properties["inner"]; inner == nil {
			t.Errorf("%s: inner property missing", name)
		} else {
			checkPropTypes(t, name+".inner", out.Components.Schemas, inner.Properties, map[string]string{"n": "string"})
		}
	}

	an := out.Paths["/anon"].Get
	if an == nil {
		t.Fatal("GET /anon missing")
	}
	var anonSchema *intspec.Schema
	for _, media := range an.Responses["200"].Content {
		anonSchema = media.Schema
	}
	if anonSchema == nil {
		t.Fatal("GET /anon: 200 response schema missing")
	}
	checkPropTypes(t, "anon", out.Components.Schemas, anonSchema.Properties, map[string]string{
		"n":     "string",
		"named": "string",
		"plain": "integer",
	})

	// The request body shares the Big component, so the decoder side is
	// covered by the same schema.
	dec := out.Paths["/decode"].Post
	if dec == nil || dec.RequestBody == nil {
		t.Fatal("POST /decode: request body missing")
	}
	for _, media := range dec.RequestBody.Content {
		if media.Schema == nil || !strings.HasSuffix(media.Schema.Ref, "_Big") {
			t.Errorf("POST /decode: request schema %+v, want $ref to Big", media.Schema)
		}
	}
}

func checkPropTypes(t *testing.T, where string, schemas, props map[string]*intspec.Schema, want map[string]string) {
	t.Helper()
	for name := range want {
		p := props[name]
		if p == nil {
			t.Errorf("%s: property %q missing", where, name)
			continue
		}
		// An unquoted named type is emitted as a $ref; compare what it resolves to.
		got := p
		for got != nil && got.Ref != "" {
			got = schemas[got.Ref[strings.LastIndex(got.Ref, "/")+1:]]
		}
		if got == nil || got.Type != want[name] {
			gotType := "<unresolved ref>"
			if got != nil {
				gotType = got.Type
			}
			t.Errorf("%s: property %q: got type %q, want %q", where, name, gotType, want[name])
		}
	}
}
