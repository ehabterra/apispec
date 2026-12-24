// Package main changes a map or an array of middleware in place after it is
// written, and ranges over it into Use: replaced, aliased, copied into, handed
// to a call. Each case goes both ways, a guard replaced by a logger (GL, open)
// and a logger replaced by a guard (LG, guarded), each with an open sibling.
// A map or an array is read as first written only if nothing changes it; where
// one may have changed, it is reported, never documented as guarded (#996).
package main

import (
	"maps"

	"auth-stored-mw-gin/auth"

	"github.com/gin-gonic/gin"
)

type T = gin.HandlerFunc

func h(c *gin.Context) { c.String(200, "ok") }

func setM(l map[string]T, v T) { l["a"] = v }
func setA(l *[1]T, v T)        { l[0] = v }
func setS(l []T, v T)          { l[0] = v }

var _ = maps.Copy[map[string]T, map[string]T]

func map_index_GL(r *gin.Engine) {
	l := map[string]T{"a": auth.Bearer()}
	l["a"] = auth.Log()
	g := r.Group("/map-index-GL")
	for _, m := range l {
		g.Use(m) // @map-index-GL
	}
	g.GET("/x", h)
	r.GET("/map-index-GL-sib", h)
}

func map_index_LG(r *gin.Engine) {
	l := map[string]T{"a": auth.Log()}
	l["a"] = auth.Bearer()
	g := r.Group("/map-index-LG")
	for _, m := range l {
		g.Use(m) // @map-index-LG
	}
	g.GET("/x", h)
	r.GET("/map-index-LG-sib", h)
}

func map_redo_GL(r *gin.Engine) {
	l := map[string]T{"a": auth.Bearer()}
	delete(l, "a")
	l["b"] = auth.Log()
	g := r.Group("/map-redo-GL")
	for _, m := range l {
		g.Use(m) // @map-redo-GL
	}
	g.GET("/x", h)
	r.GET("/map-redo-GL-sib", h)
}

func map_redo_LG(r *gin.Engine) {
	l := map[string]T{"a": auth.Log()}
	delete(l, "a")
	l["b"] = auth.Bearer()
	g := r.Group("/map-redo-LG")
	for _, m := range l {
		g.Use(m) // @map-redo-LG
	}
	g.GET("/x", h)
	r.GET("/map-redo-LG-sib", h)
}

func map_alias_GL(r *gin.Engine) {
	l := map[string]T{"a": auth.Bearer()}
	a := l
	a["a"] = auth.Log()
	g := r.Group("/map-alias-GL")
	for _, m := range l {
		g.Use(m) // @map-alias-GL
	}
	g.GET("/x", h)
	r.GET("/map-alias-GL-sib", h)
}

func map_alias_LG(r *gin.Engine) {
	l := map[string]T{"a": auth.Log()}
	a := l
	a["a"] = auth.Bearer()
	g := r.Group("/map-alias-LG")
	for _, m := range l {
		g.Use(m) // @map-alias-LG
	}
	g.GET("/x", h)
	r.GET("/map-alias-LG-sib", h)
}

func map_copy_GL(r *gin.Engine) {
	l := map[string]T{"a": auth.Bearer()}
	maps.Copy(l, map[string]T{"a": auth.Log()})
	g := r.Group("/map-copy-GL")
	for _, m := range l {
		g.Use(m) // @map-copy-GL
	}
	g.GET("/x", h)
	r.GET("/map-copy-GL-sib", h)
}

func map_copy_LG(r *gin.Engine) {
	l := map[string]T{"a": auth.Log()}
	maps.Copy(l, map[string]T{"a": auth.Bearer()})
	g := r.Group("/map-copy-LG")
	for _, m := range l {
		g.Use(m) // @map-copy-LG
	}
	g.GET("/x", h)
	r.GET("/map-copy-LG-sib", h)
}

