// Package main exercises a destination variable that is written more than once:
// a body is the response unless every value it can hold when it is read is
// io.Discard (issue #1042).
package main

import (
	"encoding/json"
	"io"
	"net/http"
)

type Item struct {
	Name string `json:"name"`
}

// The writer is the value written last.
func discardThenWriter(w http.ResponseWriter, r *http.Request) {
	var out io.Writer
	out = io.Discard
	out = w
	_ = json.NewEncoder(out).Encode(Item{})
	w.WriteHeader(http.StatusNoContent)
}

// An alias takes the value the variable holds then.
func alias(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = w
	out := dst
	dst = io.Discard
	_ = json.NewEncoder(out).Encode(Item{})
	_ = dst
	w.WriteHeader(http.StatusNoContent)
}

// So does an encoder.
func encoderVariable(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = w
	enc := json.NewEncoder(dst)
	dst = io.Discard
	_ = enc.Encode(Item{})
	_ = dst
	w.WriteHeader(http.StatusNoContent)
}

// One path keeps the writer.
func conditional(w http.ResponseWriter, r *http.Request) {
	var out io.Writer = w
	if r.URL.RawQuery == "" {
		out = io.Discard
	}
	_ = json.NewEncoder(out).Encode(Item{})
	w.WriteHeader(http.StatusNoContent)
}

// So does a switch with one case that discards.
func switched(w http.ResponseWriter, r *http.Request) {
	var out io.Writer = w
	switch {
	case r.URL.RawQuery == "":
		out = io.Discard
	}
	_ = json.NewEncoder(out).Encode(Item{})
	w.WriteHeader(http.StatusNoContent)
}

// Which of two encoders writes is not known.
func encoderReassigned(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = w
	enc := json.NewEncoder(dst)
	_ = enc.Encode(Item{})
	dst = io.Discard
	enc = json.NewEncoder(dst)
	_ = enc
	w.WriteHeader(http.StatusNoContent)
}

// A later write does not take the body back.
func discardAfter(w http.ResponseWriter, r *http.Request) {
	var out io.Writer = w
	_ = json.NewEncoder(out).Encode(Item{})
	out = io.Discard
	_ = out
	w.WriteHeader(http.StatusNoContent)
}

// A goto passes the overwrite by.
func jumped(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = w
	if r.URL.RawQuery == "" {
		goto encode
	}
	dst = io.Discard
encode:
	_ = json.NewEncoder(dst).Encode(Item{})
	w.WriteHeader(http.StatusNoContent)
}

// The next turn of a loop sees a write below the encode.
func looped(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = io.Discard
	for range 2 {
		_ = json.NewEncoder(dst).Encode(Item{})
		dst = w
	}
	w.WriteHeader(http.StatusNoContent)
}

