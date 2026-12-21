// Fixture: write-destination gating by PROVENANCE (issue #170). An encode is the
// operation response only when its destination traces back — through parameters,
// assignments, and struct construction — to the handler's response-writer
// parameter `w`. A value encoded to any other sink (a bytes.Buffer, a hash,
// io.Discard) is not the response. The response writer's identity is already in
// the code (the `w` parameter); classification is value-flow tracking, not type
// guessing. Mirror of the request-body source gating (#153, which traces a
// decoder's source to r.Body).
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
)

// User is the real response body; Secret must never reach the response.
type User struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Secret struct {
	Token string `json:"token"`
}

// loggingWriter is a custom ResponseWriter wrapper embedding the real writer.
type loggingWriter struct {
	http.ResponseWriter
}

// encodeTo is a generic helper whose destination is an io.Writer parameter.
func encodeTo(dst io.Writer, v any) { _ = json.NewEncoder(dst).Encode(v) }

func makeBuffer() *bytes.Buffer { return &bytes.Buffer{} }

// newLoggingWriter is a CONSTRUCTOR-FUNCTION wrapper around w (the common
// middleware pattern). The writer flows into the call, so the result wraps it.
func newLoggingWriter(w http.ResponseWriter) *loggingWriter { return &loggingWriter{w} }

// --- KEEP: the destination traces to the response writer w ---

// getDirect writes straight to w.
func getDirect(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(User{ID: "1"})
}

// getViaHelper threads w through an io.Writer helper parameter.
func getViaHelper(w http.ResponseWriter, r *http.Request) {
	encodeTo(w, User{ID: "2"})
}

// getViaAssign encodes through a local aliased to w.
func getViaAssign(w http.ResponseWriter, r *http.Request) {
	dst := w
	_ = json.NewEncoder(dst).Encode(User{ID: "3"})
}

// getViaWrapper encodes to a wrapper struct constructed around w.
func getViaWrapper(w http.ResponseWriter, r *http.Request) {
	lw := &loggingWriter{w}
	_ = json.NewEncoder(lw).Encode(User{ID: "4"})
}

// getViaCtorWrapper encodes to a wrapper built by a CONSTRUCTOR FUNCTION — the
// writer flows through the call argument, so the response must be kept (the
// regression that dropped these was surfacing as spurious `default` statuses).
func getViaCtorWrapper(w http.ResponseWriter, r *http.Request) {
	lw := newLoggingWriter(w)
	_ = json.NewEncoder(lw).Encode(User{ID: "5"})
}

// --- DROP: the destination is a sink unrelated to w ---

// leakBuffer encodes to a bytes.Buffer.
func leakBuffer(w http.ResponseWriter, r *http.Request) {
	var buf bytes.Buffer
	encodeTo(&buf, Secret{Token: "shh"})
	_, _ = w.Write([]byte("ok"))
}

// leakHash encodes into a hash.
func leakHash(w http.ResponseWriter, r *http.Request) {
	h := sha256.New()
	_ = json.NewEncoder(h).Encode(Secret{Token: "shh"})
	_, _ = w.Write([]byte("ok"))
}

// leakDiscard encodes to io.Discard.
func leakDiscard(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(io.Discard).Encode(Secret{Token: "shh"})
	_, _ = w.Write([]byte("ok"))
}

// leakConstructed encodes to a buffer returned by a constructor.
func leakConstructed(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(makeBuffer()).Encode(Secret{Token: "shh"})
	_, _ = w.Write([]byte("ok"))
}

// leakRecorder encodes to a locally-built httptest recorder — writer-typed but
// NOT the handler's w, so it has no response provenance.
func leakRecorder(w http.ResponseWriter, r *http.Request) {
	rec := httptest.NewRecorder()
	_ = json.NewEncoder(rec).Encode(Secret{Token: "shh"})
	_, _ = w.Write([]byte("ok"))
}

func printGreeting(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintf(w, "hello %d", 1)
}

func printPage(w http.ResponseWriter, r *http.Request) {
	fmt.Fprint(w, "<!DOCTYPE html><p>hi</p>")
}

func printChunks(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusCreated)
	fmt.Fprint(w, "<!DOCTYPE html>")
	w.Write([]byte("hello"))
}

func printBuffered(w http.ResponseWriter, r *http.Request) {
	var buf bytes.Buffer
	fmt.Fprint(&buf, "ok")
	w.Header().Set("Content-Type", "text/csv")
	w.WriteHeader(http.StatusCreated)
	buf.WriteTo(w)
}

func printWithPrefix(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusCreated)
	if r.Host != "" {
		w.Write([]byte("created: "))
	}
	fmt.Fprintln(w, "ok")
}

func printLine(w http.ResponseWriter, r *http.Request) {
	const msg = "ok"
	fmt.Fprintln(w, msg)
}

// The writer is a value being printed, not the destination.
func printLocal(w http.ResponseWriter, r *http.Request) {
	var buf bytes.Buffer
	fmt.Fprintf(&buf, "writer: %T", w)
	local := struct{ dst http.ResponseWriter }{httptest.NewRecorder()}
	fmt.Fprint(local.dst, "recorded")
	log := struct{ dst io.Writer }{&buf}
	fmt.Fprint(log.dst, "entry")
	w.WriteHeader(http.StatusAccepted)
}

func writeTo(out io.Writer) {
	fmt.Fprint(out, "ready")
}

func printRuntime(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintf(w, " %s", r.URL.Query().Get("body"))
}

