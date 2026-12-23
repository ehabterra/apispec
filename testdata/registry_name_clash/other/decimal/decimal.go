// Package decimal shares its name with the well-known decimal libraries.
package decimal

// Decimal is written as an object, not as a decimal string.
type Decimal struct {
	Units int `json:"units"`
	Scale int `json:"scale"`
}
