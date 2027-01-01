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
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/packages"
)

// TestPathFromAnotherModule: connect's NewFooHandler returns the path to mount
// its handler at. Only a text that is the same for every call is taken.
func TestPathFromAnotherModule(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "dep"), 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "go.mod"), "module example.com/p\n\ngo 1.24\n\nrequire example.com/dep v0.0.0\n\nreplace example.com/dep => ./dep\n")
	write(t, filepath.Join(dir, "dep", "go.mod"), "module example.com/dep\n\ngo 1.24\n")
	write(t, filepath.Join(dir, "dep", "names.go"), "package dep\n\nconst Other = \"other.v1.Other\"\n")
	write(t, filepath.Join(dir, "dep", "dep.go"), `package dep

import (
	"net/http"
	"os"
)

const name = "ping.v1.Ping"

var version = "/v1"

func New(s any) (string, http.Handler) {
	inner := func() string { return "/inner" }
	_ = inner
	return "/" + name + "/", http.NotFoundHandler()
}
func NewOther() (path string, h http.Handler) { return "/" + Other + "/", http.NotFoundHandler() }
func Same(b bool) string {
	if b {
		return "/same"
	}
	return "/same"
}
func Differs(b bool) string {
	if b {
		return "/one"
	}
	return "/two"
}
func Variable() string { return version }
func Env() string      { return os.Getenv("BASE") }
func Param(p string) string { return p }
func Shadow() string {
	name := os.Getenv("NAME")
	return "/" + name
}
func Changed() (path string) {
	defer func() { path = "/changed" }()
	return "/before"
}
func Bare() (path string) {
	path = "/bare"
	return
}
`)
	write(t, filepath.Join(dir, "main.go"), `package main

import (
	"net/http"

	"example.com/dep"
)

func ping() (string, http.Handler) { return dep.New(nil) }
func h(w http.ResponseWriter, r *http.Request) {}

func main() {
	mux := http.NewServeMux()
	path, handler := ping()
	mux.Handle("POST "+path, handler)
	mux.Handle(dep.NewOther())
	mux.HandleFunc(dep.Same(true), h)
	mux.HandleFunc("/a"+dep.Differs(true), h)
	mux.HandleFunc("/b"+dep.Variable(), h)
	mux.HandleFunc("/c"+dep.Env(), h)
	mux.HandleFunc("/d"+dep.Param("/x"), h)
	mux.HandleFunc("/e"+dep.Shadow(), h)
	mux.HandleFunc("/f"+dep.Changed(), h)
	mux.HandleFunc("/g"+dep.Bare(), h)
	http.ListenAndServe(":8080", mux)
}
`)
	pkgs, err := packages.Load(&packages.Config{Dir: dir, Mode: packages.LoadSyntax}, "./...")
	if err != nil {
		t.Fatal(err)
	}
	want(t, Analyze(pkgs),
		"ANY /a{Differs} ?",
		"ANY /b{Variable} ?",
		"ANY /c{Env} ?",
		"ANY /d{Param} ?",
		"ANY /e{Shadow} ?",
		"ANY /f{Changed} ?",
		"ANY /g{Bare} ?",
		"ANY /other.v1.Other/",
		"ANY /same",
		"POST /ping.v1.Ping/",
	)
}
