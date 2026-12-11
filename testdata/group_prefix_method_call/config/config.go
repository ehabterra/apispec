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
