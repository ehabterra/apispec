// Package respond stands for a third-party response helper: the analysed project
// only sees calls to it.
package respond

import (
	"net/http"
)

func Fail(w http.ResponseWriter, status int, msg string) {
	w.WriteHeader(status)
	_, _ = w.Write([]byte(msg))
}

// Note records a status and writes nothing.
func Note(status int, msg string) {}
