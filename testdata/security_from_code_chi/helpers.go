package main

import (
	"net/http"
	"os"
	"strings"

	"example.com/security-from-code-chi/token"
)

// Middleware that leaves the reading to a function, or reads two places.

var app = &token.Service{Keys: map[string]*token.User{}}

func yTokenOf(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if token.TokenOf(r) == "" {
			deny(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func yTokenErr(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok, err := token.TokenErr(r)
		if err != nil || tok == "" {
			deny(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func yAnywhere(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok, ok := token.Anywhere(r)
		if !ok || tok == "zz" {
			deny(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func yMethod(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, err := app.Authenticate(r)
		if err != nil {
			deny(w)
			return
		}
		_ = u
		next.ServeHTTP(w, r)
	})
}

func yFallback(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok := r.Header.Get("X-Key")
		if tok == "" {
			tok = r.URL.Query().Get("key")
		}
		if tok == "" {
			deny(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func yFallback3(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var tok string
		if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
			tok = h[7:]
		} else if c, err := r.Cookie("sid"); err == nil {
			tok = c.Value
		}
		if tok == "" {
			deny(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func yInlineAny(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Key") == "" && r.URL.Query().Get("key") == "" {
			deny(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func nLoose(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		k, err := token.LooseErr(r)
		if err != nil {
			deny(w)
			return
		}
		_ = k
		next.ServeHTTP(w, r)
	})
}

func nGuest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if token.GuestOr(r) == "" {
			deny(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func nGuestUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := app.GuestUser(r); err != nil {
			deny(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func nCtx(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := token.FromCtx(r); ok && r.Method == "PUT" {
			deny(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func nFallbackConst(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok := r.Header.Get("X-Key")
		if tok == "" {
			tok = r.URL.Query().Get("key")
		}
		if tok == "" {
			tok = os.Getenv("KEY") + "x"
		}
		if tok == "" {
			deny(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func nEitherReq(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Key") == "" && r.Method == "PUT" {
			deny(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}
