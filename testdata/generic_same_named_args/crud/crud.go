package crud

import "net/http"

type User struct{ CrudID int }

type Page[T any] struct{ Items []T }

type Pair[K, V any] struct {
	Key K
	Val V
}

type Box[T any] struct{ Data T }

type Crud[T any] struct{}

func (Crud[T]) Create(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}