func map_helper_GL(r *gin.Engine) {
	l := map[string]T{"a": auth.Bearer()}
	setM(l, auth.Log())
	g := r.Group("/map-helper-GL")
	for _, m := range l {
		g.Use(m) // @map-helper-GL
	}
	g.GET("/x", h)
	r.GET("/map-helper-GL-sib", h)
}

func map_helper_LG(r *gin.Engine) {
	l := map[string]T{"a": auth.Log()}
	setM(l, auth.Bearer())
	g := r.Group("/map-helper-LG")
	for _, m := range l {
		g.Use(m) // @map-helper-LG
	}
	g.GET("/x", h)
	r.GET("/map-helper-LG-sib", h)
}

func map_reassign_GL(r *gin.Engine) {
	l := map[string]T{"a": auth.Bearer()}
	l = map[string]T{"a": auth.Log()}
	g := r.Group("/map-reassign-GL")
	for _, m := range l {
		g.Use(m) // @map-reassign-GL
	}
	g.GET("/x", h)
	r.GET("/map-reassign-GL-sib", h)
}

func map_reassign_LG(r *gin.Engine) {
	l := map[string]T{"a": auth.Log()}
	l = map[string]T{"a": auth.Bearer()}
	g := r.Group("/map-reassign-LG")
	for _, m := range l {
		g.Use(m) // @map-reassign-LG
	}
	g.GET("/x", h)
	r.GET("/map-reassign-LG-sib", h)
}

func arr_index_GL(r *gin.Engine) {
	l := [1]T{auth.Bearer()}
	l[0] = auth.Log()
	g := r.Group("/arr-index-GL")
	for _, m := range l {
		g.Use(m) // @arr-index-GL
	}
	g.GET("/x", h)
	r.GET("/arr-index-GL-sib", h)
}

func arr_index_LG(r *gin.Engine) {
	l := [1]T{auth.Log()}
	l[0] = auth.Bearer()
	g := r.Group("/arr-index-LG")
	for _, m := range l {
		g.Use(m) // @arr-index-LG
	}
	g.GET("/x", h)
	r.GET("/arr-index-LG-sib", h)
}

func arr_reassign_GL(r *gin.Engine) {
	l := [1]T{auth.Bearer()}
	l = [1]T{auth.Log()}
	g := r.Group("/arr-reassign-GL")
	for _, m := range l {
		g.Use(m) // @arr-reassign-GL
	}
	g.GET("/x", h)
	r.GET("/arr-reassign-GL-sib", h)
}

func arr_reassign_LG(r *gin.Engine) {
	l := [1]T{auth.Log()}
	l = [1]T{auth.Bearer()}
	g := r.Group("/arr-reassign-LG")
	for _, m := range l {
		g.Use(m) // @arr-reassign-LG
	}
	g.GET("/x", h)
	r.GET("/arr-reassign-LG-sib", h)
}

func arr_alias_GL(r *gin.Engine) {
	l := [1]T{auth.Bearer()}
	p := &l
	p[0] = auth.Log()
	g := r.Group("/arr-alias-GL")
	for _, m := range l {
		g.Use(m) // @arr-alias-GL
	}
	g.GET("/x", h)
	r.GET("/arr-alias-GL-sib", h)
}

func arr_alias_LG(r *gin.Engine) {
	l := [1]T{auth.Log()}
	p := &l
	p[0] = auth.Bearer()
	g := r.Group("/arr-alias-LG")
	for _, m := range l {
		g.Use(m) // @arr-alias-LG
	}
	g.GET("/x", h)
	r.GET("/arr-alias-LG-sib", h)
}

func arr_copy_GL(r *gin.Engine) {
	l := [1]T{auth.Bearer()}
	copy(l[:], []T{auth.Log()})
	g := r.Group("/arr-copy-GL")
	for _, m := range l {
		g.Use(m) // @arr-copy-GL
	}
	g.GET("/x", h)
	r.GET("/arr-copy-GL-sib", h)
}

