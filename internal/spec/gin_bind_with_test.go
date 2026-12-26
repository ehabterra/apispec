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
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
)

func mkBindingSelector(meta *metadata.Metadata, pkg, name string) *metadata.CallArgument {
	sel := &metadata.CallArgument{Meta: meta}
	sel.SetKind(metadata.KindSelector)
	sel.X = &metadata.CallArgument{Meta: meta}
	sel.X.SetKind(metadata.KindIdent)
	sel.X.SetName("binding")
	sel.Sel = &metadata.CallArgument{Meta: meta}
	sel.Sel.SetKind(metadata.KindIdent)
	sel.Sel.SetName(name)
	sel.Sel.SetPkg(pkg)
	return sel
}

func TestResolveSymbolArgAndMediaTypeBinding(t *testing.T) {
	meta := &metadata.Metadata{StringPool: metadata.NewStringPool()}
	cp := NewContextProvider(meta)

	const ginBindingPkg = "github.com/gin-gonic/gin/binding"

	// Direct selector.
	if pkg, name := resolveSymbolArg(cp, mkBindingSelector(meta, ginBindingPkg, "XML"), nil); pkg != ginBindingPkg || name != "XML" {
		t.Fatalf("direct selector = (%q, %q), want (%q, %q)", pkg, name, ginBindingPkg, "XML")
	}

	// Selector whose package lives on X rather than Sel.
	xPkgSel := &metadata.CallArgument{Meta: meta}
	xPkgSel.SetKind(metadata.KindSelector)
	xPkgSel.X = &metadata.CallArgument{Meta: meta}
	xPkgSel.X.SetKind(metadata.KindIdent)
	xPkgSel.X.SetPkg(ginBindingPkg)
	xPkgSel.Sel = &metadata.CallArgument{Meta: meta}
	xPkgSel.Sel.SetKind(metadata.KindIdent)
	xPkgSel.Sel.SetName("Form")
	if pkg, name := resolveSymbolArg(cp, xPkgSel, nil); pkg != ginBindingPkg || name != "Form" {
		t.Fatalf("X-pkg selector = (%q, %q), want (%q, %q)", pkg, name, ginBindingPkg, "Form")
	}

	// Wrapped in paren/unary.
	paren := &metadata.CallArgument{Meta: meta}
	paren.SetKind(metadata.KindParen)
	paren.X = mkBindingSelector(meta, ginBindingPkg, "TOML")
	if pkg, name := resolveSymbolArg(cp, paren, nil); pkg != ginBindingPkg || name != "TOML" {
		t.Fatalf("paren selector = (%q, %q), want (%q, %q)", pkg, name, ginBindingPkg, "TOML")
	}

	// Bare ident and literal/nil fallbacks.
	ident := &metadata.CallArgument{Meta: meta}
	ident.SetKind(metadata.KindIdent)
	ident.SetPkg(ginBindingPkg)
	ident.SetName("JSON")
	if pkg, name := resolveSymbolArg(cp, ident, nil); pkg != ginBindingPkg || name != "JSON" {
		t.Fatalf("bare ident = (%q, %q), want (%q, %q)", pkg, name, ginBindingPkg, "JSON")
	}
	lit := &metadata.CallArgument{Meta: meta}
	lit.SetKind(metadata.KindLiteral)
	if pkg, name := resolveSymbolArg(cp, lit, nil); pkg != "" || name != "" {
		t.Fatalf("literal = (%q, %q), want empty", pkg, name)
	}
	if pkg, name := resolveSymbolArg(cp, nil, nil); pkg != "" || name != "" {
		t.Fatalf("nil = (%q, %q), want empty", pkg, name)
	}

	// MediaTypeBinding resolution across body, non-body, wrong-pkg, and unknown.
	pat := RequestBodyPattern{
		MediaTypeArgIndex: 1,
		MediaTypeBindings: []MediaTypeBinding{
			{PkgRegex: ginBindingPkgRegex, NameRegex: `^XML$`, ContentType: contentTypeXML},
			{PkgRegex: ginBindingPkgRegex, NameRegex: `^Query$`, NonBody: true},
		},
	}
	edgeWith := func(arg1 *metadata.CallArgument) *metadata.CallGraphEdge {
		return &metadata.CallGraphEdge{Args: []*metadata.CallArgument{ident, arg1}}
	}

	if ct, nonBody, ok := resolveMediaTypeBinding(cp, pat, edgeWith(mkBindingSelector(meta, ginBindingPkg, "XML")), nil); !ok || nonBody || ct != contentTypeXML {
		t.Errorf("XML binding = (%q, %v, %v), want (%q, false, true)", ct, nonBody, ok, contentTypeXML)
	}
	if ct, nonBody, ok := resolveMediaTypeBinding(cp, pat, edgeWith(mkBindingSelector(meta, ginBindingPkg, "Query")), nil); !ok || !nonBody || ct != "" {
		t.Errorf("Query binding = (%q, %v, %v), want (\"\", true, true)", ct, nonBody, ok)
	}
	if _, _, ok := resolveMediaTypeBinding(cp, pat, edgeWith(mkBindingSelector(meta, "example.com/other", "XML")), nil); ok {
		t.Errorf("wrong package should not match MediaTypeBinding")
	}
	if _, _, ok := resolveMediaTypeBinding(cp, pat, edgeWith(mkBindingSelector(meta, ginBindingPkg, "Custom")), nil); ok {
		t.Errorf("unknown binder name should not match MediaTypeBinding")
	}
	if _, _, ok := resolveMediaTypeBinding(cp, pat, &metadata.CallGraphEdge{}, nil); ok {
		t.Errorf("missing arg at MediaTypeArgIndex should not match")
	}
}

