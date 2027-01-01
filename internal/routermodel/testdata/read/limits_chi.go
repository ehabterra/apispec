package main

import (
	"net/http"
	"os"
	"plugin"
	"strings"

	"github.com/go-chi/chi/v5"
)

func h(w http.ResponseWriter, r *http.Request) {}

// slow has no routing in it and takes more work than a helper may.
func slow(n int) string {
	s := 0
	for i := 0; i < 250; i++ {
		for j := 0; j < 250; j++ {
			s += i * j % 7
		}
	}
	if s == n {
		return "a"
	}
	return "b"
}

// deep nests a group in each round, without an end the model can see.
func deep(r chi.Router, n int) {
	r.Get("/leaf", h)
	if n < len(os.Args)*1000 {
		r.Route("/d", func(s chi.Router) { deep(s, n+1) })
	}
}

func loaded(name string) func(chi.Router) {
	p, _ := plugin.Open(name)
	f, _ := p.Lookup("Routes")
	return f.(func(chi.Router))
}

func lookup(m map[string]string, k string) string {
	if v, ok := m[k]; ok {
		return v
	}
	return "/missing"
}

func main() {
	r := chi.NewRouter()
	r.Get("/slow/"+slow(3), h)
	r.Get("/slow2/"+slow(4), h)
	r.Route("/deep", func(r chi.Router) { deep(r, 0) })
	r.Route("/plugin", loaded("x.so"))
	r.Get(lookup(map[string]string{"a": "/found"}, "a"), h)
	r.Get(lookup(map[string]string{"a": "/found"}, "b"), h)
	r.Get(lookup(map[string]string{"a": "/either"}, os.Args[0]), h)
	some := map[string]string{"x": "/x1"}
	if len(os.Args) > 3 {
		some["maybe"] = "/some"
	}
	r.Get(lookup(some, "maybe"), h)
	some[os.Args[0]] = "/any"
	r.Get(lookup(some, "none"), h)
	all := strings.Fields("w x y z")
	for _, a := range all {
		for _, b := range all {
			p := "/" + a
			if len(os.Args) > 2 {
				p += b
			}
			r.Get(p, h)
		}
	}
	http.ListenAndServe(":0", r)
}
