// Package main is the fixture for issue #829: a body written without
// WriteHeader goes out as the implicit 200, and a 200 the handler states on
// another branch has to compose with it rather than drop one of the two.
package main

import (
	"encoding/json"
	"net/http"
)

type Article struct {
	Title string `json:"title"`
}

type ErrorResp struct {
	Message string `json:"message"`
}

type cached struct {
	Status int
	Body   Article
}

var cache = map[string]cached{}

// cachedFirst writes a status nothing can read on a branch that returns. That
// write decides only its own branch's body: the two below it are implicit 200s,
// and like the two in twoImplicit they do not compose with each other.
func cachedFirst(w http.ResponseWriter, r *http.Request) {
	if res, ok := cache[r.URL.Path]; ok {
		w.WriteHeader(res.Status)
		json.NewEncoder(w).Encode(res.Body)
		return
	}
	if r.URL.Query().Get("e") != "" {
		json.NewEncoder(w).Encode(ErrorResp{})
		return
	}
	json.NewEncoder(w).Encode(Article{})
}

// cachedLast is cachedFirst with the unread write's branch moved below the
// implicit one.
func cachedLast(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("e") != "" {
		json.NewEncoder(w).Encode(ErrorResp{})
		return
	}
	if res, ok := cache[r.URL.Path]; ok {
		w.WriteHeader(res.Status)
		json.NewEncoder(w).Encode(res.Body)
		return
	}
	json.NewEncoder(w).Encode(Article{})
}

// twoImplicit states no status anywhere: two bodies that merely defaulted to
// 200 are no evidence that one status carries both (issue #369).
func twoImplicit(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("e") != "" {
		json.NewEncoder(w).Encode(ErrorResp{})
		return
	}
	json.NewEncoder(w).Encode(Article{})
}

// statedFirst states 200 on one branch and leaves it implicit on the other:
// the handler said 200 carries ErrorResp, and Article goes out under it too.
func statedFirst(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("e") != "" {
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(ErrorResp{})
		return
	}
	json.NewEncoder(w).Encode(Article{})
}

// statedLast is statedFirst with the branches swapped.
func statedLast(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("e") == "" {
		json.NewEncoder(w).Encode(Article{})
		return
	}
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(ErrorResp{})
}

type Page struct {
	Items []Article `json:"items"`
}

// implicitPairFirst has two implicit branches above a stated 200 tail. The
// stated tail is evidence for both of them, so all three go out under 200
// exactly as in statedTailFirst, whatever order the branches are written in.
func implicitPairFirst(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("e") != "" {
		json.NewEncoder(w).Encode(ErrorResp{})
		return
	}
	if r.URL.Query().Get("p") != "" {
		json.NewEncoder(w).Encode(Page{})
		return
	}
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(Article{})
}

// statedTailFirst is implicitPairFirst with the stated branch moved first.
func statedTailFirst(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("a") != "" {
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(Article{})
		return
	}
	if r.URL.Query().Get("e") != "" {
		json.NewEncoder(w).Encode(ErrorResp{})
		return
	}
	json.NewEncoder(w).Encode(Page{})
}

// bothStated states 200 on both branches: they composed before #829 too.
func bothStated(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("e") != "" {
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(ErrorResp{})
		return
	}
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(Article{})
}

// earlyExit is the ordinary error guard: the 400 is its own response, and
// the success body keeps the implicit 200 alone.
func earlyExit(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("e") != "" {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(ErrorResp{})
		return
	}
	json.NewEncoder(w).Encode(Article{})
}

// created states 201, not 200: nothing composes across two statuses.
func created(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("new") != "" {
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(Article{})
		return
	}
	json.NewEncoder(w).Encode(ErrorResp{})
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /cached-first", cachedFirst)
	mux.HandleFunc("GET /cached-last", cachedLast)
	mux.HandleFunc("GET /implicit", twoImplicit)
	mux.HandleFunc("GET /stated-first", statedFirst)
	mux.HandleFunc("GET /stated-last", statedLast)
	mux.HandleFunc("GET /implicit-pair-first", implicitPairFirst)
	mux.HandleFunc("GET /stated-tail-first", statedTailFirst)
	mux.HandleFunc("GET /both-stated", bothStated)
	mux.HandleFunc("GET /early-exit", earlyExit)
	mux.HandleFunc("GET /created", created)
	http.ListenAndServe(":8080", mux)
}
