package main

import (
	"encoding/json"
	"net/http"

	"github.com/ehabterra/apispec/testdata/generic_forward/lib"
)

type Item struct{ ID int }
type User struct{ Name string }
type Page[T any] struct{ Rows []T }

func dec[T any](r *http.Request) (v T) { json.NewDecoder(r.Body).Decode(&v); return }

// One hop, parameter named like the inner one, and another name.
func body[T any](r *http.Request) T      { return dec[T](r) }
func bodyU[U any](r *http.Request) U     { return dec[U](r) }
func bodyTwo[V any](r *http.Request) V   { return body[V](r) }  // two hops
func bodyThree[W any](r *http.Request) W { return bodyU[W](r) } // three hops

// Composed arguments.
func bodyList[T any](r *http.Request) []T         { return dec[[]T](r) }
func bodyPtr[T any](r *http.Request) *T           { return dec[*T](r) }
func bodyPage[T any](r *http.Request) Page[T]     { return dec[Page[T]](r) }
func bodyMap[T any](r *http.Request) map[string]T { return dec[map[string]T](r) }

// Several parameters, swapped.
type Pair[A, B any] struct {
	First  A
	Second B
}

func decPair[X, Y any](r *http.Request) (p Pair[X, Y]) { json.NewDecoder(r.Body).Decode(&p); return }
func swapped[A, B any](r *http.Request) Pair[B, A]     { return decPair[B, A](r) }

// Recursion: the cycle f -> g -> f carries the caller's parameter each time.
func rec[T any](r *http.Request, n int) T {
	if n > 0 {
		return recB[T](r, n-1)
	}
	return dec[T](r)
}
func recB[U any](r *http.Request, n int) U { return rec[U](r, n) }

func read[T any](r *http.Request, name string, conv func(string) T) T {
	return conv(r.URL.Query().Get(name))
}
func page[T any](r *http.Request, conv func(string) T) T { return read[T](r, "page", conv) }

func str(s string) string { return s }

// The callee's parameters are named like the caller's but bound crosswise:
// outerAB[Item, User] calls innerAB[User, Item].
func innerAB[A, B any](r *http.Request) (p Pair[A, B]) { json.NewDecoder(r.Body).Decode(&p); return }
func outerAB[A, B any](r *http.Request) Pair[B, A]     { return innerAB[B, A](r) }

// A parameter that shares its name with a real type of the package: inside the
// helper, Item is the parameter, so a caller giving it User gets User.
func shadow[Item any](r *http.Request) Item { return dec[Item](r) }

// A real type named like the parameter of the helpers above.
type T struct{ Real bool }

func realT(r *http.Request) T { return dec[T](r) }

// One middle helper under two entry helpers, entered at two types.
func mid[T any](r *http.Request) T    { return dec[T](r) }
func entryA[T any](r *http.Request) T { return mid[T](r) }
func entryB[U any](r *http.Request) U { return mid[U](r) }

// Across packages.
func crossBody[T any](r *http.Request) T { return lib.Body[T](r) }

func main() {
	m := http.NewServeMux()
	m.HandleFunc("GET /direct", func(w http.ResponseWriter, r *http.Request) { read(r, "direct", str); w.WriteHeader(204) })
	m.HandleFunc("GET /helper", func(w http.ResponseWriter, r *http.Request) { page(r, str); w.WriteHeader(204) })
	m.HandleFunc("POST /direct", func(w http.ResponseWriter, r *http.Request) { dec[Item](r); w.WriteHeader(204) })
	m.HandleFunc("POST /helper", func(w http.ResponseWriter, r *http.Request) { body[Item](r); w.WriteHeader(204) })
	m.HandleFunc("POST /renamed", func(w http.ResponseWriter, r *http.Request) { bodyU[Item](r); w.WriteHeader(204) })
	m.HandleFunc("POST /twohops", func(w http.ResponseWriter, r *http.Request) { bodyTwo[Item](r); w.WriteHeader(204) })
	m.HandleFunc("POST /threehops", func(w http.ResponseWriter, r *http.Request) { bodyThree[Item](r); w.WriteHeader(204) })
	m.HandleFunc("POST /list", func(w http.ResponseWriter, r *http.Request) { bodyList[Item](r); w.WriteHeader(204) })
	m.HandleFunc("POST /ptr", func(w http.ResponseWriter, r *http.Request) { bodyPtr[Item](r); w.WriteHeader(204) })
	m.HandleFunc("POST /page", func(w http.ResponseWriter, r *http.Request) { bodyPage[Item](r); w.WriteHeader(204) })
	m.HandleFunc("POST /map", func(w http.ResponseWriter, r *http.Request) { bodyMap[Item](r); w.WriteHeader(204) })
	m.HandleFunc("POST /swapped", func(w http.ResponseWriter, r *http.Request) { swapped[Item, User](r); w.WriteHeader(204) })
	m.HandleFunc("POST /twin1", func(w http.ResponseWriter, r *http.Request) { body[Item](r); w.WriteHeader(204) })
	m.HandleFunc("POST /twin2", func(w http.ResponseWriter, r *http.Request) { body[User](r); w.WriteHeader(204) })
	m.HandleFunc("POST /rec", func(w http.ResponseWriter, r *http.Request) { rec[Item](r, 1); w.WriteHeader(204) })
	m.HandleFunc("POST /crosswise", func(w http.ResponseWriter, r *http.Request) { outerAB[Item, User](r); w.WriteHeader(204) })
	m.HandleFunc("POST /shadow", func(w http.ResponseWriter, r *http.Request) { shadow[User](r); w.WriteHeader(204) })
	m.HandleFunc("POST /realt", func(w http.ResponseWriter, r *http.Request) { realT(r); w.WriteHeader(204) })
	m.HandleFunc("POST /shared1", func(w http.ResponseWriter, r *http.Request) { entryA[Item](r); w.WriteHeader(204) })
	m.HandleFunc("POST /shared2", func(w http.ResponseWriter, r *http.Request) { entryB[User](r); w.WriteHeader(204) })
	m.HandleFunc("POST /shared3", func(w http.ResponseWriter, r *http.Request) { entryA[User](r); w.WriteHeader(204) })
	m.HandleFunc("POST /crosspkg", func(w http.ResponseWriter, r *http.Request) { crossBody[Item](r); w.WriteHeader(204) })
	m.HandleFunc("POST /libdirect", func(w http.ResponseWriter, r *http.Request) { lib.Body[User](r); w.WriteHeader(204) })
	http.ListenAndServe(":1", m)
}
