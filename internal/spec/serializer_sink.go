// Copyright 2026 Ehab Terra
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package spec

import (
	"slices"
	"sort"
	"strings"

	"github.com/ehabterra/apispec/internal/metadata"
)

// isSerializerCall reports whether this matched call is a configured
// serializer — a call that takes a value and returns bytes, handed no
// destination at all.
//
// Recognised POSITIVELY, by the ResponseContext.BodyTransforms table the sink
// side already uses to trace bytes back to their payload, rather than by the
// absence of a destination field on the pattern. The absence proves nothing:
// net/http's own `^Write$` reads its body from an argument and names no
// destination field either — its writer is simply the receiver — so excluding
// by shape classified the sink itself as a serializer and dropped the response
// it was carrying. A receiver is not reliably recoverable for an interface
// method call, so there is nothing to exclude it by.
//
// Naming the serializers has the same virtue it has on the sink side: the table
// is config, so a project that serializes some other way says so once, and the
// rule stays declarative.
func (r *ResponsePatternMatcherImpl) isSerializerCall(edge *metadata.CallGraphEdge) bool {
	if !r.pattern.TypeFromArg || r.pattern.DestFromReceiver || r.pattern.DestFromAnyArg {
		return false
	}
	if edge == nil || r.destResolver == nil || !r.destResolver.Enabled() {
		return false
	}
	_, ok := r.matchBodyTransform(
		r.contextProvider.GetString(edge.Callee.Name),
		r.contextProvider.GetString(edge.Callee.Pkg),
	)
	return ok
}

// resultReachesWriter reports whether the bytes a serializer returned are
// written to the response writer, within the function the call is written in.
//
// This is the forward question, and it is the only one that separates the two
// shapes a bare `^Marshal$` pattern matches:
//
//	b, _ := json.Marshal(v)                       // ← identical here
//	w.Write(b)                                    // the response
//
//	b, _ := json.Marshal(payload)                 // ← and here
//	http.NewRequest(m, u, bytes.NewReader(b))     // an OUTBOUND request body
//
// Backwards, both are "bytes that came from Marshal". The shipped default never
// had to ask: it anchors on the write sink and traces back through
// ResponseContext.BodyTransforms, so a marshal no sink reaches is simply never
// found (issue #195). A pattern the USER writes gets none of that, and on one
// real service that difference documented a mail provider's payload struct,
// an ERP credential struct and context.Context as responses of the operations
// that happened to reach them (issue #519).
//
// Scoped to the enclosing function and order-insensitive, for the reasons
// bufferReachesWriter sets out: a value handed to another function is that
// function's business, and a `w.Write(b)` textually above the marshal is still
// the same bytes reaching the same writer.
func (r *ResponsePatternMatcherImpl) resultReachesWriter(edge *metadata.CallGraphEdge) bool {
	if edge == nil || r.destResolver == nil || !r.destResolver.Enabled() {
		// No writer types configured: the gate is off, as everywhere else.
		return true
	}
	meta := r.destResolver.metadata()
	if meta == nil {
		return true
	}

	// The variables this call's result was assigned to. An assignment records
	// the callee it came from, which is how the sink side already recognises a
	// transform (unwrapWriteSink).
	names := r.resultVarNames(edge)
	if len(names) == 0 {
		// Not assigned to anything this function names — inlined into another
		// call, or discarded. Nothing to follow, and nothing claimed.
		return false
	}

	for _, sibling := range meta.Callers[edge.Caller.BaseID()] {
		if sibling == nil || sibling == edge {
			continue
		}
		if !callNamesAnyVar(sibling, names) {
			continue
		}
		// The bytes go INTO this call. Whether that call is the wire is the
		// same question the destination gate answers one level out, so it is
		// asked in the same words: the receiver it is called on, or any
		// argument that could be the writer.
		if recv := receiverIdent(meta, sibling); recv != nil &&
			r.destResolver.reachesWriter(recv, sibling, make(map[string]bool, 4)) {
			return true
		}
		for _, arg := range sibling.Args {
			// Provenance only. AnyArgReachesWriter treats an unresolved
			// argument as possibly-the-writer, which is right for a catch-all
			// that must not guess the other way — here it would keep every
			// serializer, since the bytes themselves never resolve to a writer.
			if r.destResolver.reachesWriter(arg, sibling, make(map[string]bool, 4)) {
				return true
			}
		}
	}
	return false
}