func TestPreferRequestInfoAlternates(t *testing.T) {
	jsonReq := &RequestInfo{
		ContentType: contentTypeJSON,
		BodyType:    "app.JSONItem",
		Schema:      &Schema{Ref: "#/components/schemas/app_JSONItem"},
	}
	formReq := &RequestInfo{
		ContentType: contentTypeFormURLEncoded,
		BodyType:    "app.FormItem",
		Schema:      &Schema{Ref: "#/components/schemas/app_FormItem"},
	}
	xmlReq := &RequestInfo{
		ContentType: contentTypeXML,
		BodyType:    "app.XMLItem",
		Schema:      &Schema{Ref: "#/components/schemas/app_XMLItem"},
	}
	genericReq := &RequestInfo{
		ContentType: contentTypeXML,
		BodyType:    "any",
		Schema:      &Schema{Type: "object"},
	}

	// Concrete + concrete with distinct media types keeps both and tracks types.
	merged := preferRequestInfo(jsonReq, formReq)
	if merged.ContentType != contentTypeJSON {
		t.Fatalf("primary ContentType = %q, want %q", merged.ContentType, contentTypeJSON)
	}
	if merged.Alternates[contentTypeFormURLEncoded] != formReq.Schema {
		t.Fatalf("missing form alternate: %+v", merged.Alternates)
	}
	for _, wantType := range []string{"app.JSONItem", "app.FormItem"} {
		if !slices.Contains(merged.OneOfTypes, wantType) {
			t.Errorf("OneOfTypes = %v, missing %q", merged.OneOfTypes, wantType)
		}
	}

	// A later bind replaces the previous type even when XML is secondary.
	replacement := &RequestInfo{ContentType: contentTypeXML, BodyType: "app.Shape", OneOfTypes: []string{"app.Circle", "app.Square"}, Schema: &Schema{Ref: "#/components/schemas/app_Circle"}}
	got := preferRequestInfo(preferRequestInfo(jsonReq, xmlReq), replacement)
	if got.Alternates[contentTypeXML] != replacement.Schema || !slices.Equal(got.OneOfTypes, []string{"app.JSONItem", "app.Circle", "app.Square"}) {
		t.Errorf("unexpected XML alternate or component types: %+v", got)
	}

	// Prefer a concrete schema only among binds of the same media type.
	if got := preferRequestInfo(merged, genericReq); got.Alternates[contentTypeXML] != genericReq.Schema {
		t.Error("lost generic XML alongside JSON and form")
	}
	for _, got := range []*RequestInfo{preferRequestInfo(xmlReq, genericReq), preferRequestInfo(genericReq, xmlReq)} {
		if got.Schema != xmlReq.Schema {
			t.Error("generic XML displaced concrete XML")
		}
	}

	// Third distinct media type composes cleanly.
	three := preferRequestInfo(merged, xmlReq)
	if len(three.Alternates) != 2 || three.Alternates[contentTypeXML] != xmlReq.Schema {
		t.Errorf("three media types alternates = %+v", three.Alternates)
	}

	// Re-visiting the primary media type preserves existing alternates.
	jsonReq2 := &RequestInfo{
		ContentType: contentTypeJSON,
		BodyType:    "app.JSONItemV2",
		Schema:      &Schema{Ref: "#/components/schemas/app_JSONItemV2"},
	}
	updated := preferRequestInfo(three, jsonReq2)
	if updated.Schema != jsonReq2.Schema {
		t.Errorf("primary schema did not update on same-media-type tie")
	}
	if len(updated.Alternates) != 2 || updated.Alternates[contentTypeFormURLEncoded] == nil || updated.Alternates[contentTypeXML] == nil {
		t.Errorf("same-media-type update dropped alternates: %+v", updated.Alternates)
	}
}

