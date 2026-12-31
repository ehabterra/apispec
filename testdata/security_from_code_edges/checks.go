package main

import (
	"errors"
	"net/http"
	"net/url"
	"os"
	"strings"
)

// The checks here take the key and answer with an error, yes or no, or a user.
// Those under /no/ let a request without a key go on, or can.

var (
	errBad    = errors.New("bad key")
	allowAnon = os.Getenv("DENY_ANON") == ""
	users     = map[string]*user{"secret": {"a"}}
)

type user struct{ name string }

type authError string

func (e authError) Error() string { return string(e) }

func nestedCheck(k string) error {
	if k != "" {
		if k != secret {
			return errBad
		}
	}
	return nil
}

func switchCheck(k string) error {
	switch {
	case k == "":
		return nil
	case k != secret:
		return errBad
	}
	return nil
}

func tagCheck(k string) error {
	switch k {
	case "", secret:
		return nil
	}
	return errBad
}

func anonCheck(k string) bool {
	if k == "" && allowAnon {
		return true
	}
	return k == secret
}

func flagCheck(string) bool { return allowAnon }

func elseCheck(k string) bool {
	if k != "" {
		return k == secret
	}
	return allowAnon
}

func anonUser(k string) (*user, error) {
	if k == "" {
		return nil, nil
	}
	u, ok := users[k]
	if !ok {
		return nil, errBad
	}
	return u, nil
}

func defaultCheck(k string) error {
	if k == "" {
		k = secret
	}
	if k != secret {
		return errBad
	}
	return nil
}

func throughCheck(k string) error { return nestedCheck(k) }

func pingCheck(k string) error {
	if k != "" && k != secret {
		return errBad
	}
	err := ping()
	return err
}

func ping() error { return nil }

func plainCheck(k string) error {
	if k != secret {
		return errBad
	}
	return nil
}

func emptyFirstCheck(k string) error {
	switch {
	case k == "":
		return errors.New("no key")
	case strings.HasPrefix(k, "old-"):
		return nil
	}
	return plainCheck(k)
}

func tagRefuse(k string) error {
	switch k {
	case secret, "other":
		return nil
	default:
		return authError("bad key")
	}
}

func listCheck(k string) bool {
	for _, known := range []string{secret, "other"} {
		if k == known {
			return true
		}
	}
	return false
}

func readyCheck(k string) error {
	if err := ping(); err != nil {
		return err
	}
	if users == nil {
		return errBad
	}
	return refuse(k)
}

func refuse(k string) error {
	if len(k) == 0 {
		return wrapped("no key")
	}
	if _, ok := users[k]; ok {
		return nil
	}
	return errBad
}

func wrapped(text string) error { return errors.New("auth: " + text) }

func foundUser(k string) (*user, error) {
	u, ok := users[k]
	if !ok {
		return nil, errBad
	}
	return u, nil
}

func anyOf(k string, known ...string) bool {
	for _, one := range known {
		if one == k {
			return true
		}
	}
	return false
}

// checked puts each check in a middleware of its own.
func checked(mux *http.ServeMux) {
	mux.Handle("GET /no/check/nestedCheck", nestedCheckGuard(http.HandlerFunc(ok)))
	mux.Handle("GET /no/check/switchCheck", switchCheckGuard(http.HandlerFunc(ok)))
	mux.Handle("GET /no/check/tagCheck", tagCheckGuard(http.HandlerFunc(ok)))
	mux.Handle("GET /no/check/anonCheck", anonCheckGuard(http.HandlerFunc(ok)))
	mux.Handle("GET /no/check/flagCheck", flagCheckGuard(http.HandlerFunc(ok)))
	mux.Handle("GET /no/check/elseCheck", elseCheckGuard(http.HandlerFunc(ok)))
	mux.Handle("GET /no/check/anonUser", anonUserGuard(http.HandlerFunc(ok)))
	mux.Handle("GET /no/check/defaultCheck", defaultCheckGuard(http.HandlerFunc(ok)))
	mux.Handle("GET /no/check/throughCheck", throughCheckGuard(http.HandlerFunc(ok)))
	mux.Handle("GET /no/check/pingCheck", pingCheckGuard(http.HandlerFunc(ok)))
	mux.Handle("GET /yes/check/plainCheck", plainCheckGuard(http.HandlerFunc(ok)))
	mux.Handle("GET /yes/check/emptyFirstCheck", emptyFirstCheckGuard(http.HandlerFunc(ok)))
	mux.Handle("GET /yes/check/tagRefuse", tagRefuseGuard(http.HandlerFunc(ok)))
	mux.Handle("GET /yes/check/listCheck", listCheckGuard(http.HandlerFunc(ok)))
	mux.Handle("GET /yes/check/readyCheck", readyCheckGuard(http.HandlerFunc(ok)))
	mux.Handle("GET /yes/check/refuse", refuseGuard(http.HandlerFunc(ok)))
	mux.Handle("GET /yes/check/foundUser", foundUserGuard(http.HandlerFunc(ok)))
	mux.Handle("GET /yes/check/anyOf", anyOfGuard(http.HandlerFunc(ok)))
	mux.Handle("GET /no/check/converted", converted(http.HandlerFunc(ok)))
	mux.Handle("GET /no/check/convertedVar", convertedVar(http.HandlerFunc(ok)))
	mux.Handle("GET /yes/check/otherMap", otherMap(http.HandlerFunc(ok)))
}

func nestedCheckGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := nestedCheck(r.Header.Get("X-Key")); err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func switchCheckGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := switchCheck(r.Header.Get("X-Key")); err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func tagCheckGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := tagCheck(r.Header.Get("X-Key")); err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func anonCheckGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !anonCheck(r.Header.Get("X-Key")) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func flagCheckGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !flagCheck(r.Header.Get("X-Key")) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func elseCheckGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !elseCheck(r.Header.Get("X-Key")) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func anonUserGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := anonUser(r.Header.Get("X-Key")); err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func defaultCheckGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := defaultCheck(r.Header.Get("X-Key")); err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func throughCheckGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := throughCheck(r.Header.Get("X-Key")); err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func pingCheckGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := pingCheck(r.Header.Get("X-Key")); err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func plainCheckGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := plainCheck(r.Header.Get("X-Key")); err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func emptyFirstCheckGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := emptyFirstCheck(r.Header.Get("X-Key")); err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func tagRefuseGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := tagRefuse(r.Header.Get("X-Key")); err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func listCheckGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !listCheck(r.Header.Get("X-Key")) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func readyCheckGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := readyCheck(r.Header.Get("X-Key")); err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func refuseGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := refuse(r.Header.Get("X-Key")); err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func foundUserGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := foundUser(r.Header.Get("X-Key")); err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func anyOfGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !anyOf(r.Header.Get("X-Key"), secret, "other") {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// converted fills in the header under another type of the same map.
func converted(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		url.Values(r.Header).Set("X-Key", "guest")
		if r.Header.Get("X-Key") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func convertedVar(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := url.Values(r.Header)
		h["X-Key"] = []string{"guest"}
		if r.Header.Get("X-Key") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// otherMap changes a copy of the query, and reads the header.
func otherMap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.URL.Query().Set("X-Key", "guest")
		if r.Header.Get("X-Key") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}