// resultVarNames returns the variables the call's result was assigned to in the
// function it is written in, sorted so map iteration cannot reach the answer
// (golden rule #1).
func (r *ResponsePatternMatcherImpl) resultVarNames(edge *metadata.CallGraphEdge) []string {
	calleeName := r.contextProvider.GetString(edge.Callee.Name)
	if calleeName == "" {
		return nil
	}
	calleePkg := r.contextProvider.GetString(edge.Callee.Pkg)

	seen := make(map[string]struct{}, 2)
	var names []string
	collect := func(am map[string][]metadata.Assignment) {
		for name, assigns := range am {
			for _, a := range assigns {
				if a.CalleeFunc != calleeName {
					continue
				}
				// An empty recorded package matches anything: the assignment
				// names the function it came from, and a same-package call
				// records no qualifier.
				if a.CalleePkg != "" && calleePkg != "" && a.CalleePkg != calleePkg {
					continue
				}
				if _, dup := seen[name]; !dup {
					seen[name] = struct{}{}
					names = append(names, name)
				}
				break
			}
		}
	}

	collect(edge.AssignmentMap)
	if impl, ok := r.contextProvider.(*ContextProviderImpl); ok {
		pkg := r.contextProvider.GetString(edge.Caller.Pkg)
		fnName := r.contextProvider.GetString(edge.Caller.Name)
		if fn := findFunctionByName(impl.meta, pkg, fnName); fn != nil {
			collect(fn.AssignmentMap)
		}
		// The enclosing scope may be a METHOD, which lives in Type.Methods
		// rather than the file's function table.
		if recv := r.contextProvider.GetString(edge.Caller.RecvType); recv != "" {
			collect(methodAssignmentsOf(impl.meta, pkg, recv, fnName))
		}
	}
	sort.Strings(names)
	return names
}

// methodAssignmentsOf returns a method's whole AssignmentMap. methodAssignmentMap
// answers for one variable; the forward trace does not know the name yet.
func methodAssignmentsOf(meta *metadata.Metadata, pkg, recv, name string) map[string][]metadata.Assignment {
	if meta == nil || name == "" {
		return nil
	}
	for _, fileName := range meta.SortedFileNames(pkg) {
		for _, t := range meta.SortedTypes(pkg, fileName) {
			for i := range t.Methods {
				m := &t.Methods[i]
				if meta.StringPool.GetString(m.Name) != name {
					continue
				}
				if recv != "" && meta.StringPool.GetString(m.Receiver) != recv {
					continue
				}
				return m.AssignmentMap
			}
		}
	}
	return nil
}

// callNamesAnyVar reports whether any of the call's arguments is one of the
// named variables.
func callNamesAnyVar(call *metadata.CallGraphEdge, names []string) bool {
	for _, arg := range call.Args {
		for _, name := range identsIn(arg, wrapperExprDepth) {
			for _, want := range names {
				if name == want {
					return true
				}
			}
		}
	}
	return false
}

// receiverIdent returns the receiver a method call was made on, as an ident, so
// the writer resolver can trace it the way it traces an argument.
func receiverIdent(meta *metadata.Metadata, call *metadata.CallGraphEdge) *metadata.CallArgument {
	if call.ChainParent != nil && len(call.ChainParent.Args) > 0 {
		return call.ChainParent.Args[0]
	}
	if call.CalleeVarName == "" || meta == nil {
		return nil
	}
	arg := metadata.NewCallArgument(meta)
	arg.SetKind(metadata.KindIdent)
	arg.SetName(call.CalleeVarName)
	return arg
}

// contentTypeHeaderWrite reports whether this call declares the response media
// type, and returns the type it names.
//
// A header write is not the signal; the header it NAMES is. `Content-Type` is
// compared case-insensitively because Go canonicalises header keys and a
// handler may write any spelling.
//
// Read through ConstantValue, not as a bare literal: real handlers name their
// media type with a CONSTANT — `w.Header().Set("Content-Type", contentTypeCSV)`
// — or with another package's (`echo.MIMETextPlain`, `mimeCSV`). Accepting only
// an inline string meant the shape this feature exists for was missed on any
// project that keeps its media types in one place, which is most of them.
//
// A value that is not a constant still yields nothing rather than a guess: the
// media type is then decided at runtime, and an operation documented with the
// wrong content type is worse than one documented with none (golden rule #7).
func (r *ResponsePatternMatcherImpl) contentTypeHeaderWrite(edge *metadata.CallGraphEdge) (string, bool) {
	if edge == nil {
		return "", false
	}
	name := r.contextProvider.GetString(edge.Callee.Name)
	pkg := r.contextProvider.GetString(edge.Callee.Pkg)
	recv := r.contextProvider.GetString(edge.Callee.RecvType)

	for _, w := range r.cfg.Framework.ResponseContext.ContentTypeWrites {
		header, valueArg, ok := r.headerWriteArgs(edge, w, name, pkg, recv)
		if !ok || !strings.EqualFold(header, contentTypeHeader) {
			continue
		}
		value, ok := r.contextProvider.ConstantValue(valueArg)
		if !ok || value == "" {
			continue
		}
		if w.ExtensionValue {
			if value, ok = mediaTypeOfExtension(value); !ok {
				continue
			}
		}
		return value, true
	}
	return "", false
}

