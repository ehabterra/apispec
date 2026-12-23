// Package other declares types another package aliases and defines over, so
// the nullability check has to tell a true alias from a defined type when the
// target is written through a selector.
package other

// Custom decides its own encoding, so a nil Custom is written as [] rather
// than null.
type Custom []int

func (Custom) MarshalJSON() ([]byte, error) { return []byte("[]"), nil }

// Plain is an ordinary named slice: a nil value is written as null.
type Plain []int
