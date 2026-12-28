package opid

// Created is a status code in a major-version directory.
const Created = 201

// TraceHeader is a variable, so its value is read from the declaration.
var TraceHeader = "X-Trace"

// TraceRoute is the path a route is registered with.
var TraceRoute = "GET /traced"

// ProblemType is a media type a response declares.
var ProblemType = "application/problem+json"

type settings struct {
	Key string
}

// Config is read through one of its fields.
var Config = settings{Key: "page"}

// Replaced starts with a value that init assigns over.
var Replaced = settings{Key: "initial"}

func init() {
	Replaced = settings{Key: "limit"}
}
