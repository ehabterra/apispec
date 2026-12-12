// Package main holds responders whose body argument is BUILT from a parameter
// rather than being one (issue #659).
//
// `http.Error(w, "bad "+p, 400)` with `p := req.URL.Path` mentions `req`, but
// the body is a string the method made, not the *http.Request it was made
// from. Mapping the body role back to `req` documented the request type as the
// response body of every caller.
package main

import (
	"encoding/json"
	"net/http"
)

// R is a router-like receiver carrying the project's own response helpers.
type R struct{}

// normalize is the issue's shape: the message is derived from a selector into
// the request, through a local.
func (rt *R) normalize(w http.ResponseWriter, req *http.Request) {
	p := req.URL.Path
	http.Error(w, "bad "+p, http.StatusBadRequest)
}

// rejectPath is the function-shaped variant: no receiver, and the selector is
// written straight into the message.
func rejectPath(w http.ResponseWriter, req *http.Request) {
	http.Error(w, "bad path "+req.URL.Path, http.StatusBadRequest)
}

// send forwards the caller's value unchanged: the caller's type IS the body.
func (rt *R) send(w http.ResponseWriter, v any) {
	_ = json.NewEncoder(w).Encode(v)
}

// sendRef forwards it through a plain local and its address — still the
// caller's value.
func (rt *R) sendRef(w http.ResponseWriter, v any) {
	out := v
	_ = json.NewEncoder(w).Encode(&out)
}

// fail forwards both the message and the status unchanged.
func (rt *R) fail(w http.ResponseWriter, msg string, code int) {
	http.Error(w, msg, code)
}

// failCode derives its message FROM the status: the body is the status text,
// a string, never the integer it was computed from.
func (rt *R) failCode(w http.ResponseWriter, code int) {
	http.Error(w, http.StatusText(code), code)
}

// bind decodes into the caller's destination: the caller's type IS the
// request body.
func (rt *R) bind(r *http.Request, dst any) error {
	return json.NewDecoder(r.Body).Decode(dst)
}

// bindEnvelope decodes into an envelope it builds around the destination: the
// request body is the Envelope, not the bare value the caller hands in.
func (rt *R) bindEnvelope(r *http.Request, dst any) error {
	return json.NewDecoder(r.Body).Decode(&Envelope{Data: dst})
}

// bindOrReject decodes into the caller's destination and rejects a bad body
// with a message built from the request. The rejection has no status
// parameter and a body the method makes, so it contributes nothing to the
// derived pattern — and must not take the decoder role down with it.
func (rt *R) bindOrReject(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		http.Error(w, "bad body for "+r.URL.Path, http.StatusBadRequest)
		return false
	}
	return true
}

// rejectOrBind is bindOrReject with its two calls in the other order, so the
// rejection reaches the derivation before the decode does.
func (rt *R) rejectOrBind(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.ContentLength == 0 {
		http.Error(w, "empty body for "+r.URL.Path, http.StatusBadRequest)
		return false
	}
	return json.NewDecoder(r.Body).Decode(dst) == nil
}

// sendWrapped reassigns its parameter before encoding it: the body is the map
// the method builds around the caller's value, not that value.
func (rt *R) sendWrapped(w http.ResponseWriter, v any) {
	v = map[string]any{"data": v}
	_ = json.NewEncoder(w).Encode(v)
}

// sendAliased hands its parameter back to itself through a local: whatever the
// detour, the value encoded is still the caller's.
func (rt *R) sendAliased(w http.ResponseWriter, v any) {
	out := v
	v = out
	_ = json.NewEncoder(w).Encode(v)
}

// sendDefault substitutes its own value only when the caller passes nil, so
// the body is the caller's value OR the default slice: neither alone is certain.
func (rt *R) sendDefault(w http.ResponseWriter, v any) {
	if v == nil {
		v = []Coupon{}
	}
	_ = json.NewEncoder(w).Encode(v)
}

// bindWrapped reassigns its destination before decoding into it: the request
// body is the Envelope, not the bare value the caller hands in.
func (rt *R) bindWrapped(r *http.Request, dst any) error {
	dst = &Envelope{Data: dst}
	return json.NewDecoder(r.Body).Decode(dst)
}

// sendShadowed declares, in an inner block, a local that shares its
// parameter's name and writes it again. Neither write touches the parameter:
// the value encoded below the block is still the caller's.
func (rt *R) sendShadowed(w http.ResponseWriter, v any) {
	{
		v := 0
		v = 1
		_ = v
	}
	_ = json.NewEncoder(w).Encode(v)
}

// sendShadowUsed encodes the shadow, not the parameter: the local declared
// under v's name wraps the caller's value, and that map is the body.
func (rt *R) sendShadowUsed(w http.ResponseWriter, v any) {
	if true {
		v := map[string]any{"data": v}
		_ = json.NewEncoder(w).Encode(v)
		return
	}
}

// sendThenWrap reassigns its parameter only AFTER encoding it: the write never
// reaches the call, so the body is the caller's value.
func (rt *R) sendThenWrap(w http.ResponseWriter, v any) {
	_ = json.NewEncoder(w).Encode(v)
	v = map[string]any{"data": v}
	_ = v
}

