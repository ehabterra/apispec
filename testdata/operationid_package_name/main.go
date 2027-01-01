package main

import (
	"encoding/json"
	"net/http"

	v1 "example.com/opid/api/v1"
	client "example.com/opid/cl/v3"
	"example.com/opid/go-widgets"
	w "example.com/opid/go-widgets"
	"example.com/opid/same"
	uipkg "example.com/opid/ui"
	opid "example.com/opid/v2"
)

func page(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(opid.Page[opid.Item]{})
}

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
	mux.HandleFunc("GET /v2-show", opid.Show)
	mux.HandleFunc("/v2-users", opid.Users)
	mux.HandleFunc("GET /v3-get", client.Get)
	mux.HandleFunc("GET /v1-list", v1.List)
	mux.HandleFunc("GET /v2-page", page)
	opid.Register(mux)
	_ = http.ListenAndServe(":8080", mux)
}
