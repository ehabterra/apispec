// Package config builds route prefixes from a configured site URL, the way a
// service deployed under a sub-path does.
package config

import (
	"net/url"
	"strings"
)

type Config struct {
	u      *url.URL
	prefix string
	alts   []string
}

func New() *Config { return &Config{} }

// BaseUri returns res, prefixed with the site's base path when one is
// configured. The base path is deployment configuration, not an API segment.
func (c *Config) BaseUri(res string) string {
	if c.u == nil {
		return res
	}
	return strings.TrimRight(c.u.EscapedPath(), "/") + res
}

// Pick returns one of two different paths: ambiguous, so it must stay honest.
func (c *Config) Pick(res string) string {
	if c.u == nil {
		return "/a"
	}
	return "/b"
}

// Prefix ignores its argument and returns a runtime value.
func (c *Config) Prefix(res string) string {
	return c.prefix
}

// OnlyDyn always prepends a runtime value; no return is the bare parameter.
func (c *Config) OnlyDyn(res string) string {
	return strings.TrimRight(c.u.EscapedPath(), "/") + res
}

// Fixed prepends a constant segment in one branch: the two branches serve
// different paths, so neither may be chosen.
func (c *Config) Fixed(res string) string {
	if c.u == nil {
		return res
	}
	return "/v0" + res
}

// Paren is Fixed with the constant in parentheses: the same constant segment,
// so it must decline the same way.
func (c *Config) Paren(res string) string {
	if c.u == nil {
		return res
	}
	return ("/v0") + res
}

// Escaped hands res to a function that may rewrite it through its address:
// what it returns is then not what the caller passed.
func (c *Config) Escaped(res string) string {
	normalize(&res)
	if c.u == nil {
		return res
	}
	return strings.TrimRight(c.u.EscapedPath(), "/") + res
}

func normalize(p *string) { *p = "/normalized" }

// Seg is a path segment whose pointer method rewrites it in place.
type Seg string

func (s *Seg) Clean() { *s = "/cleaned" }

// Method calls a pointer method on res, which takes res's address implicitly.
func (c *Config) Method(res Seg) string {
	res.Clean()
	if c.u == nil {
		return string(res)
	}
	return strings.TrimRight(c.u.EscapedPath(), "/") + string(res)
}

// Rune converts an integer to the character with that code point: the string
// it returns is not the argument's digits.
func (c *Config) Rune(n int) string {
	if c.u == nil {
		return string(rune(n))
	}
	return strings.TrimRight(c.u.EscapedPath(), "/") + string(rune(n))
}

// Shadow returns a local that shadows res in one branch: the identifier the
// return names there is not the parameter.
func (c *Config) Shadow(res string) string {
	if c.u == nil {
		var res = "/shadowed"
		return res
	}
	return res
}

// Ranged returns a range variable that shadows res.
func (c *Config) Ranged(res string) string {
	for _, res := range c.alts {
		return res
	}
	return res
}
