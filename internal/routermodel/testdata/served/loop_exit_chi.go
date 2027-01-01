package main

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
)

func h(w http.ResponseWriter, r *http.Request) {}

func ret(list []string) string {
	for _, x := range list {
		if strings.HasPrefix(x, "/b") {
			return x
		}
	}
	return "/none"
}
func eq(list []string) string {
	for _, x := range list {
		if x == "/b2" {
			return x
		}
	}
	return "/none2"
}
func brk(list []string) (out string) {
	for _, x := range list {
		if strings.HasSuffix(x, "3") {
			out = x
			break
		}
	}
	return
}

func main() {
	r := chi.NewRouter()
	r.Get(ret([]string{"/a1", "/b1", "/c1"}), h)
	r.Get(eq([]string{"/a2", "/b2", "/c2"}), h)
	r.Get(brk([]string{"/a3", "/b3", "/c3"}), h)
	for _, x := range []string{"/p", "/q"} {
		if strings.HasPrefix(x, "/q") {
			r.Get(x, h)
		}
	}
	_ = chi.Walk(r, func(m, p string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		println("RT", m, p)
		return nil
	})
	http.ListenAndServe("256.0.0.1:0", r)
}
