package main

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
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

func (c *Crud[T]) register(m *chi.Mux) { m.MethodFunc("POST", "/registered", c.create) }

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

func routes(m *chi.Mux) {
	m.Method("GET", "/helper", NewList[User]())
}

func other[T any](m *chi.Mux) {
	m.MethodFunc("POST", "/other", NewCrud[T]().create)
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

func (*Mod[Req]) routes(m *chi.Mux) {
	m.Method("POST", "/inline", wrap(NewRaw(search)))
	m.Method("POST", "/inline-explicit", wrap(NewRaw[Query, User](search)))
	local := NewRaw(search)
	m.Method("POST", "/forwarded", wrap(local))
}

type Resource[T any] struct{}

func NewResource[T any]() *Resource[T] { return &Resource[T]{} }

func (rs *Resource[T]) create(w http.ResponseWriter, r *http.Request) {
	var in T
	_ = json.NewDecoder(r.Body).Decode(&in)
	_ = json.NewEncoder(w).Encode(in)
}

func (rs *Resource[T]) Routes() chi.Router {
	r := chi.NewRouter()
	r.Post("/", rs.create)
	return r
}

func routesFor[T any]() chi.Router {
	r := chi.NewRouter()
	r.Post("/", (&Crud[T]{}).create)
	return r
}

func mountBlocks(m *chi.Mux, first bool) {
	var chosen chi.Router
	if first {
		chosen = routesFor[User]()
	} else {
		chosen = routesFor[Order]()
	}
	m.Mount("/routes-chosen", chosen)
	{
		block := routesFor[User]()
		m.Mount("/routes-block-users", block)
	}
	{
		block := routesFor[Order]()
		m.Mount("/routes-block-orders", block)
	}
}

func main() {
	m := chi.NewRouter()
	m.Method("GET", "/list", NewList[User]())
	m.Method("GET", "/orders", NewList[Order]())
	m.Method("POST", "/inferred", NewEndpoint(create))
	m.Method("POST", "/explicit", NewEndpoint[Order, User](create))
	m.Method("GET", "/static", NewHandler[User]())
	m.Method("GET", "/wrapped", wrap(NewList[User]()))
	local := NewList[User]()
	m.Method("GET", "/local", local)
	m.Method("GET", "/literal", &List[User]{})
	m.MethodFunc("GET", "/method", NewList[User]().ServeHTTP)
	NewCrud[Order]().register(m)
	m.MethodFunc("POST", "/crud", NewCrud[User]().create)

	var hidden creator = &Crud[User]{}
	m.MethodFunc("POST", "/hidden", hidden.create)

	routes(m)
	other[Order](m)
	m.MethodFunc("POST", "/op", (&Op[User]{}).serve)
	m.Method("GET", "/twice", wrap(wrap(NewList[User]())))
	(&Mod[Order]{}).routes(m)
	m.Mount("/mounted-orders", NewResource[Order]().Routes())
	m.Mount("/mounted-users", NewResource[User]().Routes())
	orders := NewResource[Order]().Routes()
	m.Mount("/assigned-orders", orders)
	users := NewResource[User]().Routes()
	m.Mount("/assigned-users", users)
	again := NewResource[User]().Routes()
	m.Mount("/reassigned-first", again)
	again = NewResource[Order]().Routes()
	m.Mount("/reassigned-second", again)

	m.Mount("/routes-users", routesFor[User]())
	m.Mount("/routes-orders", routesFor[Order]())
	mountBlocks(m, len(m.Routes()) > 0)

	_ = http.ListenAndServe(":8080", m)
}
