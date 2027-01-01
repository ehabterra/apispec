package main

import (
	"errors"
	"io"
	"iter"
	"log"
	"maps"
	"net/http"
	"os"
	"strings"

	"github.com/gorilla/mux"
)

func h(w http.ResponseWriter, r *http.Request) {}
func auth(n http.Handler) http.Handler         { return n }
func a1(n http.Handler) http.Handler           { return n }
func a2(n http.Handler) http.Handler           { return n }
func a3(n http.Handler) http.Handler           { return n }
func a4(n http.Handler) http.Handler           { return n }
func a5(n http.Handler) http.Handler           { return n }

var errMissing = errors.New("missing")

type registrar interface{ register(*mux.Router) error }

type plain struct{ p string }
type strict struct{ p string }
type fatal struct{}

func (x plain) register(r *mux.Router) error { r.HandleFunc(x.p, h); return nil }
func (x *strict) register(r *mux.Router) error {
	if x.p == "" {
		return errMissing
	}
	r.HandleFunc(x.p, h).Methods("GET").Name("strict")
	return nil
}
func (fatal) register(*mux.Router) error { log.Fatal("never"); return nil }

func chosen() registrar {
	switch os.Getenv("KIND") {
	case "plain":
		return plain{"/plain"}
	case "strict":
		return &strict{"/strict"}
	}
	return fatal{}
}

func names(m map[string]bool) iter.Seq[string] { return maps.Keys(m) }

func describe(v any) string {
	switch x := v.(type) {
	case error:
		return "/error"
	case io.Reader:
		return "/reader"
	case []string:
		return "/" + strings.Join(x, "-")
	case func() string:
		return x()
	}
	return "/unknown"
}

func between(n int, lo, hi float64) bool { return float64(n) > lo && float64(n) < hi }

func main() {
	r := mux.NewRouter().StrictSlash(true)
	r.Methods("GET", "PUT").Path("/path").HandlerFunc(h)
	r.Path("/host").Host("example.com").Schemes("https").HandlerFunc(h)
	r.Headers("X", "1").Subrouter().HandleFunc("/header", h)

	if err := chosen().register(r); err != nil && !errors.Is(err, errMissing) {
		log.Fatal(err)
	}

	for _, v := range []any{errMissing, os.Stdin, []string{"x", "y"}, func() string { return "/func" }, 3.5} {
		r.HandleFunc(describe(v), h)
	}

	on := map[string]bool{"/k1": true, "/k2": false}
	for k := range names(on) {
		r.HandleFunc("/keys"+k, h)
	}
	for k, yes := range on {
		if yes {
			r.HandleFunc("/on"+k, h)
		}
	}

	guarded := r.PathPrefix("/many").Subrouter()
	var mws []mux.MiddlewareFunc
	for _, m := range []struct {
		name string
		mw   mux.MiddlewareFunc
	}{{"1", a1}, {"2", a2}, {"3", a3}, {"4", a4}, {"5", a5}} {
		if os.Getenv(m.name) != "" {
			mws = append(mws, m.mw)
		}
	}
	guarded.Use(auth)
	guarded.Use(mws...)
	guarded.HandleFunc("/x", h)

	if between(len(os.Args), 1, 3) {
		r.HandleFunc("/between", h)
	}
	var none registrar
	if none == nil || none.register(r) == nil {
		r.HandleFunc("/none", h)
	}
	http.ListenAndServe(":0", r)
}
