// Package main sends its responses through a builder (issue #1297): the status
// is a field that the constructor sets, the chain may replace, and the last
// method reads.
package main

import (
	"net/http"
	"sync"

	"github.com/ehabterra/apispec/testdata/builder_status/resp"
)

func fromConstructor(w http.ResponseWriter, r *http.Request) {
	resp.New(w, r).Write()
}

func replacedOnce(w http.ResponseWriter, r *http.Request) {
	resp.New(w, r).WithStatus(http.StatusCreated).WithHeader("X-A", "1").Write()
}

func replacedTwice(w http.ResponseWriter, r *http.Request) {
	resp.New(w, r).WithStatus(http.StatusCreated).WithStatus(http.StatusAccepted).Write()
}

func splitOverVariable(w http.ResponseWriter, r *http.Request) {
	b := resp.New(w, r).WithStatus(http.StatusAccepted)
	b.WithHeader("X-A", "1")
	b.Write()
}

func replacedOnVariable(w http.ResponseWriter, r *http.Request) {
	b := resp.New(w, r)
	b = b.WithStatus(http.StatusCreated)
	b.WithStatus(http.StatusNonAuthoritativeInfo)
	b.Write()
}

func twoChains(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("id") == "" {
		resp.New(w, r).WithStatus(http.StatusBadRequest).Write()
		return
	}
	resp.New(w, r).WithStatus(http.StatusCreated).Write()
}

func statusParameter(w http.ResponseWriter, r *http.Request) {
	resp.Fail(w, r, http.StatusConflict)
}

func helperElsewhere(w http.ResponseWriter, r *http.Request) {
	resp.Text(w, r, "ok")
}

func helperNoContent(w http.ResponseWriter, r *http.Request) {
	resp.NoContent(w, r)
}

func cached(w http.ResponseWriter, r *http.Request) {
	resp.New(w, r).Cached("v1", func(b *resp.Builder) {
		b.WithHeader("X-A", "1")
		b.Write()
	})
}

// What is not clear stays `default`.

func inBranch(w http.ResponseWriter, r *http.Request) {
	b := resp.New(w, r)
	if r.URL.Query().Get("new") != "" {
		b.WithStatus(http.StatusCreated)
	}
	b.Write()
}

func inLoop(w http.ResponseWriter, r *http.Request) {
	b := resp.New(w, r)
	for range r.URL.Query() {
		b.Write()
		b.WithStatus(http.StatusAccepted)
	}
}

func fromVariable(w http.ResponseWriter, r *http.Request) {
	code := http.StatusCreated
	if r.URL.Query().Get("x") != "" {
		code = len(r.URL.Path)
	}
	resp.New(w, r).WithStatus(code).Write()
}

func handedAway(w http.ResponseWriter, r *http.Request) {
	b := resp.New(w, r)
	adjust(b)
	b.Write()
}

func adjust(b *resp.Builder) { b.WithStatus(http.StatusTeapot) }

func valueChain(w http.ResponseWriter, r *http.Request) {
	resp.NewValue(w).WithStatus(http.StatusUnauthorized).Write()
}

func valueDropped(w http.ResponseWriter, r *http.Request) {
	v := resp.NewValue(w)
	v.WithStatus(http.StatusUnauthorized) // changes a copy: 200
	v.Write()
}

func deferred(w http.ResponseWriter, r *http.Request) {
	b := resp.New(w, r)
	defer b.Write()
	b.WithStatus(http.StatusInternalServerError)
}

func captured(w http.ResponseWriter, r *http.Request) {
	b := resp.New(w, r)
	send := func() { b.Write() }
	b.WithStatus(http.StatusInternalServerError)
	send()
}

func goroutine(w http.ResponseWriter, r *http.Request) {
	b := resp.New(w, r)
	var wg sync.WaitGroup
	wg.Add(1)
	b.WithStatus(http.StatusAccepted)
	go b.Write()
	b.WithStatus(http.StatusInternalServerError)
	wg.Wait()
}

