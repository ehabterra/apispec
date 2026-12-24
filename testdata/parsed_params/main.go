package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
)

// typed parses each parameter and refuses the request when it cannot (issue
// #911), so each is documented as what it has to be.
func typed(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		http.Error(w, "bad id", http.StatusBadRequest)
		return
	}
	big, err := strconv.ParseInt(q.Get("big"), 10, 64)
	if err != nil {
		http.Error(w, "bad big", 422)
		return
	}
	count, err := strconv.ParseUint(q.Get("count"), 10, 32)
	if err != nil || count > 100 {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	ratio, err := strconv.ParseFloat(r.Header.Get("X-Ratio"), 64)
	if err != nil {
		http.Error(w, "bad ratio", http.StatusBadRequest)
		return
	}
	if _, err := strconv.ParseBool(q.Get("full")); err != nil {
		http.Error(w, "bad full", http.StatusBadRequest)
		return
	}
	limit := 10
	if text := q.Get("limit"); text != "" {
		n, err := strconv.Atoi(text)
		if err != nil {
			http.Error(w, "bad limit "+text, http.StatusBadRequest)
			return
		}
		limit = n
	}
	_ = json.NewEncoder(w).Encode([]any{id, big, count, ratio, limit})
}

// loose takes any string for every parameter, so each stays one.
func loose(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	ignored, _ := strconv.Atoi(q.Get("ignored"))

	page, err := strconv.Atoi(q.Get("fallback"))
	if err != nil {
		page = 1
	}
	if n, err := strconv.Atoi(q.Get("optional")); err == nil {
		page = n
	}
	logged, err := strconv.Atoi(q.Get("logged"))
	if err != nil {
		log.Println(err)
		return
	}
	partly, err := strconv.Atoi(q.Get("partly"))
	if err != nil && page > 1 {
		http.Error(w, "bad", http.StatusBadRequest)
		return
	}
	also := q.Get("also")
	alsoN, err := strconv.Atoi(also)
	if err != nil {
		http.Error(w, "bad", http.StatusBadRequest)
		return
	}
	log.Println("asked for", also)

	hex, err := strconv.ParseInt(q.Get("hex"), 16, 64)
	if err != nil {
		http.Error(w, "bad", http.StatusBadRequest)
		return
	}
	trimmed, err := strconv.Atoi(strings.TrimSpace(q.Get("trimmed")))
	if err != nil {
		http.Error(w, "bad", http.StatusBadRequest)
		return
	}
	either := q.Get("either")
	if page > 5 {
		either = "7"
	}
	eitherN, err := strconv.Atoi(either)
	if err != nil {
		http.Error(w, "bad", http.StatusBadRequest)
		return
	}
	// One read insists on a number and the next does not.
	if _, err := strconv.Atoi(q.Get("twice")); err != nil {
		http.Error(w, "bad", http.StatusBadRequest)
		return
	}
	_ = json.NewEncoder(w).Encode([]any{ignored, page, logged, partly, alsoN, hex, trimmed, eitherN, q.Get("twice")})
}

// unsure has an error block that may not refuse the request.
func unsure(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	early, err := strconv.Atoi(q.Get("early"))
	if err != nil {
		if q.Has("legacy") {
			return
		}
		http.Error(w, "bad", http.StatusBadRequest)
		return
	}
	noted, err := strconv.Atoi(q.Get("noted"))
	if err != nil {
		log.Println(http.StatusBadRequest, err)
		return
	}
	_, _ = fmt.Fprintln(w, early, noted)
}

// signs reads one number as unsigned or signed, so it has no lower bound.
func signs(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Has("abs") {
		if _, err := strconv.ParseUint(r.URL.Query().Get("n"), 10, 64); err != nil {
			http.Error(w, "bad", http.StatusBadRequest)
			return
		}
		return
	}
	if _, err := strconv.ParseInt(r.URL.Query().Get("n"), 10, 64); err != nil {
		http.Error(w, "bad", http.StatusBadRequest)
		return
	}
}

// filter is loaded by a helper that leaves a bad page to its caller.
type filter struct{ Page int }

func (f *filter) load(r *http.Request) error {
	n, err := strconv.Atoi(r.URL.Query().Get("page"))
	if err != nil {
		return err
	}
	f.Page = n
	return nil
}

func (f *filter) check(w http.ResponseWriter, r *http.Request) error {
	n, err := strconv.Atoi(r.URL.Query().Get("size"))
	if err != nil {
		http.Error(w, "bad", http.StatusBadRequest)
		return err
	}
	f.Page *= n
	return nil
}

// recovered goes on with a page of its own, and checks a size that check
// refuses itself.
func recovered(w http.ResponseWriter, r *http.Request) {
	f := &filter{}
	if err := f.load(r); err != nil {
		f.Page = 1
	}
	if f.check(w, r) != nil {
		return
	}
	_ = json.NewEncoder(w).Encode(f.Page)
}

func dismissed(w http.ResponseWriter, r *http.Request) {
	f := &filter{}
	_ = f.load(r)
	_ = json.NewEncoder(w).Encode(f.Page)
}

// pageOf falls back to the first page, so its caller takes any string.
func pageOf(r *http.Request) int {
	n, err := strconv.Atoi(r.URL.Query().Get("page"))
	if err != nil {
		return 1
	}
	return n
}

// sizeOf leaves the decision to its caller, which this does not follow.
func sizeOf(r *http.Request) (int, error) {
	n, err := strconv.Atoi(r.URL.Query().Get("size"))
	if err != nil {
		return 0, errors.New("bad size")
	}
	return n, nil
}

// numberOf answers the request itself, for any parameter it is asked for.
func numberOf(w http.ResponseWriter, r *http.Request, name string) (int, bool) {
	n, err := strconv.Atoi(r.URL.Query().Get(name))
	if err != nil {
		http.Error(w, "bad "+name, http.StatusBadRequest)
		return 0, false
	}
	return n, true
}

func helpers(w http.ResponseWriter, r *http.Request) {
	size, err := sizeOf(r)
	if err != nil {
		size = 10
	}
	offset, ok := numberOf(w, r, "offset")
	if !ok {
		return
	}
	_ = json.NewEncoder(w).Encode([]int{pageOf(r), size, offset})
}

// form fields follow the same rule: `twice` is also read as it comes.
func form(w http.ResponseWriter, r *http.Request) {
	size, err := strconv.Atoi(r.FormValue("size"))
	if err != nil {
		http.Error(w, "bad size", http.StatusBadRequest)
		return
	}
	if _, err := strconv.Atoi(r.FormValue("twice")); err != nil {
		http.Error(w, "bad", http.StatusBadRequest)
		return
	}
	_ = json.NewEncoder(w).Encode([]any{size, r.FormValue("twice")})
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /typed/{id}", typed)
	mux.HandleFunc("GET /loose", loose)
	mux.HandleFunc("GET /helpers", helpers)
	mux.HandleFunc("GET /recovered", recovered)
	mux.HandleFunc("GET /dismissed", dismissed)
	mux.HandleFunc("GET /unsure", unsure)
	mux.HandleFunc("GET /signs", signs)
	mux.HandleFunc("POST /form", form)
	_ = http.ListenAndServe(":8080", mux)
}
