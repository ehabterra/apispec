// A status write whose value cannot be read (issue #828): a proxy sends the
// status and the bytes its upstream answered with. Nothing typed is written
// under it, so the write was forgotten and only the handler's error branch was
// documented — the operation read as if it could only fail.
package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
)

// ErrorResp is the error branch's body.
type ErrorResp struct {
	Message string `json:"message"`
}

// Item is a typed success body.
type Item struct {
	ID string `json:"id"`
}

func fetch(r *http.Request) (*http.Response, error) {
	return http.Get("http://upstream" + r.URL.Path)
}

// proxy fails with a 502 or relays what the upstream answered.
func proxy(w http.ResponseWriter, r *http.Request) {
	resp, err := fetch(r)
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		_ = json.NewEncoder(w).Encode(ErrorResp{Message: err.Error()})
		return
	}
	defer resp.Body.Close()
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

// bare has no error branch.
func bare(w http.ResponseWriter, r *http.Request) {
	resp, _ := fetch(r)
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

func statusOnly(w http.ResponseWriter, r *http.Request) {
	resp, _ := fetch(r)
	w.WriteHeader(resp.StatusCode)
}

// declared says what the bytes are, ahead of the status.
func declared(w http.ResponseWriter, r *http.Request) {
	resp, _ := fetch(r)
	w.Header().Set("Content-Type", "text/csv")
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

// overridden declares twice: only the second is sent.
func overridden(w http.ResponseWriter, r *http.Request) {
	resp, _ := fetch(r)
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Type", "text/csv")
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

// typed and raw write a body a pattern sees: it documents the write.
func typed(w http.ResponseWriter, r *http.Request) {
	resp, _ := fetch(r)
	w.WriteHeader(resp.StatusCode)
	_ = json.NewEncoder(w).Encode(Item{})
}

func raw(w http.ResponseWriter, r *http.Request) {
	resp, _ := fetch(r)
	b, _ := io.ReadAll(resp.Body)
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(b)
}

// rawBeside502 relays bytes read up front, beside a failure of its own.
func rawBeside502(w http.ResponseWriter, r *http.Request) {
	resp, err := fetch(r)
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		_ = json.NewEncoder(w).Encode(ErrorResp{Message: err.Error()})
		return
	}
	b, _ := io.ReadAll(resp.Body)
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(b)
}

// rawBeside502Headed does so under a header of its own.
func rawBeside502Headed(w http.ResponseWriter, r *http.Request) {
	resp, err := fetch(r)
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		_ = json.NewEncoder(w).Encode(ErrorResp{Message: err.Error()})
		return
	}
	b, _ := io.ReadAll(resp.Body)
	w.Header().Set("X-Proxied", "1")
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(b)
}

// rawHelperBeside502 writes the bytes one call down from the status.
func rawHelperBeside502(w http.ResponseWriter, r *http.Request) {
	resp, err := fetch(r)
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	b, _ := io.ReadAll(resp.Body)
	w.WriteHeader(resp.StatusCode)
	writeAll(w, b)
}

func writeAll(w http.ResponseWriter, b []byte) { _, _ = w.Write(b) }

// sameBeside502 sends the failure's own type: the default would say nothing
// the 502 does not.
func sameBeside502(w http.ResponseWriter, r *http.Request) {
	resp, err := fetch(r)
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		_ = json.NewEncoder(w).Encode(ErrorResp{Message: err.Error()})
		return
	}
	w.WriteHeader(resp.StatusCode)
	_ = json.NewEncoder(w).Encode(ErrorResp{Message: resp.Status})
}

// rawRecorderBeside502 sends that status and those bytes to a recorder.
func rawRecorderBeside502(w http.ResponseWriter, r *http.Request) {
	resp, err := fetch(r)
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	b, _ := io.ReadAll(resp.Body)
	var scratch http.ResponseWriter = httptest.NewRecorder()
	scratch.WriteHeader(resp.StatusCode)
	_, _ = scratch.Write(b)
	w.WriteHeader(http.StatusNoContent)
}

