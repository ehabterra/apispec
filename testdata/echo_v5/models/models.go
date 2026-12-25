// Package models holds the request and response bodies of the echo v5 fixture.
package models

// Item is the resource the fixture serves.
type Item struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// CreateItem is the body of POST /api/items.
type CreateItem struct {
	Name string   `json:"name"`
	Tags []string `json:"tags"`
}

// ItemFilter is bound from the query string.
type ItemFilter struct {
	Q     string `query:"q"`
	Limit int    `query:"limit"`
}

// Patch is bound whole: path and body in one struct.
type Patch struct {
	ID   int    `param:"id" json:"-"`
	Name string `json:"name"`
}

// Health is a plain status body.
type Health struct {
	Status string `json:"status"`
}
