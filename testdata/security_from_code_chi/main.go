package main

import (
	"context"
	"crypto/hmac"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"

	"github.com/go-chi/chi/v5"
)

const keyHeader = "X-API-Key"

type user struct{ ID, Role string }
type store struct{ disabled bool }

func (s *store) Find(ctx context.Context, tok string) (*user, error) {
	if tok != "good" {
		return nil, errors.New("no")
	}
	return &user{ID: "1"}, nil
}
func (s *store) blocked(tok string) bool { return tok == "bad" }
func valid(tok string) bool              { return tok == "good" }
func deny(w http.ResponseWriter)         { http.Error(w, "no", http.StatusUnauthorized) }
func fail(w http.ResponseWriter, code int, msg string) {
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

type mw = func(http.Handler) http.Handler
type hf = http.HandlerFunc

// Middleware that refuses every request without its credential.
func bearerPrefix(s *store) mw {
	return func(next http.Handler) http.Handler {
		return hf(func(w http.ResponseWriter, r *http.Request) {
			h := r.Header.Get("Authorization")
			if !strings.HasPrefix(h, "Bearer ") {
				fail(w, http.StatusUnauthorized, "no")
				return
			}
			u, err := s.Find(r.Context(), strings.TrimPrefix(h, "Bearer "))
			if err != nil {
				fail(w, 401, "no")
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), keyHeader, u)))
		})
	}
}
func bearerSplit(next http.Handler) http.Handler {
	fn := func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Split(r.Header.Get("Authorization"), " ")
		if len(parts) != 2 || strings.ToLower(parts[0]) != "bearer" || !valid(parts[1]) {
			deny(w)
			return
		}
		next.ServeHTTP(w, r)
	}
	return hf(fn)
}
func bearerCut(next http.Handler) http.Handler {
	return hf(func(w http.ResponseWriter, r *http.Request) {
		tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || subtle.ConstantTimeCompare([]byte(tok), []byte("good")) != 1 {
			deny(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}
func keyConst(next http.Handler) http.Handler {
	return hf(func(w http.ResponseWriter, r *http.Request) {
		if key := r.Header.Get(keyHeader); key == "" || !hmac.Equal([]byte(key), []byte("good")) {
			deny(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}
func keyPositive(next http.Handler) http.Handler {
	return hf(func(w http.ResponseWriter, r *http.Request) {
		if valid(r.Header.Get(keyHeader)) {
			next.ServeHTTP(w, r)
			return
		}
		deny(w)
	})
}
func keyElse(next http.Handler) http.Handler {
	return hf(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(keyHeader) == "good" {
			next.ServeHTTP(w, r)
		} else {
			deny(w)
		}
	})
}
func keyLoop(next http.Handler) http.Handler {
	return hf(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get(keyHeader)
		for _, k := range []string{"good", "other"} {
			if key == k {
				next.ServeHTTP(w, r)
				return
			}
		}
		deny(w)
	})
}
func keyMap(next http.Handler) http.Handler {
	keys := map[string]user{"good": {}}
	return hf(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := keys[r.Header.Get(keyHeader)]; !ok {
			deny(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}
func cookieSwitch(next http.Handler) http.Handler {
	return hf(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie("session")
		switch {
		case errors.Is(err, http.ErrNoCookie):
			deny(w)
			return
		case err != nil:
			deny(w)
			return
		case !valid(c.Value):
			deny(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}
func delegated(next http.Handler) http.Handler { return keyConst(next) }
func headerOrQuery(next http.Handler) http.Handler {
	return hf(func(w http.ResponseWriter, r *http.Request) {
		tok := r.Header.Get("X-Token")
		if tok == "" {
			tok = r.URL.Query().Get("token")
		}
		if !valid(tok) {
			deny(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}
func twoKeys(next http.Handler) http.Handler {
	return hf(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-App") == "" || r.Header.Get("X-Secret") != "good" {
			deny(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Middleware that lets a request without the credential through.
func optional(next http.Handler) http.Handler {
	return hf(func(w http.ResponseWriter, r *http.Request) {
		if tok := r.Header.Get("X-Token"); tok != "" {
			if !valid(tok) {
				deny(w)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
func optionalAnd(next http.Handler) http.Handler {
	return hf(func(w http.ResponseWriter, r *http.Request) {
		tok := r.Header.Get("X-Token")
		if tok != "" && !valid(tok) {
			deny(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}
func guest(next http.Handler) http.Handler {
	return hf(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie("session")
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		if !valid(c.Value) {
			deny(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}
func skipPath(next http.Handler) http.Handler {
	return hf(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/no/") {
			next.ServeHTTP(w, r)
			return
		}
		if r.Header.Get(keyHeader) != "good" {
			deny(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}
func disabled(s *store) mw {
	return func(next http.Handler) http.Handler {
		if s.disabled {
			return next
		}
		return keyConst(next)
	}
}
func disabledInside(s *store) mw {
	return func(next http.Handler) http.Handler {
		return hf(func(w http.ResponseWriter, r *http.Request) {
			if !s.disabled && r.Header.Get(keyHeader) != "good" {
				deny(w)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
func defaulted(next http.Handler) http.Handler {
	return hf(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get(keyHeader)
		if key == "" {
			key = "good"
		}
		if !valid(key) {
			deny(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}
func blockedOnly(s *store) mw {
	return func(next http.Handler) http.Handler {
		return hf(func(w http.ResponseWriter, r *http.Request) {
			if s.blocked(r.Header.Get(keyHeader)) {
				deny(w)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
func tenant(next http.Handler) http.Handler {
	return hf(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Tenant") == "" {
			http.Error(w, "tenant", http.StatusBadRequest)
			return
		}
		next.ServeHTTP(w, r)
	})
}
func logOnly(next http.Handler) http.Handler {
	return hf(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(keyHeader) == "" {
			fmt.Fprintln(os.Stderr, "no key", 401)
		}
		next.ServeHTTP(w, r)
	})
}
func lang(next http.Handler) http.Handler {
	return hf(func(w http.ResponseWriter, r *http.Request) {
		l := "en"
		if c, err := r.Cookie("lang"); err == nil {
			l = c.Value
		}
		if l == "xx" {
			deny(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}
func closureWrite(next http.Handler) http.Handler {
	return hf(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get(keyHeader)
		func() { key = "good" }()
		if key == "" {
			deny(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}
func options(next http.Handler) http.Handler {
	return hf(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			next.ServeHTTP(w, r)
			return
		}
		if r.Header.Get(keyHeader) == "" {
			deny(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}
func paramKey(name string) mw {
	return func(next http.Handler) http.Handler {
		return hf(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get(name) == "" {
				deny(w)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
func echoBack(next http.Handler) http.Handler {
	return hf(func(w http.ResponseWriter, r *http.Request) {
		if w.Header().Get("X-Seen") != "" {
			deny(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func h(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }

// With an argument the program prints what each route answers to a bare request:
// every /yes route has to say 401, and no /no route may.
func main() {
	s := &store{}
	r := chi.NewRouter()
	r.With(bearerPrefix(s)).Get("/yes/bearerPrefix", h)
	r.With(bearerSplit).Get("/yes/bearerSplit", h)
	r.With(bearerCut).Get("/yes/bearerCut", h)
	r.With(keyConst).Get("/yes/keyConst", h)
	r.With(keyPositive).Get("/yes/keyPositive", h)
	r.With(keyElse).Get("/yes/keyElse", h)
	r.With(keyLoop).Get("/yes/keyLoop", h)
	r.With(keyMap).Get("/yes/keyMap", h)
	r.With(cookieSwitch).Get("/yes/cookieSwitch", h)
	r.With(delegated).Get("/yes/delegated", h)
	r.With(headerOrQuery).Get("/yes/headerOrQuery", h)
	r.With(twoKeys).Get("/yes/twoKeys", h)
	r.With(paramKey("X-Named")).Get("/yes/paramKey", h)
	r.Group(func(r chi.Router) {
		r.Use(keyConst, bearerCut)
		r.Get("/yes/stacked", h)
	})
	r.With(optional).Get("/no/optional", h)
	r.With(optionalAnd).Get("/no/optionalAnd", h)
	r.With(guest).Get("/no/guest", h)
	r.With(skipPath).Get("/no/skipPath", h)
	r.With(disabled(&store{true})).Get("/no/disabled", h)
	r.With(disabledInside(&store{true})).Get("/no/disabledInside", h)
	r.With(defaulted).Get("/no/defaulted", h)
	r.With(blockedOnly(s)).Get("/no/blockedOnly", h)
	r.With(tenant).Get("/no/tenant", h)
	r.With(logOnly).Get("/no/logOnly", h)
	r.With(lang).Get("/no/lang", h)
	r.With(closureWrite).Get("/no/closureWrite", h)
	r.With(options).Get("/no/options", h)
	r.With(echoBack).Get("/no/echoBack", h)
	r.With(yTokenOf).Get("/yes/yTokenOf", h)
	r.With(yTokenErr).Get("/yes/yTokenErr", h)
	r.With(yAnywhere).Get("/yes/yAnywhere", h)
	r.With(yMethod).Get("/yes/yMethod", h)
	r.With(yFallback).Get("/yes/yFallback", h)
	r.With(yFallback3).Get("/yes/yFallback3", h)
	r.With(yInlineAny).Get("/yes/yInlineAny", h)
	r.With(nLoose).Get("/no/nLoose", h)
	r.With(nGuest).Get("/no/nGuest", h)
	r.With(nGuestUser).Get("/no/nGuestUser", h)
	r.With(nCtx).Get("/no/nCtx", h)
	r.With(nFallbackConst).Get("/no/nFallbackConst", h)
	r.With(nEitherReq).Get("/no/nEitherReq", h)
	if len(os.Args) > 1 {
		chi.Walk(r, func(m, p string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(m, p, nil))
			fmt.Println(p, w.Code)
			return nil
		})
		return
	}
	http.ListenAndServe(":3000", r)
}