func earlyReturn(w http.ResponseWriter, r *http.Request) {
	resp.New(w, r).Mark().Once(http.StatusUnauthorized).Write() // 200
}

func embedded(w http.ResponseWriter, r *http.Request) {
	resp.NewOuter(w).Write() // 400
}

func backward(w http.ResponseWriter, r *http.Request) {
	b := resp.New(w, r)
	n := 0
again:
	if n == 1 {
		b.Write()
		return
	}
	n++
	b.WithStatus(http.StatusInternalServerError)
	goto again
}

func boundWrite(w http.ResponseWriter, r *http.Request) {
	b := resp.New(w, r)
	send := b.Write
	b.WithStatus(http.StatusInternalServerError)
	send()
}

func boundSetter(w http.ResponseWriter, r *http.Request) {
	b := resp.New(w, r)
	set := b.WithStatus
	set(http.StatusInternalServerError)
	b.Write()
}

func laterLink(w http.ResponseWriter, r *http.Request) {
	b := resp.New(w, r)
	b.WithHeader("X-A", "1").WithStatus(http.StatusAccepted)
	b.Write()
}

func otherName(w http.ResponseWriter, r *http.Request) {
	b := resp.New(w, r)
	c := b.WithHeader("X-A", "1")
	c.WithStatus(http.StatusInternalServerError)
	b.Write()
}

func kept(w http.ResponseWriter, r *http.Request) {
	b := resp.New(w, r)
	c := b.WithStatus(http.StatusInternalServerError)
	c.WithStatus(http.StatusTeapot) // the same builder
	b.Write()
}

func labelled(w http.ResponseWriter, r *http.Request) {
	b := resp.New(w, r)
outer:
	for i := range 3 {
		if i == 1 {
			b.WithStatus(http.StatusAccepted)
			continue outer
		}
	}
	b.Write()
}

func inField(w http.ResponseWriter, r *http.Request) {
	h := holder{b: resp.New(w, r)}
	h.b.WithStatus(http.StatusAccepted)
	h.b.Write()
}

func inPackage(w http.ResponseWriter, r *http.Request) {
	shared = resp.New(w, r)
	shared.Write()
}

type holder struct{ b *resp.Builder }

var shared *resp.Builder

func chainOnVariable(w http.ResponseWriter, r *http.Request) {
	b := resp.New(w, r).WithStatus(http.StatusAccepted)
	b.WithHeader("X-A", "1").Write()
}

// A builder that never writes sends nothing.
func neverWrites(w http.ResponseWriter, r *http.Request) {
	resp.New(w, r).WithStatus(http.StatusCreated).WithHeader("X-A", "1")
}

// Two links of one name: which of them sends is not told apart. Sends 201.
func sameName(w http.ResponseWriter, r *http.Request) {
	resp.New(w, r).Step(http.StatusCreated).Step(http.StatusAccepted)
}

// The other branch ran in an earlier round. Sends 500.
func otherRound(w http.ResponseWriter, r *http.Request) {
	b := resp.New(w, r)
	for i := 0; i < 2; i++ {
		if i == 0 {
			b = b.WithStatus(http.StatusInternalServerError)
		} else {
			b.Write()
		}
	}
}

// The argument changes the builder before the call runs. Sends 500.
func changedByArgument(w http.ResponseWriter, r *http.Request) {
	b := resp.New(w, r)
	b.Send(b.WithStatus(http.StatusInternalServerError))
}

// A second name can change the builder. All send 500.
func otherName2(w http.ResponseWriter, r *http.Request) {
	a := resp.New(w, r).WithStatus(http.StatusCreated)
	b := a
	a.WithStatus(http.StatusInternalServerError)
	b.Write()
}

