// Package other declares its own Article, so a body read through its
// package-level variable must document that package's type.
package other

type Article struct {
	Slug   string `json:"slug"`
	Author string `json:"author"`
}

var Default = Article{}
