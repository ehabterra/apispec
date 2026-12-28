package lib

import "net/http"

type Options struct{ Handler http.Handler }

func Must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

func New(options Options) http.Handler { return options.Handler }

func NewFrom(options *Options) http.Handler { return options.Handler }