func deferredChain(w http.ResponseWriter, r *http.Request) {
	b := resp.New(w, r)
	defer b.WithStatus(http.StatusCreated).Write()
	b.WithStatus(http.StatusInternalServerError)
}

func argumentInChain(w http.ResponseWriter, r *http.Request) {
	b := resp.New(w, r)
	b.WithStatus(http.StatusCreated).Send(b.WithStatus(http.StatusInternalServerError))
}

func setterName(w http.ResponseWriter, r *http.Request) {
	b := resp.New(w, r)
	c := b.WithStatus(http.StatusCreated)
	b.WithStatus(http.StatusInternalServerError)
	c.Write()
}

func closureBack(w http.ResponseWriter, r *http.Request) {
	a := resp.New(w, r)
	b := a.WithStatus(http.StatusCreated)
	func() { a.WithStatus(http.StatusInternalServerError) }()
	b.Write()
}

// A question asked of the builder does not change it. Sends 201.
func asked(w http.ResponseWriter, r *http.Request) {
	resp.New(w, r).WithStatus(http.StatusCreated).Encode()
}

// A link in a condition gives the builder back: nothing is said.
func chainedInCondition(w http.ResponseWriter, r *http.Request) {
	b := resp.New(w, r)
	if b.WithStatus(http.StatusCreated) == nil {
		return
	}
	b.Write()
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /constructor", fromConstructor)
	mux.HandleFunc("GET /alias", otherName2)
	mux.HandleFunc("GET /deferred-chain", deferredChain)
	mux.HandleFunc("GET /argument-in-chain", argumentInChain)
	mux.HandleFunc("GET /setter-name", setterName)
	mux.HandleFunc("GET /closure-back", closureBack)
	mux.HandleFunc("GET /asked", asked)
	mux.HandleFunc("GET /chained-in-condition", chainedInCondition)
	mux.HandleFunc("GET /same-name", sameName)
	mux.HandleFunc("GET /other-round", otherRound)
	mux.HandleFunc("GET /argument", changedByArgument)
	mux.HandleFunc("GET /once", replacedOnce)
	mux.HandleFunc("GET /twice", replacedTwice)
	mux.HandleFunc("GET /split", splitOverVariable)
	mux.HandleFunc("GET /variable", replacedOnVariable)
	mux.HandleFunc("GET /two", twoChains)
	mux.HandleFunc("GET /parameter", statusParameter)
	mux.HandleFunc("GET /text", helperElsewhere)
	mux.HandleFunc("GET /nocontent", helperNoContent)
	mux.HandleFunc("GET /cached", cached)
	mux.HandleFunc("GET /branch", inBranch)
	mux.HandleFunc("GET /loop", inLoop)
	mux.HandleFunc("GET /unclear", fromVariable)
	mux.HandleFunc("GET /handed", handedAway)
	mux.HandleFunc("GET /never", neverWrites)
	mux.HandleFunc("GET /chain-on-variable", chainOnVariable)
	mux.HandleFunc("GET /value-chain", valueChain)
	mux.HandleFunc("GET /value-dropped", valueDropped)
	mux.HandleFunc("GET /deferred", deferred)
	mux.HandleFunc("GET /captured", captured)
	mux.HandleFunc("GET /goroutine", goroutine)
	mux.HandleFunc("GET /early-return", earlyReturn)
	mux.HandleFunc("GET /embedded", embedded)
	mux.HandleFunc("GET /backward", backward)
	mux.HandleFunc("GET /bound-write", boundWrite)
	mux.HandleFunc("GET /bound-setter", boundSetter)
	mux.HandleFunc("GET /later-link", laterLink)
	mux.HandleFunc("GET /other-name", otherName)
	mux.HandleFunc("GET /kept", kept)
	mux.HandleFunc("GET /labelled", labelled)
	mux.HandleFunc("GET /in-field", inField)
	mux.HandleFunc("GET /in-package", inPackage)
	http.ListenAndServe(":8080", mux)
}
