// Package main mounts sub-muxes on an http.ServeMux through handler-to-handler
// middleware on either side of http.StripPrefix (issue #734).
//
// A middleware serves the handler it wraps, so a sub-mux behind one is mounted
// exactly as the bare sub-mux would be: `logMW(http.StripPrefix("/api", api))`
// and `http.StripPrefix("/in", logMW(in))` both serve the sub-mux's routes under
// the stripped prefix, and neither is a route of its own at the mount pattern.
package main

import (
	"encoding/json"
	"net/http"
	"time"
)

type Item struct {
	ID string `json:"id"`
}

func logMW(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
	})
}

func authMW(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
	})
}

func usersHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "users"})
}

func itemsHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "items"})
}

func bothHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "both"})
}

func localHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "local"})
}

func innerLocalHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "inner-local"})
}

func strippedLocalHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "stripped-local"})
}

func timeoutHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "timeout"})
}

func fullHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "full"})
}

func plainHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "plain"})
}

func reassignedHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "reassigned"})
}

func nestedHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "nested"})
}

func aliasHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "alias"})
}

func firstHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "first"})
}

func secondHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "second"})
}

func configuredHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "configured"})
}

func configHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "config"})
}

// timeoutFor computes a timeout from a router without serving it.
func timeoutFor(m *http.ServeMux) time.Duration {
	_ = m
	return time.Second
}

func main() {
	std := http.NewServeMux()

	// Middleware outside the strip wrapper: served at /api/users.
	api := http.NewServeMux()
	api.HandleFunc("GET /users", usersHandler)
	std.Handle("/api/", logMW(http.StripPrefix("/api", api)))

	// Middleware inside the strip wrapper: served at /in/items.
	in := http.NewServeMux()
	in.HandleFunc("GET /items", itemsHandler)
	std.Handle("/in/", http.StripPrefix("/in", logMW(in)))

	// Middleware on both sides, two deep outside: served at /both/b.
	both := http.NewServeMux()
	both.HandleFunc("GET /b", bothHandler)
	std.Handle("/both/", authMW(logMW(http.StripPrefix("/both", logMW(both)))))

	// The whole wrapped mount held in a local first: served at /lh/l.
	lh := http.NewServeMux()
	lh.HandleFunc("GET /l", localHandler)
	h := logMW(http.StripPrefix("/lh", lh))
	std.Handle("/lh/", h)

	// The strip held in a local of its own, wrapped in another: served at
	// /sl/s.
	sl := http.NewServeMux()
	sl.HandleFunc("GET /s", strippedLocalHandler)
	stripped := http.StripPrefix("/sl", sl)
	sh := logMW(stripped)
	std.Handle("/sl/", sh)

	// The middleware inside the strip held in a local: served at /li/x.
	li := http.NewServeMux()
	li.HandleFunc("GET /x", innerLocalHandler)
	lw := logMW(li)
	std.Handle("/li/", http.StripPrefix("/li", lw))

	// A middleware taking more than the handler: served at /to/t.
	to := http.NewServeMux()
	to.HandleFunc("GET /t", timeoutHandler)
	std.Handle("/to/", http.TimeoutHandler(http.StripPrefix("/to", to), time.Second, "timeout"))

	// Unstripped sub-mux behind a middleware (issue #730): ServeMux hands it
	// the full path, so it is served at /full/c and nothing is at /full/.
	full := http.NewServeMux()
	full.HandleFunc("GET /full/c", fullHandler)
	std.Handle("/full/", logMW(full))

	// A stripped FileServer behind a middleware is no router mount: a route at
	// /static/.
	std.Handle("/static/", logMW(http.StripPrefix("/static", http.FileServer(http.Dir(".")))))

	// A middleware around an ordinary handler stays a route at /plain.
	std.Handle("/plain", logMW(http.HandlerFunc(plainHandler)))

	// Two strips around one sub-mux would serve it under /n/m. One mount path
	// cannot carry both, so the mount is declined rather than documented under
	// one of them (golden rule 7): no route at /n/, and the sub-mux keeps its
	// own path until stacked strips compose.
	nm := http.NewServeMux()
	nm.HandleFunc("GET /k", nestedHandler)
	std.Handle("/n/", http.StripPrefix("/n", http.StripPrefix("/m", nm)))

	// A handler local wrapped by reassigning it through itself. The value the
	// call reads is logMW(rw), and the rw inside it was built at the line
	// above; reading the strip back out of it is not supported yet, so the
	// sub-mux keeps its own path and the mount stays a route at /rh/.
	rh := http.NewServeMux()
	rh.HandleFunc("GET /r", reassignedHandler)
	var rw http.Handler = http.StripPrefix("/rh", rh)
	rw = logMW(rw)
	std.Handle("/rh/", rw)

	// The strip reached through an alias. The mount reads through the alias,
	// but the tracker has no producer link for `alias := as`, so the sub-mux's
	// routes are not hung under it yet: it keeps its own path, and the mount is
	// not a route at /al/.
	al := http.NewServeMux()
	al.HandleFunc("GET /ta", aliasHandler)
	as := http.StripPrefix("/al", al)
	alias := as
	ah := logMW(alias)
	std.Handle("/al/", ah)

	// A strip local rewritten after a middleware captured it: /wa/ serves
	// first's routes and /wb/ second's. The tracker binds ws to its last
	// write, so /wa/ is not read as a mount (it would hang second's routes
	// under it); first keeps its own path and /wa/ stays a route.
	first := http.NewServeMux()
	first.HandleFunc("GET /tf", firstHandler)
	second := http.NewServeMux()
	second.HandleFunc("GET /ts", secondHandler)
	ws := http.StripPrefix("/wa", first)
	wh := logMW(ws)
	ws = http.StripPrefix("/wb", second)
	std.Handle("/wa/", wh)
	std.Handle("/wb/", ws)

	// A router passed to a configuration argument, not served: TimeoutHandler
	// serves only the strip, so /tc/ serves tc's routes at /tc/c. Telling the
	// timeoutFor call apart from a middleware needs to know its result cannot
	// carry a handler, a type fact the metadata does not record; the walk
	// counts cfg too and declines the mount as ambiguous, so tc keeps its own
	// path and /tc/ is not a route.
	tc := http.NewServeMux()
	tc.HandleFunc("GET /c", configuredHandler)
	cfg := http.NewServeMux()
	cfg.HandleFunc("GET /g", configHandler)
	std.Handle("/tc/", http.TimeoutHandler(http.StripPrefix("/tc", tc), timeoutFor(cfg), "timeout"))
	std.Handle("/cf/", http.StripPrefix("/cf", cfg))

	_ = http.ListenAndServe(":8080", std)
}
