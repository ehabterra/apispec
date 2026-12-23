package main

import (
	"encoding/json"
	"net/http"
	"net/netip"
	"strconv"

	"example.com/map_key_types/ids"
)

type Name string

type Number int64

// Serial is named after another named type.
type Serial Number

// Point is a struct that writes itself as text, so it can be a key.
type Point struct{ X, Y int }

func (p Point) MarshalText() ([]byte, error) {
	return []byte(strconv.Itoa(p.X) + "," + strconv.Itoa(p.Y)), nil
}

// Spot is defined over Point, so it has none of its methods.
type Spot Point

// Mark is another name for Point, methods included.
type Mark = Point

type Item struct {
	Title string `json:"title"`
}

// Maps has one map per kind of key (issue #978). encoding/json writes each as
// an object with string keys.
type Maps struct {
	ByString map[string]string         `json:"byString"`
	ByInt    map[int]string            `json:"byInt"`
	ByUint   map[uint8]int             `json:"byUint"`
	ByName   map[Name]string           `json:"byName"`
	ByNumber map[Number]Item           `json:"byNumber"`
	BySerial map[Serial]string         `json:"bySerial"`
	ByPoint  map[Point]string          `json:"byPoint"`
	ByMark   map[Mark]string           `json:"byMark"`
	ByRegion map[ids.Region]Item       `json:"byRegion"`
	BySlot   map[ids.Slot]string       `json:"bySlot"`
	ByAddr   map[netip.Addr]string     `json:"byAddr"`
	Lists    map[int][]Item            `json:"lists"`
	Nested   map[int]map[Name][]string `json:"nested"`
}

// Refused has keys encoding/json cannot write.
type Refused struct {
	ByFloat map[float64]string `json:"byFloat"`
	ByItem  map[Item]string    `json:"byItem"`
	BySpot  map[Spot]string    `json:"bySpot"`
}

func maps(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Maps{})
}

func refused(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Refused{})
}

func counts(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(map[int]Item{1: {Title: "one"}})
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /maps", maps)
	mux.HandleFunc("GET /refused", refused)
	mux.HandleFunc("GET /counts", counts)
	_ = http.ListenAndServe(":8080", mux)
}
