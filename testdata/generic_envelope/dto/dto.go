package dto

type User struct {
	Name string `json:"name"`
}

type Order struct {
	ID int `json:"id"`
}

type Env[T any] struct {
	Data T `json:"data"`
}

type Page[T any] struct {
	Items []T `json:"items"`
}

type Pair[A, B any] struct {
	A A `json:"a"`
	B B `json:"b"`
}
