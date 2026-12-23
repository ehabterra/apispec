package main

import (
	"encoding/json"
	"net/http"
)

// Limits puts validator limits on lists and maps (issue #973). `gte`/`lte`
// count the elements there, as `min`/`max` do, and a map's limits are
// `minProperties`/`maxProperties`.
type Limits struct {
	Tags   []string            `json:"tags" validate:"gte=1,lte=5"`
	Empty  []string            `json:"empty" validate:"gte=0,lte=0"`
	Nested [][]string          `json:"nested" validate:"dive,gte=1,lte=2"`
	Labels map[string]string   `json:"labels" validate:"min=1,max=5"`
	Fixed  map[string]int      `json:"fixed" validate:"len=3"`
	Groups map[string][]string `json:"groups" validate:"gte=0,lte=4"`
	Any    map[string]any      `json:"any" validate:"max=0"`

	Pair     [2]string `json:"pair" validate:"gte=1,lte=5"`
	Negative []string  `json:"negative" validate:"gte=-1,lte=5"`

	FreeList []string          `json:"freeList" validate:"required"`
	FreeMap  map[string]string `json:"freeMap" validate:"required"`
	Age      int               `json:"age" validate:"gte=1,lte=5"`
	Name     string            `json:"name" validate:"gte=1,lte=5"`
}

func create(w http.ResponseWriter, r *http.Request) {
	var l Limits
	_ = json.NewDecoder(r.Body).Decode(&l)
	_ = json.NewEncoder(w).Encode(l)
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /limits", create)
	_ = http.ListenAndServe(":8080", mux)
}
