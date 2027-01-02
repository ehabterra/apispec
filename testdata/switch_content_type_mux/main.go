// Package main sets the Content-Type in the arms of a switch and then writes a
// status: the types go out under that status, and under no other (issue #1323).
package main

import (
	"net/http"

	"github.com/gorilla/mux"
)

func send(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Query().Get("f") {
	case "csv":
		w.Header().Set("Content-Type", "text/csv")
	default:
		w.Header().Set("Content-Type", "application/xml")
	}
	w.WriteHeader(http.StatusCreated)
	w.Write([]byte("x"))
}

func main() {
	router := mux.NewRouter()
	router.HandleFunc("/status", send).Methods("GET")
	http.ListenAndServe(":8080", router)
}