// Arms of one conditional both run, on different turns.
func loopArms(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = io.Discard
	for i := range 2 {
		if i == 0 {
			dst = w
		} else {
			_ = json.NewEncoder(dst).Encode(Item{})
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// A range clause writes the variable.
func ranged(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = w
	dst = io.Discard
	for _, dst = range []io.Writer{w} {
	}
	_ = json.NewEncoder(dst).Encode(Item{})
	w.WriteHeader(http.StatusNoContent)
}

// A function literal writes when it is called.
func reassignedByClosure(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = io.Discard
	set := func() { dst = w }
	dst = io.Discard
	set()
	_ = json.NewEncoder(dst).Encode(Item{})
	w.WriteHeader(http.StatusNoContent)
}

// It reads then, too.
func readByClosure(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = io.Discard
	write := func() {
		_ = json.NewEncoder(dst).Encode(Item{})
	}
	dst = w
	write()
	w.WriteHeader(http.StatusNoContent)
}

// A deferred literal runs after every write.
func deferred(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = io.Discard
	defer func() {
		_ = json.NewEncoder(dst).Encode(Item{})
	}()
	dst = w
	w.WriteHeader(http.StatusNoContent)
}

// A name declared by an if statement is another variable.
func initStatement(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = w
	if dst := io.Discard; r.URL.RawQuery == "" {
		_ = dst
	}
	_ = json.NewEncoder(dst).Encode(Item{})
	w.WriteHeader(http.StatusNoContent)
}

// Both right-hand sides are read before either variable is written: the
// encoder takes the writer.
func takenWithWrite(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = w
	dst, enc := io.Discard, json.NewEncoder(dst)
	_ = enc.Encode(Item{})
	_ = dst
	w.WriteHeader(http.StatusNoContent)
}

// A for statement runs its post statement after the body that is written
// below it.
func postStatement(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = io.Discard
	for i := 0; i < 2; _ = json.NewEncoder(dst).Encode(Item{}) {
		i++
		dst = w
		if r.URL.RawQuery == "" {
			dst = io.Discard
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// Renderer writes to the destination it is handed.
type Renderer struct{ log io.Writer }

// encode stands for a library that is not read.
var encode func(io.Writer, any)

func (*Renderer) JSON(w io.Writer, v any) { encode(w, v) }

func newRenderer(log io.Writer) *Renderer { return &Renderer{log: log} }

// A receiver made before the variable is the response was not given it: the
// destination is read at the call.
func rendererLater(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = io.Discard
	renderer := new(Renderer)
	dst = w
	renderer.JSON(dst, Item{})
	dst = io.Discard
	_ = dst
	w.WriteHeader(http.StatusNoContent)
}

// So is one whose factory takes another writer.
func rendererLog(w http.ResponseWriter, r *http.Request) {
	var dst, log io.Writer = io.Discard, io.Discard
	renderer := newRenderer(log)
	dst = w
	renderer.JSON(dst, Item{})
	dst = io.Discard
	_ = dst
	w.WriteHeader(http.StatusNoContent)
}

// Issue #1042.
func overwritten(w http.ResponseWriter, r *http.Request) {
	var out io.Writer = w
	out = io.Discard
	_ = json.NewEncoder(out).Encode(Item{})
	w.WriteHeader(http.StatusNoContent)
}

// Every path passes the overwrite.
func armOverwritten(w http.ResponseWriter, r *http.Request) {
	var out io.Writer = w
	if r.URL.RawQuery == "" {
		out = w
	}
	out = io.Discard
	_ = json.NewEncoder(out).Encode(Item{})
	w.WriteHeader(http.StatusNoContent)
}

// The alias is made after the overwrite.
func aliasOfDiscard(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = w
	dst = io.Discard
	out := dst
	_ = json.NewEncoder(out).Encode(Item{})
	w.WriteHeader(http.StatusNoContent)
}

// A deferred call takes its encoder where it is written.
func deferredCall(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = w
	dst = io.Discard
	defer json.NewEncoder(dst).Encode(Item{})
	w.WriteHeader(http.StatusNoContent)
}

// chained
func chained(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = w
	var err error
	dst, err = io.Discard, json.NewEncoder(dst).Encode(Item{})
	_, _ = dst, err
	w.WriteHeader(http.StatusNoContent)
}

// chainedBlank
func chainedBlank(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = w
	var err error
	dst, _ = io.Discard, json.NewEncoder(dst).Encode(Item{})
	_, _ = dst, err
	w.WriteHeader(http.StatusNoContent)
}

// chainedFirst
func chainedFirst(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = w
	var err error
	err, dst = json.NewEncoder(dst).Encode(Item{}), io.Discard
	_, _ = dst, err
	w.WriteHeader(http.StatusNoContent)
}

// chainedNested
func chainedNested(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = w
	var err error
	dst, err = io.Discard, same(json.NewEncoder(dst).Encode(Item{}))
	_, _ = dst, err
	w.WriteHeader(http.StatusNoContent)
}

// chainedField
func chainedField(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = w
	var err error
	var box result
	dst, box.err = io.Discard, json.NewEncoder(dst).Encode(Item{})
	err = box.err
	_, _ = dst, err
	w.WriteHeader(http.StatusNoContent)
}

// chainedIndex
func chainedIndex(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = w
	var err error
	errs := make([]error, 1)
	dst, errs[0] = io.Discard, json.NewEncoder(dst).Encode(Item{})
	err = errs[0]
	_, _ = dst, err
	w.WriteHeader(http.StatusNoContent)
}

// chainedComposite
func chainedComposite(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = w
	var err error
	var box result
	dst, box = io.Discard, result{err: json.NewEncoder(dst).Encode(Item{})}
	err = box.err
	_, _ = dst, err
	w.WriteHeader(http.StatusNoContent)
}

// chainedLines
func chainedLines(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = w
	var err error
	dst, err = io.Discard,
		json.NewEncoder(
			dst,
		).Encode(Item{})
	_, _ = dst, err
	w.WriteHeader(http.StatusNoContent)
}

// chainedEncoder
func chainedEncoder(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = w
	var err error
	var enc *json.Encoder
	dst, enc = io.Discard, json.NewEncoder(dst)
	err = enc.Encode(Item{})
	_, _ = dst, err
	w.WriteHeader(http.StatusNoContent)
}

// chainedIf
func chainedIf(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = w
	var err error
	if dst, err = io.Discard, json.NewEncoder(dst).Encode(Item{}); err != nil {
		return
	}
	_, _ = dst, err
	w.WriteHeader(http.StatusNoContent)
}

// chainedDefine
func chainedDefine(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = w
	var err error
	{
		dst, err := io.Discard, json.NewEncoder(dst).Encode(Item{})
		_, _ = dst, err
	}
	_, _ = dst, err
	w.WriteHeader(http.StatusNoContent)
}

// chainedLoop
func chainedLoop(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = w
	var err error
	for i := 0; i < 2; i++ {
		dst, err = io.Discard, json.NewEncoder(dst).Encode(Item{})
	}
	_, _ = dst, err
	w.WriteHeader(http.StatusNoContent)
}

// replacedByArgument
func replacedByArgument(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = w
	var err error
	err = both(json.NewEncoder(dst).Encode(Item{}), discard(&dst))
	_, _ = dst, err
	w.WriteHeader(http.StatusNoContent)
}

// chainedThenNext
func chainedThenNext(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = w
	var err error
	dst, err = io.Discard, json.NewEncoder(dst).Encode(Item{})
	err = json.NewEncoder(dst).Encode(Other{})
	_, _ = dst, err
	w.WriteHeader(http.StatusNoContent)
}

// nextStatement
func nextStatement(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = w
	var err error
	dst = io.Discard
	err = json.NewEncoder(dst).Encode(Item{})
	_, _ = dst, err
	w.WriteHeader(http.StatusNoContent)
}

// statementAfter
func statementAfter(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = w
	var err error
	dst, err = io.Discard, nil
	err = json.NewEncoder(dst).Encode(Item{})
	_, _ = dst, err
	w.WriteHeader(http.StatusNoContent)
}

// A parameter has no write that shows what it was handed.
func chainedParameter(w http.ResponseWriter, r *http.Request) {
	replaceAfter(w)
}

func replaceAfter(dst io.Writer) {
	var err error
	dst, err = io.Discard, json.NewEncoder(dst).Encode(Item{})
	_, _ = dst, err
}

// chainedArm
func chainedArm(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = w
	var err error
	if r.URL.Path == "" {
		dst, err = io.Discard, json.NewEncoder(dst).Encode(Item{})
	}
	_, _ = dst, err
	w.WriteHeader(http.StatusNoContent)
}

// chainedSwitch
func chainedSwitch(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = w
	var err error
	switch dst, err = io.Discard, json.NewEncoder(dst).Encode(Item{}); {
	default:
	}
	_, _ = dst, err
	w.WriteHeader(http.StatusNoContent)
}

// chainedVarDecl
func chainedVarDecl(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = w
	var err error
	{
		var dst, e = io.Discard, json.NewEncoder(dst).Encode(Item{})
		_, _ = dst, e
	}
	_, _ = dst, err
	w.WriteHeader(http.StatusNoContent)
}

// chainedTwice
func chainedTwice(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = w
	var err error
	dst, err = io.Discard, json.NewEncoder(dst).Encode(Item{})
	dst, err = io.Discard, json.NewEncoder(dst).Encode(Item{})
	_, _ = dst, err
	w.WriteHeader(http.StatusNoContent)
}

// discardThenChain
func discardThenChain(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = w
	var err error
	dst = io.Discard
	dst, err = io.Discard, json.NewEncoder(dst).Encode(Item{})
	_, _ = dst, err
	w.WriteHeader(http.StatusNoContent)
}

// A literal's own locals, and a method's.
func chainedLiteral(w http.ResponseWriter, r *http.Request) {
	func() {
		var dst io.Writer = w
		var err error
		dst, err = io.Discard, json.NewEncoder(dst).Encode(Item{})
		_, _ = dst, err
	}()
	w.WriteHeader(http.StatusNoContent)
}

type server struct{}

func (server) chainedMethod(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = w
	var err error
	dst, err = io.Discard, json.NewEncoder(dst).Encode(Item{})
	_, _ = dst, err
	w.WriteHeader(http.StatusNoContent)
}

// A method's `var` declaration is not among the recorded writes, so where the
// writes that are recorded do not cover every path, the body is kept.
func (server) methodParallel(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = w
	var err error
	dst, err = w, json.NewEncoder(dst).Encode(Item{})
	dst = io.Discard
	_, _ = dst, err
	w.WriteHeader(http.StatusNoContent)
}

// The only recorded write comes after the read.
func (server) methodLater(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = w
	_ = json.NewEncoder(dst).Encode(Item{})
	dst = io.Discard
	_ = dst
}

// The only recorded write is in a branch.
func (server) methodBranch(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = w
	if r.URL.RawQuery == "" {
		dst = io.Discard
	}
	_ = json.NewEncoder(dst).Encode(Item{})
}

// A `:=` is recorded, and here it is the writer.
func (server) methodShort(w http.ResponseWriter, r *http.Request) {
	dst := io.Writer(w)
	if r.URL.RawQuery == "" {
		dst = io.Discard
	}
	_ = json.NewEncoder(dst).Encode(Item{})
}

// A write that runs on every path ahead of the read needs no other.
func (server) methodReplaced(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = w
	dst = io.Discard
	_ = json.NewEncoder(dst).Encode(Item{})
	w.WriteHeader(http.StatusNoContent)
}

// A parameter holds the caller's value on the path that does not write it.
func sendUnlessQuiet(dst io.Writer, quiet bool) {
	if quiet {
		dst = io.Discard
	}
	_ = json.NewEncoder(dst).Encode(Item{})
}

func branchParameter(w http.ResponseWriter, r *http.Request) {
	sendUnlessQuiet(w, r.URL.RawQuery == "")
}

type Other struct{ Name string }

type result struct{ err error }

func same(err error) error { return err }

func both(a, b error) error { return a }

func discard(dst *io.Writer) error {
	*dst = io.Discard
	return nil
}

func main() {
	http.HandleFunc("GET /discardThenWriter", discardThenWriter)
	http.HandleFunc("GET /alias", alias)
	http.HandleFunc("GET /encoderVariable", encoderVariable)
	http.HandleFunc("GET /encoderReassigned", encoderReassigned)
	http.HandleFunc("GET /conditional", conditional)
	http.HandleFunc("GET /switched", switched)
	http.HandleFunc("GET /discardAfter", discardAfter)
	http.HandleFunc("GET /jumped", jumped)
	http.HandleFunc("GET /looped", looped)
	http.HandleFunc("GET /loopArms", loopArms)
	http.HandleFunc("GET /ranged", ranged)
	http.HandleFunc("GET /reassignedByClosure", reassignedByClosure)
	http.HandleFunc("GET /readByClosure", readByClosure)
	http.HandleFunc("GET /deferred", deferred)
	http.HandleFunc("GET /initStatement", initStatement)
	http.HandleFunc("GET /takenWithWrite", takenWithWrite)
	http.HandleFunc("GET /postStatement", postStatement)
	http.HandleFunc("GET /rendererLater", rendererLater)
	http.HandleFunc("GET /rendererLog", rendererLog)
	http.HandleFunc("GET /overwritten", overwritten)
	http.HandleFunc("GET /armOverwritten", armOverwritten)
	http.HandleFunc("GET /aliasOfDiscard", aliasOfDiscard)
	http.HandleFunc("GET /deferredCall", deferredCall)
	http.HandleFunc("GET /chained", chained)
	http.HandleFunc("GET /chainedBlank", chainedBlank)
	http.HandleFunc("GET /chainedFirst", chainedFirst)
	http.HandleFunc("GET /chainedNested", chainedNested)
	http.HandleFunc("GET /chainedField", chainedField)
	http.HandleFunc("GET /chainedIndex", chainedIndex)
	http.HandleFunc("GET /chainedComposite", chainedComposite)
	http.HandleFunc("GET /chainedLines", chainedLines)
	http.HandleFunc("GET /chainedEncoder", chainedEncoder)
	http.HandleFunc("GET /chainedIf", chainedIf)
	http.HandleFunc("GET /chainedDefine", chainedDefine)
	http.HandleFunc("GET /chainedLoop", chainedLoop)
	http.HandleFunc("GET /replacedByArgument", replacedByArgument)
	http.HandleFunc("GET /chainedThenNext", chainedThenNext)
	http.HandleFunc("GET /chainedParameter", chainedParameter)
	http.HandleFunc("GET /nextStatement", nextStatement)
	http.HandleFunc("GET /statementAfter", statementAfter)
	http.HandleFunc("GET /chainedArm", chainedArm)
	http.HandleFunc("GET /chainedSwitch", chainedSwitch)
	http.HandleFunc("GET /chainedVarDecl", chainedVarDecl)
	http.HandleFunc("GET /chainedTwice", chainedTwice)
	http.HandleFunc("GET /chainedLiteral", chainedLiteral)
	http.HandleFunc("GET /discardThenChain", discardThenChain)
	http.HandleFunc("GET /chainedMethod", server{}.chainedMethod)
	http.HandleFunc("GET /methodParallel", server{}.methodParallel)
	http.HandleFunc("GET /methodLater", server{}.methodLater)
	http.HandleFunc("GET /methodBranch", server{}.methodBranch)
	http.HandleFunc("GET /methodShort", server{}.methodShort)
	http.HandleFunc("GET /methodReplaced", server{}.methodReplaced)
	http.HandleFunc("GET /branchParameter", branchParameter)
	_ = http.ListenAndServe(":8080", nil)
}
