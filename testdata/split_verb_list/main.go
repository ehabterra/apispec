// Issue #1242: verbs a router method or helper splits out of one string, spread
// into the registration or registered one by one in a loop.
package main

import (
	"net/http"
	"os"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/gorilla/mux"
)

const (
	comma    = ","
	readOnly = "GET,HEAD"
)

func h(w http.ResponseWriter, r *http.Request) {}

func dispatch(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		w.WriteHeader(http.StatusOK)
	case http.MethodDelete:
		w.WriteHeader(http.StatusNoContent)
	}
}

type API struct{ mux *mux.Router }

// Spread hands the parts on as they are.
func (a *API) Spread(verbs, path string, h http.HandlerFunc) {
	a.mux.HandleFunc(path, h).Methods(strings.Split(verbs, ",")...)
}

// Loop registers each part.
func (a *API) Loop(verbs, path string, h http.HandlerFunc) {
	for _, m := range strings.Split(verbs, ",") {
		a.mux.HandleFunc(path, h).Methods(m)
	}
}

// Seq does so over an iterator, cleaning each part.
func (a *API) Seq(verbs, path string, h http.HandlerFunc) {
	for m := range strings.SplitSeq(verbs, comma) {
		a.mux.HandleFunc(path, h).Methods(strings.ToUpper(strings.TrimSpace(m)))
	}
}

// Held keeps the parts in a variable first.
func (a *API) Held(verbs, path string, h http.HandlerFunc) {
	parts := strings.Split(verbs, ",")
	a.mux.HandleFunc(path, h).Methods(parts...)
}

// HeldLoop loops over that variable.
func (a *API) HeldLoop(verbs, path string, h http.HandlerFunc) {
	parts := strings.Split(verbs, ",")
	for _, m := range parts {
		a.mux.HandleFunc(path, h).Methods(m)
	}
}

// Pipes splits at another separator.
func (a *API) Pipes(verbs, path string, h http.HandlerFunc) {
	a.mux.HandleFunc(path, h).Methods(strings.Split(verbs, "|")...)
}

// Outer reaches Spread through one more method.
func (a *API) Outer(verbs, path string, h http.HandlerFunc) { a.Spread(verbs, path, h) }

// Rewritten changes the text first, so the caller's is not what is split.
func (a *API) Rewritten(verbs, path string, h http.HandlerFunc) {
	verbs = strings.ReplaceAll(verbs, "+", ",")
	a.mux.HandleFunc(path, h).Methods(strings.Split(verbs, ",")...)
}

// Declared may split the text or not.
func (a *API) Declared(verbs, path string, h http.HandlerFunc) {
	var parts = []string{"PATCH"}
	if verbs != "" {
		parts = strings.Split(verbs, ",")
	}
	a.mux.HandleFunc(path, h).Methods(parts...)
}

// Copied cleans each part into a variable of its own.
func (a *API) Copied(verbs, path string, h http.HandlerFunc) {
	for _, m := range strings.Split(verbs, ",") {
		verb := strings.TrimSpace(m)
		a.mux.HandleFunc(path, h).Methods(verb)
	}
}

// Reassigned writes the loop variable itself.
func (a *API) Reassigned(verbs, path string, h http.HandlerFunc) {
	for _, m := range strings.Split(verbs, ",") {
		m = strings.TrimSpace(m)
		a.mux.HandleFunc(path, h).Methods(m)
	}
}

// Rest leaves the first part out.
func (a *API) Rest(verbs, path string, h http.HandlerFunc) {
	a.mux.HandleFunc(path, h).Methods(strings.Split(verbs, ",")[1:]...)
}

// Tidied cleans the text before it splits it.
func (a *API) Tidied(verbs, path string, h http.HandlerFunc) {
	clean := strings.TrimSpace(verbs)
	a.mux.HandleFunc(path, h).Methods(strings.Split(strings.ToUpper(clean), ",")...)
}

// Grown adds a verb to the parts.
func (a *API) Grown(verbs, path string, h http.HandlerFunc) {
	parts := strings.Split(verbs, ",")
	parts = append(parts, "PUT")
	a.mux.HandleFunc(path, h).Methods(parts...)
}

// Shadowed has a loop variable named like the verb registered after it.
func (a *API) Shadowed(verbs, path string, h http.HandlerFunc) {
	m := "PATCH"
	for _, m := range strings.Split(verbs, ",") {
		_ = m
	}
	a.mux.HandleFunc(path, h).Methods(m)
}

// First puts the verbs at the head of the chain, split at the caller's separator.
func (a *API) First(verbs, sep, path string, h http.HandlerFunc) {
	a.mux.Methods(strings.Split(verbs, sep)...).Path(path).HandlerFunc(h)
}

