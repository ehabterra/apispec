package main

import (
	"net/http"

	"example.com/opid/go-widgets"
	w "example.com/opid/go-widgets"
	"example.com/opid/same"
	uipkg "example.com/opid/ui"
)

func main() {
	mux := http.NewServeMux()
	h := &uipkg.H{}
	mux.Handle("GET /ui", uipkg.Handler)
	mux.HandleFunc("GET /fn", uipkg.Fn)
	mux.HandleFunc("GET /thing", uipkg.Get)
	mux.HandleFunc("GET /list", h.List)
	mux.HandleFunc("GET /same", same.Plain)
	sh := &same.H{}
	mux.HandleFunc("GET /same-list", sh.List)
	mux.Handle("GET /same-value", same.Value)
	mux.HandleFunc("GET /unaliased", widgets.Show)
	mux.HandleFunc("GET /aliased", w.Other)
	_ = http.ListenAndServe(":8080", mux)
}
