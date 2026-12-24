// Package sinks holds writers other packages encode into.
package sinks

import "io"

// Drop throws away what it is given.
var Drop io.Writer = io.Discard

// Live is swapped for the response writer while a request is served.
var Live io.Writer = io.Discard
