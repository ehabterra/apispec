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

type First struct {
	A string `json:"a"`
}

type Second struct {
	B string `json:"b"`
}

func aliasKept(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	b, _ := json.Marshal(First{A: "1"})
	c := append(b, '\n')
	b, _ = json.Marshal(Second{B: "2"})
	_, _ = w.Write(c)
	_ = b
}

func aliasChain(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	b, _ := json.Marshal(First{A: "1"})
	c := append(b, '\n')
	b, _ = json.Marshal(Second{B: "2"})
	d := append(c, ' ')
	_, _ = w.Write(d)
	_ = b
}

type HelperDirty struct {
	ID string `json:"id"`
}

func encodeHelperDirty(v any) []byte {
	b, _ := json.Marshal(v)
	line := append(b, '\n')
	line = append(line, 'x')
	return line
}

func writeHelperDirty(w http.ResponseWriter, v any) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(encodeHelperDirty(v))
}

func helperDirty(w http.ResponseWriter, r *http.Request) {
	writeHelperDirty(w, HelperDirty{ID: "1"})
}

type HelperDirtySelf struct {
	ID string `json:"id"`
}

func encodeHelperDirtySelf(v any) []byte {
	b, _ := json.Marshal(v)
	b = append(b, 'x')
	return b
}

func writeHelperDirtySelf(w http.ResponseWriter, v any) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(encodeHelperDirtySelf(v))
}

func helperDirtySelf(w http.ResponseWriter, r *http.Request) {
	writeHelperDirtySelf(w, HelperDirtySelf{ID: "1"})
}

type HelperDirtyBranch struct {
	ID string `json:"id"`
}

func encodeHelperDirtyBranch(v any) []byte {
	b, _ := json.Marshal(v)
	line := append(b, '\n')
	if len(line) > 1 {
		line = append(line, suffix...)
	}
	line = append(line, '\n')
	return line
}

func writeHelperDirtyBranch(w http.ResponseWriter, v any) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(encodeHelperDirtyBranch(v))
}

func helperDirtyBranch(w http.ResponseWriter, r *http.Request) {
	writeHelperDirtyBranch(w, HelperDirtyBranch{ID: "1"})
}

type HelperDirtyLater struct {
	ID string `json:"id"`
}

func encodeHelperDirtyLater(v any) []byte {
	b, _ := json.Marshal(v)
	line := append(b, '\n')
	if len(line) > 1 {
		return line
	}
	line = append(line, 'x')
	return line
}

func writeHelperDirtyLater(w http.ResponseWriter, v any) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(encodeHelperDirtyLater(v))
}

func helperDirtyLater(w http.ResponseWriter, r *http.Request) {
	writeHelperDirtyLater(w, HelperDirtyLater{ID: "1"})
}

type HelperReplaced struct {
	ID string `json:"id"`
}

func encodeHelperReplaced(v any) []byte {
	b, _ := json.Marshal(v)
	line := append(b, '\n')
	line = []byte("plain")
	return line
}

func writeHelperReplaced(w http.ResponseWriter, v any) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(encodeHelperReplaced(v))
}

func helperReplaced(w http.ResponseWriter, r *http.Request) {
	writeHelperReplaced(w, HelperReplaced{ID: "1"})
}

type HelperAlias struct {
	ID string `json:"id"`
}

func encodeHelperAlias(v any) []byte {
	b, _ := json.Marshal(v)
	line := append(b, '\n')
	b = append(b, 'x')
	_ = b
	return line
}

func writeHelperAlias(w http.ResponseWriter, v any) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(encodeHelperAlias(v))
}

func helperAlias(w http.ResponseWriter, r *http.Request) {
	writeHelperAlias(w, HelperAlias{ID: "1"})
}

const newlineByte = '\n'

const typedByte byte = '\n'

const braceByte = '}'

var varByte byte = '\n'

type NamedByte struct {
	ID string `json:"id"`
}

func writeNamedByte(w http.ResponseWriter, v any) {
	w.WriteHeader(http.StatusOK)
	out, _ := json.Marshal(v)
	_, _ = w.Write(append(out, newlineByte))
}

func namedByte(w http.ResponseWriter, r *http.Request) { writeNamedByte(w, NamedByte{ID: "1"}) }

type TypedByte struct {
	ID string `json:"id"`
}

func writeTypedByte(w http.ResponseWriter, v any) {
	w.WriteHeader(http.StatusOK)
	out, _ := json.Marshal(v)
	_, _ = w.Write(append(out, typedByte))
}

func typedByteH(w http.ResponseWriter, r *http.Request) { writeTypedByte(w, TypedByte{ID: "1"}) }

type NamedBrace struct {
	ID string `json:"id"`
}

func writeNamedBrace(w http.ResponseWriter, v any) {
	w.WriteHeader(http.StatusOK)
	out, _ := json.Marshal(v)
	_, _ = w.Write(append(out, braceByte))
}

func namedBrace(w http.ResponseWriter, r *http.Request) { writeNamedBrace(w, NamedBrace{ID: "1"}) }

type VariableByte struct {
	ID string `json:"id"`
}

func writeVariableByte(w http.ResponseWriter, v any) {
	w.WriteHeader(http.StatusOK)
	out, _ := json.Marshal(v)
	_, _ = w.Write(append(out, varByte))
}

func variableByte(w http.ResponseWriter, r *http.Request) {
	writeVariableByte(w, VariableByte{ID: "1"})
}

type HelperFallback struct {
	ID string `json:"id"`
}

// A fallback for a failed marshal: the helper still documents the marshalled type.
func encodeHelperFallback(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		b = []byte("{}")
	}
	return b
}

func writeHelperFallback(w http.ResponseWriter, v any) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(encodeHelperFallback(v))
}

func helperFallback(w http.ResponseWriter, r *http.Request) {
	writeHelperFallback(w, HelperFallback{ID: "1"})
}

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
	mux.HandleFunc("GET /alias-kept", aliasKept)
	mux.HandleFunc("GET /alias-chain", aliasChain)
	mux.HandleFunc("GET /helper-dirty", helperDirty)
	mux.HandleFunc("GET /helper-dirty-self", helperDirtySelf)
	mux.HandleFunc("GET /helper-dirty-branch", helperDirtyBranch)
	mux.HandleFunc("GET /helper-dirty-later", helperDirtyLater)
	mux.HandleFunc("GET /helper-replaced", helperReplaced)
	mux.HandleFunc("GET /helper-alias", helperAlias)
	mux.HandleFunc("GET /named-byte", namedByte)
	mux.HandleFunc("GET /typed-byte", typedByteH)
	mux.HandleFunc("GET /named-brace", namedBrace)
	mux.HandleFunc("GET /variable-byte", variableByte)
	mux.HandleFunc("GET /helper-fallback", helperFallback)
	_ = http.ListenAndServe(":8080", mux)
}
