// Package main exercises gorilla/mux sub-routers mounted under a path prefix
// (issue #696).
//
// mux never strips the matched prefix: `PathPrefix(p).Handler(sub)` only gates
// dispatch, so `sub` still sees the full request path and its routes are served
// at their own paths. Only a strip wrapper composes a prefix:
// `PathPrefix(p).Handler(http.StripPrefix(p, sub))` serves sub's `/s` at `p/s`.
// The prefix that composes is the strip wrapper's argument, not PathPrefix's.
package main

import (
	"encoding/json"
	"net/http"
	"os"

	"github.com/gorilla/mux"
)

type Item struct {
	ID string `json:"id"`
}

func plainHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "plain"})
}

func stripHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "strip"})
}

func varHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "var"})
}

func helperHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "helper"})
}

func docsHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "docs"})
}

func nestedHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "nested"})
}

func deepHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "deep"})
}

func branchAHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "branch-a"})
}

func branchBHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "branch-b"})
}

func reassignedHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "reassigned"})
}

// mountStripped mounts a router passed in by the caller, one function deeper
// than the router's own registrations.
func mountStripped(r *mux.Router, sub *mux.Router) {
	r.PathPrefix("/h").Handler(http.StripPrefix("/h", sub))
}

func main() {
	r := mux.NewRouter()

	// Unstripped: mux matches `/plain/...` but hands plain the full path, so
	// plain's `/p` route is documented at `/p`, never at `/plain/p`. No request
	// comes to it, because `/p` does not match `/plain`.
	plain := mux.NewRouter()
	plain.HandleFunc("/p", plainHandler).Methods("GET")
	r.PathPrefix("/plain").Handler(plain)

	// Stripped inline: served at /strip/s.
	strip := mux.NewRouter()
	strip.HandleFunc("/s", stripHandler).Methods("GET")
	r.PathPrefix("/strip").Handler(http.StripPrefix("/strip", strip))

	// Stripped through a variable (golden rule 11): served at /v/vv.
	vr := mux.NewRouter()
	vr.HandleFunc("/vv", varHandler).Methods("GET")
	sh := http.StripPrefix("/v", vr)
	r.PathPrefix("/v").Handler(sh)

	// Stripped inside a helper the router is passed to: served at /h/hh.
	hr := mux.NewRouter()
	hr.HandleFunc("/hh", helperHandler).Methods("GET")
	mountStripped(r, hr)

	// Stripped under a prefixed subrouter: mux hands the wrapper the full
	// path, so the strip prefix spells out the subrouter's prefix too and
	// replaces it rather than joining it. Served at /api/docs/dd.
	api := r.PathPrefix("/api").Subrouter()
	dr := mux.NewRouter()
	dr.HandleFunc("/dd", docsHandler).Methods("GET")
	api.PathPrefix("/docs").Handler(http.StripPrefix("/api/docs", dr))

	// Stripped inside a router that is itself served stripped: mid receives
	// `/b/s` once `/a` is stripped, so the inner strip prefix spells out only
	// what mid matched, not the outer `/a`. Served at /a/b/s.
	mid := mux.NewRouter()
	inner := mux.NewRouter()
	inner.HandleFunc("/s", nestedHandler).Methods("GET")
	mid.PathPrefix("/b").Handler(http.StripPrefix("/b", inner))
	// Below the outer strip, a subrouter that never strips: the inner strip
	// prefix spells out the subrouter's `/x` and replaces it, while the `/a`
	// stripped further out stays. Served at /a/x/c/t.
	mx := mid.PathPrefix("/x").Subrouter()
	deep := mux.NewRouter()
	deep.HandleFunc("/t", deepHandler).Methods("GET")
	mx.PathPrefix("/c").Handler(http.StripPrefix("/x/c", deep))
	r.PathPrefix("/a").Handler(http.StripPrefix("/a", mid))

	// A wrapper local reassigned on a branch: which wrapper reaches the call
	// depends on the condition: each router is under its own wrapper's prefix.
	ka := mux.NewRouter()
	ka.HandleFunc("/ka", branchAHandler).Methods("GET")
	kb := mux.NewRouter()
	kb.HandleFunc("/kb2", branchBHandler).Methods("GET")
	kw := http.StripPrefix("/k", ka)
	if os.Getenv("ALT_MOUNT") != "" {
		kw = http.StripPrefix("/kb", kb)
	}
	r.PathPrefix("/k").Handler(kw)

	// A wrapper local overwritten unconditionally before the call: only the
	// second wrapper is in effect. Served at /d/dd2.
	unused := mux.NewRouter()
	dr2 := mux.NewRouter()
	dr2.HandleFunc("/dd2", reassignedHandler).Methods("GET")
	dw := http.StripPrefix("/old", unused)
	dw = http.StripPrefix("/d", dr2)
	r.PathPrefix("/d").Handler(dw)

	// A stripped handler that is no router is not a mount.
	r.PathPrefix("/static/").Handler(http.StripPrefix("/static/", http.FileServer(http.Dir("."))))

	_ = http.ListenAndServe(":8080", r)
}
