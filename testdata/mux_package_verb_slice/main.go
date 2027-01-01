// Verb lists held in package variables (issue #1035).
package main

import (
	"encoding/json"
	"log"
	"net/http"
	"slices"
	"sort"
	"strings"

	"github.com/ehabterra/apispec/testdata/mux_package_verb_slice/verbs"
	"github.com/gorilla/mux"
)

type Item struct {
	ID int `json:"id"`
}

func h(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{})
}

const verbHead = "HEAD"

var (
	pkgVerbs   = []string{"GET", "DELETE"}
	constVerbs = []string{http.MethodPut, verbHead}
	readVerbs  = []string{"POST", "PUT"}

	assigned  = []string{"GET", "DELETE"}
	appended  = []string{"GET", "DELETE"}
	element   = []string{"GET", "DELETE"}
	addressed = []string{"GET", "DELETE"}
	cleared   = []string{"GET", "DELETE"}
	copied    = []string{"GET", "DELETE"}
	sorted    = []string{"GET", "DELETE"}
	reversed  = []string{"GET", "DELETE"}
	setHere   = []string{"PUT"}

	subVerbs = []string{"POST", "PUT"}
)

func init() {
	verbs.Changed = []string{"GET"}
}

func change() {
	assigned = []string{"PUT"}
	appended = append(appended, "PUT")
	element[0] = "PUT"
	_ = &addressed
	clear(cleared)
	copy(copied[1:], []string{"PUT"})
	sort.Strings(sorted)
	slices.Reverse(reversed)
}

func allow(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Allow", strings.Join(readVerbs, ", "))
	if !slices.Contains(readVerbs, r.Method) {
		log.Fatalf("%v", readVerbs)
	}
}

func split(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		_ = json.NewEncoder(w).Encode(Item{})
	case http.MethodDelete:
		w.WriteHeader(http.StatusNoContent)
	}
}

func accessor() []string { return readVerbs }

func register(r *mux.Router, path string, list []string) {
	r.HandleFunc(path, h).Methods(list...)
}

type holder struct{ verbs []string }

func indirect(r *mux.Router) {
	one := r.Methods(subVerbs...).Subrouter()
	one.HandleFunc("/sub-one", h)
	one.PathPrefix("/deep").Subrouter().HandleFunc("/sub-deep", h)
	two := r.Methods(assigned...).Subrouter()
	two.HandleFunc("/sub-two", h)
	two.HandleFunc("/sub-three", h)
	two.HandleFunc("/sub-literal", h).Methods("PATCH")
	r.Methods(subVerbs...).Subrouter().HandleFunc("/sub-chained", h)
	r.Methods(subVerbs...).PathPrefix("/sub-prefix").Subrouter().HandleFunc("/x", h)
	r.HandleFunc("/sub-after", h).Methods(subVerbs...).Subrouter()

	held := r.Path("/held-route").HandlerFunc(h)
	held.Methods(subVerbs...)
	early := r.Methods(subVerbs...)
	early.Path("/held-early").HandlerFunc(h)

	r.HandleFunc("/accessor", h).Methods(accessor()...)
	register(r, "/helper", subVerbs)
	field := holder{verbs: subVerbs}
	r.HandleFunc("/field", h).Methods(field.verbs...)
	byName := map[string][]string{"a": subVerbs}
	r.HandleFunc("/map", h).Methods(byName["a"]...)
	r.HandleFunc("/index", h).Methods(subVerbs[0])
	r.HandleFunc("/reslice", h).Methods(subVerbs[1:]...)
	local := assigned
	r.HandleFunc("/local", h).Methods(local...)
}

func main() {
	change()
	r := mux.NewRouter()
	r.HandleFunc("/pkg", h).Methods(pkgVerbs...)
	r.Methods(pkgVerbs...).Path("/first").HandlerFunc(h)
	r.Path("/path-handler").Handler(http.HandlerFunc(h)).Methods(pkgVerbs...)
	r.Handle("/handle", http.HandlerFunc(h)).Methods(pkgVerbs...)
	r.HandleFunc("/consts", h).Methods(constVerbs...)
	r.HandleFunc("/other", h).Methods(verbs.Fixed...)
	r.HandleFunc("/read", allow).Methods(readVerbs...)

	r.HandleFunc("/assigned", h).Methods(assigned...)
	r.Methods(assigned...).Path("/assigned-first").HandlerFunc(h)
	r.HandleFunc("/appended", h).Methods(appended...)
	r.HandleFunc("/element", h).Methods(element...)
	r.HandleFunc("/addressed", h).Methods(addressed...)
	r.HandleFunc("/cleared", h).Methods(cleared...)
	r.HandleFunc("/copied", h).Methods(copied...)
	r.HandleFunc("/sorted", h).Methods(sorted...)
	r.HandleFunc("/reversed", h).Methods(reversed...)
	r.HandleFunc("/other-changed", h).Methods(verbs.Changed...)
	r.HandleFunc("/both", h).Methods(assigned...)
	r.HandleFunc("/both", h).Methods("POST")
	r.Methods(assigned...).Path("/explicit").HandlerFunc(h).Methods("GET")
	r.HandleFunc("/dispatch", split).Methods(assigned...)

	setHere = []string{"GET", "PATCH"}
	r.HandleFunc("/set-here", h).Methods(setHere...)

	api := r.PathPrefix("/api").Subrouter()
	api.HandleFunc("/nested", h).Methods(pkgVerbs...)

	indirect(r)
	_ = http.ListenAndServe(":8080", r)
}
