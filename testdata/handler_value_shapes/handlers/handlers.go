// Package handlers declares handler types in a second package, so a
// registration names them through a selector (handlers.Ping{}) rather than a
// bare identifier.
package handlers

import (
	"encoding/json"
	"net/http"
)

// Pong is the cross-package handlers' response body.
type Pong struct {
	Pong bool `json:"pong"`
}

// Ping serves through a value receiver: handlers.Ping{} is an http.Handler.
type Ping struct{}

// ServeHTTP answers a ping through a value receiver.
func (Ping) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Pong{Pong: true})
}

// PPing serves through a pointer receiver: only &handlers.PPing{} is an
// http.Handler.
type PPing struct{}

// ServeHTTP answers a ping through a pointer receiver.
func (*PPing) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Pong{Pong: true})
}