// unknownContentTypeWrite reports whether the call sets Content-Type to a value
// the analysis cannot turn into a media type: decided at runtime, or an
// extension the fixed table lacks. The handler DID declare one, so a text
// helper's text/plain fallback does not apply; which one it is stays unsaid
// rather than guessed (golden rule #7).
//
// A name/value write (byName) counts only when its name is the constant
// Content-Type, and only when every other declaration on the route is on a
// branch that returns without reaching it. A
// constant empty value declares nothing there, nor as the only argument of a
// setter that always names Content-Type (ContentTypeWrite.ValueOnly).
func (r *ResponsePatternMatcherImpl) unknownContentTypeWrite(edge *metadata.CallGraphEdge) (unknown, byName bool) {
	if edge == nil {
		return false, false
	}
	name := r.contextProvider.GetString(edge.Callee.Name)
	pkg := r.contextProvider.GetString(edge.Callee.Pkg)
	recv := r.contextProvider.GetString(edge.Callee.RecvType)
	// Decides on the first matching entry that names Content-Type, so the
	// regexes of those entries must stay disjoint or a later one is shadowed.
	for _, w := range r.cfg.Framework.ResponseContext.ContentTypeWrites {
		header, valueArg, ok := r.headerWriteArgs(edge, w, name, pkg, recv)
		if !ok || !strings.EqualFold(header, contentTypeHeader) {
			continue
		}
		value, ok := r.contextProvider.ConstantValue(valueArg)
		if !w.ValueOnly && !w.ExtensionValue {
			return !ok && !isParameterOf(edge.Caller, valueArg), true
		}
		if ok && value == "" && len(edge.Args) == 1 {
			// An empty value clears the header, which leaves nothing declared:
			// the body's own configured default applies.
			return false, false
		}
		if ok && value != "" && w.ExtensionValue {
			_, ok = mediaTypeOfExtension(value)
		}
		return !ok || value == "", false
	}
	return false, false
}

func isParameterOf(frame metadata.Call, value *metadata.CallArgument) bool {
	if value.GetKind() != metadata.KindIdent {
		return false
	}
	var params []*metadata.CallArgument
	if fn, m := frameDecl(frame); fn != nil {
		params = fn.Signature.Args
	} else if m != nil {
		params = m.Signature.Args
	}
	return slices.ContainsFunc(params, func(p *metadata.CallArgument) bool { return p.GetName() == value.GetName() })
}

// contentTypeHeader is the one header a header write DECLARES the media type
// through. OpenAPI ignores a response header of that name, so it is never
// documented as one (see responseHeaderWrite).
const contentTypeHeader = "Content-Type"

// headerWriteArgs reports whether the call is the configured header write w,
// with the constant header NAME it sets and the argument holding its value.
// A name decided at runtime is no header anything can document.
func (r *ResponsePatternMatcherImpl) headerWriteArgs(edge *metadata.CallGraphEdge, w ContentTypeWrite, name, pkg, recv string) (string, *metadata.CallArgument, bool) {
	if !matchesCall(CredentialAccessor{
		CallRegex:     w.CallRegex,
		RecvTypeRegex: w.RecvTypeRegex,
	}, name, pkg, recv) {
		return "", nil, false
	}
	if w.ValueOnly || w.ExtensionValue {
		// The call is the declaration: no name argument to read, and never a
		// response header, since the header it sets is Content-Type.
		if w.ValueArgIndex < 0 || w.ValueArgIndex >= len(edge.Args) {
			return "", nil, false
		}
		return contentTypeHeader, edge.Args[w.ValueArgIndex], true
	}
	if w.NameArgIndex < 0 || w.NameArgIndex >= len(edge.Args) ||
		w.ValueArgIndex < 0 || w.ValueArgIndex >= len(edge.Args) {
		return "", nil, false
	}
	header, ok := r.contextProvider.ConstantValue(edge.Args[w.NameArgIndex])
	if !ok || header == "" {
		return "", nil, false
	}
	return header, edge.Args[w.ValueArgIndex], true
}