func arr_copy_LG(r *gin.Engine) {
	l := [1]T{auth.Log()}
	copy(l[:], []T{auth.Bearer()})
	g := r.Group("/arr-copy-LG")
	for _, m := range l {
		g.Use(m) // @arr-copy-LG
	}
	g.GET("/x", h)
	r.GET("/arr-copy-LG-sib", h)
}

func arr_helper_GL(r *gin.Engine) {
	l := [1]T{auth.Bearer()}
	setA(&l, auth.Log())
	g := r.Group("/arr-helper-GL")
	for _, m := range l {
		g.Use(m) // @arr-helper-GL
	}
	g.GET("/x", h)
	r.GET("/arr-helper-GL-sib", h)
}

func arr_helper_LG(r *gin.Engine) {
	l := [1]T{auth.Log()}
	setA(&l, auth.Bearer())
	g := r.Group("/arr-helper-LG")
	for _, m := range l {
		g.Use(m) // @arr-helper-LG
	}
	g.GET("/x", h)
	r.GET("/arr-helper-LG-sib", h)
}

func arr_part_GL(r *gin.Engine) {
	l := [1]T{auth.Bearer()}
	s := l[:]
	s[0] = auth.Log()
	g := r.Group("/arr-part-GL")
	for _, m := range l {
		g.Use(m) // @arr-part-GL
	}
	g.GET("/x", h)
	r.GET("/arr-part-GL-sib", h)
}

func arr_part_LG(r *gin.Engine) {
	l := [1]T{auth.Log()}
	s := l[:]
	s[0] = auth.Bearer()
	g := r.Group("/arr-part-LG")
	for _, m := range l {
		g.Use(m) // @arr-part-LG
	}
	g.GET("/x", h)
	r.GET("/arr-part-LG-sib", h)
}

func arr_filled_GL(r *gin.Engine) {
	var l [2]T
	l[0] = auth.Log()
	m := l[0]
	g := r.Group("/arr-filled-GL")
	g.Use(m) // @arr-filled-GL
	g.GET("/x", h)
	r.GET("/arr-filled-GL-sib", h)
}

func arr_filled_LG(r *gin.Engine) {
	var l [2]T
	l[0] = auth.Bearer()
	m := l[0]
	g := r.Group("/arr-filled-LG")
	g.Use(m) // @arr-filled-LG
	g.GET("/x", h)
	r.GET("/arr-filled-LG-sib", h)
}

func arr_filled_range_GL(r *gin.Engine) {
	var l [2]T
	l[0] = auth.Log()
	g := r.Group("/arr-filled-range-GL")
	for _, m := range l {
		g.Use(m) // @arr-filled-range-GL
	}
	g.GET("/x", h)
	r.GET("/arr-filled-range-GL-sib", h)
}

func arr_filled_range_LG(r *gin.Engine) {
	var l [2]T
	l[0] = auth.Bearer()
	g := r.Group("/arr-filled-range-LG")
	for _, m := range l {
		g.Use(m) // @arr-filled-range-LG
	}
	g.GET("/x", h)
	r.GET("/arr-filled-range-LG-sib", h)
}

func param_GL(r *gin.Engine, mws ...T) {
	mws = []T{auth.Log()}
	g := r.Group("/param-GL")
	m := mws[0]
	g.Use(m) // @param-GL
	g.GET("/x", h)
	r.GET("/param-GL-sib", h)
}

func param_LG(r *gin.Engine, mws ...T) {
	mws = []T{auth.Bearer()}
	g := r.Group("/param-LG")
	m := mws[0]
	g.Use(m) // @param-LG
	g.GET("/x", h)
	r.GET("/param-LG-sib", h)
}

func main() {
	r := gin.New()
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
	arr_filled_range_GL(r)
	arr_filled_range_LG(r)
	param_GL(r, auth.Log())
	param_LG(r, auth.Log())
	_ = r.Run()
}
