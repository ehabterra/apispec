// Fixture for issue #947: with schema.nullableWhenNil on, null is written the
// way the target OpenAPI version writes it (`type: "null"` in 3.1, `nullable`
// in 3.0), and a body is widened only where the encoder writes a nil value as
// null. encoding/xml writes nothing for one.
package main

import (
	"encoding/json"
	"encoding/xml"
	"net/http"
	"strconv"
)

type State string

const (
	StateOn  State = "on"
	StateOff State = "off"
)

type Item struct {
	Name string `json:"name" xml:"name"`
}

type Post struct {
	Author *string  `json:"author"`
	Tags   []string `json:"tags"`
	Item   *Item    `json:"item"`
	State  *State   `json:"state"`
	Extra  any      `json:"extra"`
	Title  string   `json:"title"`
	// Links by name.
	Links map[string]*Item `json:"links"`
}

func getPost(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Post{})
}

func listTags(w http.ResponseWriter, r *http.Request) {
	var tags []string
	_ = json.NewEncoder(w).Encode(tags)
}

func getItem(w http.ResponseWriter, r *http.Request) {
	var item *Item
	_ = json.NewEncoder(w).Encode(item)
}

func getNil(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(nil)
}

func listXML(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/xml")
	var items []Item
	_ = xml.NewEncoder(w).Encode(items)
}

// Through a helper, whose parameter is followed to the handler's variable.
func writeXML(w http.ResponseWriter, v any) {
	_ = xml.NewEncoder(w).Encode(v)
}

func listXMLViaHelper(w http.ResponseWriter, r *http.Request) {
	var items []Item
	writeXML(w, items)
}

// One status, two representations: only the JSON one can be null.
func negotiate(w http.ResponseWriter, r *http.Request) {
	var items []Item
	if r.Header.Get("Accept") == "application/xml" {
		_ = xml.NewEncoder(w).Encode(items)
		return
	}
	_ = json.NewEncoder(w).Encode(items)
}

// The same under a status that cannot be read: one representation is kept, and
// it must not take the null of the other.
func negotiateUnknownStatus(w http.ResponseWriter, r *http.Request) {
	code, _ := strconv.Atoi(r.URL.Query().Get("code"))
	w.WriteHeader(code)
	var items []Item
	if r.Header.Get("Accept") == "application/xml" {
		_ = xml.NewEncoder(w).Encode(items)
		return
	}
	_ = json.NewEncoder(w).Encode(items)
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /post", getPost)
	mux.HandleFunc("GET /tags", listTags)
	mux.HandleFunc("GET /item", getItem)
	mux.HandleFunc("GET /nil", getNil)
	mux.HandleFunc("GET /xml", listXML)
	mux.HandleFunc("GET /xml-helper", listXMLViaHelper)
	mux.HandleFunc("GET /negotiate", negotiate)
	mux.HandleFunc("GET /negotiate-unknown", negotiateUnknownStatus)
	_ = http.ListenAndServe(":8080", mux)
}
