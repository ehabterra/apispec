package main

import (
	"encoding/json"
	"net/http"
)

type Labels map[string]string

type Item struct {
	Title string `json:"title"`
}

// Rules puts validator rules on the values of maps (issue #979): those after
// `dive`, except the ones between `keys` and `endkeys`, which are the keys'.
type Rules struct {
	List   []string                     `json:"list" validate:"dive,max=5"`
	Map    map[string]string            `json:"map" validate:"dive,max=5"`
	Both   map[string]string            `json:"both" validate:"max=3,dive,email"`
	Keys   map[string]string            `json:"keys" validate:"dive,keys,max=2,endkeys,max=5"`
	OnlyK  map[string]string            `json:"onlyKeys" validate:"min=1,dive,keys,max=2,endkeys"`
	Lists  map[string][]string          `json:"lists" validate:"max=4,dive,min=1,max=2,dive,min=3"`
	Deep   map[string]map[string]string `json:"deep" validate:"dive,keys,max=1,endkeys,max=2,dive,keys,max=3,endkeys,max=4"`
	Scores map[string]int               `json:"scores" validate:"dive,min=0,max=10"`
	Choice map[string]string            `json:"choice" validate:"dive,oneof=on off"`
	Named  Labels                       `json:"named" validate:"max=6,dive,max=7"`
	Items  map[string]Item              `json:"items" validate:"dive,required"`

	Free      map[string]string `json:"free"`
	FreeNamed Labels            `json:"freeNamed"`
}

func create(w http.ResponseWriter, r *http.Request) {
	var rules Rules
	_ = json.NewDecoder(r.Body).Decode(&rules)
	_ = json.NewEncoder(w).Encode(rules)
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /rules", create)
	_ = http.ListenAndServe(":8080", mux)
}