// statusBesideRecorder answers with that status, and sends the bytes to a
// recorder alone.
func statusBesideRecorder(w http.ResponseWriter, r *http.Request) {
	resp, err := fetch(r)
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		_ = json.NewEncoder(w).Encode(ErrorResp{Message: err.Error()})
		return
	}
	b, _ := io.ReadAll(resp.Body)
	var scratch http.ResponseWriter = httptest.NewRecorder()
	w.Header().Set("X-Proxied", "1")
	w.WriteHeader(resp.StatusCode)
	_, _ = scratch.Write(b)
}

// statusBesideRecorderHelper does so through a helper that takes any writer.
func statusBesideRecorderHelper(w http.ResponseWriter, r *http.Request) {
	resp, err := fetch(r)
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	b, _ := io.ReadAll(resp.Body)
	w.WriteHeader(resp.StatusCode)
	writeAll(httptest.NewRecorder(), b)
}

// statusBesideRecorderDeclared declares a media type, which goes with the
// status.
func statusBesideRecorderDeclared(w http.ResponseWriter, r *http.Request) {
	resp, err := fetch(r)
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	b, _ := io.ReadAll(resp.Body)
	var scratch http.ResponseWriter = httptest.NewRecorder()
	w.Header().Set("Content-Type", "text/csv")
	w.WriteHeader(resp.StatusCode)
	_, _ = scratch.Write(b)
}

// rawBesideRecorder sends the bytes to a recorder first, then to the response.
func rawBesideRecorder(w http.ResponseWriter, r *http.Request) {
	resp, err := fetch(r)
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	b, _ := io.ReadAll(resp.Body)
	var scratch http.ResponseWriter = httptest.NewRecorder()
	w.WriteHeader(resp.StatusCode)
	_, _ = scratch.Write(b)
	_, _ = w.Write(b)
}

// typedInHelper writes the status here and the body one call down.
func typedInHelper(w http.ResponseWriter, r *http.Request) {
	resp, _ := fetch(r)
	w.WriteHeader(resp.StatusCode)
	encodeItem(w)
}

func encodeItem(w http.ResponseWriter) {
	_ = json.NewEncoder(w).Encode(Item{})
}

func constStatus(w http.ResponseWriter, r *http.Request) {
	resp, _ := fetch(r)
	w.WriteHeader(http.StatusAccepted)
	_, _ = io.Copy(w, resp.Body)
}

func streamOnly(w http.ResponseWriter, r *http.Request) {
	resp, _ := fetch(r)
	_, _ = io.Copy(w, resp.Body)
}

