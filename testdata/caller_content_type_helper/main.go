package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/render"
)

type Problem struct {
	Title string `json:"title"`
}

type Item struct {
	ID string `json:"id"`
}

// writeRaw sends bytes under the status it is given. It declares no media
// type: the handler that calls it does.
func writeRaw(w http.ResponseWriter, status int, b []byte) {
	w.WriteHeader(status)
	_, _ = w.Write(b)
}

// writeJSON encodes under the status it is given. json.Encoder writes no
// Content-Type, so the body goes out under whatever the caller declared.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writeBytes writes bytes and no status.
func writeBytes(w http.ResponseWriter, b []byte) {
	_, _ = w.Write(b)
}

// sendRaw and sendJSON put one more frame between the declaration and the
// write.
func sendRaw(w http.ResponseWriter, status int, b []byte) {
	writeRaw(w, status, b)
}

func sendJSON(w http.ResponseWriter, status int, v any) {
	writeJSON(w, status, v)
}

// writeOwn declares its own media type, replacing the caller's.
func writeOwn(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// renderErr goes through render.JSON, which sets Content-Type itself.
func renderErr(w http.ResponseWriter, r *http.Request, status int, v any) {
	render.Status(r, status)
	render.JSON(w, r, v)
}

// failIf writes an error only on one path: the caller's declaration still goes
// out under the caller's own status on the other.
func failIf(w http.ResponseWriter, fail bool) {
	if fail {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(Problem{Title: "bad"})
	}
}

// writeMaybeText declares a media type of its own on one branch only: which
// one the bytes go out under is not known, and the caller's is no answer.
func writeMaybeText(w http.ResponseWriter, status int, b []byte) {
	if len(b) == 0 {
		w.Header().Set("Content-Type", "text/plain")
	}
	w.WriteHeader(status)
	_, _ = w.Write(b)
}

var errNotExist = errors.New("not exist")

// plainError declares its own media type before writing the status: an
// error helper reached after a caller's declaration replaces it.
func plainError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(msg))
}

func notFound(w http.ResponseWriter) {
	plainError(w, http.StatusNotFound, "not found")
}

// serverError picks the status from the error, one frame above the helper
// that declares.
func serverError(w http.ResponseWriter, err error) {
	if errors.Is(err, errNotExist) {
		notFound(w)
		return
	}
	plainError(w, http.StatusInternalServerError, err.Error())
}

// htmlError declares text/html only when nothing was declared before it, so
// a caller's declaration is still what goes out.
func htmlError(w http.ResponseWriter, status int) {
	if w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", "text/html")
	}
	w.WriteHeader(status)
	_, _ = w.Write([]byte("<p>error</p>"))
}

// writeFeed declares the feed's media type, then hands a failed write to
// an error helper that declares its own.
func writeFeed(w http.ResponseWriter, atom bool) {
	if atom {
		w.Header().Set("Content-Type", "application/atom+xml")
		if _, err := w.Write([]byte("<feed/>")); err != nil {
			serverError(w, err)
		}
	} else {
		w.Header().Set("Content-Type", "application/rss+xml")
		if _, err := w.Write([]byte("<rss/>")); err != nil {
			serverError(w, err)
		}
	}
}

func lookup(r *http.Request) error {
	if r.URL.Query().Get("user") == "" {
		return errNotExist
	}
	return nil
}

// feed answers a failed lookup before any declaration, then has writeFeed
// declare the feed's type.
func feed(w http.ResponseWriter, r *http.Request) {
	if err := lookup(r); err != nil {
		notFound(w)
		return
	}
	writeFeed(w, r.URL.Query().Get("format") == "atom")
}

