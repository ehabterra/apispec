package main

import (
	"net/http"
)

func earlyReturn(w http.ResponseWriter, r *http.Request) {
	var out = []byte("x")
	if r.URL.Query().Get("debug") != "" {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(out)
		return
	}
	w.Header().Set("Content-Type", "application/xml")
	_, _ = w.Write(out)
}

func conditions(w http.ResponseWriter, r *http.Request) {
	var out = []byte("x")
	if r.URL.Query().Get("debug") != "" {
		w.Header().Set("Content-Type", "application/json")
	}
	if r.FormValue("f") == "x" {
		w.Header().Set("Content-Type", "application/xml")
	}
	_, _ = w.Write(out)
}

func conditionsLiteral(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("debug") != "" {
		w.Header().Set("Content-Type", "application/json")
	}
	if r.FormValue("f") == "x" {
		w.Header().Set("Content-Type", "application/xml")
	}
	_, _ = w.Write([]byte("x"))
}

func statusArms(w http.ResponseWriter, r *http.Request) {
	var out = []byte("x")
	if r.URL.Query().Get("debug") != "" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(202)
	} else {
		w.Header().Set("Content-Type", "application/xml")
		w.WriteHeader(201)
	}
	_, _ = w.Write(out)
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /early-return", earlyReturn)
	mux.HandleFunc("GET /conditions", conditions)
	mux.HandleFunc("GET /conditions-literal", conditionsLiteral)
	mux.HandleFunc("GET /status-arms", statusArms)
	_ = http.ListenAndServe(":8080", mux)
}
