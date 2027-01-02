// Package main sends its responses through a builder (issue #1297): the status
// is a field that the constructor sets, the chain may replace, and the last
// method reads.
package main

import (
	"net/http"

	"github.com/ehabterra/apispec/testdata/builder_status/resp"
)

func fromConstructor(w http.ResponseWriter, r *http.Request) {
	resp.New(w, r).Write()
}

func replacedOnce(w http.ResponseWriter, r *http.Request) {
	resp.New(w, r).WithStatus(http.StatusCreated).WithHeader("X-A", "1").Write()
}

func replacedTwice(w http.ResponseWriter, r *http.Request) {
	resp.New(w, r).WithStatus(http.StatusCreated).WithStatus(http.StatusAccepted).Write()
}

func splitOverVariable(w http.ResponseWriter, r *http.Request) {
	b := resp.New(w, r).WithStatus(http.StatusAccepted)
	b.WithHeader("X-A", "1")
	b.Write()
}

func replacedOnVariable(w http.ResponseWriter, r *http.Request) {
	b := resp.New(w, r)
	b = b.WithStatus(http.StatusCreated)
	b.WithStatus(http.StatusNonAuthoritativeInfo)
	b.Write()
}

func twoChains(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("id") == "" {
		resp.New(w, r).WithStatus(http.StatusBadRequest).Write()
		return
	}
	resp.New(w, r).WithStatus(http.StatusCreated).Write()
}

func statusParameter(w http.ResponseWriter, r *http.Request) {
	resp.Fail(w, r, http.StatusConflict)
}

func helperElsewhere(w http.ResponseWriter, r *http.Request) {
	resp.Text(w, r, "ok")
}

func helperNoContent(w http.ResponseWriter, r *http.Request) {
	resp.NoContent(w, r)
}

func cached(w http.ResponseWriter, r *http.Request) {
	resp.New(w, r).Cached("v1", func(b *resp.Builder) {
		b.WithHeader("X-A", "1")
		b.Write()
	})
}

// What is not clear stays `default`.

func inBranch(w http.ResponseWriter, r *http.Request) {
	b := resp.New(w, r)
	if r.URL.Query().Get("new") != "" {
		b.WithStatus(http.StatusCreated)
	}
	b.Write()
}

func inLoop(w http.ResponseWriter, r *http.Request) {
	b := resp.New(w, r)
	for range r.URL.Query() {
		b.Write()
		b.WithStatus(http.StatusAccepted)
	}
}

func fromVariable(w http.ResponseWriter, r *http.Request) {
	code := http.StatusCreated
	if r.URL.Query().Get("x") != "" {
		code = len(r.URL.Path)
	}
	resp.New(w, r).WithStatus(code).Write()
}

func handedAway(w http.ResponseWriter, r *http.Request) {
	b := resp.New(w, r)
	adjust(b)
	b.Write()
}

func adjust(b *resp.Builder) { b.WithStatus(http.StatusTeapot) }

// A builder that never writes sends nothing.
func neverWrites(w http.ResponseWriter, r *http.Request) {
	resp.New(w, r).WithStatus(http.StatusCreated).WithHeader("X-A", "1")
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /constructor", fromConstructor)
	mux.HandleFunc("GET /once", replacedOnce)
	mux.HandleFunc("GET /twice", replacedTwice)
	mux.HandleFunc("GET /split", splitOverVariable)
	mux.HandleFunc("GET /variable", replacedOnVariable)
	mux.HandleFunc("GET /two", twoChains)
	mux.HandleFunc("GET /parameter", statusParameter)
	mux.HandleFunc("GET /text", helperElsewhere)
	mux.HandleFunc("GET /nocontent", helperNoContent)
	mux.HandleFunc("GET /cached", cached)
	mux.HandleFunc("GET /branch", inBranch)
	mux.HandleFunc("GET /loop", inLoop)
	mux.HandleFunc("GET /unclear", fromVariable)
	mux.HandleFunc("GET /handed", handedAway)
	mux.HandleFunc("GET /never", neverWrites)
	http.ListenAndServe(":8080", mux)
}
