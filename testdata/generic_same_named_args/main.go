package main

import (
	"encoding/json"
	"net/http"

	"github.com/ehabterra/apispec/testdata/generic_same_named_args/alpha"
	"github.com/ehabterra/apispec/testdata/generic_same_named_args/beta"
	"github.com/ehabterra/apispec/testdata/generic_same_named_args/crud"
	"github.com/ehabterra/apispec/testdata/generic_same_named_args/solo"
	"github.com/ehabterra/apispec/testdata/generic_same_named_args/wire/v2"
)

type Wrapper struct {
	crud.Page[alpha.User]
	Other crud.Box[crud.Page[beta.User]]
}

func alphaPage(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(crud.Page[alpha.User]{})
}

func betaPage(w http.ResponseWriter, r *http.Request) {
	var page crud.Page[beta.User]
	json.NewEncoder(w).Encode(page)
}

func ownUser(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(crud.User{})
}

func ownPage(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(crud.Page[crud.User]{})
}

func orders(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(crud.Page[solo.Order]{})
}

func events(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(crud.Box[wire.Event]{})
}

func pair(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(crud.Pair[alpha.User, beta.User]{})
}

func nested(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(crud.Box[crud.Box[alpha.User]]{})
}

func slice(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(crud.Box[[]beta.User]{})
}

func dict(w http.ResponseWriter, r *http.Request) {
	var box crud.Box[map[string]beta.User]
	json.NewEncoder(w).Encode(box)
}

func wrapper(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(Wrapper{})
}

func main() {
	http.HandleFunc("GET /alpha", alphaPage)
	http.HandleFunc("GET /beta", betaPage)
	http.HandleFunc("GET /own-user", ownUser)
	http.HandleFunc("GET /own-page", ownPage)
	http.HandleFunc("GET /orders", orders)
	http.HandleFunc("GET /events", events)
	http.HandleFunc("GET /pair", pair)
	http.HandleFunc("GET /nested", nested)
	http.HandleFunc("GET /slice", slice)
	http.HandleFunc("GET /dict", dict)
	http.HandleFunc("GET /wrapper", wrapper)
	http.HandleFunc("POST /alpha-crud", crud.Crud[alpha.User]{}.Create)
	http.HandleFunc("POST /beta-crud", crud.Crud[beta.User]{}.Create)
	_ = http.ListenAndServe(":8080", nil)
}
