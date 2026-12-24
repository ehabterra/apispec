// Package main changes a map or an array of middleware in place after it is
// written, and ranges over it into Use: replaced, aliased, copied into, handed
// to a call. Each case goes both ways, a guard replaced by a logger (GL, open)
// and a logger replaced by a guard (LG, guarded), each with an open sibling.
// A map or an array is read as first written only if nothing changes it; where
// one may have changed, it is reported, never documented as guarded (#996).
package main

import (
	"maps"
	"net/http"

	"auth-stored-mw-chi/auth"

	"github.com/go-chi/chi/v5"
)

type T = func(http.Handler) http.Handler

func h(w http.ResponseWriter, r *http.Request) {}

func setM(l map[string]T, v T) { l["a"] = v }
func setA(l *[1]T, v T)        { l[0] = v }
func setS(l []T, v T)          { l[0] = v }

var _ = maps.Copy[map[string]T, map[string]T]

type NM map[string]T
type NA [1]T
type AM = map[string]T

func (m NM) Set(v T)  { m["a"] = v }
func (a *NA) Set(v T) { a[0] = v }
func setAM(l AM, v T) { l["a"] = v }

func map_index_GL(r chi.Router) {
	l := map[string]T{"a": auth.Bearer()}
	l["a"] = auth.Log()
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @map-index-GL
		}
		g.Get("/map-index-GL", h)
	})
	r.Get("/map-index-GL-sib", h)
}

func map_index_LG(r chi.Router) {
	l := map[string]T{"a": auth.Log()}
	l["a"] = auth.Bearer()
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @map-index-LG
		}
		g.Get("/map-index-LG", h)
	})
	r.Get("/map-index-LG-sib", h)
}

func map_redo_GL(r chi.Router) {
	l := map[string]T{"a": auth.Bearer()}
	delete(l, "a")
	l["b"] = auth.Log()
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @map-redo-GL
		}
		g.Get("/map-redo-GL", h)
	})
	r.Get("/map-redo-GL-sib", h)
}

func map_redo_LG(r chi.Router) {
	l := map[string]T{"a": auth.Log()}
	delete(l, "a")
	l["b"] = auth.Bearer()
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @map-redo-LG
		}
		g.Get("/map-redo-LG", h)
	})
	r.Get("/map-redo-LG-sib", h)
}

func map_alias_GL(r chi.Router) {
	l := map[string]T{"a": auth.Bearer()}
	a := l
	a["a"] = auth.Log()
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @map-alias-GL
		}
		g.Get("/map-alias-GL", h)
	})
	r.Get("/map-alias-GL-sib", h)
}

func map_alias_LG(r chi.Router) {
	l := map[string]T{"a": auth.Log()}
	a := l
	a["a"] = auth.Bearer()
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @map-alias-LG
		}
		g.Get("/map-alias-LG", h)
	})
	r.Get("/map-alias-LG-sib", h)
}

func map_copy_GL(r chi.Router) {
	l := map[string]T{"a": auth.Bearer()}
	maps.Copy(l, map[string]T{"a": auth.Log()})
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @map-copy-GL
		}
		g.Get("/map-copy-GL", h)
	})
	r.Get("/map-copy-GL-sib", h)
}

func map_copy_LG(r chi.Router) {
	l := map[string]T{"a": auth.Log()}
	maps.Copy(l, map[string]T{"a": auth.Bearer()})
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @map-copy-LG
		}
		g.Get("/map-copy-LG", h)
	})
	r.Get("/map-copy-LG-sib", h)
}

func map_helper_GL(r chi.Router) {
	l := map[string]T{"a": auth.Bearer()}
	setM(l, auth.Log())
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @map-helper-GL
		}
		g.Get("/map-helper-GL", h)
	})
	r.Get("/map-helper-GL-sib", h)
}

func map_helper_LG(r chi.Router) {
	l := map[string]T{"a": auth.Log()}
	setM(l, auth.Bearer())
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @map-helper-LG
		}
		g.Get("/map-helper-LG", h)
	})
	r.Get("/map-helper-LG-sib", h)
}

func map_reassign_GL(r chi.Router) {
	l := map[string]T{"a": auth.Bearer()}
	l = map[string]T{"a": auth.Log()}
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @map-reassign-GL
		}
		g.Get("/map-reassign-GL", h)
	})
	r.Get("/map-reassign-GL-sib", h)
}

func map_reassign_LG(r chi.Router) {
	l := map[string]T{"a": auth.Log()}
	l = map[string]T{"a": auth.Bearer()}
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @map-reassign-LG
		}
		g.Get("/map-reassign-LG", h)
	})
	r.Get("/map-reassign-LG-sib", h)
}

func arr_index_GL(r chi.Router) {
	l := [1]T{auth.Bearer()}
	l[0] = auth.Log()
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @arr-index-GL
		}
		g.Get("/arr-index-GL", h)
	})
	r.Get("/arr-index-GL-sib", h)
}

