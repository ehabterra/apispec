// Package config builds route prefixes from a configured site URL.
package config

import (
	"net/url"
	"strings"
)

const ApiUri = "/api/v1"

type Config struct{ u *url.URL }

func New() *Config { return &Config{} }

// BaseUri returns res, prefixed with the site's base path when one is
// configured.
func (c *Config) BaseUri(res string) string {
	if c.u == nil {
		return res
	}
	return strings.TrimRight(c.u.EscapedPath(), "/") + res
}

// Pick returns one of two different paths: ambiguous.
func (c *Config) Pick(res string) string {
	if c.u == nil {
		return "/a"
	}
	return "/b"
}
