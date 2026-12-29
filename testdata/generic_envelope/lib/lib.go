// Package lib holds handler factories declared away from the routes: each puts
// its value in a generic envelope from a third package.
package lib

import (
	"encoding/json"
	"net/http"

	"github.com/ehabterra/apispec/testdata/generic_envelope/dto"
)

func Envelope[T any](f func() T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(dto.Env[T]{Data: f()})
	}
}

// Local writes the envelope to a variable first, and reads one from the request.
func Local[T any](f func() T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in dto.Env[T]
		_ = json.NewDecoder(r.Body).Decode(&in)
		e := dto.Env[T]{Data: f()}
		_ = json.NewEncoder(w).Encode(e)
	}
}

// Real and Own have a parameter called User: Real names the type dto.User,
// which the parameter does not replace, and Own names the parameter.
func Real[User any](f func() User) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(dto.Env[dto.User]{})
	}
}

func Own[User any](f func() User) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(dto.Env[User]{})
	}
}

// Srv is a generic type: the receiver fills its methods' parameters.
type Srv[T any] struct{ F func() T }

func (s *Srv[T]) Get(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(dto.Env[T]{Data: s.F()})
}

func Deep[T any](f func() T) http.HandlerFunc {
	return wrap(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(dto.Env[T]{Data: f()})
	})
}

func wrap(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { h(w, r) }
}

// Lit writes it from a literal inside the handler's literal.
func Lit[T any](f func() T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		func() {
			_ = json.NewEncoder(w).Encode(dto.Env[T]{Data: f()})
		}()
	}
}