// sendLooped writes its parameter below the call too, but inside the loop the
// call is in: every pass after the first encodes the wrapped value.
func (rt *R) sendLooped(w http.ResponseWriter, v any) {
	for i := 0; i < 2; i++ {
		_ = json.NewEncoder(w).Encode(v)
		v = map[string]any{"data": v}
	}
}

// maybeWrap wraps its interface-typed parameter only on one branch: the body
// is the caller's Parcel OR the Wrapper, and the Wrapper alone is no more
// certain than the Parcel alone.
func maybeWrap(w http.ResponseWriter, v Payload, wrap bool) {
	if wrap {
		v = Wrapper{Data: v}
	}
	_ = json.NewEncoder(w).Encode(v)
}

// alwaysWrap wraps its interface-typed parameter on every path: the body is
// the Wrapper.
func alwaysWrap(w http.ResponseWriter, v Payload) {
	v = Wrapper{Data: v}
	_ = json.NewEncoder(w).Encode(v)
}

// sendMaybeWrapped is maybeWrap as a method.
func (rt *R) sendMaybeWrapped(w http.ResponseWriter, v Payload, wrap bool) {
	if wrap {
		v = Wrapper{Data: v}
	}
	_ = json.NewEncoder(w).Encode(v)
}

// sendDetoured hands its parameter a value through a local that was set from
// a shadow of it: the encoded value is the shadow's map, not the caller's.
func (rt *R) sendDetoured(w http.ResponseWriter, v any) {
	var out any
	{
		v := map[string]any{"data": v}
		out = v
	}
	v = out
	_ = json.NewEncoder(w).Encode(v)
}

// sendAliasReset hands its parameter back to itself through a local and
// rewrites the local only after the call: the body is still the caller's.
func (rt *R) sendAliasReset(w http.ResponseWriter, v any) {
	out := v
	v = out
	_ = json.NewEncoder(w).Encode(v)
	out = 0
	_ = out
}

// reject builds its message from the request and forwards its status: the
// status is the caller's, the body is not.
func (rt *R) reject(w http.ResponseWriter, req *http.Request, code int) {
	http.Error(w, "rejected "+req.URL.Path, code)
}

// deny forwards to reject unchanged. It writes nothing itself, so whether its
// body is the caller's is whatever reject already established: it is not.
func (rt *R) deny(w http.ResponseWriter, req *http.Request, code int) {
	rt.reject(w, req, code)
}

// Envelope wraps every payload bindEnvelope reads.
type Envelope struct {
	Data any `json:"data"`
}

// Order is the payload handed to bindEnvelope.
type Order struct {
	Qty int `json:"qty"`
}

// Gadget is the payload handed to bindOrReject.
type Gadget struct {
	Serial string `json:"serial"`
}

// Part is the payload handed to rejectOrBind.
type Part struct {
	Code string `json:"code"`
}

// Receipt is the value sendWrapped wraps.
type Receipt struct {
	Total int `json:"total"`
}

// Ticket is the value sendAliased and sendDefault are handed.
type Ticket struct {
	Seat string `json:"seat"`
}

// Coupon is sendDefault's own default.
type Coupon struct {
	Code string `json:"code"`
}

// Voucher is held by a caller local that shares send's parameter name.
type Voucher struct {
	Amount int `json:"amount"`
}

// Ledger is handed to sendShadowed.
type Ledger struct {
	Balance int `json:"balance"`
}

// Beta is handed to sendShadowUsed.
type Beta struct {
	Stage string `json:"stage"`
}

// Badge is handed to sendThenWrap.
type Badge struct {
	Label string `json:"label"`
}

// Token is handed to sendLooped.
type Token struct {
	Value string `json:"value"`
}

// Payload is the interface maybeWrap, alwaysWrap and sendMaybeWrapped accept.
type Payload interface {
	Kind() string
}

// Parcel is the Payload the callers hand in.
type Parcel struct {
	Weight int `json:"weight"`
}

// Kind implements Payload.
func (Parcel) Kind() string { return "parcel" }

// Wrapper is the Payload the helpers wrap a value in.
type Wrapper struct {
	Data Payload `json:"data"`
}

// Kind implements Payload.
func (Wrapper) Kind() string { return "wrapper" }

// Pass is handed to sendDetoured.
type Pass struct {
	Gate string `json:"gate"`
}

// Stamp is handed to sendAliasReset.
type Stamp struct {
	Mark string `json:"mark"`
}

// Shipment is the payload handed to bindWrapped.
type Shipment struct {
	Weight int `json:"weight"`
}

// Item is the body send documents.
type Item struct {
	ID int `json:"id"`
}

// Widget is the body sendRef documents.
type Widget struct {
	Name string `json:"name"`
}

func normalized(w http.ResponseWriter, r *http.Request) {
	rt := &R{}
	if r.URL.Query().Get("strict") != "" {
		rt.normalize(w, r)
		return
	}
	rt.send(w, Item{})
}

