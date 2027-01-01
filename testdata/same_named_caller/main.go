package main

import (
	"net/http"

	"samenamedcaller/billing"
	"samenamedcaller/users"
)

func main() {
	h := &users.Handler{}
	http.HandleFunc("GET /billing", billing.List)
	http.HandleFunc("GET /billing/export", billing.Export)
	http.HandleFunc("GET /users", h.List)
	http.HandleFunc("GET /users/export", h.Export())
	_ = http.ListenAndServe(":0", nil)
}
