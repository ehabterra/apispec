// Package write has helpers that take the writer and the body alone.
package write

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/http"
)

// The write that counts where the name did, beside a direct one.
func XML(w http.ResponseWriter, v any) { _ = xml.NewEncoder(w).Encode(v) }

// The local that hides the parameter is the status, not the parameter.
func JSON(w http.ResponseWriter, v any) {
	{
		v := 200
		w.WriteHeader(v)
	}
	var b bytes.Buffer
	_ = json.NewEncoder(&b).Encode(v)
	fmt.Fprintf(w, "%s", b.String())
}

// Bytes under a type the helper declares, which is not the name's.
func HTML(w http.ResponseWriter, b []byte) {
	w.Header().Set("Content-Type", "text/plain")
	_, _ = w.Write(b)
}

// Nothing here declares a type, so the name is all there is.
func String(w http.ResponseWriter, b []byte) { _, _ = w.Write(b) }

func Data(w http.ResponseWriter, b []byte) {
	w.Header().Set("Content-Type", "application/pdf")
	_, _ = w.Write(b)
}