func arr_index_LG(r chi.Router) {
	l := [1]T{auth.Log()}
	l[0] = auth.Bearer()
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @arr-index-LG
		}
		g.Get("/arr-index-LG", h)
	})
	r.Get("/arr-index-LG-sib", h)
}

func arr_reassign_GL(r chi.Router) {
	l := [1]T{auth.Bearer()}
	l = [1]T{auth.Log()}
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @arr-reassign-GL
		}
		g.Get("/arr-reassign-GL", h)
	})
	r.Get("/arr-reassign-GL-sib", h)
}

func arr_reassign_LG(r chi.Router) {
	l := [1]T{auth.Log()}
	l = [1]T{auth.Bearer()}
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @arr-reassign-LG
		}
		g.Get("/arr-reassign-LG", h)
	})
	r.Get("/arr-reassign-LG-sib", h)
}

func arr_alias_GL(r chi.Router) {
	l := [1]T{auth.Bearer()}
	p := &l
	p[0] = auth.Log()
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @arr-alias-GL
		}
		g.Get("/arr-alias-GL", h)
	})
	r.Get("/arr-alias-GL-sib", h)
}

func arr_alias_LG(r chi.Router) {
	l := [1]T{auth.Log()}
	p := &l
	p[0] = auth.Bearer()
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @arr-alias-LG
		}
		g.Get("/arr-alias-LG", h)
	})
	r.Get("/arr-alias-LG-sib", h)
}

func arr_copy_GL(r chi.Router) {
	l := [1]T{auth.Bearer()}
	copy(l[:], []T{auth.Log()})
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @arr-copy-GL
		}
		g.Get("/arr-copy-GL", h)
	})
	r.Get("/arr-copy-GL-sib", h)
}

func arr_copy_LG(r chi.Router) {
	l := [1]T{auth.Log()}
	copy(l[:], []T{auth.Bearer()})
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @arr-copy-LG
		}
		g.Get("/arr-copy-LG", h)
	})
	r.Get("/arr-copy-LG-sib", h)
}

func arr_helper_GL(r chi.Router) {
	l := [1]T{auth.Bearer()}
	setA(&l, auth.Log())
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @arr-helper-GL
		}
		g.Get("/arr-helper-GL", h)
	})
	r.Get("/arr-helper-GL-sib", h)
}

func arr_helper_LG(r chi.Router) {
	l := [1]T{auth.Log()}
	setA(&l, auth.Bearer())
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @arr-helper-LG
		}
		g.Get("/arr-helper-LG", h)
	})
	r.Get("/arr-helper-LG-sib", h)
}

func arr_part_GL(r chi.Router) {
	l := [1]T{auth.Bearer()}
	s := l[:]
	s[0] = auth.Log()
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @arr-part-GL
		}
		g.Get("/arr-part-GL", h)
	})
	r.Get("/arr-part-GL-sib", h)
}

func arr_part_LG(r chi.Router) {
	l := [1]T{auth.Log()}
	s := l[:]
	s[0] = auth.Bearer()
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @arr-part-LG
		}
		g.Get("/arr-part-LG", h)
	})
	r.Get("/arr-part-LG-sib", h)
}

func arr_filled_GL(r chi.Router) {
	var l [2]T
	l[0] = auth.Log()
	m := l[0]
	r.Group(func(g chi.Router) {
		g.Use(m) // @arr-filled-GL
		g.Get("/arr-filled-GL", h)
	})
	r.Get("/arr-filled-GL-sib", h)
}

func arr_filled_LG(r chi.Router) {
	var l [2]T
	l[0] = auth.Bearer()
	m := l[0]
	r.Group(func(g chi.Router) {
		g.Use(m) // @arr-filled-LG
		g.Get("/arr-filled-LG", h)
	})
	r.Get("/arr-filled-LG-sib", h)
}

func nmap_index_GL(r chi.Router) {
	l := NM{"a": auth.Bearer()}
	l["a"] = auth.Log()
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @nmap-index-GL
		}
		g.Get("/nmap-index-GL", h)
	})
	r.Get("/nmap-index-GL-sib", h)
}

func nmap_index_LG(r chi.Router) {
	l := NM{"a": auth.Log()}
	l["a"] = auth.Bearer()
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @nmap-index-LG
		}
		g.Get("/nmap-index-LG", h)
	})
	r.Get("/nmap-index-LG-sib", h)
}

func nmap_method_GL(r chi.Router) {
	l := NM{"a": auth.Bearer()}
	l.Set(auth.Log())
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @nmap-method-GL
		}
		g.Get("/nmap-method-GL", h)
	})
	r.Get("/nmap-method-GL-sib", h)
}

