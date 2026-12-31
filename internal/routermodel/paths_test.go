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

package routermodel

import (
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

func TestCoversPath(t *testing.T) {
	for _, tc := range []struct {
		prefix, path string
		want         int
	}{
		{"/", "/a", 1},
		{"*", "/a", 1},
		{"/a/*", "/a/b/c", 1},
		{"/a", "/a/b", 1},
		{"/a", "/ab", -1},
		{"/a/b", "/a", -1},
		{"/:id", "/a", 1},
		{"/a/:id", "/b/1", -1},
		{"/a", "/" + hole("Getenv") + "/b", 0},
		{"/" + hole("Getenv"), "/a", 0},
		{"/" + hole("Getenv") + "/x", "/" + hole("Getenv") + "/x/y", 1},
	} {
		if got := coversPath(tc.prefix, tc.path); got != tc.want {
			t.Errorf("coversPath(%q, %q) = %d, want %d", tc.prefix, tc.path, got, tc.want)
		}
	}
}

func TestSprintf(t *testing.T) {
	for _, tc := range []struct {
		parts []string
		want  string
	}{
		{[]string{"/a"}, "/a"},
		{[]string{"/%s/%d", "a", "1"}, "/a/1"},
		{[]string{"/100%%/%v", "x"}, "/100%/x"},
		{[]string{"/a%", "x"}, "/a%"},
		{[]string{"/%s/%s", "a"}, hole("Sprintf")},
		{[]string{"/%05d", "3"}, hole("Sprintf")},
	} {
		if got := sprintf(tc.parts); got != tc.want {
			t.Errorf("sprintf(%q) = %q, want %q", tc.parts, got, tc.want)
		}
	}
}

// TestAnalyzeLibrary reads a package that has no main and some type errors: each
// function that nothing calls is a start, and only what is broken is left out.
func TestAnalyzeLibrary(t *testing.T) {
	res := analyze(t, "", `package lib

import "net/http"

func h(w http.ResponseWriter, r *http.Request) {}

var broken = missing.New()

func fill(m *http.ServeMux, p string) { m.HandleFunc(p, h) }

func Public(m *http.ServeMux) { fill(m, "/public") }

type API struct{ mux *http.ServeMux }

func (a *API) Routes() { a.mux.HandleFunc("GET /api", h) }

func Statement(m *http.ServeMux) {
	missing.Call()
	m.HandleFunc("/statement", h)
}

func Declares(m *http.ServeMux) {
	x := missing.Name()
	m.HandleFunc(x, h)
}

func Branches(m *http.ServeMux) {
	if missing.Yes() {
		m.HandleFunc("/branch", h)
	}
}
`)
	want(t, res, "ANY /{m}/public |? ?", "ANY /{m}/statement |? ?", "GET /{mux}/api |? ?")
	skipped := 0
	for _, n := range res.Notes {
		if n.Text == "a declaration with a type error was not read" {
			skipped++
		}
	}
	if skipped != 4 {
		t.Errorf("%d declarations noted as not read, want 4: %v", skipped, res.Notes)
	}
}

// TestAnalyzeWithoutTypes gives the model packages it can't read. It runs beside
// the engine, so it may not fail.
func TestAnalyzeWithoutTypes(t *testing.T) {
	if res := Analyze([]*packages.Package{{Name: "main"}}); len(res.Routes) != 0 {
		t.Errorf("routes from nothing: %v", res.Routes)
	}
	res := Analyze([]*packages.Package{nil})
	if len(res.Notes) != 1 || !strings.HasPrefix(res.Notes[0].Text, "the model failed") {
		t.Errorf("a failure is not noted: %v", res.Notes)
	}
}

// TestPlacesLimit mounts one router at more places than the model lists.
func TestPlacesLimit(t *testing.T) {
	res := analyze(t, "", `package main

import (
	"net/http"
	"strconv"
)

func h(w http.ResponseWriter, r *http.Request) {}

func main() {
	m, sub := http.NewServeMux(), http.NewServeMux()
	sub.HandleFunc("/x", h)
	for i := 0; i < 290; i++ {
		p := "/a" + strconv.Itoa(i)
		m.Handle(p+"/", http.StripPrefix(p, sub))
		m.Handle("/b"+p+"/", http.StripPrefix("/b"+p, sub))
	}
	http.ListenAndServe(":0", m)
}
`)
	if len(res.Routes) != maxPlaces || len(res.Notes) != 1 {
		t.Errorf("%d routes, want %d and one note: %v", len(res.Routes), maxPlaces, res.Notes)
	}
}
