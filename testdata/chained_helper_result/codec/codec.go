// Package codec wraps encoding/json behind an interface chosen at start-up, so
// NewEncoder's result is produced two calls down, inside the package.
package codec

import (
	"encoding/json"
	"io"
)

type Encoder interface {
	Encode(v any) error
}

type Interface interface {
	Marshal(v any) ([]byte, error)
	NewEncoder(w io.Writer) Encoder
}

type std struct{}

func (std) Marshal(v any) ([]byte, error)  { return json.Marshal(v) }
func (std) NewEncoder(w io.Writer) Encoder { return json.NewEncoder(w) }

func pick() Interface { return std{} }

var Default = pick()

// NewEncoder returns the default handler's encoder.
func NewEncoder(w io.Writer) Encoder { return Default.NewEncoder(w) }
