package main

import (
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
)

func h(w http.ResponseWriter, r *http.Request) {}

func main() {
	r := chi.NewRouter()
	n := 1
	if len(os.Args) > 2 {
		n = 2
	}
	for _, p := range []string{"/l1", "/l2"}[:n] {
		r.Get(p, h)
	}
	var out []string
	for _, a := range os.Args {
		if a == "x" {
			out = append(out, "/m1")
		}
	}
	for _, p := range out {
		r.Get(p, h)
	}
	keys := make([]string, 0, 3)
	for range os.Args {
		keys = append(keys, "/k1")
	}
	for _, p := range keys {
		r.Get(p, h)
	}
	http.ListenAndServe(":0", r)
}
