// Package token reads who a request comes from.
package token

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
)

type User struct{ Name string }
type Service struct{ Keys map[string]*User }

func TokenOf(r *http.Request) string {
	return strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
}
func TokenErr(r *http.Request) (string, error) {
	h := r.Header.Get("Authorization")
	if h == "" {
		return "", errors.New("missing")
	}
	parts := strings.Fields(h)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "bearer") {
		return "", fmt.Errorf("bad header")
	}
	return parts[1], nil
}
func Anywhere(r *http.Request) (string, bool) {
	if c, err := r.Cookie("sid"); err == nil {
		return c.Value, true
	}
	if k := r.Header.Get("X-Key"); k != "" {
		return k, true
	}
	return "", false
}
func (s *Service) Authenticate(r *http.Request) (*User, error) {
	name, pass, ok := r.BasicAuth()
	if !ok {
		return nil, errors.New("no")
	}
	u, found := s.Keys[name+pass]
	if !found {
		return nil, errors.New("no")
	}
	return u, nil
}
func LooseErr(r *http.Request) (string, error) { return r.Header.Get("X-Key"), nil }
func GuestOr(r *http.Request) string {
	if k := r.Header.Get("X-Key"); k != "" {
		return k
	}
	return "guest"
}
func (s *Service) GuestUser(r *http.Request) (*User, error) {
	if r.Header.Get("X-Key") == "" {
		return &User{"guest"}, nil
	}
	return nil, errors.New("no")
}
func FromCtx(r *http.Request) (*User, bool) { u, ok := r.Context().Value("u").(*User); return u, ok }
