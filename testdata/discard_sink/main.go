// Handlers that encode into a package-level variable (issue #943). One that
// holds io.Discard, or another sink, never sends what is encoded into it; one
// that anything else may be stored in might be the response.
package main

import (
	"encoding/json"
	stream "io"
	"io/ioutil"
	"net/http"
	"os"

	"github.com/ehabterra/apispec/testdata/discard_sink/sinks"
)

// Probe is encoded to nowhere.
type Probe struct {
	Size int `json:"size"`
}

// User is, or may be, sent.
type User struct {
	Name string `json:"name"`
}

var (
	sink    stream.Writer = stream.Discard
	untyped               = (stream.Discard)
	old                   = ioutil.Discard
	chained               = sink
	foreign               = sinks.Drop
	console stream.Writer = os.Stderr

	reassigned stream.Writer = stream.Discard
	addressed  stream.Writer = stream.Discard
	unset      stream.Writer
	built                    = build()
	first                    = second
	second     stream.Writer = &relay{}
)

type relay struct{ to stream.Writer }

func (r *relay) Write(p []byte) (int, error) { return r.to.Write(p) }

func build() stream.Writer { return stream.Discard }

func point(w *stream.Writer) { *w = os.Stdout }

func dropDirect(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(stream.Discard).Encode(Probe{})
	w.WriteHeader(http.StatusNoContent)
}

func dropIoutil(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(ioutil.Discard).Encode(Probe{})
	w.WriteHeader(http.StatusNoContent)
}

func dropVar(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(sink).Encode(Probe{})
	w.WriteHeader(http.StatusNoContent)
}

func dropUntyped(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(untyped).Encode(Probe{})
	w.WriteHeader(http.StatusNoContent)
}

func dropOld(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(old).Encode(Probe{})
	w.WriteHeader(http.StatusNoContent)
}

func dropChained(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(chained).Encode(Probe{})
	w.WriteHeader(http.StatusNoContent)
}

func dropForeign(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(foreign).Encode(Probe{})
	w.WriteHeader(http.StatusNoContent)
}

func dropSelector(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(sinks.Drop).Encode(Probe{})
	w.WriteHeader(http.StatusNoContent)
}

func dropConsole(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(console).Encode(Probe{})
	w.WriteHeader(http.StatusNoContent)
}

// dropLocal reaches the variables through locals.
func dropLocal(w http.ResponseWriter, r *http.Request) {
	dst := sink
	again := dst
	_ = json.NewEncoder(again).Encode(Probe{})
	w.WriteHeader(http.StatusNoContent)
}

func dropLocalSelector(w http.ResponseWriter, r *http.Request) {
	var dst stream.Writer = sinks.Drop
	_ = json.NewEncoder(dst).Encode(Probe{})
	w.WriteHeader(http.StatusNoContent)
}

func keepReassigned(w http.ResponseWriter, r *http.Request) {
	reassigned = w
	_ = json.NewEncoder(reassigned).Encode(User{})
}

func keepAddressed(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(addressed).Encode(User{})
}

func keepUnset(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(unset).Encode(User{})
}

func keepBuilt(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(built).Encode(User{})
}

func keepRelay(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(first).Encode(User{})
}

func keepLive(w http.ResponseWriter, r *http.Request) {
	sinks.Live = w
	_ = json.NewEncoder(sinks.Live).Encode(User{})
}

// keepQuiet sends the body unless it is asked not to.
func keepQuiet(w http.ResponseWriter, r *http.Request) {
	var dst stream.Writer = w
	if r.URL.Query().Has("quiet") {
		dst = sink
	}
	_ = json.NewEncoder(dst).Encode(User{})
}

func keepEither(w http.ResponseWriter, r *http.Request) {
	var dst stream.Writer
	if r.URL.Query().Has("quiet") {
		dst = sink
	} else {
		dst = w
	}
	_ = json.NewEncoder(dst).Encode(User{})
}

