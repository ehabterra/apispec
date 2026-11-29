// A status the handler writes before calling a helper that sends the body
// (issue #622). The handler's WriteHeader sits in the handler's frame and the
// body in the helper's, so pairing, which looked for a status on the body's own
// frame only, left every such body unpaired: the 202 went out bodyless, one body
// took the implicit 200 and the other was dropped colliding with it.
//
// A write that dominates the call into the helper dominates everything the
// helper runs, so the body goes out under it.
package main

import (
	"encoding/json"
	"net/http"
	"strconv"
)

// Item is the success body.
type Item struct {
	ID string `json:"id"`
}

// Err is the failure body.
type Err struct {
	Message string `json:"message"`
}

func noop() {}

// writeItemIf sends Item on one arm only.
func writeItemIf(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("q") != "" {
		_ = json.NewEncoder(w).Encode(Item{})
	} else {
		noop()
	}
}

// writeErrElse sends Err on the other arm only.
func writeErrElse(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("q") != "" {
		noop()
	} else {
		_ = json.NewEncoder(w).Encode(Err{})
	}
}

// writeItemReturn sends Item and leaves early.
func writeItemReturn(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("q") != "" {
		_ = json.NewEncoder(w).Encode(Item{})
		return
	}
	noop()
}

// writeErr always sends Err.
func writeErr(w http.ResponseWriter) {
	_ = json.NewEncoder(w).Encode(Err{})
}

// writeItem always sends Item.
func writeItem(w http.ResponseWriter) {
	_ = json.NewEncoder(w).Encode(Item{})
}

// branchy writes the status, then hands both arms' bodies to helpers.
func branchy(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusAccepted)
	writeItemIf(w, r)
	writeErrElse(w, r)
}

// early writes the status, then calls a helper that may return early and one
// that always writes.
func early(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusAccepted)
	writeItemReturn(w, r)
	writeErr(w)
}

// Svc is a receiver whose methods send the bodies.
type Svc struct{}

func (s *Svc) itemIf(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("q") != "" {
		_ = json.NewEncoder(w).Encode(Item{})
	} else {
		noop()
	}
}

func (s *Svc) errElse(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("q") != "" {
		noop()
	} else {
		_ = json.NewEncoder(w).Encode(Err{})
	}
}

// methods is branchy with the helpers as methods.
func (s *Svc) methods(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusAccepted)
	s.itemIf(w, r)
	s.errElse(w, r)
}

// nested reaches the body two calls below the status write.
func nested(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusCreated)
	relay(w)
}

func relay(w http.ResponseWriter) {
	writeItem(w)
}

// statusAfter writes its status only after the helper has sent the body, so
// the body does not go out under it.
func statusAfter(w http.ResponseWriter, r *http.Request) {
	writeItem(w)
	w.WriteHeader(http.StatusAccepted)
}

// branchStatus writes its status on one arm only, which does not dominate the
// helper call below it.
func branchStatus(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("bad") != "" {
		w.WriteHeader(http.StatusBadRequest)
	}
	writeItem(w)
}

// ownStatus: a status the helper writes itself is the nearest one to its body,
// and decides it, as a second write does within one function.
func ownStatus(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusAccepted)
	writeConflict(w)
}

func writeConflict(w http.ResponseWriter) {
	w.WriteHeader(http.StatusConflict)
	_ = json.NewEncoder(w).Encode(Err{})
}

// guarded writes its status, then leaves early on an arm with its own status:
// the arm never reaches the helper call, so the status above it still does.
func guarded(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusAccepted)
	if r.URL.Query().Get("bad") != "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	writeItem(w)
}

// respondItem is a shared responder: the status comes from its caller and the
// body from a helper below it.
func respondItem(w http.ResponseWriter, status int) {
	w.WriteHeader(status)
	writeItem(w)
}

func sharedCreated(w http.ResponseWriter, r *http.Request) {
	respondItem(w, http.StatusCreated)
}

func sharedConflict(w http.ResponseWriter, r *http.Request) {
	respondItem(w, http.StatusConflict)
}

// unread writes a status read from the request: the body below goes out under
// it, which is not the implicit 200 even though its value is unknown.
func unread(w http.ResponseWriter, r *http.Request) {
	code, _ := strconv.Atoi(r.URL.Query().Get("code"))
	w.WriteHeader(code)
	writeItem(w)
}

// respondBoth is a shared responder that sends its own body and then a
// helper's, on one path. Its body claims the status traced in from the caller;
// the helper's is a second response on that path and does not claim it again.
func respondBoth(w http.ResponseWriter, status int) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(Item{})
	writeErr(w)
}

func sharedBoth(w http.ResponseWriter, r *http.Request) {
	respondBoth(w, http.StatusCreated)
}

// ownThenHelper is respondBoth with the status written in the handler itself.
func ownThenHelper(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(Item{})
	writeErr(w)
}

// helperThenOwn sends the helper's body on an arm that returns before the
// frame's own body, so the two never go out together.
func helperThenOwn(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusAccepted)
	if r.URL.Query().Get("bad") != "" {
		writeErr(w)
		return
	}
	_ = json.NewEncoder(w).Encode(Item{})
}

// writeItemGuarded leaves early under its own status; the body below that arm
// never follows it.
func writeItemGuarded(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("bad") != "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	_ = json.NewEncoder(w).Encode(Item{})
}

func guardedHelper(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusAccepted)
	writeItemGuarded(w, r)
}

// writeItemMaybe writes its own status on an arm that falls through to the
// body, so that status may be the one the body goes out under.
func writeItemMaybe(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("bad") != "" {
		w.WriteHeader(http.StatusBadRequest)
	}
	_ = json.NewEncoder(w).Encode(Item{})
}

func maybeHelper(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusAccepted)
	writeItemMaybe(w, r)
}

func main() {
	s := &Svc{}
	http.HandleFunc("/branchy", branchy)
	http.HandleFunc("/early", early)
	http.HandleFunc("/methods", s.methods)
	http.HandleFunc("/nested", nested)
	http.HandleFunc("/status-after", statusAfter)
	http.HandleFunc("/branch-status", branchStatus)
	http.HandleFunc("/own-status", ownStatus)
	http.HandleFunc("/guarded", guarded)
	http.HandleFunc("/shared-created", sharedCreated)
	http.HandleFunc("/shared-conflict", sharedConflict)
	http.HandleFunc("/unread", unread)
	http.HandleFunc("/shared-both", sharedBoth)
	http.HandleFunc("/own-then-helper", ownThenHelper)
	http.HandleFunc("/helper-then-own", helperThenOwn)
	http.HandleFunc("/guarded-helper", guardedHelper)
	http.HandleFunc("/maybe-helper", maybeHelper)
	http.HandleFunc("/closure", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		writeItem(w)
	})
	_ = http.ListenAndServe(":8080", nil)
}
