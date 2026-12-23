// Package uuid shares its name with the well-known UUID libraries.
package uuid

// UUID is written as an object, not as a UUID string.
type UUID struct {
	Hi int `json:"hi"`
	Lo int `json:"lo"`
}
