// Package lib is a module with a /v2 path suffix.
package lib

// T is a struct written in place by its users.
type T struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// Num is a number type.
type Num int

// Label is the name a function returns.
func Label() string { return "label" }

// Version is a package constant.
const Version = "v2"

// Default is a package variable.
var Default = T{ID: 1}
