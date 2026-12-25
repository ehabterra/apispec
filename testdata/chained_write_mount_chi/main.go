package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func ok(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }

type Users struct{}

func NewUsers() *Users { return &Users{} }

func (u *Users) Self() *Users { return u }

func (u *Users) list(w http.ResponseWriter, r *http.Request) { ok(w, r) }

func (u *Users) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/users", u.list)
	return r
}

type Orders struct{}

func NewOrders() *Orders { return &Orders{} }

func (o *Orders) list(w http.ResponseWriter, r *http.Request) { ok(w, r) }

func (o *Orders) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/orders", o.list)
	return r
}

func setup(m chi.Router) {
	users := NewUsers().Routes()
	m.Mount("/setup", users)

	sub := NewUsers().Routes()
	m.Mount("/setup-first", sub)
	sub = NewOrders().Routes()
	m.Mount("/setup-second", sub)
}

func main() {
	m := chi.NewRouter()

	users := NewUsers().Routes()
	m.Mount("/main", users)

	deep := NewUsers().Self().Routes()
	m.Mount("/deep", deep)

	sub := NewUsers().Routes()
	m.Mount("/first", sub)
	sub = NewOrders().Routes()
	m.Mount("/second", sub)

	setup(m)
	_ = http.ListenAndServe(":8080", m)
}
