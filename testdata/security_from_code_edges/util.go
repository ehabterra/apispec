package main

import (
	"net/http"
	"strings"
	"unicode"
)

func isBlank(s string) bool { return strings.TrimSpace(s) == "" }
func isBlankLong(s string) bool {
	for _, r := range s {
		if !unicode.IsSpace(r) {
			return false
		}
	}
	return true
}
func present(s string) bool { return s != "" }
func valid(s string) bool {
	for _, k := range []string{"a", "b"} {
		if k == s {
			return true
		}
	}
	return false
}
func audit(w http.ResponseWriter, code int) {}
func refuseMaybe(w http.ResponseWriter) {
	if enabled {
		w.WriteHeader(401)
	}
}
func refuseEarly(w http.ResponseWriter) {
	if !enabled {
		return
	}
	w.WriteHeader(401)
}
func writeError(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(code)
	if _, err := w.Write([]byte(msg)); err != nil {
		println(err)
	}
}
func deny(w http.ResponseWriter) { writeError(w, http.StatusUnauthorized, "no") }
func denyBoth(w http.ResponseWriter) {
	if enabled {
		writeError(w, 401, "json")
	} else {
		http.Error(w, "text", 401)
	}
}