func keepEitherReversed(w http.ResponseWriter, r *http.Request) {
	var dst stream.Writer
	if r.URL.Query().Has("loud") {
		dst = w
	} else {
		dst = sink
	}
	_ = json.NewEncoder(dst).Encode(User{})
}

func keepQuietDirect(w http.ResponseWriter, r *http.Request) {
	var dst stream.Writer = w
	if r.URL.Query().Has("quiet") {
		dst = stream.Discard
	}
	_ = json.NewEncoder(dst).Encode(User{})
}

// keepReplaced has its sink swapped for the response writer.
func keepReplaced(w http.ResponseWriter, r *http.Request) {
	dst := sink
	replace(&dst, w)
	_ = json.NewEncoder(dst).Encode(User{})
}

func replace(dst *stream.Writer, with stream.Writer) { *dst = with }

// dropTwice reaches one sink by two assignments.
func dropTwice(w http.ResponseWriter, r *http.Request) {
	base := sink
	dst := base
	if r.URL.Query().Has("again") {
		dst = base
	}
	_ = json.NewEncoder(dst).Encode(Probe{})
	w.WriteHeader(http.StatusNoContent)
}

// dropBoth picks between two sinks.
func dropBoth(w http.ResponseWriter, r *http.Request) {
	dst := sink
	if r.URL.Query().Has("console") {
		dst = console
	}
	_ = json.NewEncoder(dst).Encode(Probe{})
	w.WriteHeader(http.StatusNoContent)
}

// keepShadowed writes to its own parameter, which only shares the name.
func keepShadowed(w http.ResponseWriter, r *http.Request) {
	send(w)
}

func send(sink stream.Writer) {
	_ = json.NewEncoder(sink).Encode(User{})
}

// keepShadowedLocal does the same through a local.
func keepShadowedLocal(w http.ResponseWriter, r *http.Request) {
	sendLocal(w)
}

func sendLocal(sink stream.Writer) {
	dst := sink
	_ = json.NewEncoder(dst).Encode(User{})
}

func main() {
	point(&addressed)

	http.HandleFunc("GET /drop/direct", dropDirect)
	http.HandleFunc("GET /drop/ioutil", dropIoutil)
	http.HandleFunc("GET /drop/var", dropVar)
	http.HandleFunc("GET /drop/untyped", dropUntyped)
	http.HandleFunc("GET /drop/old", dropOld)
	http.HandleFunc("GET /drop/chained", dropChained)
	http.HandleFunc("GET /drop/foreign", dropForeign)
	http.HandleFunc("GET /drop/selector", dropSelector)
	http.HandleFunc("GET /drop/console", dropConsole)
	http.HandleFunc("GET /drop/local", dropLocal)
	http.HandleFunc("GET /drop/local-selector", dropLocalSelector)

	http.HandleFunc("GET /keep/reassigned", keepReassigned)
	http.HandleFunc("GET /keep/addressed", keepAddressed)
	http.HandleFunc("GET /keep/unset", keepUnset)
	http.HandleFunc("GET /keep/built", keepBuilt)
	http.HandleFunc("GET /keep/relay", keepRelay)
	http.HandleFunc("GET /keep/live", keepLive)
	http.HandleFunc("GET /drop/both", dropBoth)
	http.HandleFunc("GET /drop/twice", dropTwice)
	http.HandleFunc("GET /keep/replaced", keepReplaced)
	http.HandleFunc("GET /keep/quiet", keepQuiet)
	http.HandleFunc("GET /keep/either", keepEither)
	http.HandleFunc("GET /keep/either-reversed", keepEitherReversed)
	http.HandleFunc("GET /keep/quiet-direct", keepQuietDirect)
	http.HandleFunc("GET /keep/shadowed", keepShadowed)
	http.HandleFunc("GET /keep/shadowed-local", keepShadowedLocal)
	_ = http.ListenAndServe(":8080", nil)
}
