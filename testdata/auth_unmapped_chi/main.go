// Package main uses auth middleware that has no securityMappings entry, in
// several credential and wiring forms, next to middleware that is not auth (#1202).
package main

import (
	"net/http"
	"time"

	"example.com/shop/ifaceheader"
	"example.com/shop/ownheader"
	"example.com/shop/ownrequest"
	"github.com/go-chi/chi/v5"
)

// Header and Request are project types that share their names with net/http's.
// They read nothing from the request, yet sameName is reported on chi and
// mux: the net/http patterns accept the bare type name, and a type with that
// name cannot be told from the stdlib one by name alone (rule 7). That is a
// known false report. It is kept, because the same patterns are what report
// the wrapper types in ownheader, ownrequest and ifaceheader, whose own
// Get/FormValue take the credential name as a parameter. An open route with no
// warning is worse than one report on an unrelated type.
type Header map[string]string

func (h Header) Get(k string) string { return h[k] }

type Request struct{ h Header }

func (q *Request) BasicAuth() (string, string, bool) { return "", "", false }

func h(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }

// Auth: each of these must be reported.

func headerAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func cookieAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := r.Cookie("session"); err != nil {
			next.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func queryAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("api_key") == "" {
			next.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func basicAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := r.BasicAuth(); !ok {
			next.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func statusAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "" {
			w.WriteHeader(401)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func jsonAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "" {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func mappedAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Not auth: each of these must stay quiet.

func logger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		defer func() { _ = time.Since(start) }()
		next.ServeHTTP(w, r)
	})
}

func requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Request-Id") == "" {
			w.Header().Set("X-Request-Id", "generated")
		}
		next.ServeHTTP(w, r)
	})
}

func rateLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.RemoteAddr == "" {
			http.Error(w, "slow down", http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func roleCheck(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		next.ServeHTTP(w, r)
	})
}

func sameName(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var hd Header
		var q Request
		_, _, _ = q.BasicAuth()
		if hd.Get("Authorization") == "" {
			next.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func traceHeader(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Trace") != "" || r.URL.Query().Get("page") != "" {
			next.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func main() {
	r := chi.NewRouter()
	r.Use(logger, requestID, cors)

	r.Route("/use", func(r chi.Router) {
		r.Use(headerAuth)
		r.Get("/x", h)
	})
	r.Route("/cookie", func(r chi.Router) {
		r.Use(cookieAuth)
		r.Get("/x", h)
	})
	r.Route("/query", func(r chi.Router) {
		r.Use(queryAuth)
		r.Get("/x", h)
	})
	r.Route("/basic", func(r chi.Router) {
		r.Use(basicAuth)
		r.Get("/x", h)
	})
	r.Route("/status", func(r chi.Router) {
		r.Use(statusAuth)
		r.Get("/x", h)
	})
	r.Route("/json", func(r chi.Router) {
		r.Use(jsonAuth)
		r.Get("/x", h)
	})
	r.With(headerAuth).Get("/route", h)
	r.Route("/wrapped", func(r chi.Router) {
		r.Use(ownheader.OwnHeaderAuth, ownrequest.OwnRequestAuth, ifaceheader.IfaceHeaderAuth)
		r.Get("/x", h)
	})
	r.Route("/mapped", func(r chi.Router) {
		r.Use(mappedAuth)
		r.Get("/x", h)
	})
	r.Route("/quiet", func(r chi.Router) {
		r.Use(rateLimit, roleCheck, sameName, traceHeader)
		r.Get("/x", h)
	})

	_ = http.ListenAndServe(":0", r)
}
