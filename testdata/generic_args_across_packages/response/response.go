// Package response holds the generic types, and an Item that nobody asks for.
package response

type Item struct {
	Wrong string `json:"wrong"`
}

type Page[T any] struct {
	Rows []T          `json:"rows"`
	ByID map[string]T `json:"byId"`
}

type List[T any] []T
