package main

import (
	"fmt"
	"iter"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
)

func h(w http.ResponseWriter, r *http.Request) {}

// value holds its router by value and hands out its address.
type value struct {
	mux  chi.Mux
	path string
}

func newValue(p string) *value { return &value{mux: *chi.NewMux(), path: p} }

func (v *value) fill() *value { v.mux.Get(v.path, h); return v }

type adder interface{ add(chi.Router) }
type one struct{ p string }
type two struct{ one }
type many []adder

func (o one) add(r chi.Router) { r.Get(o.p, h) }
func (t two) add(r chi.Router) { t.one.add(r); r.Get(t.p+"/two", h) }
func (m many) add(r chi.Router) {
	for _, a := range m {
		a.add(r)
	}
}

// pairs is an iterator with two values.
func pairs(m ...string) iter.Seq2[string, string] {
	return func(yield func(string, string) bool) {
		for i := 0; i+1 < len(m); i += 2 {
			if !yield(m[i], m[i+1]) {
				return
			}
		}
	}
}

func compose(fs ...func(chi.Router)) func(chi.Router) {
	return func(r chi.Router) {
		for _, f := range fs {
			f(r)
		}
	}
}

func get(p string) func(chi.Router) { return func(r chi.Router) { r.Get(p, h) } }

type builder struct {
	r    chi.Router
	base string
}

func (b builder) at(p string) builder  { b.base += p; return b }
func (b builder) get(p string) builder { b.r.Get(b.base+p, h); return b }

type num interface{ ~int | ~int64 }

func numbered[N num](r chi.Router, from, to N) {
	for i := to; i > from; i-- {
		if -i < -2 {
			r.Get(fmt.Sprintf("/num/%d", int(i)), h)
		}
	}
}

func split(s string) (head, tail string) {
	head, tail, ok := strings.Cut(s, ":")
	if !ok {
		return s, ""
	}
	return head, tail
}

func fact(n int) int {
	if n <= 1 {
		return 1
	}
	return n * fact(n-1)
}

type tree map[string]any

func (t tree) walk(r chi.Router, at string) {
	for k, v := range t {
		switch x := v.(type) {
		case tree:
			x.walk(r, at+"/"+k)
		case http.HandlerFunc:
			r.Get(at+"/"+k, x)
		case []string:
			for _, m := range x {
				r.MethodFunc(m, at+"/"+k, h)
			}
		}
	}
}

func main() {
	r := chi.NewRouter()

	many{one{"/one"}, two{one{"/base"}}, many{one{"/deep"}}}.add(r)
	for m, p := range pairs("GET", "/pair/a", "POST", "/pair/b") {
		r.MethodFunc(m, p, h)
	}
	r.Route("/c", compose(get("/x"), get("/y"), compose(get("/z"))))
	builder{r: r}.at("/b1").get("/a").at("/b2").get("/b")
	numbered(r, 0, 4)
	numbered[int64](r, 2, 3)
	tree{"t": tree{"leaf": http.HandlerFunc(h), "verbs": []string{"PUT", "PATCH"}}, "top": http.HandlerFunc(h)}.walk(r, "/w")

	f := (*value).fill
	sub := f(newValue("/val"))
	r.Mount("/v", &sub.mux)

	var add func(chi.Router) = one{"/bound"}.add
	add(r)
	func(rs ...chi.Router) {
		for i := range rs {
			rs[i].Get(fmt.Sprintf("/variadic%d", i), h)
		}
	}(r, r.With())

	i := 0
outer:
	for {
		for j := 0; j < 3; j++ {
			i++
			if i == 5 {
				break outer
			}
			if j == 1 {
				continue outer
			}
			r.Get("/label/"+[]string{"a", "b", "c", "d", "e", "f"}[i], h)
		}
	}
	var p *string
	s := "/ptr"
	if p == nil {
		p = &s
	}
	*p += "/changed"
	r.Get(s, h)
	st := struct{ a, b string }{"/st", "a"}
	cp := st
	cp.a = "/cp"
	r.Get(st.a, h)
	r.Get(cp.a, h)
	swap := [2]string{"/s0", "/s1"}
	swap[0], swap[1] = swap[1]+"x", swap[0]+"y"
	r.Get(swap[0], h)
	r.Get(swap[1], h)
	switch {
	case len(swap) > 2:
		r.Get("/len3", h)
	case fact(3) == 6:
		r.Get("/fact", h)
		fallthrough
	default:
		r.Get("/fall", h)
	}
	goto end
end:
	r.Get("/end", h)

	_ = chi.Walk(r, func(m, p string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		println("RT", m, p)
		return nil
	})
	http.ListenAndServe("256.0.0.1:0", r)
}

var _ = split
