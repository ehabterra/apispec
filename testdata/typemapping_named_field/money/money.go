// Package money declares a named type with a basic underlying kind that the
// test maps through typeMapping (issue #930).
package money

type Cents int64

const (
	Zero Cents = 0
	One  Cents = 1
)
