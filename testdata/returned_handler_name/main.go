// Package main registers handlers that a constructor returns by name rather
// than as a function literal (#1148).
package main

import (
	"errors"
	"log"
	"net/http"
	"os"

	"returned-handler-name/pages"
)

func show(w http.ResponseWriter, r *http.Request) {
	_ = r.URL.Query().Get("show")
	w.WriteHeader(http.StatusAccepted)
}

func other(w http.ResponseWriter, r *http.Request) {
	_ = r.URL.Query().Get("other")
	w.WriteHeader(http.StatusCreated)
}

type api struct{}

func (a *api) list(w http.ResponseWriter, r *http.Request) {
	_ = r.URL.Query().Get("list")
	w.WriteHeader(http.StatusAccepted)
}

func (a *api) List() http.HandlerFunc { return a.list }

type lister interface {
	list(w http.ResponseWriter, r *http.Request)
}

func viaInterface(l lister) http.HandlerFunc { return l.list }

func newShow() http.HandlerFunc { return show }
func converted() http.Handler   { return http.HandlerFunc(show) }
func nested() http.HandlerFunc  { return newShow() }
func home() http.HandlerFunc    { return pages.Home }

// logged calls something before it returns the handler.
func logged() http.HandlerFunc {
	log.Println("made")
	return show
}

func withError() (http.HandlerFunc, error) {
	if os.Getenv("BROKEN") != "" {
		return nil, errors.New("broken")
	}
	return show, nil
}

// either returns one of two handlers, and both are documented.
func either() http.HandlerFunc {
	if os.Getenv("OTHER") != "" {
		return other
	}
	return show
}

// pair returns two: which one a variable holds is not read.
func pair() (http.HandlerFunc, http.HandlerFunc) { return show, other }

// passed returns what it is given, not the function that has the parameter's
// name.
func passed(show http.HandlerFunc) http.HandlerFunc { return show }

func register(m *http.ServeMux, path string, h http.HandlerFunc) { m.HandleFunc(path, h) }

func main() {
	a := &api{}
	m := http.NewServeMux()
	m.HandleFunc("GET /named", newShow())
	m.HandleFunc("GET /method", a.List())
	m.HandleFunc("GET /interface", viaInterface(a))
	m.Handle("GET /converted", converted())
	m.HandleFunc("GET /nested", nested())
	m.HandleFunc("GET /package", pages.About())
	m.HandleFunc("GET /selector", home())
	m.HandleFunc("GET /logged", logged())
	m.HandleFunc("GET /either", either())
	m.HandleFunc("GET /passed", passed(other))

	local := newShow()
	m.HandleFunc("GET /local", local)
	checked, err := withError()
	if err != nil {
		log.Fatal(err)
	}
	m.HandleFunc("GET /checked", checked)
	replaced := newShow()
	replaced = other
	m.HandleFunc("GET /replaced", replaced)
	_, second := pair()
	m.HandleFunc("GET /second", second)

	register(m, "GET /helper", newShow())
	register(m, "GET /helper-other", other)
	log.Fatal(http.ListenAndServe(":8080", m))
}
