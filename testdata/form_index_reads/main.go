package main

import (
	"net/http"
	"net/url"
	"strings"
)

const tagKey = "tag"

type server struct{}

type filter struct {
	Form map[string][]string
}

func values(r *http.Request, k string) []string {
	if r.Form == nil {
		_ = r.ParseMultipartForm(1 << 20)
	}
	if v, ok := r.Form[k]; ok {
		return v
	}
	return nil
}

func list(w http.ResponseWriter, r *http.Request) {
	_ = values(r, "status")
	w.WriteHeader(204)
}

func twice(w http.ResponseWriter, r *http.Request) {
	_ = values(r, "first")
	_ = values(r, tagKey)
	w.WriteHeader(204)
}

func inline(w http.ResponseWriter, r *http.Request) {
	_ = r.URL.Query()["label"]
	_ = r.Form["state"][0]
	for range r.PostForm[tagKey] {
	}
}

func submit(w http.ResponseWriter, r *http.Request) {
	_, _ = r.PostForm["ids"]
	_ = r.URL.Query()["page"]
	w.WriteHeader(204)
}

func (s *server) queried(r *http.Request, k string) []string {
	return r.URL.Query()[k]
}

func (s *server) direct(w http.ResponseWriter, r *http.Request) {
	_ = r.URL.Query()["direct"]
	w.WriteHeader(204)
}

func (s *server) method(w http.ResponseWriter, r *http.Request) {
	_ = s.queried(r, "owner")
	w.WriteHeader(204)
}

func accessorFirst(w http.ResponseWriter, r *http.Request) {
	_ = r.URL.Query().Get("q")
	_ = r.FormValue("sort")
	_ = r.URL.Query()["q"]
	_ = r.Form["sort"]
}

func indexFirst(w http.ResponseWriter, r *http.Request) {
	_ = r.URL.Query()["q"]
	_ = r.Form["sort"]
	_ = r.URL.Query().Get("q")
	_ = r.FormValue("sort")
}

func put(r *http.Request, k, v string) {
	r.Form[k] = []string{v}
}

func lowered(r *http.Request, k string) []string {
	k = strings.ToLower(k)
	return r.Form[k]
}

func writes(w http.ResponseWriter, r *http.Request) {
	r.Form["written"] = []string{"1"}
	_ = r.Form["written"]
	r.PostForm["appended"] = append(r.PostForm["appended"], "1")
	delete(r.Form, "deleted")
	if len(r.Form["counted"]) > 0 {
		w.WriteHeader(204)
	}
	put(r, "stored", "1")
}

var mutableKey = "mutable"

func unknown(w http.ResponseWriter, r *http.Request) {
	localKey := "local"
	_ = values(r, mutableKey)
	_ = values(r, localKey)
	_ = r.URL.Query()[mutableKey]
	_ = r.URL.Query()[localKey]
	_ = lowered(r, "Mixed")
	_ = values(r, r.Method)
	out, _ := http.NewRequest("GET", "http://example.com", nil)
	_ = out.Form["outbound"]
	local := url.Values{}
	_ = local["local"]
	q := r.URL.Query()
	_ = q["aliased"]
	f := filter{}
	_ = f.Form["own"]
}

func wrapped() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_ = r.URL.Query()["closure"]
	}
}

func main() {
	s := &server{}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /list", list)
	mux.HandleFunc("GET /twice", twice)
	mux.HandleFunc("GET /inline", inline)
	mux.HandleFunc("POST /submit", submit)
	mux.HandleFunc("GET /method", s.method)
	mux.HandleFunc("GET /direct", s.direct)
	mux.HandleFunc("GET /accessor-first", accessorFirst)
	mux.HandleFunc("GET /index-first", indexFirst)
	mux.HandleFunc("GET /writes", writes)
	mux.HandleFunc("GET /unknown", unknown)
	mux.HandleFunc("GET /wrapped", wrapped())
	mux.HandleFunc("GET /literal", func(w http.ResponseWriter, r *http.Request) {
		_ = r.URL.Query()["literal"]
	})
	_ = http.ListenAndServe(":8080", mux)
}
