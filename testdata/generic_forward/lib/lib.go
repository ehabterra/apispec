// Package lib holds generic helpers a route reaches from another package.
package lib

import (
	"encoding/json"
	"net/http"
)

func Dec[T any](r *http.Request) (v T) { json.NewDecoder(r.Body).Decode(&v); return }

// Body passes its own parameter to another helper of the same package.
func Body[T any](r *http.Request) T { return Dec[T](r) }
