package main

import (
	"encoding/json"
	"net/http"

	my "example.com/constpkg/myopid"
	"example.com/constpkg/status"
	nested "example.com/constpkg/status/codes"
	opid "example.com/constpkg/v2"
)

func create(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(opid.Created)
}

func accept(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(codes.Accepted)
}

func acceptNested(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(nested.Accepted)
}

func reset(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(my.Reset)
}

func traced(w http.ResponseWriter, r *http.Request) {
	_ = r.Header.Get(opid.TraceHeader)
	w.WriteHeader(http.StatusOK)
}

func configured(w http.ResponseWriter, r *http.Request) {
	_ = r.URL.Query().Get(opid.Config.Key)
	w.WriteHeader(http.StatusOK)
}

func replaced(w http.ResponseWriter, r *http.Request) {
	_ = r.URL.Query().Get(opid.Replaced.Key)
	w.WriteHeader(http.StatusOK)
}

func problem(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", opid.ProblemType)
	_ = json.NewEncoder(w).Encode("problem")
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /created", create)
	mux.HandleFunc("POST /accepted", accept)
	mux.HandleFunc("POST /accepted-nested", acceptNested)
	mux.HandleFunc("POST /reset", reset)
	mux.HandleFunc(opid.TraceRoute, traced)
	mux.HandleFunc("GET /configured", configured)
	mux.HandleFunc("GET /replaced", replaced)
	mux.HandleFunc("GET /problem", problem)
	_ = http.ListenAndServe(":8080", mux)
}
