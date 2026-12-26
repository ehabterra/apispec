package bound

import "net/http"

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
