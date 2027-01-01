// Package main has middleware that refuses with 401/403 through a function of a
// library whose body is not analysed (#1234), next to middleware that is not auth.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/go-chi/chi/v5"
	"log"
	"net/http"

	"example.com/respond"
)

// denied is the project's own constant: its VALUE is what counts.
const denied = 401

const base = 401

// StatusUnauthorized shares its name with net/http's and is not 401: a name that
// looks like a status is not evidence, the value is.
const StatusUnauthorized = 200

func h(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }

// ownHandler answers 401 through the library, in a handler, not a middleware:
// it is not a guard and must not be named.
func ownHandler(w http.ResponseWriter, r *http.Request) {
	respond.Fail(w, http.StatusUnauthorized, "no")
}

func libAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/never" {
			respond.Fail(w, http.StatusUnauthorized, "no")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func libNumber(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/never" {
			respond.Fail(w, 401, "no")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func libConv(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/never" {
			respond.Fail(w, int(401), "no")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func libArith(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/never" {
			respond.Fail(w, 200+201, "no")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func libHex(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/never" {
			respond.Fail(w, 0x191, "no")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func libOctal(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/never" {
			respond.Fail(w, 0401, "no")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func libDiff(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/never" {
			respond.Fail(w, base-401, "no")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func libEncoder(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/never" {
			respond.Enc(json.NewEncoder(&bytes.Buffer{}), http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// The status and the writer are both passed, to a call that takes neither as such.
func libSprint(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/never" {
			_ = fmt.Sprint(w, http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func libFprintf(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/never" {
			fmt.Fprintf(w, "%d", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func libSprintNum(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/never" {
			_ = fmt.Sprint(w, 401)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func libInt64(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/never" {
			_ = fmt.Sprint(w, int64(http.StatusUnauthorized))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func libNested(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/never" {
			_ = fmt.Sprint(fmt.Sprint(w, http.StatusOK), http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func libFprint(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/never" {
			_, _ = fmt.Fprint(w, 401)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// An outer expression that starts with the constant is not the constant.
func libSum(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/never" {
			n := len(r.URL.Path)
			respond.Fail(w, base+n, "no")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func libTimes(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/never" {
			n := len(r.URL.Path)
			respond.Fail(w, base*n, "no")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// A role check: 403 is not "not authenticated", so it stays quiet.
func libForbidden(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/never" {
			respond.Fail(w, 403, "no")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func libOwnConst(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/never" {
			respond.Fail(w, denied, "no")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func libNote(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/never" {
			respond.Note(http.StatusUnauthorized, "no")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func libServerError(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/never" {
			respond.Fail(w, http.StatusInternalServerError, "boom")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func libVariable(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/never" {
			code := 401
			respond.Fail(w, code, "no")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func libSameName(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/never" {
			respond.Fail(w, StatusUnauthorized, "no")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func libLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/never" {
			log.Printf("refused %d", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func main() {
	r := chi.NewRouter()
	r.Group(func(r chi.Router) {
		r.Use(libAuth)
		r.Get("/libAuth", h)
	})
	r.Group(func(r chi.Router) {
		r.Use(libNumber)
		r.Get("/libNumber", h)
	})
	r.Group(func(r chi.Router) {
		r.Use(libConv)
		r.Get("/libConv", h)
	})
	r.Group(func(r chi.Router) {
		r.Use(libArith)
		r.Get("/libArith", h)
	})
	r.Group(func(r chi.Router) {
		r.Use(libHex)
		r.Get("/libHex", h)
	})
	r.Group(func(r chi.Router) {
		r.Use(libOctal)
		r.Get("/libOctal", h)
	})
	r.Group(func(r chi.Router) {
		r.Use(libDiff)
		r.Get("/libDiff", h)
	})
	r.Group(func(r chi.Router) {
		r.Use(libEncoder)
		r.Get("/libEncoder", h)
	})
	r.Group(func(r chi.Router) {
		r.Use(libSprint)
		r.Get("/libSprint", h)
	})
	r.Group(func(r chi.Router) {
		r.Use(libFprintf)
		r.Get("/libFprintf", h)
	})
	r.Group(func(r chi.Router) {
		r.Use(libSprintNum)
		r.Get("/libSprintNum", h)
	})
	r.Group(func(r chi.Router) {
		r.Use(libInt64)
		r.Get("/libInt64", h)
	})
	r.Group(func(r chi.Router) {
		r.Use(libNested)
		r.Get("/libNested", h)
	})
	r.Group(func(r chi.Router) {
		r.Use(libFprint)
		r.Get("/libFprint", h)
	})
	r.Group(func(r chi.Router) {
		r.Use(libSum)
		r.Get("/libSum", h)
	})
	r.Group(func(r chi.Router) {
		r.Use(libTimes)
		r.Get("/libTimes", h)
	})
	r.Group(func(r chi.Router) {
		r.Use(libForbidden)
		r.Get("/libForbidden", h)
	})
	r.Group(func(r chi.Router) {
		r.Use(libOwnConst)
		r.Get("/libOwnConst", h)
	})
	r.Group(func(r chi.Router) {
		r.Use(libNote)
		r.Get("/libNote", h)
	})
	r.Group(func(r chi.Router) {
		r.Use(libServerError)
		r.Get("/libServerError", h)
	})
	r.Group(func(r chi.Router) {
		r.Use(libVariable)
		r.Get("/libVariable", h)
	})
	r.Group(func(r chi.Router) {
		r.Use(libSameName)
		r.Get("/libSameName", h)
	})
	r.Group(func(r chi.Router) {
		r.Use(libLog)
		r.Get("/libLog", h)
	})
	r.Get("/handler", ownHandler)
	_ = http.ListenAndServe(":8080", r)
}
