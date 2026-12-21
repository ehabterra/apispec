// Package other declares its own Article, with fields the main package's
// Article does not have, so a body read through other.Holder must document
// this one.
package other

type Article struct {
	Slug   string `json:"slug"`
	Author string `json:"author"`
}

type Holder struct {
	Body Article
}

func Get() Holder { return Holder{} }
