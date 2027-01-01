package lib

import (
	"encoding/json"
	"net/http"
)

type Page[T any] struct {
	Items []T
	Next  *T
}
type Item struct{ Lib bool }

func Decode[T any](r *http.Request) (T, error) {
	var v T
	err := json.NewDecoder(r.Body).Decode(&v)
	return v, err
}
func Must[T any](r *http.Request) T { v, _ := Decode[T](r); return v }
func Send[T any](w http.ResponseWriter, code int, v T) {
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
func Paged[T any](w http.ResponseWriter, v []T) { Send(w, 200, Page[T]{Items: v}) }
func Handle[In, Out any](f func(In) (Out, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		in, err := Decode[In](r)
		if err != nil {
			Send(w, 400, Problem{})
			return
		}
		out, _ := f(in)
		Send(w, 201, out)
	}
}
func Outer[In, Out any](f func(In) (Out, error)) http.HandlerFunc   { return Handle(f) }
func Crossed[Out, In any](f func(In) (Out, error)) http.HandlerFunc { return Handle[In, Out](f) }

type Problem struct{ Detail string }
