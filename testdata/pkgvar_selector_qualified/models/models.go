// Package models declares a type read through a package-level variable by
// main, reproducing issue #935: the type of models.Default was recorded with
// its package trimmed (`Article`), so the mapper keyed a second, bare-named
// component next to the qualified one a composite literal produces.
package models

type Article struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
}

var Default = Article{}

var DefaultPtr = &Article{}

var Defaults = []Article{}
