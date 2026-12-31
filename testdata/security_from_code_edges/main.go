// Edge cases of reading a middleware's security out of its code (#373). Those
// under /no have a check and a 401, but answer a request without the credential:
// the check is not what it looks like. Run with an argument, the program prints
// what each route answers to a bare request.
package main

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"strings"
)

var enabled = len(os.Getenv("ENABLED")) > 0
var secret = "s"

type H = http.Handler

func ok(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }

func ranged(n H) H {
	var h H = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Key") == "" {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
	for _, h = range []H{n} {
	}
	return h
}
func loopPost(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("X-Key")
		for i := 0; i < 1; key = "guest" {
			i++
		}
		if key == "" {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func concat(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("X-Key") + "guest"
		if key == "" {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func concatCompare(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if "k-"+r.Header.Get("X-Key") != "k-"+secret {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func splitZero(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(strings.Split(r.Header.Get("X-Key"), ":")) == 0 {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func splitTwo(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Split(r.Header.Get("Authorization"), " ")
		if len(parts) != 2 || parts[0] != "Bearer" {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func splitOne(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Split(r.Header.Get("X-Key"), " ")
		if len(parts) != 1 {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func fields(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Fields(r.Header.Get("Authorization"))
		if len(parts) < 2 || !strings.EqualFold(parts[0], "bearer") {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func containsEmpty(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("X-Key"), "") {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func containsReverse(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains("abc,def", r.Header.Get("X-Key")) {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func containsWord(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("X-Key"), "k") {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func foldReverse(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.EqualFold(secret, r.Header.Get("X-Key")) {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func noCookieIs(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie("sid")
		if errors.Is(err, http.ErrNoCookie) {
			n.ServeHTTP(w, r)
			return
		}
		if c.Value != secret {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func cookieErr(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie("sid")
		if err != nil || c.Value != secret {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func lenNegative(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(r.Header.Get("X-Key")) < 0 {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func lenOne(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(r.Header.Get("X-Key")) < 1 {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func lenExact(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if 8 != len(r.Header.Get("X-Key")) {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func lenLong(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(r.Header.Get("X-Key")) > 64 {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func auditOnly(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Key") == "" {
			audit(w, http.StatusUnauthorized)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func maybeRefuse(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Key") == "" {
			refuseMaybe(w)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func earlyRefuse(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Key") == "" {
			refuseEarly(w)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func helperRefuse(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Key") == "" {
			deny(w)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func helperStatus(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Key") == "" {
			writeError(w, http.StatusUnauthorized, "no")
			return
		}
		n.ServeHTTP(w, r)
	})
}
func bothRefuse(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Key") == "" {
			denyBoth(w)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func blankPass(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("X-Key")
		if isBlank(key) {
			n.ServeHTTP(w, r)
			return
		}
		if key != secret {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func blankLongPass(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("X-Key")
		if isBlankLong(key) {
			n.ServeHTTP(w, r)
			return
		}
		if key != secret {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func blankRefuse(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isBlank(r.Header.Get("X-Key")) {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func presentGate(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !present(r.Header.Get("X-Key")) {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func validGate(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !valid(r.Header.Get("X-Key")) {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func sprintf(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fmt.Sprintf("u:%s", r.Header.Get("X-Key")) == "" {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func replaceEmpty(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.ReplaceAll(r.Header.Get("X-Key"), "", "x") == "" {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func cut(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok, found := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !found || tok != secret {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}

func main() {
	mux := http.NewServeMux()
	mux.Handle("GET /no/ranged", ranged(http.HandlerFunc(ok)))
	mux.Handle("GET /no/loopPost", loopPost(http.HandlerFunc(ok)))
	mux.Handle("GET /no/concat", concat(http.HandlerFunc(ok)))
	mux.Handle("GET /yes/concatCompare", concatCompare(http.HandlerFunc(ok)))
	mux.Handle("GET /no/splitZero", splitZero(http.HandlerFunc(ok)))
	mux.Handle("GET /yes/splitTwo", splitTwo(http.HandlerFunc(ok)))
	mux.Handle("GET /no/splitOne", splitOne(http.HandlerFunc(ok)))
	mux.Handle("GET /yes/fields", fields(http.HandlerFunc(ok)))
	mux.Handle("GET /no/containsEmpty", containsEmpty(http.HandlerFunc(ok)))
	mux.Handle("GET /no/containsReverse", containsReverse(http.HandlerFunc(ok)))
	mux.Handle("GET /yes/containsWord", containsWord(http.HandlerFunc(ok)))
	mux.Handle("GET /yes/foldReverse", foldReverse(http.HandlerFunc(ok)))
	mux.Handle("GET /no/noCookieIs", noCookieIs(http.HandlerFunc(ok)))
	mux.Handle("GET /yes/cookieErr", cookieErr(http.HandlerFunc(ok)))
	mux.Handle("GET /no/lenNegative", lenNegative(http.HandlerFunc(ok)))
	mux.Handle("GET /yes/lenOne", lenOne(http.HandlerFunc(ok)))
	mux.Handle("GET /yes/lenExact", lenExact(http.HandlerFunc(ok)))
	mux.Handle("GET /no/lenLong", lenLong(http.HandlerFunc(ok)))
	mux.Handle("GET /no/auditOnly", auditOnly(http.HandlerFunc(ok)))
	mux.Handle("GET /no/maybeRefuse", maybeRefuse(http.HandlerFunc(ok)))
	mux.Handle("GET /no/earlyRefuse", earlyRefuse(http.HandlerFunc(ok)))
	mux.Handle("GET /yes/helperRefuse", helperRefuse(http.HandlerFunc(ok)))
	mux.Handle("GET /yes/helperStatus", helperStatus(http.HandlerFunc(ok)))
	mux.Handle("GET /yes/bothRefuse", bothRefuse(http.HandlerFunc(ok)))
	mux.Handle("GET /no/blankPass", blankPass(http.HandlerFunc(ok)))
	mux.Handle("GET /no/blankLongPass", blankLongPass(http.HandlerFunc(ok)))
	mux.Handle("GET /yes/blankRefuse", blankRefuse(http.HandlerFunc(ok)))
	mux.Handle("GET /yes/presentGate", presentGate(http.HandlerFunc(ok)))
	mux.Handle("GET /yes/validGate", validGate(http.HandlerFunc(ok)))
	mux.Handle("GET /no/sprintf", sprintf(http.HandlerFunc(ok)))
	mux.Handle("GET /no/replaceEmpty", replaceEmpty(http.HandlerFunc(ok)))
	mux.Handle("GET /yes/cut", cut(http.HandlerFunc(ok)))
	if len(os.Args) > 1 {
		var out []string
		for _, p := range []string{"/no/ranged", "/no/loopPost", "/no/concat", "/yes/concatCompare", "/no/splitZero", "/yes/splitTwo", "/no/splitOne", "/yes/fields", "/no/containsEmpty", "/no/containsReverse", "/yes/containsWord", "/yes/foldReverse", "/no/noCookieIs", "/yes/cookieErr", "/no/lenNegative", "/yes/lenOne", "/yes/lenExact", "/no/lenLong", "/no/auditOnly", "/no/maybeRefuse", "/no/earlyRefuse", "/yes/helperRefuse", "/yes/helperStatus", "/yes/bothRefuse", "/no/blankPass", "/no/blankLongPass", "/yes/blankRefuse", "/yes/presentGate", "/yes/validGate", "/no/sprintf", "/no/replaceEmpty", "/yes/cut"} {
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, httptest.NewRequest("GET", p, nil))
			out = append(out, fmt.Sprint(p, " ", w.Code))
		}
		sort.Strings(out)
		fmt.Println(strings.Join(out, "\n"))
		return
	}
	_ = http.ListenAndServe(":8080", mux)
}
