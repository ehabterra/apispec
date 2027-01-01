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

func shortDeny(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Key") == "" {
			_ = enabled && denied(w)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func denied(w http.ResponseWriter) bool { w.WriteHeader(401); return true }
func shortFirst(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Key") == "" {
			_ = denied(w) && enabled
			return
		}
		n.ServeHTTP(w, r)
	})
}
func countUp(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n1 := len(r.Header.Get("X-Key"))
		n1++
		if n1 == 0 {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func addOne(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n1 := len(r.Header.Get("X-Key"))
		n1 += 1
		if n1 == 0 {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func missingPass(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("X-Key")
		missing := !(key != "")
		if missing {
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
func missingRefuse(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("X-Key")
		missing := !(key != "")
		if missing {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func invalidPass(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("X-Key")
		invalid := !valid(key)
		if invalid {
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
func invalidRefuse(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("X-Key")
		invalid := !valid(key)
		if invalid {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func firstStatus(w http.ResponseWriter, status, detail int) { w.WriteHeader(status) }
func firstOfTwo(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Key") == "" {
			firstStatus(w, 204, 401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func secondStatus(w http.ResponseWriter, detail, status int) { w.WriteHeader(status) }
func secondOfTwo(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Key") == "" {
			secondStatus(w, 204, 401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func outerStatus(w http.ResponseWriter, code int) { secondStatus(w, 204, code) }
func twoDeep(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Key") == "" {
			outerStatus(w, 401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func changeStatus(w http.ResponseWriter, status int) {
	if !enabled {
		status = 204
	}
	w.WriteHeader(status)
}
func changedStatus(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Key") == "" {
			changeStatus(w, 401)
			return
		}
		n.ServeHTTP(w, r)
	})
}

// A guest gets in on the second turn.
func loopGuest(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("X-Key")
		for range 2 {
			if key != "" {
				n.ServeHTTP(w, r)
				return
			}
			key = "guest"
		}
		w.WriteHeader(401)
	})
}

type cred struct{ Token string }

func fieldGuest(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c := cred{Token: r.Header.Get("X-Key")}
		if c.Token == "" {
			c.Token = "guest"
		}
		if c.Token == "" {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func fillGuest(p *string) *http.Response { *p = "guest"; return &http.Response{} }
func answerFills(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("X-Key")
		_ = fillGuest(&key)
		if key == "" {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func setGuest(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("X-Key", "guest")
		if r.Header.Get("x-key") == "" {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func indexGuest(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header["X-Key"] = []string{"guest"}
		if r.Header.Get("X-Key") == "" {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func setOther(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("X-Trace", "1")
		if r.Header.Get("X-Key") == "" {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func isAnon(k string) bool {
	if k == "" {
		return true
	}
	return false
}
func anonPass(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("X-Key")
		if isAnon(key) {
			n.ServeHTTP(w, r)
			return
		}
		if key != "secret" {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func isKnown(k string) bool {
	if k == "" {
		return false
	}
	for _, known := range []string{"a", "b"} {
		if k == known {
			return true
		}
	}
	return false
}
func knownGate(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isKnown(r.Header.Get("X-Key")) {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func countDown(w http.ResponseWriter, status int) {
	for status > 204 {
		status--
	}
	w.WriteHeader(status)
}
func countedStatus(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Key") == "" {
			countDown(w, 401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func write401(w http.ResponseWriter) bool { w.WriteHeader(401); return true }
func refuseIf(w http.ResponseWriter)      { _ = enabled && write401(w) }
func shortRefuse(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Key") == "" {
			refuseIf(w)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func setQueryName(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("key", "guest")
		if r.URL.Query().Get("key") == "" {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func validIf(k string) bool {
	if !enabled {
		return true
	}
	return k == "secret"
}
func switchedOff(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !validIf(r.Header.Get("X-Key")) {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func validOr(k string) bool { return !enabled || k == "secret" }
func switchedOr(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !validOr(r.Header.Get("X-Key")) {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func checkIf(k string) error {
	if !enabled {
		return nil
	}
	if k != "secret" {
		return errors.New("no")
	}
	return nil
}
func switchedErr(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := checkIf(r.Header.Get("X-Key")); err != nil {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func lookupIf(k string) *cred {
	if !enabled {
		return &cred{}
	}
	return known[k]
}
func switchedUser(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if lookupIf(r.Header.Get("X-Key")) == nil {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}

var known = map[string]*cred{"secret": {}}

func lookup(k string) (*cred, error) {
	if c, ok := known[k]; ok {
		return c, nil
	}
	return nil, errors.New("no")
}
func lookedUp(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := lookup(r.Header.Get("X-Key")); err != nil {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func ownHeader(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Key", "guest")
		if w.Header().Get("X-Key") == "" {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func ownHeaderVar(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Key", "guest")
		if h.Get("X-Key") == "" {
			w.WriteHeader(401)
			return
		}
		n.ServeHTTP(w, r)
	})
}
func asked(r *http.Request) *http.Response {
	return &http.Response{Header: http.Header{"X-Key": {r.URL.Path}}}
}
func otherAnswer(n H) H {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := asked(r)
		if resp.Header.Get("X-Key") == "" {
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
	mux.Handle("GET /no/shortDeny", shortDeny(http.HandlerFunc(ok)))
	mux.Handle("GET /yes/shortFirst", shortFirst(http.HandlerFunc(ok)))
	mux.Handle("GET /no/countUp", countUp(http.HandlerFunc(ok)))
	mux.Handle("GET /no/addOne", addOne(http.HandlerFunc(ok)))
	mux.Handle("GET /no/missingPass", missingPass(http.HandlerFunc(ok)))
	mux.Handle("GET /yes/missingRefuse", missingRefuse(http.HandlerFunc(ok)))
	mux.Handle("GET /no/invalidPass", invalidPass(http.HandlerFunc(ok)))
	mux.Handle("GET /yes/invalidRefuse", invalidRefuse(http.HandlerFunc(ok)))
	mux.Handle("GET /no/firstOfTwo", firstOfTwo(http.HandlerFunc(ok)))
	mux.Handle("GET /yes/secondOfTwo", secondOfTwo(http.HandlerFunc(ok)))
	mux.Handle("GET /yes/twoDeep", twoDeep(http.HandlerFunc(ok)))
	mux.Handle("GET /no/changedStatus", changedStatus(http.HandlerFunc(ok)))
	mux.Handle("GET /no/ownHeader", ownHeader(http.HandlerFunc(ok)))
	mux.Handle("GET /no/ownHeaderVar", ownHeaderVar(http.HandlerFunc(ok)))
	mux.Handle("GET /no/otherAnswer", otherAnswer(http.HandlerFunc(ok)))
	mux.Handle("GET /no/loopGuest", loopGuest(http.HandlerFunc(ok)))
	mux.Handle("GET /no/fieldGuest", fieldGuest(http.HandlerFunc(ok)))
	mux.Handle("GET /no/answerFills", answerFills(http.HandlerFunc(ok)))
	mux.Handle("GET /no/setGuest", setGuest(http.HandlerFunc(ok)))
	mux.Handle("GET /no/indexGuest", indexGuest(http.HandlerFunc(ok)))
	mux.Handle("GET /yes/setOther", setOther(http.HandlerFunc(ok)))
	mux.Handle("GET /no/anonPass", anonPass(http.HandlerFunc(ok)))
	mux.Handle("GET /yes/knownGate", knownGate(http.HandlerFunc(ok)))
	mux.Handle("GET /no/countedStatus", countedStatus(http.HandlerFunc(ok)))
	mux.Handle("GET /no/shortRefuse", shortRefuse(http.HandlerFunc(ok)))
	mux.Handle("GET /yes/setQueryName", setQueryName(http.HandlerFunc(ok)))
	mux.Handle("GET /no/switchedOff", switchedOff(http.HandlerFunc(ok)))
	mux.Handle("GET /no/switchedOr", switchedOr(http.HandlerFunc(ok)))
	mux.Handle("GET /no/switchedErr", switchedErr(http.HandlerFunc(ok)))
	mux.Handle("GET /no/switchedUser", switchedUser(http.HandlerFunc(ok)))
	mux.Handle("GET /yes/lookedUp", lookedUp(http.HandlerFunc(ok)))
	checked(mux)
	if len(os.Args) > 1 {
		var out []string
		for _, p := range []string{"/no/ranged", "/no/loopPost", "/no/concat", "/yes/concatCompare", "/no/splitZero", "/yes/splitTwo", "/no/splitOne", "/yes/fields", "/no/containsEmpty", "/no/containsReverse", "/yes/containsWord", "/yes/foldReverse", "/no/noCookieIs", "/yes/cookieErr", "/no/lenNegative", "/yes/lenOne", "/yes/lenExact", "/no/lenLong", "/no/auditOnly", "/no/maybeRefuse", "/no/earlyRefuse", "/yes/helperRefuse", "/yes/helperStatus", "/yes/bothRefuse", "/no/blankPass", "/no/blankLongPass", "/yes/blankRefuse", "/yes/presentGate", "/yes/validGate", "/no/sprintf", "/no/replaceEmpty", "/yes/cut", "/no/shortDeny", "/yes/shortFirst", "/no/countUp", "/no/addOne", "/no/missingPass", "/yes/missingRefuse", "/no/invalidPass", "/yes/invalidRefuse", "/no/firstOfTwo", "/yes/secondOfTwo", "/yes/twoDeep", "/no/changedStatus", "/no/ownHeader", "/no/ownHeaderVar", "/no/otherAnswer", "/no/loopGuest", "/no/fieldGuest", "/no/answerFills", "/no/setGuest", "/no/indexGuest", "/yes/setOther", "/no/anonPass", "/yes/knownGate", "/no/countedStatus", "/no/shortRefuse", "/yes/setQueryName", "/no/switchedOff", "/no/switchedOr", "/no/switchedErr", "/no/switchedUser", "/yes/lookedUp"} {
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