// feedHTML is feed with an error helper that keeps a declaration already
// made.
func feedHTML(w http.ResponseWriter, r *http.Request) {
	if err := lookup(r); err != nil {
		htmlError(w, http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/atom+xml")
	if _, err := w.Write([]byte("<feed/>")); err != nil {
		htmlError(w, http.StatusInternalServerError)
	}
}

func declaredRaw(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/pdf")
	writeRaw(w, http.StatusCreated, []byte("%PDF"))
}

// inlineRaw is declaredRaw with the helper's statements written in the
// handler: the helper form must document what this one does.
func inlineRaw(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/pdf")
	w.WriteHeader(http.StatusCreated)
	_, _ = w.Write([]byte("%PDF"))
}

// tentative declares the media type a serializer produces, then has the
// helper write raw bytes under it.
func tentative(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	writeRaw(w, http.StatusCreated, []byte("{}"))
}

func declaredJSON(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/problem+json")
	writeJSON(w, http.StatusForbidden, Problem{Title: "forbidden"})
}

func deepRaw(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/csv")
	sendRaw(w, http.StatusCreated, []byte("id\n1\n"))
}

func deepJSON(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/problem+json")
	sendJSON(w, http.StatusConflict, Problem{Title: "conflict"})
}

// oneArm declares only when asked: the bytes may or may not go out as PDF.
func oneArm(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("pdf") != "" {
		w.Header().Set("Content-Type", "application/pdf")
	}
	writeRaw(w, http.StatusAccepted, []byte("%PDF"))
}

// declaredAfter sets the header once the helper has already sent the body.
func declaredAfter(w http.ResponseWriter, _ *http.Request) {
	writeRaw(w, http.StatusCreated, []byte("%PDF"))
	w.Header().Set("Content-Type", "application/pdf")
}

// committed writes the status before declaring: the headers are on the wire,
// and the declaration has no effect on the bytes the helper writes.
func committed(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusCreated)
	w.Header().Set("Content-Type", "application/pdf")
	writeBytes(w, []byte("%PDF"))
}

func ownType(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/csv")
	writeOwn(w, http.StatusInternalServerError, Problem{Title: "failed"})
}

func renderType(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv")
	renderErr(w, r, http.StatusBadGateway, Problem{Title: "upstream"})
}

func conditionalHelper(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/problem+json")
	failIf(w, r.URL.Query().Get("fail") != "")
}

func ownBranch(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/pdf")
	writeMaybeText(w, http.StatusCreated, []byte("%PDF"))
}

// streamOrRaw streams under the status already in effect on one path and
// writes a 201 with bytes on the other.
func streamOrRaw(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("stream") != "" {
		_, _ = io.Copy(w, r.Body)
		return
	}
	w.WriteHeader(http.StatusCreated)
	_, _ = w.Write([]byte("a,b"))
}

// failOrRaw exits early with a response of its own before the bytes.
func failOrRaw(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("fail") != "" {
		http.Error(w, "bad", http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusCreated)
	_, _ = w.Write([]byte("a,b"))
}

func streamHelper(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv")
	streamOrRaw(w, r)
}

func inlineStream(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv")
	if r.URL.Query().Get("stream") != "" {
		_, _ = io.Copy(w, r.Body)
		return
	}
	w.WriteHeader(http.StatusCreated)
	_, _ = w.Write([]byte("a,b"))
}

func failHelper(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv")
	failOrRaw(w, r)
}

// overridden sets the Content-Type twice before the helper writes: only the
// second is ever sent.
func overridden(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Type", "application/zip")
	writeRaw(w, http.StatusCreated, []byte("PK"))
}

func inlineOverridden(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Type", "application/zip")
	w.WriteHeader(http.StatusCreated)
	_, _ = w.Write([]byte("PK"))
}

// undeclared shares writeJSON with declaredJSON and declares nothing.
func undeclared(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusAccepted, Item{ID: "1"})
}

func main() {
	r := chi.NewRouter()
	r.Get("/raw", declaredRaw)
	r.Get("/inline-raw", inlineRaw)
	r.Get("/tentative", tentative)
	r.Get("/problem", declaredJSON)
	r.Get("/deep-raw", deepRaw)
	r.Get("/deep-json", deepJSON)
	r.Get("/one-arm", oneArm)
	r.Get("/after", declaredAfter)
	r.Get("/committed", committed)
	r.Get("/own-type", ownType)
	r.Get("/render-type", renderType)
	r.Get("/undeclared", undeclared)
	r.Get("/conditional-helper", conditionalHelper)
	r.Get("/own-branch", ownBranch)
	r.Get("/feed", feed)
	r.Get("/feed-html", feedHTML)
	r.Get("/stream-helper", streamHelper)
	r.Get("/inline-stream", inlineStream)
	r.Get("/fail-helper", failHelper)
	r.Get("/overridden", overridden)
	r.Get("/inline-overridden", inlineOverridden)
	_ = http.ListenAndServe(":8080", r)
}
