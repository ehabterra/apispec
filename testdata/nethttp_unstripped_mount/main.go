// Package main exercises net/http sub-muxes mounted with ServeMux.Handle
// (issue #730).
//
// http.ServeMux never strips the pattern it matched: a sub-mux mounted with
// `Handle("/full/", full)` receives the full request path, so its own
// registrations spell out the whole path and nothing composes. Only
// `Handle(p, http.StripPrefix(s, sub))` serves sub's routes under s.
package main

import (
	"encoding/json"
	"net/http"
)

type Item struct {
	ID string `json:"id"`
}

func bareHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "bare"})
}

func fullHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "full"})
}

func usersHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "users"})
}

func varHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "var"})
}

func methodHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "method"})
}

func leafHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "leaf"})
}

func innerFullHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "inner-full"})
}

func helperHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "helper"})
}

func mwHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "mw"})
}

func mwLocalHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "mw-local"})
}

func lateHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "late"})
}

func earlyHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "early"})
}

func wrappedHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "wrapped"})
}

// logMW is a pass-through middleware: its result serves whatever it wraps.
func logMW(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeHTTP(w, r)
	})
}

// statusHandler is an ordinary handler value: registering it with Handle is a
// route, never a mount.
type statusHandler struct{}

func (h *statusHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "status"})
}

// mountUnstripped mounts a sub-mux passed in by the caller without a strip
// wrapper, one function deeper than the sub-mux's own registrations.
func mountUnstripped(std *http.ServeMux, sub *http.ServeMux) {
	std.Handle("/hu/", sub)
}

func main() {
	std := http.NewServeMux()

	// Unstripped, registering a bare path: sb sees `/sb/b`, which its `/b`
	// pattern never matches. Honest is `/b`, never the invented `/sb/b`.
	sb := http.NewServeMux()
	sb.HandleFunc("GET /b", bareHandler)
	std.Handle("/sb/", sb)

	// Unstripped, the idiomatic nesting: full's own pattern spells the whole
	// path. Served at /full/c, never /full/full/c.
	full := http.NewServeMux()
	full.HandleFunc("GET /full/c", fullHandler)
	std.Handle("/full/", full)

	// Unstripped inside a helper the sub-mux is passed to: served at /hu/hh.
	hu := http.NewServeMux()
	hu.HandleFunc("GET /hu/hh", helperHandler)
	mountUnstripped(std, hu)

	// Stripped control: served at /api/users.
	api := http.NewServeMux()
	api.HandleFunc("GET /users", usersHandler)
	std.Handle("/api/", http.StripPrefix("/api", api))

	// Stripped through a local (golden rule 11): served at /v/vv.
	vm := http.NewServeMux()
	vm.HandleFunc("GET /vv", varHandler)
	vw := http.StripPrefix("/v", vm)
	std.Handle("/v/", vw)

	// The prefix is read when the wrapper is built: rw strips "/rp" though rp
	// holds "/late" by the time it is mounted. Served at /rp/items.
	rpm := http.NewServeMux()
	rpm.HandleFunc("GET /items", lateHandler)
	rp := "/rp"
	rw := http.StripPrefix(rp, rpm)
	rp = "/late"
	std.Handle("/rp/", rw)
	_ = rp

	// The control: a reassignment BEFORE the wrapper is built is the value it
	// strips. Served at /lp/items, never /early/items.
	lpm := http.NewServeMux()
	lpm.HandleFunc("GET /items", earlyHandler)
	lp := "/early"
	lp = "/lp"
	lw := http.StripPrefix(lp, lpm)
	std.Handle("/lp/", lw)

	// Stripped with a Go 1.22 method pattern: the path the wrapper strips is
	// the prefix, the verb is not part of it. Served at /m/mm.
	mm := http.NewServeMux()
	mm.HandleFunc("GET /mm", methodHandler)
	std.Handle("GET /m/", http.StripPrefix("/m", mm))

	// Stripped inside a sub-mux that is itself served stripped: mid receives
	// `/y/z` once `/x` is gone, so the inner strip composes onto `/x`.
	// Served at /x/y/z.
	mid := http.NewServeMux()
	leaf := http.NewServeMux()
	leaf.HandleFunc("GET /z", leafHandler)
	mid.Handle("/y/", http.StripPrefix("/y", leaf))
	// Unstripped inside the stripped mid: wm receives `/w/q` once `/x` is
	// gone, and its own pattern spells that out. Served at /x/w/q.
	wm := http.NewServeMux()
	wm.HandleFunc("GET /w/q", innerFullHandler)
	mid.Handle("/w/", wm)
	std.Handle("/x/", http.StripPrefix("/x", mid))

	// Unstripped behind a middleware: the wrapped sub-mux still receives the
	// full path, so it is no mount, and the middleware call around it is no
	// route either. Served at /mw/items, never /mw/mw/items or a POST /mw/.
	mw := http.NewServeMux()
	mw.HandleFunc("GET /mw/items", mwHandler)
	std.Handle("/mw/", logMW(mw))

	// The same middleware held in a local first (golden rule 11). Served at
	// /ml/items, never /ml/ml/items or a POST /ml/.
	ml := http.NewServeMux()
	ml.HandleFunc("GET /ml/items", mwLocalHandler)
	mlh := logMW(ml)
	std.Handle("/ml/", mlh)

	// A middleware around an ordinary handler stays a route.
	std.Handle("GET /wrapped", logMW(http.HandlerFunc(wrappedHandler)))

	// A stripped handler that is no router is a route, not a mount.
	std.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir("."))))

	// An ordinary handler value stays a route.
	status := &statusHandler{}
	std.Handle("GET /status", status)

	_ = http.ListenAndServe(":8080", std)
}
