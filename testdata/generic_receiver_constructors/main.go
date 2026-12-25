package main

import (
	"context"
	"encoding/json"
	"net/http"
)

type User struct {
	Name string `json:"name"`
}

type Order struct {
	ID int `json:"id"`
}

type List[T any] struct{}

func NewList[T any]() *List[T] { return &List[T]{} }

func NewHandler[T any]() http.Handler { return &List[T]{} }

func (l *List[T]) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var out []T
	_ = json.NewEncoder(w).Encode(out)
}

type Endpoint[Req, Res any] struct{ fn func(Req) Res }

func NewEndpoint[Req, Res any](fn func(Req) Res) *Endpoint[Req, Res] {
	return &Endpoint[Req, Res]{fn: fn}
}

func (e *Endpoint[Req, Res]) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var in Req
	_ = json.NewDecoder(r.Body).Decode(&in)
	var out Res
	_ = json.NewEncoder(w).Encode(out)
}

func create(Order) User { return User{} }

func wrap(h http.Handler) http.Handler { return h }

type Crud[T any] struct{}

func NewCrud[T any]() *Crud[T] { return &Crud[T]{} }

func (c *Crud[T]) create(w http.ResponseWriter, r *http.Request) {
	var in T
	_ = json.NewDecoder(r.Body).Decode(&in)
	_ = json.NewEncoder(w).Encode(in)
}

func (c *Crud[T]) register(m *http.ServeMux) { m.HandleFunc("POST /registered", c.create) }

type creator interface {
	create(http.ResponseWriter, *http.Request)
}

type CreateReq struct {
	Title string `json:"title"`
}

func Handle[Req, Res any](fn func(context.Context, Req) (Res, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in Req
		_ = json.NewDecoder(r.Body).Decode(&in)
		out, _ := fn(r.Context(), in)
		_ = json.NewEncoder(w).Encode(out)
	}
}

func createOp(context.Context, CreateReq) (Order, error) { return Order{}, nil }

type Op[Req any] struct{}

func (o *Op[Req]) serve(w http.ResponseWriter, r *http.Request) {
	Handle(createOp)(w, r)
}

func routes(m *http.ServeMux) {
	m.Handle("GET /helper", NewList[User]())
}

func other[T any](m *http.ServeMux) {
	m.HandleFunc("POST /other", NewCrud[T]().create)
}

type Query struct {
	Term string `json:"term"`
}

type Raw[Req, Res any] struct{ fn func(Req) Res }

func NewRaw[Req, Res any](fn func(Req) Res) *Raw[Req, Res] { return &Raw[Req, Res]{fn: fn} }

func (h *Raw[Req, Res]) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var in Req
	_ = json.NewDecoder(r.Body).Decode(&in)
	_ = json.NewEncoder(w).Encode(h.fn(in))
}

func search(Query) User { return User{} }

type Mod[Req any] struct{}

func (*Mod[Req]) routes(m *http.ServeMux) {
	m.Handle("POST /inline", wrap(NewRaw(search)))
	m.Handle("POST /inline-explicit", wrap(NewRaw[Query, User](search)))
	local := NewRaw(search)
	m.Handle("POST /forwarded", wrap(local))
}

func main() {
	m := http.NewServeMux()
	m.Handle("GET /list", NewList[User]())
	m.Handle("GET /orders", NewList[Order]())
	m.Handle("POST /inferred", NewEndpoint(create))
	m.Handle("POST /explicit", NewEndpoint[Order, User](create))
	m.Handle("GET /static", NewHandler[User]())
	m.Handle("GET /wrapped", wrap(NewList[User]()))
	local := NewList[User]()
	m.Handle("GET /local", local)
	m.Handle("GET /literal", &List[User]{})
	m.HandleFunc("GET /method", NewList[User]().ServeHTTP)
	NewCrud[Order]().register(m)
	m.HandleFunc("POST /crud", NewCrud[User]().create)

	var hidden creator = &Crud[User]{}
	m.HandleFunc("POST /hidden", hidden.create)

	routes(m)
	other[Order](m)
	m.HandleFunc("POST /op", (&Op[User]{}).serve)
	m.Handle("GET /twice", wrap(wrap(NewList[User]())))
	(&Mod[Order]{}).routes(m)

	_ = http.ListenAndServe(":8080", m)
}
