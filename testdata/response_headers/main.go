// Package main sets response headers from net/http handlers (issue #363).
//
// Documented:
//
//	GET  /items         X-Total-Count and Link under 200
//	POST /items         X-Request-Id under 400, 429 and 201 (set ahead of
//	                    every branch); Retry-After under 429 only (set on its
//	                    arm); Location under 201 only
//	GET  /search        X-Total-Count, set by a helper the handler calls first
//	GET  /named         Link, its value a named constant decoded as Go reads it
//	GET  /escaped       X-Test and its ETag example, named and valued by
//	                    package variables decoded as Go reads them
//	GET  /early-hints   X-Final under 200: a 103 sends the headers so far
//	                    and leaves them open
//	GET|POST /dispatch  X-Both under both methods' 200; X-Get under GET's only
//	GET|POST /modes     X-Mode under both, its example each method's own value
//	GET|POST /path-arm  X-Path under both: a path test ahead of the verbs is
//	                    one either can reach
//	GET|POST /path-after-get  X-Not-Get under POST only
//
// Not documented:
//
//	a header whose name is decided at runtime
//	w.Header().Get — a read
//	Content-Type — a media type, never a header
//	X-Outbound on a request the handler builds
//	X-Only on a handler that writes nothing: it gains no response
//	X-Late, set after WriteHeader put the headers on the wire — whether or
//	not the status it wrote can be read
//	a header named by a package variable that is reassigned at runtime
//	X-Maybe, set by a helper only on one of its paths
//	X-Late on /two-writes, set after the first Write put the headers on the
//	wire, though a second Write follows it
//	X-Default on /dispatch, set only by the switch's default arm, which
//	answers neither GET nor POST though it sends the same 200
//	X-Other on /path-arm, set past both verbs' arms
//	X-Bogus on /bogus, set on a case no verb equals
//	X-Not-Get on /not-get GET, set where `r.Method != GET`
//	an X-Mode example on /mode-clash GET, set twice to different values
package main

import (
	"encoding/json"
	"flag"
	"net/http"
	"os"
	"strconv"
)

type Item struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type Error struct {
	Message string `json:"message"`
}

func list(w http.ResponseWriter, r *http.Request) {
	items := []Item{{ID: 1, Name: "a"}}
	w.Header().Set("X-Total-Count", strconv.Itoa(len(items)))
	w.Header().Set("Link", `</items?page=2>; rel="next"`)
	_ = json.NewEncoder(w).Encode(items)
}

func create(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Request-Id", "req-1")
	var in Item
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(Error{Message: err.Error()})
		return
	}
	if in.Name == "" {
		w.Header().Set("Retry-After", "30")
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	w.Header().Set("Location", "/items/1")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(in)
}

func setTotal(w http.ResponseWriter, n int) {
	w.Header().Set("X-Total-Count", strconv.Itoa(n))
}

func maybeTag(w http.ResponseWriter, n int) {
	if n > 0 {
		w.Header().Set("X-Maybe", "1")
	}
}

func search(w http.ResponseWriter, r *http.Request) {
	items := []Item{{ID: 1, Name: "a"}}
	setTotal(w, len(items))
	maybeTag(w, len(items))
	_ = json.NewEncoder(w).Encode(items)
}

func negatives(w http.ResponseWriter, r *http.Request) {
	w.Header().Set(r.Method+"-Echo", "1")
	_ = w.Header().Get("X-Read")
	w.Header().Set("Content-Type", "application/json")
	out, _ := http.NewRequest(http.MethodGet, "https://upstream.example.test/v1", nil)
	out.Header.Set("X-Outbound", "1")
	_ = out
	_ = json.NewEncoder(w).Encode(Item{})
}

func headerOnly(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Only", "1")
}

func late(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusAccepted)
	w.Header().Set("X-Late", "1")
	_ = json.NewEncoder(w).Encode(Item{})
}

// lateRuntime commits the headers under a status only known at runtime.
func lateRuntime(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(statusFor(r))
	w.Header().Set("X-Late", "1")
	_ = json.NewEncoder(w).Encode(Item{})
}

func statusFor(r *http.Request) int {
	n, _ := strconv.Atoi(r.URL.Query().Get("status"))
	return n
}

const nextLink = "</items?page=2>; rel=\"next\""

func named(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Link", nextLink)
	_ = json.NewEncoder(w).Encode([]Item{})
}

// headerName starts as X-Initial, but the header main sets is whatever the
// environment names.
var headerName = "X-Initial"

func mutable(w http.ResponseWriter, r *http.Request) {
	w.Header().Set(headerName, "1")
	_ = json.NewEncoder(w).Encode(Item{})
}

// flagName and aliasedName are never assigned, but main hands their
// addresses out: flag.StringVar writes the flag's value through one, and a
// pointer write the other. Neither names X-Flag-Initial or X-Alias-Initial.
var (
	flagName    = "X-Flag-Initial"
	aliasedName = "X-Alias-Initial"
)

func flagged(w http.ResponseWriter, r *http.Request) {
	w.Header().Set(flagName, "1")
	w.Header().Set(aliasedName, "1")
	_ = json.NewEncoder(w).Encode(Item{})
}

// escapedName and escapedTag are spelled with escapes; their values are
// X-Test and W/"1".
var (
	escapedName = "X-\x54est"
	escapedTag  = "W/\"1\""
)

