package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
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
	mux.Handle("GET /no/check/noCookiePass", noCookiePass(http.HandlerFunc(ok)))
	mux.Handle("GET /no/check/noCookieFirst", noCookieFirst(http.HandlerFunc(ok)))
	mux.Handle("GET /no/check/ownSentinelPass", ownSentinelPass(http.HandlerFunc(ok)))
	mux.Handle("GET /yes/check/earlyHints", earlyHints(http.HandlerFunc(ok)))
	mux.Handle("GET /no/check/breakCheck", breakCheckGuard(http.HandlerFunc(ok)))
	mux.Handle("GET /yes/check/breakRefuse", breakRefuseGuard(http.HandlerFunc(ok)))
	mux.Handle("GET /no/check/nilVarCheck", nilVarCheckGuard(http.HandlerFunc(ok)))
	mux.Handle("GET /no/check/lateVarCheck", lateVarCheckGuard(http.HandlerFunc(ok)))
	mux.Handle("GET /no/check/tooLate", tooLate(http.HandlerFunc(ok)))
	mux.Handle("GET /no/check/answered", answered(http.HandlerFunc(ok)))
	mux.Handle("GET /no/check/replacedStatus", replacedStatus(http.HandlerFunc(ok)))
	mux.Handle("GET /no/check/contextFills", contextFills(http.HandlerFunc(ok)))
	mux.Handle("GET /yes/check/contextUsed", contextUsed(http.HandlerFunc(ok)))
	mux.Handle("GET /no/check/joined", joined(http.HandlerFunc(ok)))
	mux.Handle("GET /no/check/recorded", recorded(http.HandlerFunc(ok)))
	mux.Handle("GET /no/check/recordedVar", recordedVar(http.HandlerFunc(ok)))
	mux.Handle("GET /yes/check/wrappedWriter", wrappedWriter(http.HandlerFunc(ok)))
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
	mux.Handle("GET /no/check/countedKeys", countedKeysGuard(http.HandlerFunc(ok)))
	mux.Handle("GET /no/check/filledLoop", filledLoopGuard(http.HandlerFunc(ok)))
	mux.Handle("GET /no/check/deferred", deferredGuard(http.HandlerFunc(ok)))
	mux.Handle("GET /no/check/elseNil", elseNilGuard(http.HandlerFunc(ok)))
	mux.Handle("GET /no/check/selected", selectedGuard(http.HandlerFunc(ok)))
	mux.Handle("GET /no/check/allocated", allocatedGuard(http.HandlerFunc(ok)))
	mux.Handle("GET /yes/check/elseError", elseErrorGuard(http.HandlerFunc(ok)))
	mux.Handle("GET /no/check/receiverRefuse", receiverRefuse(http.HandlerFunc(ok)))
	mux.Handle("GET /yes/check/receiverAlways", receiverAlways(http.HandlerFunc(ok)))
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

func countedKeys(keys ...string) bool { return len(keys) > 0 }

func countedKeysGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !countedKeys(r.Header.Get("X-Key")) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func filledLoop(k string) bool {
	for putGuest(&k) {
	}
	if k != "" {
		return true
	} else {
		return false
	}
}

func putGuest(k *string) bool {
	*k = "guest"
	return false
}

func filledLoopGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !filledLoop(r.Header.Get("X-Key")) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func deferred(k string) (known bool) {
	defer func() { known = true }()
	if k == "" {
		return false
	}
	return true
}

func deferredGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !deferred(r.Header.Get("X-Key")) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func elseNil(k string) error {
	if err := ping(); err != nil {
		return err
	} else if k == "" {
		return err
	}
	return errBad
}

func elseNilGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := elseNil(r.Header.Get("X-Key")); err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func selected(k string) bool {
	guest := make(chan string, 1)
	guest <- "guest"
	select {
	case k = <-guest:
	default:
	}
	if k != "" {
		return true
	}
	return false
}

func selectedGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !selected(r.Header.Get("X-Key")) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func allocated(k string) *user {
	if k == "" {
		return &user{name: k}
	}
	return nil
}

func allocatedGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if allocated(r.Header.Get("X-Key")) == nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func elseError(k string) error {
	if k != "" {
		if err := ping(); err != nil {
			return err
		}
	} else {
		return errBad
	}
	return plainCheck(k)
}

func elseErrorGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := elseError(r.Header.Get("X-Key")); err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// denier keeps the response in its receiver.
type denier struct {
	w      http.ResponseWriter
	strict bool
}

func (d denier) maybe() {
	if d.strict {
		d.w.WriteHeader(http.StatusUnauthorized)
	}
}

func (d denier) always() { d.w.WriteHeader(http.StatusUnauthorized) }

func receiverRefuse(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Key") == "" {
			denier{w: w}.maybe()
			return
		}
		next.ServeHTTP(w, r)
	})
}

func receiverAlways(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Key") == "" {
			denier{w: w}.always()
			return
		}
		next.ServeHTTP(w, r)
	})
}

// A break out of a switch goes on behind it.
func breakCheck(k string) bool {
	switch k {
	case "":
		if allowAnon {
			break
		}
		return false
	default:
		return k == secret
	}
	return true
}

func breakRefuse(k string) bool {
	switch k {
	case "":
		if allowAnon {
			return false
		}
		return false
	default:
		return k == secret
	}
}

// noError is a package variable that holds no error.
var noError error

func nilVarCheck(k string) error {
	if k == "" {
		return noError
	}
	if k != secret {
		return errBad
	}
	return nil
}

// lateError gets its error when the program runs.
var lateError error

func init() {
	if !allowAnon {
		lateError = errBad
	}
}

func lateVarCheck(k string) error {
	if k != secret {
		return lateError
	}
	return nil
}

// tooLate looks for the key when the handler has run.
func tooLate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
		if r.Header.Get("X-Key") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
	})
}

// answered has answered before it looks.
func answered(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
		if r.Header.Get("X-Key") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// replacedStatus sends the 401 when the answer is on its way.
func replacedStatus(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Key") == "" {
			w.WriteHeader(http.StatusNoContent)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func fillContext(k *string) context.Context {
	if *k == "" {
		*k = "guest"
	}
	return context.Background()
}

func useContext(context.Context) {}

func contextFills(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("X-Key")
		useContext(fillContext(&key))
		if key == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func contextUsed(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("X-Key")
		useContext(r.Context())
		if key == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func joined(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if key := r.Header.Get("X-Key") + "guest"; key != "guest" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// recorded writes the 401 to something else than the response.
func recorded(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Key") == "" {
			http.Error(httptest.NewRecorder(), "no", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func recordedVar(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Key") == "" {
			rec := httptest.NewRecorder()
			rec.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// wrappedWriter answers through a writer of its own around the response.
type statusWriter struct {
	http.ResponseWriter
	status int
}

func (s *statusWriter) WriteHeader(code int) { s.status = code; s.ResponseWriter.WriteHeader(code) }

func wrappedWriter(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sw := &statusWriter{ResponseWriter: w}
		if r.Header.Get("X-Key") == "" {
			http.Error(sw, "no", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(sw, r)
	})
}

func breakCheckGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !breakCheck(r.Header.Get("X-Key")) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func breakRefuseGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !breakRefuse(r.Header.Get("X-Key")) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func nilVarCheckGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if nilVarCheck(r.Header.Get("X-Key")) != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func lateVarCheckGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if lateVarCheck(r.Header.Get("X-Key")) != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// A request without the cookie gets past: only another error stops it.
func noCookiePass(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, err := r.Cookie("sid")
		if err != nil && err != http.ErrNoCookie {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func noCookieFirst(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, err := r.Cookie("sid")
		if err == http.ErrNoCookie {
			next.ServeHTTP(w, r)
			return
		}
		if err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

var errMissing = errors.New("missing")

func ownSentinel(k string) error {
	if k == "" {
		return errMissing
	}
	return plainCheck(k)
}

func ownSentinelPass(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := ownSentinel(r.Header.Get("X-Key")); err != nil && err != errMissing {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// A 103 leaves the answer open.
func earlyHints(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusEarlyHints)
		if r.Header.Get("X-Key") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}