func nmap_method_LG(r chi.Router) {
	l := NM{"a": auth.Log()}
	l.Set(auth.Bearer())
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @nmap-method-LG
		}
		g.Get("/nmap-method-LG", h)
	})
	r.Get("/nmap-method-LG-sib", h)
}

func narr_index_GL(r chi.Router) {
	l := NA{auth.Bearer()}
	l[0] = auth.Log()
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @narr-index-GL
		}
		g.Get("/narr-index-GL", h)
	})
	r.Get("/narr-index-GL-sib", h)
}

func narr_index_LG(r chi.Router) {
	l := NA{auth.Log()}
	l[0] = auth.Bearer()
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @narr-index-LG
		}
		g.Get("/narr-index-LG", h)
	})
	r.Get("/narr-index-LG-sib", h)
}

func narr_method_GL(r chi.Router) {
	l := NA{auth.Bearer()}
	l.Set(auth.Log())
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @narr-method-GL
		}
		g.Get("/narr-method-GL", h)
	})
	r.Get("/narr-method-GL-sib", h)
}

func narr_method_LG(r chi.Router) {
	l := NA{auth.Log()}
	l.Set(auth.Bearer())
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @narr-method-LG
		}
		g.Get("/narr-method-LG", h)
	})
	r.Get("/narr-method-LG-sib", h)
}

func alias_index_GL(r chi.Router) {
	l := AM{"a": auth.Bearer()}
	l["a"] = auth.Log()
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @alias-index-GL
		}
		g.Get("/alias-index-GL", h)
	})
	r.Get("/alias-index-GL-sib", h)
}

func alias_index_LG(r chi.Router) {
	l := AM{"a": auth.Log()}
	l["a"] = auth.Bearer()
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @alias-index-LG
		}
		g.Get("/alias-index-LG", h)
	})
	r.Get("/alias-index-LG-sib", h)
}

func alias_method_GL(r chi.Router) {
	l := AM{"a": auth.Bearer()}
	setAM(l, auth.Log())
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @alias-method-GL
		}
		g.Get("/alias-method-GL", h)
	})
	r.Get("/alias-method-GL-sib", h)
}

func alias_method_LG(r chi.Router) {
	l := AM{"a": auth.Log()}
	setAM(l, auth.Bearer())
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @alias-method-LG
		}
		g.Get("/alias-method-LG", h)
	})
	r.Get("/alias-method-LG-sib", h)
}

func arr_filled_range_GL(r chi.Router) {
	var l [2]T
	l[0] = auth.Log()
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @arr-filled-range-GL
		}
		g.Get("/arr-filled-range-GL", h)
	})
	r.Get("/arr-filled-range-GL-sib", h)
}

func arr_filled_range_LG(r chi.Router) {
	var l [2]T
	l[0] = auth.Bearer()
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @arr-filled-range-LG
		}
		g.Get("/arr-filled-range-LG", h)
	})
	r.Get("/arr-filled-range-LG-sib", h)
}

func param_GL(r chi.Router, mws ...T) {
	mws = []T{auth.Log()}
	r.Group(func(g chi.Router) {
		m := mws[0]
		g.Use(m) // @param-GL
		g.Get("/param-GL", h)
	})
	r.Get("/param-GL-sib", h)
}

func param_LG(r chi.Router, mws ...T) {
	mws = []T{auth.Bearer()}
	r.Group(func(g chi.Router) {
		m := mws[0]
		g.Use(m) // @param-LG
		g.Get("/param-LG", h)
	})
	r.Get("/param-LG-sib", h)
}

func main() {
	r := chi.NewRouter()
	map_index_GL(r)
	map_index_LG(r)
	map_redo_GL(r)
	map_redo_LG(r)
	map_alias_GL(r)
	map_alias_LG(r)
	map_copy_GL(r)
	map_copy_LG(r)
	map_helper_GL(r)
	map_helper_LG(r)
	map_reassign_GL(r)
	map_reassign_LG(r)
	arr_index_GL(r)
	arr_index_LG(r)
	arr_reassign_GL(r)
	arr_reassign_LG(r)
	arr_alias_GL(r)
	arr_alias_LG(r)
	arr_copy_GL(r)
	arr_copy_LG(r)
	arr_helper_GL(r)
	arr_helper_LG(r)
	arr_part_GL(r)
	arr_part_LG(r)
	arr_filled_GL(r)
	arr_filled_LG(r)
	nmap_index_GL(r)
	nmap_index_LG(r)
	nmap_method_GL(r)
	nmap_method_LG(r)
	narr_index_GL(r)
	narr_index_LG(r)
	narr_method_GL(r)
	narr_method_LG(r)
	alias_index_GL(r)
	alias_index_LG(r)
	alias_method_GL(r)
	alias_method_LG(r)
	arr_filled_range_GL(r)
	arr_filled_range_LG(r)
	param_GL(r, auth.Log())
	param_LG(r, auth.Log())
	_ = http.ListenAndServe(":8080", r)
}
