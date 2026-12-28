package main

import (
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

func NewList[T any]() http.Handler { return &List[T]{} }

func (l *List[T]) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var out []T
	_ = json.NewEncoder(w).Encode(out)
}

type Crud[T any] struct{}

func (c *Crud[T]) register(m *chi.Mux) { _ = m }

func main() {
	m := chi.NewRouter()
	(&Crud[Order]{}).register(m)
	m.Method("GET", "/list", NewList[User]())

	_ = http.ListenAndServe(":8080", m)
}
