package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"
)

func h(w http.ResponseWriter, r *http.Request) {}
func auth(n http.Handler) http.Handler         { return n }

type plugin struct {
	register func(chi.Router)
	paths    []string
}

var env = os.Getenv("BASE")

func load() []plugin { return nil }

func fail(msg string) { log.Fatal(msg) }

func main() {
	r := chi.NewRouter()
	r.Get("/join/"+strings.Join(os.Args, "-"), h)
	r.Get(fmt.Sprintf(env, 1), h)
	r.Get(fmt.Sprintf("/w/%05d/%s", 3), h)
	r.Get("/up/"+strings.ToUpper(env), h)
	r.Get("/rep/"+strings.ReplaceAll(env, "a", "b"), h)
	for _, p := range strings.Split(env, ",") {
		r.Get("/split/"+p, h)
	}
	for _, p := range strings.SplitN("a,b,c", ",", len(os.Args)) {
		r.Get("/splitn/"+p, h)
	}
	if strings.HasPrefix(env, "/v") {
		r.With(auth).Get("/maybe", h)
	} else {
		r.Get("/maybe", h)
	}
	if strings.ToLower(env) == "x" {
		r.Use(auth)
	}
	r.Get("/after", h)
	for _, p := range os.Args {
		r.Get("/arg/"+p[1:], h)
	}
	for p := range slices.Values(os.Args) {
		r.Get("/val/"+p, h)
	}
	plug := load()
	for _, p := range plug {
		r.Route("/plugin", p.register)
	}
	var f func(chi.Router)
	if len(os.Args) > 9 {
		f = func(r chi.Router) { r.Get("/f", h) }
	}
	if f != nil {
		r.Group(f)
	}
	if env == "" {
		fail("no base")
	}
	r.Get("/end", h)
	http.ListenAndServe(":0", r)
}
