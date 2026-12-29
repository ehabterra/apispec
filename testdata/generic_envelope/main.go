// Command generic_envelope exercises generic handler factories that put their
// value in a generic envelope, `Env[T]{Data: v}` (issue #1192).
package main

import (
	"encoding/json"
	"net/http"

	"github.com/ehabterra/apispec/testdata/generic_envelope/dto"
	"github.com/ehabterra/apispec/testdata/generic_envelope/lib"
)

func getUser() dto.User    { return dto.User{} }
func getUsers() []dto.User { return nil }
func getOrder() dto.Order  { return dto.Order{} }
func getName() string      { return "" }

func envelope[T any](f func() T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(dto.Env[T]{Data: f()})
	}
}

func pointer[T any](f func() T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(&dto.Env[T]{Data: f()})
	}
}

func local[T any](f func() T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		e := dto.Env[T]{Data: f()}
		_ = json.NewEncoder(w).Encode(e)
	}
}

func nested[T any](f func() T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(dto.Env[dto.Page[T]]{})
	}
}

func slice[T any](f func() T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode([]dto.Env[T]{})
	}
}

func sliceArg[T any](f func() T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(dto.Env[[]T]{})
	}
}

func swap[A, B any](a func() A, b func() B) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(dto.Pair[B, A]{})
	}
}

// fixed names a declared type, whatever its parameter is given.
func fixed[T any](f func() T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(dto.Env[dto.Order]{})
	}
}

func request[T any](f func() T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in dto.Env[T]
		_ = json.NewDecoder(r.Body).Decode(&in)
		w.WriteHeader(http.StatusNoContent)
	}
}

func respond[T any](w http.ResponseWriter, v T) {
	_ = json.NewEncoder(w).Encode(dto.Env[T]{Data: v})
}

// inner has no parameters; shadow's, called User, is not visible in it.
func inner(w http.ResponseWriter) {
	_ = json.NewEncoder(w).Encode(dto.Env[dto.User]{})
}

func shadow[User any](f func() User) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { inner(w) }
}

func keyed[K comparable, T any](k func() K, f func() T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(dto.Env[map[K]T]{})
	}
}

type Account struct {
	Owner string `json:"owner"`
}

func account() dto.Env[Account] { return dto.Env[Account]{} }

// returned encodes what account returns: its Account is the declared type,
// although the parameter here is called Account too.
func returned[Account any](f func() Account) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(account())
	}
}

func run[T any](f func()) { f() }

// between calls a generic helper, whose own T is Order, around the write.
func between[T any](f func() T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		run[dto.Order](func() {
			_ = json.NewEncoder(w).Encode(dto.Env[T]{Data: f()})
		})
	}
}

func main() {
	http.HandleFunc("GET /env/user", envelope(getUser))
	http.HandleFunc("GET /env/order", envelope(getOrder))
	http.HandleFunc("GET /env/users", envelope(getUsers))
	http.HandleFunc("GET /pointer", pointer(getUser))
	http.HandleFunc("GET /local", local(getUser))
	http.HandleFunc("GET /nested", nested(getUser))
	http.HandleFunc("GET /slice", slice(getUser))
	http.HandleFunc("GET /slicearg", sliceArg(getOrder))
	http.HandleFunc("GET /swap", swap(getUser, getOrder))
	http.HandleFunc("GET /fixed", fixed(getUser))
	http.HandleFunc("POST /request", request(getUser))
	http.HandleFunc("GET /helper", func(w http.ResponseWriter, r *http.Request) { respond(w, dto.User{}) })
	http.HandleFunc("GET /shadow", shadow(getOrder))
	http.HandleFunc("GET /between", between(getUser))
	http.HandleFunc("GET /keyed", keyed(getName, getUser))
	http.HandleFunc("GET /returned", returned(getOrder))

	// The variable breaks the way back to the factory's type arguments.
	stored := envelope(getUser)
	http.HandleFunc("GET /stored", stored)

	http.HandleFunc("GET /lib/user", lib.Envelope(getUser))
	http.HandleFunc("GET /lib/order", lib.Envelope(getOrder))
	http.HandleFunc("GET /lib/string", lib.Envelope(getName))
	http.HandleFunc("GET /lib/any", lib.Envelope(func() any { return nil }))
	http.HandleFunc("POST /lib/local", lib.Local(getUser))
	http.HandleFunc("GET /lib/real", lib.Real(getOrder))
	http.HandleFunc("GET /lib/own", lib.Own(getOrder))
	s := &lib.Srv[dto.Order]{F: getOrder}
	http.HandleFunc("GET /lib/method", s.Get)
	http.HandleFunc("GET /lib/deep", lib.Deep(getUser))
	http.HandleFunc("GET /lib/literal", lib.Lit(getUser))

	_ = http.ListenAndServe(":8080", nil)
}
