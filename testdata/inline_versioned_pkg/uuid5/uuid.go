// Package uuid stands in for a /v5 module whose type has a well-known format.
package uuid

// UUID is a 128-bit identifier written as a string.
type UUID [16]byte

// MarshalText renders the canonical form.
func (u UUID) MarshalText() ([]byte, error) {
	return []byte("00000000-0000-0000-0000-000000000000"), nil
}
