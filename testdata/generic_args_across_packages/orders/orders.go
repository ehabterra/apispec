// Package orders has its own Item and puts it in a type of package response.
package orders

import "github.com/ehabterra/apispec/testdata/generic_args_across_packages/response"

type Item struct {
	Total float64 `json:"total"`
}

type Report[T any] struct {
	Own  response.Page[Item] `json:"own"`
	Page response.Page[T]    `json:"page"`
}
