// Package main has middleware that refuses with 401/403 through a function of a
// library whose body is not analysed (#1234), next to middleware that is not auth.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/gorilla/mux"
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
	r := mux.NewRouter()
	libAuthR := r.PathPrefix("/libAuth").Subrouter()
	libAuthR.Use(libAuth)
	libAuthR.HandleFunc("/x", h).Methods("GET")
	libNumberR := r.PathPrefix("/libNumber").Subrouter()
	libNumberR.Use(libNumber)
	libNumberR.HandleFunc("/x", h).Methods("GET")
	libConvR := r.PathPrefix("/libConv").Subrouter()
	libConvR.Use(libConv)
	libConvR.HandleFunc("/x", h).Methods("GET")
	libArithR := r.PathPrefix("/libArith").Subrouter()
	libArithR.Use(libArith)
	libArithR.HandleFunc("/x", h).Methods("GET")
	libHexR := r.PathPrefix("/libHex").Subrouter()
	libHexR.Use(libHex)
	libHexR.HandleFunc("/x", h).Methods("GET")
	libOctalR := r.PathPrefix("/libOctal").Subrouter()
	libOctalR.Use(libOctal)
	libOctalR.HandleFunc("/x", h).Methods("GET")
	libDiffR := r.PathPrefix("/libDiff").Subrouter()
	libDiffR.Use(libDiff)
	libDiffR.HandleFunc("/x", h).Methods("GET")
	libEncoderR := r.PathPrefix("/libEncoder").Subrouter()
	libEncoderR.Use(libEncoder)
	libEncoderR.HandleFunc("/x", h).Methods("GET")
	libSprintR := r.PathPrefix("/libSprint").Subrouter()
	libSprintR.Use(libSprint)
	libSprintR.HandleFunc("/x", h).Methods("GET")
	libFprintfR := r.PathPrefix("/libFprintf").Subrouter()
	libFprintfR.Use(libFprintf)
	libFprintfR.HandleFunc("/x", h).Methods("GET")
	libSprintNumR := r.PathPrefix("/libSprintNum").Subrouter()
	libSprintNumR.Use(libSprintNum)
	libSprintNumR.HandleFunc("/x", h).Methods("GET")
	libInt64R := r.PathPrefix("/libInt64").Subrouter()
	libInt64R.Use(libInt64)
	libInt64R.HandleFunc("/x", h).Methods("GET")
	libNestedR := r.PathPrefix("/libNested").Subrouter()
	libNestedR.Use(libNested)
	libNestedR.HandleFunc("/x", h).Methods("GET")
	libFprintR := r.PathPrefix("/libFprint").Subrouter()
	libFprintR.Use(libFprint)
	libFprintR.HandleFunc("/x", h).Methods("GET")
	libSumR := r.PathPrefix("/libSum").Subrouter()
	libSumR.Use(libSum)
	libSumR.HandleFunc("/x", h).Methods("GET")
	libTimesR := r.PathPrefix("/libTimes").Subrouter()
	libTimesR.Use(libTimes)
	libTimesR.HandleFunc("/x", h).Methods("GET")
	libForbiddenR := r.PathPrefix("/libForbidden").Subrouter()
	libForbiddenR.Use(libForbidden)
	libForbiddenR.HandleFunc("/x", h).Methods("GET")
	libOwnConstR := r.PathPrefix("/libOwnConst").Subrouter()
	libOwnConstR.Use(libOwnConst)
	libOwnConstR.HandleFunc("/x", h).Methods("GET")
	libNoteR := r.PathPrefix("/libNote").Subrouter()
	libNoteR.Use(libNote)
	libNoteR.HandleFunc("/x", h).Methods("GET")
	libServerErrorR := r.PathPrefix("/libServerError").Subrouter()
	libServerErrorR.Use(libServerError)
	libServerErrorR.HandleFunc("/x", h).Methods("GET")
	libVariableR := r.PathPrefix("/libVariable").Subrouter()
	libVariableR.Use(libVariable)
	libVariableR.HandleFunc("/x", h).Methods("GET")
	libSameNameR := r.PathPrefix("/libSameName").Subrouter()
	libSameNameR.Use(libSameName)
	libSameNameR.HandleFunc("/x", h).Methods("GET")
	libLogR := r.PathPrefix("/libLog").Subrouter()
	libLogR.Use(libLog)
	libLogR.HandleFunc("/x", h).Methods("GET")
	r.HandleFunc("/handler", ownHandler).Methods("GET")
	_ = http.ListenAndServe(":8080", r)
}
