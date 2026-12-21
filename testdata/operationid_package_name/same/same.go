package same

import "net/http"

// Plain is in a package whose name equals its directory.
func Plain(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
}

// H is a handler type with a method handler.
type H struct{}

func (h *H) List(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
}

// Value is a package-level handler value.
var Value = http.HandlerFunc(Plain)
