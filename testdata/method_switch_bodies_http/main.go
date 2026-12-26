// Package main reads a request body in more than one arm of an r.Method
// dispatch: every verb keeps the body its own arm reads (issue #834).
package main

import (
	"encoding/json"
	"net/http"
)

type CreateReq struct {
	N string `json:"n"`
}

type UpdateReq struct {
	M string `json:"m"`
}

type Item struct {
	ID string `json:"id"`
}

func create(w http.ResponseWriter, r *http.Request) {
	var q CreateReq
	_ = json.NewDecoder(r.Body).Decode(&q)
	w.WriteHeader(http.StatusCreated)
}

func update(w http.ResponseWriter, r *http.Request) {
	var q UpdateReq
	_ = json.NewDecoder(r.Body).Decode(&q)
	w.WriteHeader(http.StatusOK)
}

func decode(r *http.Request, v any) {
	_ = json.NewDecoder(r.Body).Decode(v)
}

// helpers reads each body in a function its arm calls.
func helpers(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		create(w, r)
	case http.MethodPut:
		update(w, r)
	case http.MethodGet:
		_ = json.NewEncoder(w).Encode(Item{})
	}
}

// inline reads each body in the arm, in an if chain.
func inline(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPut {
		var q UpdateReq
		_ = json.NewDecoder(r.Body).Decode(&q)
		w.WriteHeader(http.StatusOK)
	} else if r.Method == http.MethodPost {
		var q CreateReq
		_ = json.NewDecoder(r.Body).Decode(&q)
		w.WriteHeader(http.StatusCreated)
	}
}

// sharedHelper decodes a different type through one helper.
func sharedHelper(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		var q CreateReq
		decode(r, &q)
		w.WriteHeader(http.StatusCreated)
	case http.MethodPut:
		var q UpdateReq
		decode(r, &q)
		w.WriteHeader(http.StatusOK)
	}
}

// sameHelper calls one function, with one type, from both arms.
func sameHelper(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		create(w, r)
	case http.MethodPut:
		create(w, r)
	case http.MethodDelete:
		w.WriteHeader(http.StatusNoContent)
	}
}

// ahead reads the body before it looks at the verb.
func ahead(w http.ResponseWriter, r *http.Request) {
	var q CreateReq
	_ = json.NewDecoder(r.Body).Decode(&q)
	switch r.Method {
	case http.MethodPost:
		w.WriteHeader(http.StatusCreated)
	case http.MethodPut:
		w.WriteHeader(http.StatusOK)
	}
}

// notForGet skips the decode for a GET, ahead of the switch.
func notForGet(w http.ResponseWriter, r *http.Request) {
	var q CreateReq
	if r.Method != http.MethodGet {
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
			http.Error(w, "bad body", http.StatusBadRequest)
			return
		}
	}
	switch r.Method {
	case http.MethodGet:
		w.WriteHeader(http.StatusOK)
	case http.MethodPost:
		w.WriteHeader(http.StatusCreated)
	}
}

// eitherVerbArm is eitherVerb with the two verbs as the first arm of the chain.
func eitherVerbArm(w http.ResponseWriter, r *http.Request) {
	var q CreateReq
	if r.Method == http.MethodPost || r.Method == http.MethodPut {
		_ = json.NewDecoder(r.Body).Decode(&q)
		w.WriteHeader(http.StatusCreated)
	} else if r.Method == http.MethodGet {
		w.WriteHeader(http.StatusOK)
	} else if r.Method == http.MethodDelete {
		w.WriteHeader(http.StatusNoContent)
	}
}

// guardedDefault sets a header in a default arm inside a guard POST passes.
func guardedDefault(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		switch r.Method {
		case http.MethodPost:
			create(w, r)
		default:
			w.Header().Set("X-Default", "1")
			w.WriteHeader(http.StatusCreated)
		}
	}
}

// eitherVerb decodes for two verbs in one block, ahead of the switch.
func eitherVerb(w http.ResponseWriter, r *http.Request) {
	var q CreateReq
	if r.Method == http.MethodPost || r.Method == http.MethodPut {
		_ = json.NewDecoder(r.Body).Decode(&q)
	}
	switch r.Method {
	case http.MethodPost:
		w.WriteHeader(http.StatusCreated)
	case http.MethodPut:
		w.WriteHeader(http.StatusOK)
	case http.MethodDelete:
		w.WriteHeader(http.StatusNoContent)
	}
}

// refuseOthers turns the other verbs away, then decodes for the rest.
func refuseOthers(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodPut {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var q CreateReq
	_ = json.NewDecoder(r.Body).Decode(&q)
	switch r.Method {
	case http.MethodPost:
		w.WriteHeader(http.StatusCreated)
	case http.MethodPut:
		w.WriteHeader(http.StatusOK)
	}
}

// inDefault reads a body only for the verbs no arm names.
func inDefault(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		_ = json.NewEncoder(w).Encode(Item{})
	case http.MethodPost:
		create(w, r)
	default:
		update(w, r)
	}
}

// afterGet returns for a GET, so the body below is never a GET's.
func afterGet(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		_ = json.NewEncoder(w).Encode(Item{})
		return
	}
	create(w, r)
}

type server struct{}

// method dispatches in a method handler.
func (server) method(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		create(w, r)
	case http.MethodPut:
		update(w, r)
	}
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("/helpers", helpers)
	mux.HandleFunc("/inline", inline)
	mux.HandleFunc("/shared-helper", sharedHelper)
	mux.HandleFunc("/same-helper", sameHelper)
	mux.HandleFunc("/ahead", ahead)
	mux.HandleFunc("/not-for-get", notForGet)
	mux.HandleFunc("/either-verb", eitherVerb)
	mux.HandleFunc("/either-verb-arm", eitherVerbArm)
	mux.HandleFunc("/guarded-default", guardedDefault)
	mux.HandleFunc("/refuse-others", refuseOthers)
	mux.HandleFunc("/default", inDefault)
	mux.HandleFunc("/after-get", afterGet)
	mux.HandleFunc("/method", server{}.method)
	mux.HandleFunc("/closure", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost:
			create(w, r)
		case http.MethodPut:
			update(w, r)
		}
	})
	// The verb is the registration's; the other arm is dead for it.
	mux.HandleFunc("POST /explicit", helpers)
	mux.HandleFunc("PUT /explicit", helpers)
	mux.HandleFunc("GET /explicit", helpers)
	_ = http.ListenAndServe(":8080", mux)
}