// register is a plain function.
func register(r *mux.Router, verbs, path string) {
	r.HandleFunc(path, h).Methods(strings.Split(verbs, ",")...)
}

// shortened registers only the first of the verbs it is given.
func shortened(r *mux.Router, verbs []string, path string) {
	verbs = verbs[:1]
	r.HandleFunc(path, h).Methods(verbs...)
}

// one registers the verb a loop in its caller hands it.
func one(r *mux.Router, verb, path string) { r.HandleFunc(path, h).Methods(verb) }

func each(r *mux.Router, verbs, path string) {
	for _, m := range strings.Split(verbs, ",") {
		one(r, m, path)
	}
}

func muxRoutes() http.Handler {
	r := mux.NewRouter()
	api := &API{mux: r}
	api.Spread("GET", "/spread-one", h)
	api.Spread("GET,PUT", "/spread", h)
	api.Spread("GET,PROPFIND", "/spread-dav", h)
	api.Spread(readOnly, "/spread-const", h)
	api.Loop("GET", "/loop-one", h)
	api.Loop("GET,DELETE", "/loop", h)
	api.Seq("get, put", "/seq", h)
	api.Held("PUT,PATCH", "/held", h)
	api.HeldLoop("PUT,DELETE", "/held-loop", h)
	api.Pipes("PUT|DELETE", "/pipes", h)
	api.Outer("GET,PATCH", "/outer", h)
	api.Shadowed("GET,PUT", "/shadowed", h)
	api.First("PUT;PATCH", ";", "/first", h)
	api.Tidied(" get,put ", "/tidied", h)
	verbs := "PATCH,DELETE"
	api.Spread(verbs, "/local", h)
	register(r, "DELETE,PATCH", "/plain")
	each(r, "GET,PATCH", "/each")
	r.HandleFunc("/inline", h).Methods(strings.Split("GET,PUT", ",")...)
	r.HandleFunc("/joined", h).Methods(strings.Split(http.MethodGet+comma+http.MethodPut, comma)...)
	api.Copied("GET, PUT", "/copied", h)

	// gorilla/mux compares the part with its space, so PUT is never served.
	api.Spread("GET, PUT", "/spaced", h)

	// Unknown verbs: reported, not documented as POST.
	api.Spread(os.Getenv("VERBS"), "/unknown-spread", h)
	api.Loop(os.Getenv("VERBS"), "/unknown-loop", h)
	api.Rewritten("GET+PUT", "/unknown-rewritten", h)
	api.First(os.Getenv("VERBS"), ",", "/unknown-first", h)

	// Not the split alone: which verbs are left is not known either.
	api.Grown("GET", "/unknown-grown", h)
	api.Declared("GET", "/unknown-declared", h)
	api.Reassigned("GET, PUT", "/unknown-reassigned", h)
	api.Rest("GET,PUT", "/unknown-rest", h)
	shortened(r, strings.Split("GET,PUT", ","), "/unknown-shortened")

	// The handler says which verbs it answers.
	api.Spread(os.Getenv("VERBS"), "/dispatch", dispatch)
	return r
}

type web struct{ chi chi.Router }

// Handle is a registration that takes verb, path and handler in one call.
func (s *web) Handle(verbs, path string, h http.HandlerFunc) {
	for _, m := range strings.Split(verbs, ",") {
		s.chi.MethodFunc(m, path, h)
	}
}

// Either loops over several verbs and hands one on as it is.
func (s *web) Either(verbs, path string, h http.HandlerFunc) {
	if strings.Contains(verbs, ",") {
		for m := range strings.SplitSeq(verbs, ",") {
			s.chi.MethodFunc(strings.TrimSpace(m), path, h)
		}
	} else {
		s.chi.MethodFunc(verbs, path, h)
	}
}

// Group registers in a function literal, which reads the verbs from outside.
func (s *web) Group(verbs string) {
	s.chi.Route("/chi-group", func(r chi.Router) {
		for _, m := range strings.Split(verbs, ",") {
			r.MethodFunc(m, "/x", h)
		}
	})
}

func chiRoutes() http.Handler {
	s := &web{chi: chi.NewRouter()}
	s.Handle("GET", "/chi-one", h)
	s.Handle("PUT,DELETE", "/chi-two", h)
	s.Handle("GET,PROPFIND", "/chi-dav", h)
	s.Handle("PROPFIND", "/chi-only-dav", h)
	s.Either("GET", "/chi-either-one", h)
	s.Either("GET, PATCH", "/chi-either", h)
	s.Handle(os.Getenv("VERBS"), "/chi-unknown", h)
	s.Group("GET,PUT")
	return s.chi
}

func main() {
	go func() { _ = http.ListenAndServe(":8081", chiRoutes()) }()
	_ = http.ListenAndServe(":8080", muxRoutes())
}
