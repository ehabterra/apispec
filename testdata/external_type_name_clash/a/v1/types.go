// Package v1 stands in for a versioned dependency. Its package name and type
// names are the same as those of example.net/b/v1, its shapes are not.
package v1

// Items is only ever used as a response body.
type Items struct {
	Name string `json:"name"`
}

// ID is used as a struct field, as is its namesake.
type ID string
