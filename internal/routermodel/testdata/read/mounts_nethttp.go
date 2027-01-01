package main

import (
	"expvar"
	"net/http"
	"os"
	"strings"
)

func h(w http.ResponseWriter, r *http.Request) {}

type server struct {
	mux  *http.ServeMux
	base string
	wrap []func(http.Handler) http.Handler
}

func (s *server) handle(p string, x http.HandlerFunc) {
	var out http.Handler = x
	for _, w := range s.wrap {
		out = w(out)
	}
	verb, path, ok := strings.Cut(p, " ")
	if !ok {
		s.mux.Handle(s.base+p, out)
		return
	}
	s.mux.Handle(verb+" "+s.base+path, out)
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.mux.ServeHTTP(w, r) }

type cors struct{ http.Handler }
type limited struct {
	h http.Handler
	n int
}

func (l *limited) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if l.n > 0 {
		l.h.ServeHTTP(w, r)
	}
}

func limit(n int) func(http.Handler) http.Handler {
	return func(x http.Handler) http.Handler { return &limited{x, n} }
}

func versioned(v string, m *http.ServeMux) http.Handler {
	outer := http.NewServeMux()
	outer.Handle("/"+v+"/", http.StripPrefix("/"+v, m))
	return outer
}

func main() {
	api := http.NewServeMux()
	api.HandleFunc("GET /users/{id}", h)
	api.HandleFunc("/any", h)
	api.HandleFunc("GET example.com/host", h)

	s := &server{mux: http.NewServeMux(), base: "/s", wrap: []func(http.Handler) http.Handler{limit(3)}}
	s.handle("/plain", h)
	s.handle("/other", h)

	root := http.NewServeMux()
	root.Handle("/v1/", versioned("v1", api))
	root.Handle("/s/", s)
	root.Handle("/cors", cors{http.HandlerFunc(h)})
	root.Handle("/debug/vars", expvar.Handler())
	root.Handle("/files/", http.StripPrefix("/files/", http.FileServer(http.Dir("."))))
	root.Handle("/redirect", http.RedirectHandler("/any", 301))
	if p := os.Getenv("EXTRA"); p != "" {
		root.HandleFunc(p, h)
	}
	switch h := http.Handler(root).(type) {
	case *http.ServeMux:
		h.HandleFunc("DELETE /typed", func(http.ResponseWriter, *http.Request) {})
	}
	var final http.Handler = cors{root}
	final = limit(2)(final)
	http.ListenAndServe(os.Getenv("ADDR"), final)
}
