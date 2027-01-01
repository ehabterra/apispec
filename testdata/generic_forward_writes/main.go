// Generic helpers that hand what they were given on to another generic function,
// for what a handler writes as well as for what it reads (issue #1150).
package main

import (
	"encoding/json"
	"net/http"

	"github.com/ehabterra/apispec/testdata/generic_forward_writes/lib"
)

type Item struct{ ID int }
type User struct{ Name string }
type Err struct{ Code int }
type Env[T any] struct{ Data T }
type Pair[A, B any] struct {
	A A
	B B
}

func respond[T any](w http.ResponseWriter, v T)      { _ = json.NewEncoder(w).Encode(v) }
func env[T any](w http.ResponseWriter, v T)          { respond(w, Env[T]{Data: v}) }
func list[T any](w http.ResponseWriter, v T)         { respond(w, []T{v}) }
func byKey[T any](w http.ResponseWriter, v T)        { respond(w, map[string]T{"a": v}) }
func written[T any](w http.ResponseWriter, v T)      { respond[Env[T]](w, Env[T]{Data: v}) }
func local[T any](w http.ResponseWriter, v T)        { e := Env[T]{Data: v}; respond(w, e) }
func other[V any](w http.ResponseWriter, v V)        { respond(w, Env[V]{Data: v}) }
func swap[A, B any](w http.ResponseWriter, a A, b B) { two(w, b, a) }
func two[A, B any](w http.ResponseWriter, a A, b B)  { respond(w, Pair[A, B]{a, b}) }
func plain[T any](w http.ResponseWriter, v T)        { respond(w, v) }
func deep[T any](w http.ResponseWriter, v T)         { env(w, Env[T]{Data: v}) }

func realItem(w http.ResponseWriter)                { respond[Item](w, Item{}) }
func hides[Item any](w http.ResponseWriter, v Item) { realItem(w) }

func conv[Out, In any](w http.ResponseWriter, r *http.Request, f func(In) Out) {
	var in In
	_ = json.NewDecoder(r.Body).Decode(&in)
	_ = json.NewEncoder(w).Encode(f(in))
}
func outer[In any](w http.ResponseWriter, r *http.Request, v In) {
	conv[User](w, r, func(Item) User { return User{} })
}

func dec[T any](r *http.Request) (v T)  { _ = json.NewDecoder(r.Body).Decode(&v); return }
func body[T any](r *http.Request) T     { return dec[T](r) }
func bodies[T any](r *http.Request) []T { return dec[[]T](r) }

func l0[T any](w http.ResponseWriter, v T) { l1(w, Pair[T, T]{v, v}) }
func l1[T any](w http.ResponseWriter, v T) { l2(w, Pair[T, T]{v, v}) }
func l2[T any](w http.ResponseWriter, v T) { l3(w, Pair[T, T]{v, v}) }
func l3[T any](w http.ResponseWriter, v T) { l4(w, Pair[T, T]{v, v}) }
func l4[T any](w http.ResponseWriter, v T) { l5(w, Pair[T, T]{v, v}) }
func l5[T any](w http.ResponseWriter, v T) { l6(w, Pair[T, T]{v, v}) }
func l6[T any](w http.ResponseWriter, v T) { l7(w, Pair[T, T]{v, v}) }
func l7[T any](w http.ResponseWriter, v T) { l8(w, Pair[T, T]{v, v}) }
func l8[T any](w http.ResponseWriter, v T) { respond(w, v) }

type Box[T any] struct{ v T }

func (b Box[T]) Send(w http.ResponseWriter) { lib.Send(w, 200, b.v) }
func (b Box[T]) Page(w http.ResponseWriter) { lib.Paged(w, []T{b.v}) }

