package api

type User struct {
	Login string `json:"login"`
}

type Request struct {
	Note string `json:"note"`
}

type Response struct {
	Code int `json:"code"`
}

type List[T any] struct {
	Data []T `json:"data"`
}

type Result[V, E any] struct {
	Value V `json:"value"`
	Err   E `json:"err"`
}
