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

import "testing"

func TestWithoutMajorVersion(t *testing.T) {
	for in, want := range map[string]string{
		"github.com/gofrs/uuid/v5.UUID": "github.com/gofrs/uuid.UUID",
		"example.org/ext/lib/v12.T":     "example.org/ext/lib.T",
		// Not a major-version segment: a package that happens to be named so.
		"a/v1.Items":  "a/v1.Items",
		"a/v0.Items":  "a/v0.Items",
		"a/v2x.Items": "a/v2x.Items",
		"a/vendor.T":  "a/vendor.T",
		"v2.T":        "v2.T",
		"uuid.UUID":   "uuid.UUID",
	} {
		if got := withoutMajorVersion(in); got != want {
			t.Errorf("withoutMajorVersion(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLookupExternalType(t *testing.T) {
	exact := &Schema{Description: "exact"}
	bare := &Schema{Description: "unversioned"}
	cfg := &APISpecConfig{ExternalTypes: []ExternalType{
		{Name: "example.org/lib.T", OpenAPIType: bare},
		{Name: "example.org/lib/v2.T", OpenAPIType: exact},
	}}
	if e := lookupExternalType(cfg, "example.org/lib/v2.T"); e == nil || e.OpenAPIType != exact {
		t.Errorf("an exact entry must beat the unversioned one: %+v", e)
	}
	if e := lookupExternalType(cfg, "example.org/lib/v3.T"); e == nil || e.OpenAPIType != bare {
		t.Errorf("an entry without the version applies to any major version: %+v", e)
	}
	// Never by short name: that is how two modules' types would be confused.
	if e := lookupExternalType(cfg, "other.org/lib/v2.T"); e != nil {
		t.Errorf("another module matched: %+v", e)
	}
	if e := lookupExternalType(cfg, "lib.T"); e != nil {
		t.Errorf("a short name matched an externalTypes entry: %+v", e)
	}
	if !configHasExternalType(cfg, "example.org/lib/v3.T") {
		t.Error("configHasExternalType must agree with the lookup")
	}
}

// The built-in fiber.Map entry has no version, and applies to every major one;
// a user's entry of that name replaces it as before.
func TestLookupExternalType_Fiber(t *testing.T) {
	cfg := DefaultFiberConfig()
	for _, name := range []string{"github.com/gofiber/fiber.Map", "github.com/gofiber/fiber/v2.Map", "github.com/gofiber/fiber/v3.Map"} {
		if e := lookupExternalType(cfg, name); e == nil || e.OpenAPIType.Type != "object" {
			t.Errorf("%s: %+v", name, e)
		}
	}
	mine := &Schema{Type: "object", Description: "mine"}
	cfg.ExternalTypes = []ExternalType{{Name: "github.com/gofiber/fiber.Map", OpenAPIType: mine}}
	if e := lookupExternalType(cfg, "github.com/gofiber/fiber/v2.Map"); e == nil || e.OpenAPIType != mine {
		t.Errorf("a user's entry must apply to /v2: %+v", e)
	}
}

// A user's entry for echo's Map, written without the version, still applies to
// the /v4 type, and an exact entry for it wins.
func TestLookupExternalType_Echo(t *testing.T) {
	bare, exact := &Schema{Description: "bare"}, &Schema{Description: "exact"}
	cfg := &APISpecConfig{ExternalTypes: []ExternalType{{Name: "github.com/labstack/echo.Map", OpenAPIType: bare}}}
	if e := lookupExternalType(cfg, "github.com/labstack/echo/v4.Map"); e == nil || e.OpenAPIType != bare {
		t.Errorf("an echo.Map entry must apply to /v4: %+v", e)
	}
	cfg.ExternalTypes = append(cfg.ExternalTypes, ExternalType{Name: "github.com/labstack/echo/v4.Map", OpenAPIType: exact})
	if e := lookupExternalType(cfg, "github.com/labstack/echo/v4.Map"); e == nil || e.OpenAPIType != exact {
		t.Errorf("the exact entry must win: %+v", e)
	}
}

func TestShortNameMatchesBare_Versioned(t *testing.T) {
	for _, tc := range []struct {
		entry, goType string
		want          bool
	}{
		{"lib.T", "example.org/ext/lib/v2.T", true},
		{"example.org/ext/lib.T", "example.org/ext/lib/v2.T", true},
		{"uuid.UUID", "github.com/gofrs/uuid/v5.UUID", true},
		{"v2.T", "example.org/ext/lib/v2.T", true}, // today's short form
		{"v1.Items", "a/v1.Items", true},
		{"lib.T", "example.org/ext/other/v2.T", false},
		// A path that carries its version names one package.
		{"example.org/aaa/v2.T", "other.net/bbb/v2.T", false},
		{"lib.T", "[]example.org/ext/lib/v2.T", false},
	} {
		if got := shortNameMatchesBare(tc.entry, tc.goType); got != tc.want {
			t.Errorf("shortNameMatchesBare(%q, %q) = %v, want %v", tc.entry, tc.goType, got, tc.want)
		}
	}
}

// An externalTypes entry for another uuid must not defer the registry for a
// /v5 type no entry supplies: the lookup says no, so it must too.
func TestConfigHasExternalType_NotWiderThanLookup(t *testing.T) {
	for _, name := range []string{"github.com/google/uuid.UUID", "uuid.UUID"} {
		cfg := &APISpecConfig{ExternalTypes: []ExternalType{{Name: name, OpenAPIType: &Schema{Type: "object"}}}}
		if configHasExternalType(cfg, "github.com/gofrs/uuid/v5.UUID") {
			t.Errorf("entry %q claims a gofrs v5 type the lookup would not give it", name)
		}
		s, _, ok := resolveExternalType("github.com/gofrs/uuid/v5.UUID", cfg, nil, map[string]*Schema{}, map[string]bool{})
		if !ok || s == nil || s.Type != "string" || s.Format != "uuid" {
			t.Errorf("entry %q: gofrs v5 resolves to %+v ok=%v, want string/uuid", name, s, ok)
		}
	}
}

// A full versioned path in typeMapping is exact: it does not reach another
// module's type of the same short name, and the exact entry still wins.
func TestLookupConfigSchema_FullVersionedPathIsExact(t *testing.T) {
	aaa := &Schema{Description: "aaa"}
	cfg := &APISpecConfig{TypeMapping: []TypeMapping{{GoType: "example.org/aaa/v2.T", OpenAPIType: aaa}}}
	if got := lookupConfigSchema(cfg, "example.org/aaa/v2.T"); got != aaa {
		t.Errorf("exact entry lost: %+v", got)
	}
	if got := lookupConfigSchema(cfg, "other.net/bbb/v2.T"); got != nil {
		t.Errorf("another module's type matched: %+v", got)
	}
}

func TestMajorVersionFallbackKeepsArgumentPackages(t *testing.T) {
	entry := &Schema{Type: "string"}
	cfg := &APISpecConfig{ExternalTypes: []ExternalType{{Name: "example.org/crud.Box[example.org/wire.Event]", OpenAPIType: entry}}}

	for _, name := range []string{
		"example.org/crud.Box[example.org/wire.Event]",
		"example.org/crud/v2.Box[example.org/wire.Event]",
	} {
		if e := lookupExternalType(cfg, name); e == nil || e.OpenAPIType != entry {
			t.Errorf("%s: want the entry, got %+v", name, e)
		}
	}
	for _, name := range []string{
		"example.org/crud.Box[example.org/wire/v2.Event]",
		"*example.org/crud.Box[example.org/wire/v2.Event]",
	} {
		if e := lookupExternalType(cfg, name); e != nil {
			t.Errorf("%s: an entry for wire.Event must not apply, got %+v", name, e)
		}
	}
}
