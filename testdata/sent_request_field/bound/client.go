package bound

import (
	"log"
	"net/http"
	"text/template"
)

func build() *http.Request {
	out, _ := http.NewRequest("GET", "http://x", nil)
	return out
}

func setQuery[T ~string](out *http.Request, raw T) { out.URL.RawQuery = string(raw) }

type setter struct{}

func (*setter) fill(out *http.Request, raw string) { out.URL.RawQuery = raw }

type target string

func (t target) build() *http.Request {
	out, _ := http.NewRequest("GET", string(t), nil)
	return out
}

type page string

func (t page) build() *http.Request {
	out, _ := http.NewRequest("GET", string(t), nil)
	return out
}

func Bound(w http.ResponseWriter, r *http.Request) {
	out := build()
	setQuery[string](out, r.URL.RawQuery)
	_ = out.URL.Query().Get("generic")
	to := build()
	(*setter).fill(&setter{}, to, r.URL.RawQuery)
	_ = to.URL.Query().Get("expr")
	by := target(r.URL.String()).build()
	_ = by.URL.Query().Get("receiver")
	w.WriteHeader(204)
}

func Unbound(w http.ResponseWriter, r *http.Request) {
	_ = page("http://x").build().URL.Query().Get("sent")
	w.WriteHeader(204)
}

func setRaw(out *http.Request, raw string) { out.URL.RawQuery = raw }

func Unmatched(w http.ResponseWriter, r *http.Request) {
	a := build()
	set := setRaw
	set(a, r.URL.RawQuery)
	_ = a.URL.Query().Get("function")
	b := build()
	map[string]func(*http.Request, string){"raw": setRaw}["raw"](b, r.URL.RawQuery)
	_ = b.URL.Query().Get("mapped")
	c := build()
	_ = template.New("page").ExecuteTemplate(w, r.URL.RawQuery, c)
	_ = c.URL.Query().Get("library")
}

type fromCall struct{ req *http.Request }

type fromChannel struct{ req *http.Request }

// Unread builds URLs from sources that can't be followed.
func Unread(w http.ResponseWriter, r *http.Request) {
	target := func() string { return r.URL.String() }
	a := &fromCall{}
	a.req, _ = http.NewRequest("GET", target(), nil)
	_ = a.req.URL.Query().Get("closure")
	queue := make(chan string, 1)
	queue <- r.URL.String()
	b := &fromChannel{}
	b.req, _ = http.NewRequest("GET", <-queue, nil)
	_ = b.req.URL.Query().Get("channel")
	w.WriteHeader(204)
}

func Logged(w http.ResponseWriter, r *http.Request) {
	out := build()
	log.Printf("sending %v", out)
	_, _ = http.DefaultClient.Do(out)
	_ = out.URL.Query().Get("logged")
	w.WriteHeader(204)
}
