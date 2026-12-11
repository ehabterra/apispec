package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/ehabterra/apispec/testdata/group_prefix_method_call_chi/config"
)

func list(w http.ResponseWriter, r *http.Request)    { w.Write([]byte("ok")) }
func mounted(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }
func pick(w http.ResponseWriter, r *http.Request)    { w.Write([]byte("ok")) }

func main() {
	r := chi.NewRouter()
	conf := config.New()

	// Route group whose prefix is built by a cross-package method.
	r.Route(conf.BaseUri(config.ApiUri), func(r chi.Router) {
		r.Get("/l", list)
	})

	// A sub-router mounted at a prefix held in a variable first.
	sub := chi.NewRouter()
	sub.Get("/m", mounted)
	base := conf.BaseUri("/sub")
	r.Mount(base, sub)

	// Negative: two different returns.
	r.Route(conf.Pick("/ignored"), func(r chi.Router) {
		r.Get("/p", pick)
	})

	http.ListenAndServe(":8080", r)
}