// responseHeaderWrite reads the response header a configured header write sets
// — `w.Header().Set("Location", …)`, gin's `c.Header(k, v)`, fiber's
// `c.Set(k, v)` — through the same calls a Content-Type declaration is read
// from (issue #363). One vocabulary rather than a second setter list: every
// call that can declare the media type sets any other header just the same.
//
// ok is false for anything that is not a documentable response header: a call
// no write names, a header name decided at runtime, Content-Type itself (a
// media type, which OpenAPI ignores under `headers`), and a header map that
// is provably not the response's — an outbound request's, or a map nothing
// sends (HeaderWriteDetached, issue #543). Like a Content-Type declaration,
// a write whose provenance is unknown counts as the response's.
//
// Provenance is the costly question, and it is left to pairing: a shared
// responder's header arrives once per route it serves, and pairing asks only
// of a write that would change some response (see ResponseHeaderWrite.detached).
//
// The value is read only as an example, and only when it is a constant.
func (r *ResponsePatternMatcherImpl) responseHeaderWrite(node TrackerNodeInterface) (*ResponseInfo, bool) {
	edge := node.GetEdge()
	if edge == nil || r.destResolver == nil || !r.destResolver.Enabled() {
		return nil, false
	}
	name := r.contextProvider.GetString(edge.Callee.Name)
	pkg := r.contextProvider.GetString(edge.Callee.Pkg)
	recv := r.contextProvider.GetString(edge.Callee.RecvType)
	for _, w := range r.cfg.Framework.ResponseContext.ContentTypeWrites {
		header, valueArg, ok := r.headerWriteArgs(edge, w, name, pkg, recv)
		if !ok || strings.EqualFold(header, contentTypeHeader) {
			continue
		}
		h := &ResponseHeaderWrite{Name: header}
		h.detached = func() bool { return r.destResolver.HeaderWriteDetached(node) }
		if value, ok := r.contextProvider.ConstantValue(valueArg); ok {
			h.Example = value
		}
		return &ResponseInfo{StatusCode: -1, HeaderWrite: h}, true
	}
	return nil, false
}

// serializerCovers reports whether a declared media type is one the configured
// serializers already describe — application/json, application/xml, and
// whatever else a response pattern names.
//
// For those, an unresolved body is unresolved, NOT bytes. Synthesising an
// opaque `{type: string, format: binary}` there actively misdescribes a JSON
// document as a binary blob, which is worse than saying nothing: a generated
// client stops parsing it. The opaque body exists for STREAMS — text/csv,
// application/pdf, application/octet-stream — where bytes is the truth.
//
// Compared on the media type alone, so `application/json; charset=utf-8`
// matches `application/json`: the charset is not a different format.
func (r *ResponsePatternMatcherImpl) serializerCovers(mediaType string) bool {
	if baseMediaType(mediaType) == "" {
		return false
	}
	if sameMediaType(mediaType, r.cfg.Defaults.ResponseContentType) {
		return true
	}
	for _, p := range r.cfg.Framework.ResponsePatterns {
		// A pattern that declares a media type AND reads a body type is a
		// serializer: it describes what it writes. One that carries no body
		// type (this pattern itself, a status-only write) describes nothing,
		// so it does not cover anything.
		if p.TypeFromArg && p.DefaultContentType != "" && sameMediaType(p.DefaultContentType, mediaType) {
			return true
		}
	}
	return false
}

// baseMediaType is a Content-Type without its parameters, lower-cased:
// `application/json; charset=utf-8` is `application/json`.
func baseMediaType(ct string) string {
	if i := strings.IndexByte(ct, ';'); i >= 0 {
		ct = ct[:i]
	}
	return strings.ToLower(strings.TrimSpace(ct))
}

// sameMediaType compares two Content-Types on the media type alone.
func sameMediaType(a, b string) bool {
	return baseMediaType(a) != "" && baseMediaType(a) == baseMediaType(b)
}

// isJSONMediaType reports whether a Content-Type names a JSON document:
// application/json or a structured-syntax `+json` type (RFC 6839) such as
// application/problem+json.
func isJSONMediaType(ct string) bool {
	b := baseMediaType(ct)
	return b == contentTypeJSON || strings.HasSuffix(b, "+json")
}
