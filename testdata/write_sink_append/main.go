package main

import (
	"encoding/json"
	"net/http"
)

const newline = "\n"

var suffix = []byte("tail")

type Byte struct {
	ID string `json:"id"`
}

func writeByte(w http.ResponseWriter, v any) {
	w.WriteHeader(http.StatusOK)
	out, _ := json.Marshal(v)
	_, _ = w.Write(append(out, '\n'))
}

func byteHandler(w http.ResponseWriter, r *http.Request) { writeByte(w, Byte{ID: "1"}) }

type StringSpread struct {
	ID string `json:"id"`
}

func writeStringSpread(w http.ResponseWriter, v any) {
	w.WriteHeader(http.StatusOK)
	out, _ := json.Marshal(v)
	_, _ = w.Write(append(out, "\n"...))
}

func stringSpread(w http.ResponseWriter, r *http.Request) {
	writeStringSpread(w, StringSpread{ID: "1"})
}

type ConvertedSpread struct {
	ID string `json:"id"`
}

func writeConvertedSpread(w http.ResponseWriter, v any) {
	w.WriteHeader(http.StatusOK)
	out, _ := json.Marshal(v)
	_, _ = w.Write(append(out, []byte("\r\n")...))
}

func convertedSpread(w http.ResponseWriter, r *http.Request) {
	writeConvertedSpread(w, ConvertedSpread{ID: "1"})
}

type Several struct {
	ID string `json:"id"`
}

func writeSeveral(w http.ResponseWriter, v any) {
	w.WriteHeader(http.StatusOK)
	out, _ := json.Marshal(v)
	_, _ = w.Write(append(out, ' ', '\t', '\r', '\n'))
}

func several(w http.ResponseWriter, r *http.Request) { writeSeveral(w, Several{ID: "1"}) }

type Constant struct {
	ID string `json:"id"`
}

func writeConstant(w http.ResponseWriter, v any) {
	w.WriteHeader(http.StatusOK)
	out, _ := json.Marshal(v)
	_, _ = w.Write(append(out, newline...))
}

func constant(w http.ResponseWriter, r *http.Request) { writeConstant(w, Constant{ID: "1"}) }

type Nested struct {
	ID string `json:"id"`
}

func writeNested(w http.ResponseWriter, v any) {
	w.WriteHeader(http.StatusOK)
	out, _ := json.Marshal(v)
	_, _ = w.Write(append(append(out, ' '), '\n'))
}

func nested(w http.ResponseWriter, r *http.Request) { writeNested(w, Nested{ID: "1"}) }

type Assigned struct {
	ID string `json:"id"`
}

func writeAssigned(w http.ResponseWriter, v any) {
	w.WriteHeader(http.StatusOK)
	out, _ := json.Marshal(v)
	line := append(out, '\n')
	_, _ = w.Write(line)
}

func assigned(w http.ResponseWriter, r *http.Request) { writeAssigned(w, Assigned{ID: "1"}) }

type Reassigned struct {
	ID string `json:"id"`
}

func writeReassigned(w http.ResponseWriter, v any) {
	w.WriteHeader(http.StatusOK)
	out, _ := json.Marshal(v)
	out = append(out, '\n')
	_, _ = w.Write(out)
}

func reassigned(w http.ResponseWriter, r *http.Request) { writeReassigned(w, Reassigned{ID: "1"}) }

type Returned struct {
	ID string `json:"id"`
}

func writeReturned(w http.ResponseWriter, v any) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(encodeReturned(v))
}

func returned(w http.ResponseWriter, r *http.Request) { writeReturned(w, Returned{ID: "1"}) }

type ReturnedVar struct {
	ID string `json:"id"`
}

func writeReturnedVar(w http.ResponseWriter, v any) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(encodeReturnedVar(v))
}

func returnedVar(w http.ResponseWriter, r *http.Request) { writeReturnedVar(w, ReturnedVar{ID: "1"}) }

type AppendedCall struct {
	ID string `json:"id"`
}

func writeAppendedCall(w http.ResponseWriter, v any) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(append(encodeCall(v), '\n'))
}

func appendedCall(w http.ResponseWriter, r *http.Request) {
	writeAppendedCall(w, AppendedCall{ID: "1"})
}

type OtherBytes struct {
	ID string `json:"id"`
}

func writeOtherBytes(w http.ResponseWriter, v any) {
	w.WriteHeader(http.StatusOK)
	out, _ := json.Marshal(v)
	_, _ = w.Write(append(out, suffix...))
}

func otherBytes(w http.ResponseWriter, r *http.Request) { writeOtherBytes(w, OtherBytes{ID: "1"}) }

type OtherLiteral struct {
	ID string `json:"id"`
}

func writeOtherLiteral(w http.ResponseWriter, v any) {
	w.WriteHeader(http.StatusOK)
	out, _ := json.Marshal(v)
	_, _ = w.Write(append(out, '}'))
}

func otherLiteral(w http.ResponseWriter, r *http.Request) {
	writeOtherLiteral(w, OtherLiteral{ID: "1"})
}

type Mixed struct {
	ID string `json:"id"`
}

func writeMixed(w http.ResponseWriter, v any) {
	w.WriteHeader(http.StatusOK)
	out, _ := json.Marshal(v)
	_, _ = w.Write(append(out, '\n', 'x'))
}

func mixed(w http.ResponseWriter, r *http.Request) { writeMixed(w, Mixed{ID: "1"}) }

type OtherReassigned struct {
	ID string `json:"id"`
}

func writeOtherReassigned(w http.ResponseWriter, v any) {
	w.WriteHeader(http.StatusOK)
	out, _ := json.Marshal(v)
	out = append(out, suffix...)
	out = append(out, '\n')
	_, _ = w.Write(out)
}

func otherReassigned(w http.ResponseWriter, r *http.Request) {
	writeOtherReassigned(w, OtherReassigned{ID: "1"})
}

type Prefixed struct {
	ID string `json:"id"`
}

func writePrefixed(w http.ResponseWriter, v any) {
	w.WriteHeader(http.StatusOK)
	out, _ := json.Marshal(v)
	_, _ = w.Write(append(suffix, out...))
}

func prefixed(w http.ResponseWriter, r *http.Request) { writePrefixed(w, Prefixed{ID: "1"}) }

func encodeReturned(v any) []byte {
	out, _ := json.Marshal(v)
	return append(out, '\n')
}

func encodeReturnedVar(v any) []byte {
	out, _ := json.Marshal(v)
	out = append(out, '\n')
	return out
}

func encodeCall(v any) []byte {
	out, _ := json.Marshal(v)
	return out
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /byte", byteHandler)
	mux.HandleFunc("GET /string-spread", stringSpread)
	mux.HandleFunc("GET /converted-spread", convertedSpread)
	mux.HandleFunc("GET /several", several)
	mux.HandleFunc("GET /constant", constant)
	mux.HandleFunc("GET /nested", nested)
	mux.HandleFunc("GET /assigned", assigned)
	mux.HandleFunc("GET /reassigned", reassigned)
	mux.HandleFunc("GET /returned", returned)
	mux.HandleFunc("GET /returned-var", returnedVar)
	mux.HandleFunc("GET /appended-call", appendedCall)
	mux.HandleFunc("GET /other-bytes", otherBytes)
	mux.HandleFunc("GET /other-literal", otherLiteral)
	mux.HandleFunc("GET /mixed", mixed)
	mux.HandleFunc("GET /other-reassigned", otherReassigned)
	mux.HandleFunc("GET /prefixed", prefixed)
	_ = http.ListenAndServe(":8080", mux)
}