func escaped(w http.ResponseWriter, r *http.Request) {
	w.Header().Set(escapedName, escapedTag)
	_ = json.NewEncoder(w).Encode(Item{})
}

// earlyHints sends a 103 first. Informational responses leave the header
// map open, so X-Final still goes out with the 200.
func earlyHints(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusEarlyHints)
	w.Header().Set("X-Final", "1")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(Item{})
}

// twoWrites commits the headers with its first Write.
func twoWrites(w http.ResponseWriter, r *http.Request) {
	_, _ = w.Write([]byte("first"))
	w.Header().Set("X-Late", "1")
	_, _ = w.Write([]byte("last"))
}

// dispatch sets X-Both ahead of the method switch, X-Get on the GET arm and
// X-Default on the arm that serves every other method.
func dispatch(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Both", "1")
	switch r.Method {
	case http.MethodGet:
		w.Header().Set("X-Get", "1")
		_ = json.NewEncoder(w).Encode(Item{})
	case http.MethodPost:
		_ = json.NewEncoder(w).Encode(Item{})
	default:
		w.Header().Set("X-Default", "1")
		_ = json.NewEncoder(w).Encode(Item{})
	}
}

// modes sets X-Mode to a different constant on each method's arm: each
// operation documents its own value, not the clash of the two.
func modes(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		w.Header().Set("X-Mode", "read")
		_ = json.NewEncoder(w).Encode(Item{})
	case http.MethodPost:
		w.Header().Set("X-Mode", "write")
		_ = json.NewEncoder(w).Encode(Item{})
	}
}

// modeClash sets X-Mode twice on GET's one path, to different constants, so
// GET has no one value to document; POST's is its own.
func modeClash(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		w.Header().Set("X-Mode", "read")
		w.Header().Set("X-Mode", "peek")
		_ = json.NewEncoder(w).Encode(Item{})
	case http.MethodPost:
		w.Header().Set("X-Mode", "write")
		_ = json.NewEncoder(w).Encode(Item{})
	}
}

// pathArm tests the path ahead of the verbs: GET and POST both reach that arm,
// so its X-Path is theirs. The arm below the verbs' is not reached by either of
// them, and its X-Other is neither's.
func pathArm(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/path-arm/a" {
		w.Header().Set("X-Path", "1")
		_ = json.NewEncoder(w).Encode(Item{})
	} else if r.Method == http.MethodGet {
		_ = json.NewEncoder(w).Encode(Item{})
	} else if r.Method == http.MethodPost {
		_ = json.NewEncoder(w).Encode(Item{})
	} else if r.URL.Path == "/path-arm/b" {
		w.Header().Set("X-Other", "1")
		_ = json.NewEncoder(w).Encode(Item{})
	}
}

// pathAfterGet tests the path once GET's arm has passed: only POST reaches it.
func pathAfterGet(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		_ = json.NewEncoder(w).Encode(Item{})
	} else if r.URL.Path == "/path-after-get/a" {
		w.Header().Set("X-Not-Get", "1")
		_ = json.NewEncoder(w).Encode(Item{})
	} else if r.Method == http.MethodPost {
		_ = json.NewEncoder(w).Encode(Item{})
	}
}

// bogus has a case on a constant no verb equals, ahead of GET's: GET and POST
// never reach it, so its X-Bogus is neither's.
func bogus(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "BOGUS":
		w.Header().Set("X-Bogus", "1")
		_ = json.NewEncoder(w).Encode(Item{})
	case http.MethodGet:
		_ = json.NewEncoder(w).Encode(Item{})
	case http.MethodPost:
		_ = json.NewEncoder(w).Encode(Item{})
	}
}

// notGet sets X-Not-Get on the arm a negated test guards: GET never runs it.
func notGet(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("X-Not-Get", "1")
		_ = json.NewEncoder(w).Encode(Item{})
	} else if r.Method == http.MethodGet {
		_ = json.NewEncoder(w).Encode(Item{})
	}
}

func main() {
	headerName = os.Getenv("HEADER_NAME")
	flag.StringVar(&flagName, "header", "X-Flag-Initial", "response header name")
	p := &aliasedName
	*p = os.Getenv("ALIAS_HEADER")
	flag.Parse()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /items", list)
	mux.HandleFunc("POST /items", create)
	mux.HandleFunc("GET /search", search)
	mux.HandleFunc("GET /negatives", negatives)
	mux.HandleFunc("GET /header-only", headerOnly)
	mux.HandleFunc("GET /late", late)
	mux.HandleFunc("GET /late-runtime", lateRuntime)
	mux.HandleFunc("GET /named", named)
	mux.HandleFunc("GET /mutable", mutable)
	mux.HandleFunc("GET /escaped", escaped)
	mux.HandleFunc("GET /flagged", flagged)
	mux.HandleFunc("GET /early-hints", earlyHints)
	mux.HandleFunc("GET /two-writes", twoWrites)
	mux.HandleFunc("/dispatch", dispatch)
	mux.HandleFunc("/modes", modes)
	mux.HandleFunc("/mode-clash", modeClash)
	mux.HandleFunc("/path-arm", pathArm)
	mux.HandleFunc("/path-after-get", pathAfterGet)
	mux.HandleFunc("/bogus", bogus)
	mux.HandleFunc("/not-get", notGet)
	_ = http.ListenAndServe(":8080", mux)
}