// relay is the helper form: the status and the bytes are written one call down.
func relay(w http.ResponseWriter, resp *http.Response) {
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

func helper(w http.ResponseWriter, r *http.Request) {
	resp, _ := fetch(r)
	relay(w, resp)
}

// helperBoth sends both outcomes from helpers of one depth.
func helperBoth(w http.ResponseWriter, r *http.Request) {
	resp, err := fetch(r)
	if err != nil {
		fail(w, err)
		return
	}
	relay(w, resp)
}

func fail(w http.ResponseWriter, err error) {
	w.WriteHeader(http.StatusBadGateway)
	_ = json.NewEncoder(w).Encode(ErrorResp{Message: err.Error()})
}

// declaredHelper declares here; the status is written one call down.
func declaredHelper(w http.ResponseWriter, r *http.Request) {
	resp, _ := fetch(r)
	w.Header().Set("Content-Type", "text/csv")
	relay(w, resp)
}

// arms writes two unreadable statuses, of which exactly one is sent.
func arms(w http.ResponseWriter, r *http.Request) {
	resp, _ := fetch(r)
	if r.URL.Query().Get("strict") != "" {
		w.WriteHeader(resp.StatusCode)
	} else {
		w.WriteHeader(statusFor(r))
	}
}

// declaredArms relays under a media type of each arm's own.
func declaredArms(w http.ResponseWriter, r *http.Request) {
	resp, _ := fetch(r)
	if r.URL.Query().Get("csv") != "" {
		w.Header().Set("Content-Type", "text/csv")
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

// typedDeclaredArms sends one media type typed on one arm and streamed on
// another, and a second one on the last.
func typedDeclaredArms(w http.ResponseWriter, r *http.Request) {
	resp, _ := fetch(r)
	switch r.URL.Query().Get("as") {
	case "item":
		w.Header().Set("Content-Type", "text/csv")
		w.WriteHeader(resp.StatusCode)
		_ = json.NewEncoder(w).Encode(Item{})
	case "csv":
		w.Header().Set("Content-Type", "text/csv")
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
	default:
		w.Header().Set("Content-Type", "application/pdf")
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
	}
}

// headedArms sends a typed body on one arm, and a header with a media type of
// its own on the other.
func headedArms(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Has("item") {
		w.Header().Set("X-Source", "store")
		w.WriteHeader(statusFor(r))
		_ = json.NewEncoder(w).Encode(Item{})
		return
	}
	resp, _ := fetch(r)
	w.Header().Set("X-Proxied", "1")
	w.Header().Set("X-Source", "upstream")
	w.Header().Set("Content-Type", "text/csv")
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

// headedBareArm is headedArms with no media type on the second arm.
func headedBareArm(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Has("item") {
		w.WriteHeader(statusFor(r))
		_ = json.NewEncoder(w).Encode(Item{})
		return
	}
	w.Header().Set("X-Proxied", "1")
	w.WriteHeader(statusFor(r))
}

func statusFor(r *http.Request) int { return len(r.URL.Path) }

// constArm sends a constant status on one arm and an unreadable one after it.
func constArm(w http.ResponseWriter, r *http.Request) {
	resp, _ := fetch(r)
	if r.URL.Query().Get("empty") != "" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

// typedArm sends a typed body under one unreadable status and relays under
// another.
func typedArm(w http.ResponseWriter, r *http.Request) {
	resp, _ := fetch(r)
	if r.URL.Query().Get("item") != "" {
		w.WriteHeader(statusFor(r))
		_ = json.NewEncoder(w).Encode(Item{})
		return
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

// earlyDeclared streams its cached copy under the implicit 200 and returns
// before the unreadable status is written: that 200 is real.
func earlyDeclared(w http.ResponseWriter, r *http.Request) {
	resp, _ := fetch(r)
	if r.URL.Query().Get("cached") != "" {
		w.Header().Set("Content-Type", "text/csv")
		_, _ = io.Copy(w, r.Body)
		return
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

// recorder writes the unreadable status to a recorder, not to the response.
func recorder(w http.ResponseWriter, r *http.Request) {
	resp, _ := fetch(r)
	rec := httptest.NewRecorder()
	rec.WriteHeader(resp.StatusCode)
	_ = json.NewEncoder(w).Encode(Item{})
}

// recorderHelper hands the recorder to a helper that takes any writer: the
// status it writes is the recorder's. A bare 204 is all this handler sends.
func recorderHelper(w http.ResponseWriter, r *http.Request) {
	resp, _ := fetch(r)
	relay(httptest.NewRecorder(), resp)
	rec := httptest.NewRecorder()
	relay(rec, resp)
	noContent(w)
}

// renderer renders to any writer, and answers the status when it is a response.
type renderer struct{}

func (renderer) render(w io.Writer, code int) {
	if rw, ok := w.(http.ResponseWriter); ok {
		rw.Header().Set("Content-Type", "text/html")
		rw.WriteHeader(code)
	}
	_, _ = io.WriteString(w, "<p>hi</p>")
}

// rendered hands the renderer the response.
func rendered(w http.ResponseWriter, r *http.Request) { renderer{}.render(w, statusFor(r)) }

// buffered hands it a buffer: no status is written at all.
func buffered(w http.ResponseWriter, r *http.Request) {
	var buf bytes.Buffer
	renderer{}.render(&buf, statusFor(r))
	noContent(w)
}

// session holds the response's writer where nothing shows how it got there.
type session struct{ w http.ResponseWriter }

func sessionOf(r *http.Request) *session {
	s, _ := r.Context().Value(session{}).(*session)
	return s
}

// held writes through the session's field: not provably another writer's.
func held(_ http.ResponseWriter, r *http.Request) {
	s := sessionOf(r)
	s.w.WriteHeader(statusFor(r))
}

// heldLocal is held through a local.
func heldLocal(_ http.ResponseWriter, r *http.Request) {
	s := sessionOf(r)
	dst := s.w
	dst.WriteHeader(statusFor(r))
}

// statusWriter wraps a writer; its WriteHeader is the wrapped writer's.
type statusWriter struct{ http.ResponseWriter }

func sessionWriter(s *session) *statusWriter { return &statusWriter{s.w} }

// heldWrapped wraps the session's writer where the field is read.
func heldWrapped(_ http.ResponseWriter, r *http.Request) {
	s := sessionOf(r)
	sw := &statusWriter{s.w}
	sw.WriteHeader(statusFor(r))
}

// heldBuilt wraps it in a constructor, which is handed the session alone.
func heldBuilt(_ http.ResponseWriter, r *http.Request) {
	sw := sessionWriter(sessionOf(r))
	sw.WriteHeader(statusFor(r))
}

// wrappedLater gives the wrapper its writer once it is built.
func wrappedLater(w http.ResponseWriter, r *http.Request) {
	sw := &statusWriter{}
	sw.ResponseWriter = w
	sw.WriteHeader(statusFor(r))
}

// wrappedVar does so on a variable declared without a value.
func wrappedVar(w http.ResponseWriter, r *http.Request) {
	resp, _ := fetch(r)
	var sw statusWriter
	sw.ResponseWriter = w
	relay(&sw, resp)
}

// wrappedCaptured gets it from a local function that captured the writer.
func wrappedCaptured(w http.ResponseWriter, r *http.Request) {
	wrap := func() *statusWriter { return &statusWriter{w} }
	sw := wrap()
	sw.WriteHeader(statusFor(r))
}

// recorderWrapped wraps a recorder instead: still not the response.
func recorderWrapped(w http.ResponseWriter, r *http.Request) {
	resp, _ := fetch(r)
	rec := httptest.NewRecorder()
	relay(&statusWriter{rec}, resp)
	sw := &statusWriter{}
	sw.ResponseWriter = httptest.NewRecorder()
	sw.WriteHeader(statusFor(r))
	noContent(w)
}

// wrappedAlias gives the wrapper its writer through another variable.
func wrappedAlias(w http.ResponseWriter, r *http.Request) {
	sw := &statusWriter{}
	alias := sw
	alias.ResponseWriter = w
	relayStatus(sw, r)
}

// holder leads to a wrapper through a field.
type holder struct{ in *statusWriter }

// wrappedInside does so through a value that holds the wrapper.
func wrappedInside(w http.ResponseWriter, r *http.Request) {
	sw := &statusWriter{}
	h := holder{in: sw}
	h.in.ResponseWriter = w
	relayStatus(sw, r)
}

// wrappedStored does so through a value the wrapper was stored into.
func wrappedStored(w http.ResponseWriter, r *http.Request) {
	x := &statusWriter{}
	h := holder{}
	h.in = x
	h.in.ResponseWriter = w
	var dst http.ResponseWriter = x
	dst.WriteHeader(statusFor(r))
}

// recorderStored stores a recorder there instead: still not the response.
func recorderStored(w http.ResponseWriter, r *http.Request) {
	x := &statusWriter{}
	h := holder{}
	h.in = x
	h.in.ResponseWriter = httptest.NewRecorder()
	var dst http.ResponseWriter = x
	dst.WriteHeader(statusFor(r))
	w.WriteHeader(http.StatusNoContent)
}

// wrappedReplaced overwrites the whole wrapper.
func wrappedReplaced(w http.ResponseWriter, r *http.Request) {
	sw := &statusWriter{}
	*sw = statusWriter{w}
	relayStatus(sw, r)
}

// recorderAlias stores a recorder through the other variable instead.
func recorderAlias(w http.ResponseWriter, r *http.Request) {
	sw := &statusWriter{}
	alias := sw
	alias.ResponseWriter = httptest.NewRecorder()
	relayStatus(sw, r)
	noContent(w)
}

// wrappedAttached has a helper give the wrapper its writer.
func wrappedAttached(w http.ResponseWriter, r *http.Request) {
	x := &statusWriter{}
	attach(x, w)
	var dst http.ResponseWriter = x
	dst.WriteHeader(statusFor(r))
}

func attach(x *statusWriter, w http.ResponseWriter) { x.ResponseWriter = w }

// wrappedAttachedDeep does so two calls down, through a value holding it.
func wrappedAttachedDeep(w http.ResponseWriter, r *http.Request) {
	x := &statusWriter{}
	attachHeld(holder{in: x}, w)
	relayStatus(x, r)
}

func attachHeld(h holder, to http.ResponseWriter) {
	dst := to
	attach(h.in, dst)
}

// wrappedThrough builds it in the call to a helper that stores the writer and
// sends the status.
func wrappedThrough(w http.ResponseWriter, r *http.Request) { relayThrough(&statusWriter{}, w, r) }

func relayThrough(x *statusWriter, to http.ResponseWriter, r *http.Request) {
	attach(x, to)
	relayStatus(x, r)
}

// recorderThrough has it store a recorder.
func recorderThrough(w http.ResponseWriter, r *http.Request) {
	relayThrough(&statusWriter{}, httptest.NewRecorder(), r)
	noContent(w)
}

// Reset points the wrapper at another writer.
func (s *statusWriter) Reset(w http.ResponseWriter) { s.ResponseWriter = w }

// wrappedReset has the wrapper's own method do it.
func wrappedReset(w http.ResponseWriter, r *http.Request) {
	x := &statusWriter{}
	x.Reset(w)
	relayStatus(x, r)
}

// attacher is implemented nowhere in sight.
type attacher interface {
	attach(x *statusWriter, w http.ResponseWriter)
}

var attachments attacher

// wrappedUnseen hands both to a function whose body is not there to read.
func wrappedUnseen(w http.ResponseWriter, r *http.Request) {
	x := &statusWriter{}
	attachments.attach(x, w)
	relayStatus(x, r)
}

// recorderAttached hands the same helpers a recorder: still not the response,
// though a helper that only reads the wrapper is handed both.
func recorderAttached(w http.ResponseWriter, r *http.Request) {
	x := &statusWriter{}
	attach(x, httptest.NewRecorder())
	relayStatus(x, r)
	y := &statusWriter{}
	y.Reset(httptest.NewRecorder())
	relayStatus(y, r)
	copyHeaders(w, y)
	z := &statusWriter{}
	attachments.attach(z, httptest.NewRecorder())
	relayStatus(z, r)
	noContent(w)
}

func copyHeaders(dst http.ResponseWriter, src *statusWriter) {
	for k, v := range src.Header() {
		dst.Header()[k] = v
	}
}

// countingWriter keeps what it is told was sent.
type countingWriter struct {
	http.ResponseWriter
	code int
	body []byte
}

func (c *countingWriter) note(code int, b []byte) {
	c.code = code
	c.body = append(c.body, b...)
}

// recorderCounted wraps a recorder in one: what it keeps is no writer.
func recorderCounted(w http.ResponseWriter, r *http.Request) {
	resp, _ := fetch(r)
	b, _ := io.ReadAll(resp.Body)
	x := &countingWriter{ResponseWriter: httptest.NewRecorder()}
	x.note(resp.StatusCode, b)
	relayStatus(x, r)
	noContent(w)
}

// wrappedValue keeps the wrapper itself rather than a pointer to it.
func wrappedValue(w http.ResponseWriter, r *http.Request) {
	x := statusWriter{}
	attach(&x, w)
	relayStatus(&x, r)
}

func wrappedValueReset(w http.ResponseWriter, r *http.Request) {
	x := statusWriter{}
	x.Reset(w)
	relayStatus(&x, r)
}

// taggedWriter holds the wrapper by value, embedded.
type taggedWriter struct {
	statusWriter
	tag string
}

// wrappedEmbedded hands over the address of the embedded wrapper.
func wrappedEmbedded(w http.ResponseWriter, r *http.Request) {
	x := &taggedWriter{tag: r.URL.Path}
	attach(&x.statusWriter, w)
	relayStatus(x, r)
}

func wrappedEmbeddedReset(w http.ResponseWriter, r *http.Request) {
	x := &taggedWriter{tag: r.URL.Path}
	x.statusWriter.Reset(w)
	relayStatus(x, r)
}

// recorderValue gives each of them a recorder: still not the response.
func recorderValue(w http.ResponseWriter, r *http.Request) {
	x := statusWriter{}
	attach(&x, httptest.NewRecorder())
	relayStatus(&x, r)
	y := &taggedWriter{tag: r.URL.Path}
	attach(&y.statusWriter, httptest.NewRecorder())
	y.statusWriter.Reset(httptest.NewRecorder())
	relayStatus(y, r)
	noContent(w)
}

// resetter hides which type stores the writer.
type resetter interface{ Reset(w http.ResponseWriter) }

func point(x resetter, w http.ResponseWriter) { x.Reset(w) }

// wrappedInterface has the store made through an interface's method.
func wrappedInterface(w http.ResponseWriter, r *http.Request) {
	x := &statusWriter{}
	point(x, w)
	relayStatus(x, r)
}

func wrappedInterfaceVar(w http.ResponseWriter, r *http.Request) {
	x := &statusWriter{}
	var y resetter = x
	y.Reset(w)
	relayStatus(x, r)
}

// The package in an inline interface's method belongs to the argument type.
func wrappedInlineInterface(w http.ResponseWriter, r *http.Request) {
	x := &statusWriter{}
	var y interface{ Reset(http.ResponseWriter) } = x
	y.Reset(w)
	relayStatus(x, r)
}

// recorderInterface has it store a recorder.
func recorderInterface(w http.ResponseWriter, r *http.Request) {
	x := &statusWriter{}
	point(x, httptest.NewRecorder())
	relayStatus(x, r)
	noContent(w)
}

// recorderReplayed sends on what a recorder was sent. Its methods are handed
// the writer, and a library's value keeps none.
func recorderReplayed(w http.ResponseWriter, r *http.Request) {
	rec := httptest.NewRecorder()
	relayStatus(rec, r)
	w.WriteHeader(http.StatusAccepted)
	_, _ = rec.Body.WriteTo(w)
	_ = rec.Result().Header.Write(w)
}

func relayStatus(w http.ResponseWriter, r *http.Request) { w.WriteHeader(statusFor(r)) }

// recorderFirst tries the answer on a recorder, then sends its own: what went
// to the recorder did not answer the request.
func recorderFirst(w http.ResponseWriter, r *http.Request) {
	var scratch http.ResponseWriter = httptest.NewRecorder()
	scratch.WriteHeader(statusFor(r))
	w.WriteHeader(statusFor(r))
}

// recorderWrittenFirst sends the recorder a body.
func recorderWrittenFirst(w http.ResponseWriter, r *http.Request) {
	var scratch http.ResponseWriter = httptest.NewRecorder()
	_, _ = scratch.Write([]byte("draft"))
	w.WriteHeader(statusFor(r))
}

// recorderThenHelper leaves its own answer to a helper: only the recorder is
// written to here.
func recorderThenHelper(w http.ResponseWriter, r *http.Request) {
	var scratch http.ResponseWriter = httptest.NewRecorder()
	scratch.WriteHeader(http.StatusAccepted)
	relayStatus(w, r)
}

// recorderThenDeclared sends the recorder a status ahead of its own headers,
// which are still open.
func recorderThenDeclared(w http.ResponseWriter, r *http.Request) {
	var scratch http.ResponseWriter = httptest.NewRecorder()
	scratch.WriteHeader(http.StatusAccepted)
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("X-Proxied", "1")
	w.WriteHeader(statusFor(r))
}

// sentThenDeclared sends the response that status instead: headers set after it
// are never sent.
func sentThenDeclared(w http.ResponseWriter, r *http.Request) {
	var scratch http.ResponseWriter = httptest.NewRecorder()
	w.WriteHeader(http.StatusAccepted)
	scratch.WriteHeader(http.StatusAccepted)
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("X-Proxied", "1")
	w.WriteHeader(statusFor(r))
}

// responder is built from nothing; the writer is handed to its method.
type responder struct{}

func newResponder() *responder { return &responder{} }

func (*responder) respond(w http.ResponseWriter, code int) { w.WriteHeader(code) }

func responded(w http.ResponseWriter, r *http.Request) {
	p := newResponder()
	p.respond(w, statusFor(r))
}

func noContent(w http.ResponseWriter) { w.WriteHeader(http.StatusNoContent) }

// tally is another type with a WriteHeader of its own.
type tally struct{ codes map[int]int }

func (t *tally) WriteHeader(code int) { t.codes[code]++ }

func counted(w http.ResponseWriter, r *http.Request) {
	resp, _ := fetch(r)
	(&tally{codes: map[int]int{}}).WriteHeader(resp.StatusCode)
	_ = json.NewEncoder(w).Encode(Item{})
}

// deeper answers itself; the unreadable status is written two calls down.
func deeper(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("bad") != "" {
		reject(w, r)
		return
	}
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(Item{})
}

func reject(w http.ResponseWriter, r *http.Request) { rejectWith(w, statusFor(r)) }

func rejectWith(w http.ResponseWriter, code int) { w.WriteHeader(code) }

// inlineFailHelper answers its failure itself and relays from a helper: the
// relay is deeper than the handler's own response, as in deeper.
func inlineFailHelper(w http.ResponseWriter, r *http.Request) {
	resp, err := fetch(r)
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	relay(w, resp)
}

// inlineFailDeclared is inlineFailHelper with a declaration ahead of the call.
func inlineFailDeclared(w http.ResponseWriter, r *http.Request) {
	resp, err := fetch(r)
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "text/csv")
	relay(w, resp)
}

// late writes the unreadable status once the body already went out: the
// server ignores it.
func late(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{})
	w.WriteHeader(statusFor(r))
}

// closure is the handler as a function literal.
func closure() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		resp, err := fetch(r)
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
	}
}

// byMethod relays on GET only: the undetermined response is GET's.
func byMethod(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		resp, _ := fetch(r)
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
	case http.MethodPost:
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(Item{})
	}
}

// headed sets a response header ahead of the unreadable status.
func headed(w http.ResponseWriter, r *http.Request) {
	resp, _ := fetch(r)
	w.Header().Set("X-Proxied", "1")
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /proxy", proxy)
	mux.HandleFunc("GET /bare", bare)
	mux.HandleFunc("GET /status-only", statusOnly)
	mux.HandleFunc("GET /declared", declared)
	mux.HandleFunc("GET /overridden", overridden)
	mux.HandleFunc("GET /typed", typed)
	mux.HandleFunc("GET /raw", raw)
	mux.HandleFunc("GET /raw-beside-502", rawBeside502)
	mux.HandleFunc("GET /raw-beside-502-headed", rawBeside502Headed)
	mux.HandleFunc("GET /raw-helper-beside-502", rawHelperBeside502)
	mux.HandleFunc("GET /same-beside-502", sameBeside502)
	mux.HandleFunc("GET /raw-recorder-beside-502", rawRecorderBeside502)
	mux.HandleFunc("GET /status-beside-recorder", statusBesideRecorder)
	mux.HandleFunc("GET /status-beside-recorder-helper", statusBesideRecorderHelper)
	mux.HandleFunc("GET /status-beside-recorder-declared", statusBesideRecorderDeclared)
	mux.HandleFunc("GET /raw-beside-recorder", rawBesideRecorder)
	mux.HandleFunc("GET /typed-in-helper", typedInHelper)
	mux.HandleFunc("GET /const-status", constStatus)
	mux.HandleFunc("GET /stream-only", streamOnly)
	mux.HandleFunc("GET /helper", helper)
	mux.HandleFunc("GET /helper-both", helperBoth)
	mux.HandleFunc("GET /declared-helper", declaredHelper)
	mux.HandleFunc("GET /arms", arms)
	mux.HandleFunc("GET /declared-arms", declaredArms)
	mux.HandleFunc("GET /typed-declared-arms", typedDeclaredArms)
	mux.HandleFunc("GET /headed-arms", headedArms)
	mux.HandleFunc("GET /headed-bare-arm", headedBareArm)
	mux.HandleFunc("GET /const-arm", constArm)
	mux.HandleFunc("GET /typed-arm", typedArm)
	mux.HandleFunc("GET /early-declared", earlyDeclared)
	mux.HandleFunc("GET /recorder", recorder)
	mux.HandleFunc("GET /recorder-helper", recorderHelper)
	mux.HandleFunc("GET /rendered", rendered)
	mux.HandleFunc("GET /buffered", buffered)
	mux.HandleFunc("GET /held", held)
	mux.HandleFunc("GET /held-local", heldLocal)
	mux.HandleFunc("GET /held-wrapped", heldWrapped)
	mux.HandleFunc("GET /held-built", heldBuilt)
	mux.HandleFunc("GET /wrapped-later", wrappedLater)
	mux.HandleFunc("GET /wrapped-var", wrappedVar)
	mux.HandleFunc("GET /wrapped-captured", wrappedCaptured)
	mux.HandleFunc("GET /wrapped-alias", wrappedAlias)
	mux.HandleFunc("GET /wrapped-inside", wrappedInside)
	mux.HandleFunc("GET /wrapped-stored", wrappedStored)
	mux.HandleFunc("GET /wrapped-replaced", wrappedReplaced)
	mux.HandleFunc("GET /wrapped-attached", wrappedAttached)
	mux.HandleFunc("GET /wrapped-attached-deep", wrappedAttachedDeep)
	mux.HandleFunc("GET /wrapped-through", wrappedThrough)
	mux.HandleFunc("GET /recorder-through", recorderThrough)
	mux.HandleFunc("GET /wrapped-reset", wrappedReset)
	mux.HandleFunc("GET /wrapped-unseen", wrappedUnseen)
	mux.HandleFunc("GET /wrapped-value", wrappedValue)
	mux.HandleFunc("GET /wrapped-value-reset", wrappedValueReset)
	mux.HandleFunc("GET /wrapped-embedded", wrappedEmbedded)
	mux.HandleFunc("GET /wrapped-embedded-reset", wrappedEmbeddedReset)
	mux.HandleFunc("GET /recorder-value", recorderValue)
	mux.HandleFunc("GET /wrapped-interface", wrappedInterface)
	mux.HandleFunc("GET /wrapped-interface-var", wrappedInterfaceVar)
	mux.HandleFunc("GET /wrapped-inline-interface", wrappedInlineInterface)
	mux.HandleFunc("GET /recorder-interface", recorderInterface)
	mux.HandleFunc("GET /recorder-replayed", recorderReplayed)
	mux.HandleFunc("GET /recorder-attached", recorderAttached)
	mux.HandleFunc("GET /recorder-counted", recorderCounted)
	mux.HandleFunc("GET /recorder-wrapped", recorderWrapped)
	mux.HandleFunc("GET /recorder-alias", recorderAlias)
	mux.HandleFunc("GET /recorder-stored", recorderStored)
	mux.HandleFunc("GET /recorder-first", recorderFirst)
	mux.HandleFunc("GET /recorder-written-first", recorderWrittenFirst)
	mux.HandleFunc("GET /recorder-then-helper", recorderThenHelper)
	mux.HandleFunc("GET /recorder-then-declared", recorderThenDeclared)
	mux.HandleFunc("GET /sent-then-declared", sentThenDeclared)
	mux.HandleFunc("GET /responded", responded)
	mux.HandleFunc("GET /counted", counted)
	mux.HandleFunc("GET /deeper", deeper)
	mux.HandleFunc("GET /inline-fail-helper", inlineFailHelper)
	mux.HandleFunc("GET /inline-fail-declared", inlineFailDeclared)
	mux.HandleFunc("GET /late", late)
	mux.HandleFunc("GET /closure", closure())
	mux.HandleFunc("/by-method", byMethod)
	mux.HandleFunc("GET /headed", headed)
	_ = http.ListenAndServe(":8080", mux)
}
