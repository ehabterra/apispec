package main

import (
	"net/http"
	"net/url"
)

// requestValues is a producer every handler below calls: the value it returns
// is handed to helpers by some routes and not by others.
func requestValues(r *http.Request) url.Values {
	v, _ := url.ParseQuery(r.URL.RawQuery)
	return v
}

// readVerbose reads a query parameter off the value it was handed.
func readVerbose(values url.Values, dst *bool) { *dst = values.Get("verbose") == "1" }

// readPage reads a query parameter; both of its routes call it.
func readPage(values url.Values) string { return values.Get("page") }

// forwardSort hands its value on to readSort: the read is two calls deep.
func forwardSort(values url.Values) string { return readSort(values) }

func readSort(values url.Values) string { return values.Get("sort") }

// listItems calls the producer and never the helper: no verbose.
func listItems(w http.ResponseWriter, r *http.Request) {
	v := requestValues(r)
	_, _ = w.Write([]byte(v.Encode()))
}

// getItem is the only route that calls readVerbose.
func getItem(w http.ResponseWriter, r *http.Request) {
	v := requestValues(r)
	var b bool
	readVerbose(v, &b)
	_, _ = w.Write([]byte(r.PathValue("id")))
}

// Both page routes call readPage: both document page.
func listPages(w http.ResponseWriter, r *http.Request) {
	v := requestValues(r)
	_, _ = w.Write([]byte(readPage(v)))
}

func getPage(w http.ResponseWriter, r *http.Request) {
	v := requestValues(r)
	_, _ = w.Write([]byte(readPage(v) + r.PathValue("id")))
}

// Only the sorted route forwards its value to readSort.
func listSorted(w http.ResponseWriter, r *http.Request) {
	v := requestValues(r)
	_, _ = w.Write([]byte(forwardSort(v)))
}

func listUnsorted(w http.ResponseWriter, r *http.Request) {
	v := requestValues(r)
	_, _ = w.Write([]byte(v.Encode()))
}

// readInline reads the value a call argument produced in place.
func readInline(values url.Values) string { return values.Get("inline") }

// Only /inline hands the producer's result straight to the helper.
func inlineItems(w http.ResponseWriter, r *http.Request) {
	_, _ = w.Write([]byte(readInline(requestValues(r))))
}

// A method handler is registered as a value too: nothing calls it.
type catalog struct{}

func readShow(values url.Values) string { return values.Get("show") }

func (catalog) show(w http.ResponseWriter, r *http.Request) {
	v := requestValues(r)
	_, _ = w.Write([]byte(readShow(v)))
}

func (catalog) index(w http.ResponseWriter, r *http.Request) {
	v := requestValues(r)
	_, _ = w.Write([]byte(v.Encode()))
}

// declarePDF sets the media type on the header map it was handed. /pdf hands
// it a variable holding the response's header (the #546 shape); /bytes writes
// raw bytes and declares nothing.
func declarePDF(h http.Header) { h.Set("Content-Type", "application/pdf") }

func pdf(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	declarePDF(h)
	_, _ = w.Write([]byte("%PDF"))
}

func rawBytes(w http.ResponseWriter, r *http.Request) {
	_, _ = w.Write([]byte("%PDF"))
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /items", listItems)
	mux.HandleFunc("GET /items/{id}", getItem)
	mux.HandleFunc("GET /pages", listPages)
	mux.HandleFunc("GET /pages/{id}", getPage)
	mux.HandleFunc("GET /sorted", listSorted)
	mux.HandleFunc("GET /unsorted", listUnsorted)
	mux.HandleFunc("GET /inline", inlineItems)
	c := catalog{}
	mux.HandleFunc("GET /catalog/{id}", c.show)
	mux.HandleFunc("GET /catalog", c.index)
	mux.HandleFunc("GET /pdf", pdf)
	mux.HandleFunc("GET /bytes", rawBytes)
	_ = http.ListenAndServe(":8080", mux)
}