func create(i Item) (User, error)              { return User{}, nil }
func many(i []Item) (map[string]User, error)   { return nil, nil }
func inline[T any](w http.ResponseWriter, v T) { func() { lib.Send(w, 200, v) }() }
func wrap[T any](f func(T)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { f(lib.Must[T](r)); w.WriteHeader(204) }
}
func wrap2[T any](f func([]T)) http.HandlerFunc { return wrap(f) }
func read[T any](r *http.Request) *T            { v := lib.Must[T](r); return &v }

func main() {
	h := http.HandleFunc
	h("GET /env", func(w http.ResponseWriter, r *http.Request) { env(w, Item{}) })
	h("GET /list", func(w http.ResponseWriter, r *http.Request) { list(w, Item{}) })
	h("GET /bykey", func(w http.ResponseWriter, r *http.Request) { byKey(w, Item{}) })
	h("GET /written", func(w http.ResponseWriter, r *http.Request) { written(w, Item{}) })
	h("GET /local", func(w http.ResponseWriter, r *http.Request) { local(w, Item{}) })
	h("GET /other", func(w http.ResponseWriter, r *http.Request) { other(w, Item{}) })
	h("GET /swap", func(w http.ResponseWriter, r *http.Request) { swap(w, Item{}, User{}) })
	h("GET /plain", func(w http.ResponseWriter, r *http.Request) { plain(w, Item{}) })
	h("GET /plainuser", func(w http.ResponseWriter, r *http.Request) { plain(w, User{}) })
	h("GET /deep", func(w http.ResponseWriter, r *http.Request) { deep(w, Item{}) })
	h("GET /hides", func(w http.ResponseWriter, r *http.Request) { hides(w, User{}) })
	h("POST /conv", func(w http.ResponseWriter, r *http.Request) { conv[User](w, r, func(Item) User { return User{} }) })
	h("POST /outer", func(w http.ResponseWriter, r *http.Request) { outer(w, r, Err{}) })
	h("POST /body", func(w http.ResponseWriter, r *http.Request) { body[Item](r); w.WriteHeader(204) })
	h("POST /bodyuser", func(w http.ResponseWriter, r *http.Request) { body[User](r); w.WriteHeader(204) })
	h("POST /bodies", func(w http.ResponseWriter, r *http.Request) { bodies[Item](r); w.WriteHeader(204) })
	h("GET /ladder", func(w http.ResponseWriter, r *http.Request) { l0(w, Item{}) })
	h("POST /decode", func(w http.ResponseWriter, r *http.Request) { lib.Send(w, 200, lib.Must[Item](r)) })
	h("POST /decodelib", func(w http.ResponseWriter, r *http.Request) { lib.Send(w, 200, lib.Must[lib.Item](r)) })
	h("GET /paged", func(w http.ResponseWriter, r *http.Request) { lib.Paged(w, []Item{}) })
	h("GET /pagedlib", func(w http.ResponseWriter, r *http.Request) { lib.Paged(w, []lib.Item{}) })
	h("GET /pagedpage", func(w http.ResponseWriter, r *http.Request) { lib.Paged(w, []lib.Page[User]{}) })
	h("POST /handle", lib.Handle(create))
	h("POST /handlemany", lib.Handle(many))
	h("POST /libouter", lib.Outer(create))
	h("POST /crossed", lib.Crossed(create))
	h("GET /inline", func(w http.ResponseWriter, r *http.Request) { inline(w, User{}) })
	h("POST /wrap", wrap(func(Item) {}))
	h("POST /wrap2", wrap2(func([]User) {}))
	h("POST /read", func(w http.ResponseWriter, r *http.Request) { lib.Send(w, 200, read[User](r)) })
	h("GET /method", func(w http.ResponseWriter, r *http.Request) { Box[Item]{}.Send(w) })
	h("GET /methodpage", func(w http.ResponseWriter, r *http.Request) { Box[User]{}.Page(w) })
	h("GET /twice", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X") == "" {
			lib.Send(w, 404, lib.Problem{})
			return
		}
		lib.Paged(w, []User{})
	})
	_ = http.ListenAndServe(":8080", nil)
}