func rejected(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("strict") != "" {
		rejectPath(w, r)
		return
	}
	_ = json.NewEncoder(w).Encode(Item{})
}

func widgets(w http.ResponseWriter, r *http.Request) {
	rt := &R{}
	if r.URL.Query().Get("missing") != "" {
		rt.fail(w, "no such widget", http.StatusNotFound)
		return
	}
	if r.URL.Query().Get("taken") != "" {
		rt.failCode(w, http.StatusConflict)
		return
	}
	rt.sendRef(w, Widget{})
}

func createWidget(w http.ResponseWriter, r *http.Request) {
	var in Widget
	if err := (&R{}).bind(r, &in); err != nil {
		return
	}
	w.WriteHeader(http.StatusCreated)
}

func createOrder(w http.ResponseWriter, r *http.Request) {
	var in Order
	if err := (&R{}).bindEnvelope(r, &in); err != nil {
		return
	}
	w.WriteHeader(http.StatusCreated)
}

func createGadget(w http.ResponseWriter, r *http.Request) {
	var in Gadget
	if !(&R{}).bindOrReject(w, r, &in) {
		return
	}
	w.WriteHeader(http.StatusCreated)
}

func createPart(w http.ResponseWriter, r *http.Request) {
	var in Part
	if !(&R{}).rejectOrBind(w, r, &in) {
		return
	}
	w.WriteHeader(http.StatusCreated)
}

func receipts(w http.ResponseWriter, r *http.Request) {
	(&R{}).sendWrapped(w, Receipt{})
}

func aliased(w http.ResponseWriter, r *http.Request) {
	(&R{}).sendAliased(w, Ticket{})
}

func defaulted(w http.ResponseWriter, r *http.Request) {
	(&R{}).sendDefault(w, Ticket{})
}

// vouchers assigns a local named like send's parameter. Only send's own
// assignments say whether its v was overwritten; the caller's v is the value
// handed in.
func vouchers(w http.ResponseWriter, r *http.Request) {
	v := Voucher{Amount: 5}
	(&R{}).send(w, v)
}

func createShipment(w http.ResponseWriter, r *http.Request) {
	var in Shipment
	if err := (&R{}).bindWrapped(r, &in); err != nil {
		return
	}
	w.WriteHeader(http.StatusCreated)
}

func ledgers(w http.ResponseWriter, r *http.Request) {
	(&R{}).sendShadowed(w, Ledger{})
}

func betas(w http.ResponseWriter, r *http.Request) {
	(&R{}).sendShadowUsed(w, Beta{})
}

func badges(w http.ResponseWriter, r *http.Request) {
	(&R{}).sendThenWrap(w, Badge{})
}

func tokens(w http.ResponseWriter, r *http.Request) {
	(&R{}).sendLooped(w, Token{})
}

func parcels(w http.ResponseWriter, r *http.Request) {
	maybeWrap(w, Parcel{}, r.URL.Query().Get("wrap") != "")
}

func wrappers(w http.ResponseWriter, r *http.Request) {
	alwaysWrap(w, Parcel{})
}

func boxes(w http.ResponseWriter, r *http.Request) {
	(&R{}).sendMaybeWrapped(w, Parcel{}, r.URL.Query().Get("wrap") != "")
}

func passes(w http.ResponseWriter, r *http.Request) {
	(&R{}).sendDetoured(w, Pass{})
}

func stamps(w http.ResponseWriter, r *http.Request) {
	(&R{}).sendAliasReset(w, Stamp{})
}

func denied(w http.ResponseWriter, r *http.Request) {
	rt := &R{}
	if r.URL.Query().Get("token") == "" {
		rt.deny(w, r, http.StatusForbidden)
		return
	}
	rt.send(w, Item{})
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /normalized", normalized)
	mux.HandleFunc("GET /rejected", rejected)
	mux.HandleFunc("GET /widgets", widgets)
	mux.HandleFunc("POST /widgets", createWidget)
	mux.HandleFunc("POST /orders", createOrder)
	mux.HandleFunc("POST /gadgets", createGadget)
	mux.HandleFunc("POST /parts", createPart)
	mux.HandleFunc("GET /receipts", receipts)
	mux.HandleFunc("GET /denied", denied)
	mux.HandleFunc("GET /aliased", aliased)
	mux.HandleFunc("GET /defaulted", defaulted)
	mux.HandleFunc("GET /vouchers", vouchers)
	mux.HandleFunc("POST /shipments", createShipment)
	mux.HandleFunc("GET /ledgers", ledgers)
	mux.HandleFunc("GET /betas", betas)
	mux.HandleFunc("GET /badges", badges)
	mux.HandleFunc("GET /tokens", tokens)
	mux.HandleFunc("GET /parcels", parcels)
	mux.HandleFunc("GET /wrappers", wrappers)
	mux.HandleFunc("GET /boxes", boxes)
	mux.HandleFunc("GET /passes", passes)
	mux.HandleFunc("GET /stamps", stamps)
	_ = http.ListenAndServe(":8080", mux)
}
