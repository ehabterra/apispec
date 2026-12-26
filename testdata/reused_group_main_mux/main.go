// Package main reassigns a group variable inside the branches of main, the
// entry function, which nothing calls (#1116, #1117). The prefixes of the arms
// are alternatives and are never put together in one path: a write is a group of
// its own, whichever function holds it.
package main

import (
	"net/http"
	"os"

	"github.com/gorilla/mux"
)

func h(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("ok")) }

func main() {
	r := mux.NewRouter()
	on := os.Getenv("A") != ""
	two := os.Getenv("B") != ""

	// if / else: each arm is a group of its own.
	g := r.PathPrefix("/ie").Subrouter()
	if on {
		g = g.PathPrefix("/v2").Subrouter()
	} else {
		g = g.PathPrefix("/v1").Subrouter()
	}
	g.HandleFunc("/x", h)

	// else-if chain with a final else.
	e := r.PathPrefix("/ei").Subrouter()
	if on {
		e = e.PathPrefix("/1").Subrouter()
	} else if two {
		e = e.PathPrefix("/2").Subrouter()
	} else {
		e = e.PathPrefix("/3").Subrouter()
	}
	e.HandleFunc("/x", h)

	// switch with a default.
	s := r.PathPrefix("/sw").Subrouter()
	switch os.Getenv("M") {
	case "1":
		s = s.PathPrefix("/one").Subrouter()
	default:
		s = s.PathPrefix("/def").Subrouter()
	}
	s.HandleFunc("/x", h)

	// A plain if: the group made from the old one is documented, the old one is
	// not yet (#1112); no path may be invented.
	p := r.PathPrefix("/pi").Subrouter()
	if on {
		p = p.PathPrefix("/admin").Subrouter()
	}
	p.HandleFunc("/x", h)

	// An arm that returns leaves the other as the only way on.
	q := r.PathPrefix("/ret").Subrouter()
	if two {
		return
	} else {
		q = q.PathPrefix("/1").Subrouter()
	}
	q.HandleFunc("/x", h)

	// Two blocks that each declare a variable of the same name (#1117).
	{
		b := r.PathPrefix("/b1").Subrouter()
		if on {
			b = b.PathPrefix("/a").Subrouter()
		} else {
			b = b.PathPrefix("/b").Subrouter()
		}
		b.HandleFunc("/x", h)
	}
	{
		b := r.PathPrefix("/b2").Subrouter()
		if on {
			b = b.PathPrefix("/c").Subrouter()
		} else {
			b = b.PathPrefix("/d").Subrouter()
		}
		b.HandleFunc("/y", h)
	}
	// The same two blocks with a plain if each.
	{
		b := r.PathPrefix("/b3").Subrouter()
		if on {
			b = b.PathPrefix("/admin").Subrouter()
		}
		b.HandleFunc("/x", h)
	}
	{
		b := r.PathPrefix("/b4").Subrouter()
		if on {
			b = b.PathPrefix("/staff").Subrouter()
		}
		b.HandleFunc("/y", h)
	}

	_ = http.ListenAndServe(":8080", r)
}
