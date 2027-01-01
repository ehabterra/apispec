package main

import (
	"fmt"
	"iter"
	"net/http"
	"os"
	"strings"

	"github.com/go-chi/chi/v5"
)

func h(w http.ResponseWriter, r *http.Request) {}

// module knows its routes only through an interface.
type module interface {
	Routes(r chi.Router)
	Name() string
}

type users struct{ version int }

func (u users) Routes(r chi.Router) { r.Get(fmt.Sprintf("/v%d/%s", u.version, u.Name()), h) }
func (u users) Name() string        { return "users" }

type orders struct {
	users // Name comes from the embedded type
	kinds map[int]string
}

func (o *orders) Routes(r chi.Router) {
	for i := 1; i <= 2; i++ {
		r.Get("/"+o.Name()+"/"+o.kinds[i], h)
	}
}

// a router that is passed as a plain handler, and asked for its type.
func attach(r chi.Router, p string, x http.Handler) {
	if sub, ok := x.(chi.Router); ok {
		sub.Get("/typed", h)
	}
	r.Mount(p, x)
}

func pick(kind any) string {
	switch k := kind.(type) {
	case string:
		return "/text-" + k
	case int:
		if k < 0 {
			return "/negative"
		}
		return "/number"
	case nil:
		return "/nil"
	}
	return "/other"
}

func paths(yes bool) iter.Seq[string] {
	return func(yield func(string) bool) {
		if !yes {
			yield("/no")
			return
		}
		for _, p := range []string{"/seq/a", "/seq/b", "/seq/c"} {
			if !yield(p) {
				return
			}
		}
	}
}

func must(ok bool, p string) string {
	if !ok {
		panic("bad " + p)
	}
	return p
}

func first(list []string) string {
	for _, x := range list {
		if strings.HasPrefix(x, "/b") {
			return x
		}
	}
	return "/none"
}

type table [2]string

type config struct {
	names table
	extra *string
	on    bool
}

func (c config) list() (out []string) {
	for i := range c.names {
		out = append(out, c.names[i])
	}
	if c.extra != nil && c.on {
		out = append(out, *c.extra)
	}
	return out
}

var registry = map[string]func(chi.Router){}

func init() {
	registry["/reg/a"] = func(r chi.Router) { r.Get("/one", h) }
	registry["/reg/b"] = func(r chi.Router) { r.Get("/two", h) }
}

func main() {
	r := chi.NewRouter()

	mods := []module{users{version: 2}, &orders{kinds: map[int]string{1: "open", 2: "closed"}}}
	for _, m := range mods {
		m.Routes(r)
	}

	attach(r, "/sub", chi.NewRouter())

	for _, k := range []any{"x", 1, -1, nil, 2.5} {
		r.Get("/pick"+pick(k), h)
	}
	for p := range paths(true) {
		if p == "/seq/c" {
			break
		}
		r.Get(p, h)
	}
	for p := range paths(false) {
		r.Get(p, h)
	}
	r.Get(must(true, "/must"), h)
	r.Get(first([]string{"/a1", "/b1", "/b2"}), h)
	r.Get(first(nil), h)

	extra := "/list/c"
	for _, p := range (config{names: table{"/list/a", "/list/b"}, extra: &extra, on: true}).list() {
		r.Get(p, h)
	}
	for p, reg := range registry {
		r.Route(p, reg)
	}

	parts := strings.Split("users,items", ",")
	r.Get("/"+strings.Join(parts, "/"), h)
	r.Get(fmt.Sprintf("/100%%/%v", len(parts)), h)
	r.Get(strings.ReplaceAll("/x-y-z", "-", "/"), h)
	r.Get("/"+strings.Trim(" /trim/ ", " /"), h)

	n := 0
	for {
		n++
		if n == 2 {
			continue
		}
		if n >= 4 {
			break
		}
		r.Get(fmt.Sprintf("/loop/%d", n), h)
	}
	var none chi.Router
	if none != nil {
		none.Get("/never", h)
	}
	arr := [3]int{1, 2, 3}
	for _, x := range arr[1:] {
		r.Get(fmt.Sprintf("/arr/%d", x), h)
	}
	_ = chi.Walk(r, func(m, p string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		println("RT", m, p)
		return nil
	})
	if len(os.Args) > 5 {
		http.ListenAndServe(":0", r)
	}
}
