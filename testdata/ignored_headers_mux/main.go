// Package main reads headers a proxy sets, through a helper shared by several
// handlers (the shape of gitea's getRequestScheme), beside headers that are the
// API's own. The proxy ones are left out of the parameters by default
// (framework.ignoredHeaders); the rest are documented.
package main

import (
	"net/http"

	"github.com/gorilla/mux"
)

// requestScheme is read by every handler that builds an absolute URL.
func requestScheme(c *http.Request) string {
	if proto := c.Header.Get("X-Forwarded-Proto"); proto != "" {
		return proto
	}
	if ssl := c.Header.Get("X-Forwarded-Ssl"); ssl == "on" {
		return "https"
	}
	if s := c.Header.Get("x-url-scheme"); s != "" {
		return s
	}
	if c.Header.Get("Front-End-Https") == "on" {
		return "https"
	}
	return "http"
}

func self(w http.ResponseWriter, c *http.Request) {
	_ = requestScheme(c)
	_ = c.Header.Get("X-Real-IP")
	_ = c.Header.Get("X-Request-Id")
	_ = c.Header.Get("X-Tenant-Trace")
	_, _ = w.Write([]byte("ok"))
}

func plain(w http.ResponseWriter, c *http.Request) {
	_ = c.Header.Get("X-Request-Id")
	_, _ = w.Write([]byte("ok"))
}

func main() {
	r := mux.NewRouter()
	r.HandleFunc("/self", self).Methods("GET")
	r.HandleFunc("/plain", plain).Methods("GET")
	_ = http.ListenAndServe(":8080", r)
}