func printToDiscard(dst io.Writer) {
	dst = io.Discard
	fmt.Fprint(dst, "ok")
}

func printToSaved(dst io.Writer) {
	saved := dst
	var buf bytes.Buffer
	dst = &buf
	fmt.Fprint(dst, "ok")
	buf.WriteTo(saved)
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /greeting", printGreeting)
	mux.HandleFunc("GET /page", printPage)
	mux.HandleFunc("GET /chunks", printChunks)
	mux.HandleFunc("GET /buffered", printBuffered)
	mux.HandleFunc("GET /page-parts", func(w http.ResponseWriter, r *http.Request) {
		var buf bytes.Buffer
		fmt.Fprint(&buf, "<ht")
		fmt.Fprint(&buf, "ml>")
		buf.WriteTo(w)
	})
	mux.HandleFunc("GET /partial", func(w http.ResponseWriter, r *http.Request) {
		var buf bytes.Buffer
		fmt.Fprint(&buf, "<ht")
		if r.URL.Query().Has("discard") {
			io.Copy(io.Discard, &buf)
		}
		fmt.Fprint(&buf, "ml>")
		buf.WriteTo(w)
	})
	mux.HandleFunc("/by-method", func(w http.ResponseWriter, r *http.Request) {
		var buf bytes.Buffer
		fmt.Fprint(&buf, "ok")
		switch r.Method {
		case http.MethodGet:
			buf.WriteTo(w)
		case http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		}
	})
	mux.HandleFunc("GET /full-prefix", func(w http.ResponseWriter, r *http.Request) {
		const block = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
		var buf bytes.Buffer
		fmt.Fprint(&buf, block, block, block, block, block, block, block, block)
		if r.URL.Query().Has("discard") {
			buf.WriteTo(io.Discard)
		}
		fmt.Fprint(&buf, "<html>")
		buf.WriteTo(w)
	})
	mux.HandleFunc("GET /redirected", func(w http.ResponseWriter, r *http.Request) {
		printToDiscard(w)
		w.WriteHeader(http.StatusAccepted)
	})
	mux.HandleFunc("GET /saved", func(w http.ResponseWriter, r *http.Request) {
		printToSaved(w)
	})
	mux.HandleFunc("GET /send", func(w http.ResponseWriter, r *http.Request) {
		var buf bytes.Buffer
		fmt.Fprint(&buf, "ok")
		switch r.URL.Query().Get("mode") {
		case "drop":
			buf.WriteTo(io.Discard)
		case "skip":
			io.Copy(io.Discard, &buf)
		default:
			buf.WriteTo(w)
		}
	})
	mux.HandleFunc("GET /consumed", func(w http.ResponseWriter, r *http.Request) {
		var buf bytes.Buffer
		fmt.Fprint(&buf, "draft")
		w.WriteHeader(http.StatusAccepted)
		switch r.URL.Query().Get("mode") {
		case "skip":
			buf.WriteTo(io.Discard)
			return
		default:
			io.Copy(io.Discard, &buf)
		}
		buf.WriteTo(w)
	})
	mux.HandleFunc("GET /maybe", func(w http.ResponseWriter, r *http.Request) {
		var buf bytes.Buffer
		fmt.Fprint(&buf, "ok")
		if r.URL.Query().Has("discard") {
			buf.WriteTo(io.Discard)
			return
		}
		buf.WriteTo(w)
	})
	mux.HandleFunc("GET /reassign", func(w http.ResponseWriter, r *http.Request) {
		var dst io.Writer = w
		fmt.Fprint(dst, "ok")
		dst = io.Discard
		fmt.Fprint(dst, "<html>")
	})
	mux.HandleFunc("GET /prefix", printWithPrefix)
	mux.HandleFunc("GET /line", printLine)
	mux.HandleFunc("GET /local", printLocal)
	mux.HandleFunc("GET /log", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(os.Stderr, "accepted")
		w.WriteHeader(http.StatusAccepted)
	})
	mux.HandleFunc("GET /out", func(w http.ResponseWriter, r *http.Request) {
		writeTo(w)
	})
	mux.HandleFunc("GET /scratch", func(w http.ResponseWriter, r *http.Request) {
		var buf bytes.Buffer
		writeTo(&buf)
		w.WriteHeader(http.StatusAccepted)
	})
	mux.HandleFunc("GET /runtime", printRuntime)
	mux.HandleFunc("GET /draft", func(w http.ResponseWriter, r *http.Request) {
		var preview bytes.Buffer
		var dst io.Writer = &preview
		fmt.Fprint(dst, "<html>draft")
		w.Header().Set("Content-Type", "text/csv")
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte("title,preview\ndraft," + preview.String()))
	})
	mux.HandleFunc("GET /published", func(w http.ResponseWriter, r *http.Request) {
		var dst io.Writer = w
		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(dst, "ready")
	})
	mux.HandleFunc("GET /direct", getDirect)
	mux.HandleFunc("GET /helper", getViaHelper)
	mux.HandleFunc("GET /assign", getViaAssign)
	mux.HandleFunc("GET /wrapper", getViaWrapper)
	mux.HandleFunc("GET /ctor-wrapper", getViaCtorWrapper)
	mux.HandleFunc("POST /leak-buffer", leakBuffer)
	mux.HandleFunc("POST /leak-hash", leakHash)
	mux.HandleFunc("POST /leak-discard", leakDiscard)
	mux.HandleFunc("POST /leak-constructed", leakConstructed)
	mux.HandleFunc("POST /leak-recorder", leakRecorder)
	_ = http.ListenAndServe(":8080", mux)
}