func TestGinBindWithMethodScope(t *testing.T) {
	pos := func(line int) codePos { return codePos{file: "handler.go", line: line, col: 1} }
	arms := armScope{scope: handlerScope{file: "handler.go", start: pos(1), end: pos(30)}, ranges: map[string][]lineRange{"POST": {{start: 5, end: 9}}, "PUT": {{start: 15, end: 19}}}}
	post := &RequestInfo{ContentType: contentTypeJSON, Schema: &Schema{Ref: "A"}, EntrySites: []codePos{pos(6)}}
	put := &RequestInfo{ContentType: contentTypeXML, Schema: &Schema{Ref: "B"}, File: "handler.go", Line: 16}
	route := &RouteInfo{Request: preferRequestInfo(post, put), requestReads: []*RequestInfo{post, put}}
	for method, want := range map[string]*RequestInfo{"POST": post, "PUT": put} {
		arms.method = method
		got := routeScopedToArm(route, arms, "").Request
		if got == nil || got.Schema != want.Schema || len(got.Alternates) > 0 {
			t.Errorf("%s body = %+v, want only %s", method, got, want.ContentType)
		}
	}
}

func TestGinBindWithFixedJSON(t *testing.T) {
	for _, name := range []string{"BindJSON", "ShouldBindJSON", "ShouldBindBodyWithJSON"} {
		if !slices.ContainsFunc(ginRequestBodyPatterns(""), func(p RequestBodyPattern) bool {
			return regexMatches(p.CallRegex, name) && p.DefaultContentType == contentTypeJSON
		}) {
			t.Errorf("%s should override the default with JSON", name)
		}
	}
}

func TestGinConfigSecondaryViewKeepsBindWithPatterns(t *testing.T) {
	merged := MergeFrameworkConfigs(DefaultHTTPConfig(), SecondaryView(DefaultGinConfig()))

	foundReq := false
	for _, p := range merged.Framework.RequestBodyPatterns {
		if len(p.MediaTypeBindings) > 0 && p.RecvTypeRegex != "" {
			foundReq = true
		}
	}
	if !foundReq {
		t.Errorf("SecondaryView/MergeFrameworkConfigs dropped gin's explicit-binder RequestBodyPattern")
	}

	foundParam := false
	for _, p := range merged.Framework.ParamPatterns {
		for _, sb := range p.StructBindings {
			if sb.SourcePkgRegex == ginBindingPkgRegex && sb.SourceRegex == `^Query$` {
				foundParam = true
			}
		}
	}
	if !foundParam {
		t.Errorf("SecondaryView/MergeFrameworkConfigs dropped gin's explicit-binder Query ParamPattern")
	}
}
