// Package other declares its own listResponse with different fields, so a
// bare-name lookup could land a body on the wrong type.
package other

import "time"

type listResponse struct {
	Total int    `json:"total"`
	Next  string `json:"next"`
}

// NewListResponse is a cross-package constructor returning the package's own
// unexported listResponse.
func NewListResponse() *listResponse { return &listResponse{} }

// Page is an exported type returned by a cross-package constructor.
type Page struct {
	Cursor string `json:"cursor"`
}

// NewPage returns an exported type from another package.
func NewPage() Page { return Page{} }

// Stamp returns a stdlib type, which must not be qualified with this package.
func Stamp() time.Time { return time.Now() }
