// Fixture: registration helpers that build the handler chain in a slice of
// their own and spread it into the registrar (issue #868). gin's endpoint is
// the chain's LAST element, whichever parameter the expression mentions first:
//
//	func (r *router) single(p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
//		hs := append(ms, h)
//		r.e.POST(p, hs...)
//	}
//
// Methods and plain functions are read by different code, so every shape is
// here as both.
package main

import (
	"net/http"
	"os"
	"slices"

	"github.com/gin-gonic/gin"

	"append-chain-handler-gin/kit"
)

type In struct {
	Name string `json:"name"`
}

type Item struct {
	ID int `json:"id"`
}

// create makes an item.
func create(c *gin.Context) {
	var in In
	_ = c.ShouldBindJSON(&in)
	c.JSON(http.StatusOK, Item{})
}

// auth is the middleware.
func auth(c *gin.Context) { c.Next() }

// guard turns a caller without a key away.
func guard(c *gin.Context) {
	if c.GetHeader("X-Key") == "" {
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}
	c.Next()
}

// last ends a chain in its caller's stead.
func last(c *gin.Context) { c.Status(http.StatusNoContent) }

type router struct {
	e  *gin.Engine
	ms []gin.HandlerFunc
}

// The caller's handler goes last.

func (r *router) single(p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	hs := append(ms, h)
	r.e.POST(p, hs...)
}

// fieldHeld prepends the router's stored chain before the caller's (issue #882).
func (r *router) fieldHeld(p string, ms ...gin.HandlerFunc) {
	hs := append(r.ms, ms...)
	r.e.POST(p, hs...)
}

func (r *router) both(p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	hs := append(ms, h)
	r.e.POST(p, hs...)
	r.e.PUT(p, hs...)
}

func (r *router) inline(p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	r.e.POST(p, append(ms, h)...)
}

func (r *router) inlineBoth(p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	r.e.POST(p, append(ms, h)...)
	r.e.PUT(p, append(ms, h)...)
}

func (r *router) declared(p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	var hs = append(ms, h)
	r.e.POST(p, hs...)
}

func (r *router) behindAuth(p string, h gin.HandlerFunc) {
	hs := append([]gin.HandlerFunc{auth}, h)
	r.e.POST(p, hs...)
}

func (r *router) literal(p string, h gin.HandlerFunc) {
	hs := gin.HandlersChain{auth, h}
	r.e.POST(p, hs...)
}

func (r *router) steps(p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	hs := []gin.HandlerFunc{auth}
	hs = append(hs, ms...)
	hs = append(hs, h)
	r.e.POST(p, hs...)
}

// optional adds a middleware on one path only; both paths end with h.
func (r *router) optional(p string, h gin.HandlerFunc, guarded bool) {
	var hs []gin.HandlerFunc
	if guarded {
		hs = append(hs, auth)
	}
	hs = append(hs, h)
	if os.Getenv("TRACE") != "" {
		hs = append([]gin.HandlerFunc{auth}, hs...)
	}
	r.e.POST(p, hs...)
}

// guarded writes the whole chain again on one path; h still ends it.
func (r *router) guarded(p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	hs := []gin.HandlerFunc{h}
	if len(ms) > 0 {
		hs = append(ms, h)
	}
	r.e.POST(p, hs...)
}

// eitherWay leaves no path without a chain, though it declares an empty one.
func (r *router) eitherWay(p string, h gin.HandlerFunc, b bool) {
	var hs []gin.HandlerFunc
	if b {
		hs = []gin.HandlerFunc{auth, h}
	} else {
		hs = []gin.HandlerFunc{h}
	}
	r.e.POST(p, hs...)
	r.e.PUT(p, hs...)
}

// pinged ends with another package's function on both paths.
func (r *router) pinged(p string, b bool) {
	hs := []gin.HandlerFunc{kit.Ping}
	if b {
		hs = []gin.HandlerFunc{auth, kit.Ping}
	}
	r.e.POST(p, hs...)
}

func (r *router) self(p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	ms = append(ms, h)
	r.e.POST(p, ms...)
}

// grown registers the chain before it goes on growing.
func (r *router) grown(p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	hs := append(ms, h)
	r.e.POST(p, hs...)
	hs = append(hs, last)
	r.e.PUT(p, hs...)
}

// The caller's chain goes last.

func (r *router) chain(p string, ms ...gin.HandlerFunc) {
	hs := append([]gin.HandlerFunc{auth}, ms...)
	r.e.POST(p, hs...)
}

func (r *router) chainBoth(p string, ms ...gin.HandlerFunc) {
	hs := append([]gin.HandlerFunc{auth}, ms...)
	r.e.POST(p, hs...)
	r.e.PUT(p, hs...)
}

// onward hands its chain to chainBoth as a slice, one frame further out.
func (r *router) onward(p string, ms ...gin.HandlerFunc) {
	hs := append([]gin.HandlerFunc{auth}, ms...)
	r.chainBoth(p, hs...)
}

// adapted converts the chain one handler at a time.
func (r *router) adapted(p string, ms ...gin.HandlerFunc) {
	hs := make([]gin.HandlerFunc, 0, len(ms))
	for _, m := range ms {
		hs = append(hs, logged(m))
	}
	r.e.POST(p, hs...)
}

func logged(h gin.HandlerFunc) gin.HandlerFunc { return func(c *gin.Context) { h(c) } }

// Something else goes last, or nothing says what does.

// over ends with a handler of its own.
func (r *router) over(p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	hs := append(ms, h)
	hs = append(hs, last)
	r.e.POST(p, hs...)
}

// first ends with the caller's last middleware, and with h when there is none.
func (r *router) first(p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	hs := append([]gin.HandlerFunc{h}, ms...)
	r.e.POST(p, hs...)
}

// firstApart is first with the path between the two.
func (r *router) firstApart(h gin.HandlerFunc, p string, ms ...gin.HandlerFunc) {
	hs := append([]gin.HandlerFunc{h}, ms...)
	r.e.POST(p, hs...)
}

// branch ends with one handler or the other.
func (r *router) branch(p string, h, g gin.HandlerFunc, b bool) {
	hs := []gin.HandlerFunc{h}
	if b {
		hs = []gin.HandlerFunc{g}
	}
	r.e.POST(p, hs...)
}

// replaced registers another chain on one path.
func (r *router) replaced(p string, ms ...gin.HandlerFunc) {
	hs := ms
	if len(hs) == 0 {
		hs = []gin.HandlerFunc{auth}
	}
	r.e.POST(p, hs...)
}

var chains = map[string][]gin.HandlerFunc{}

func (r *router) mapped(p string, h gin.HandlerFunc) {
	chains[p] = append(chains[p], h)
	hs := chains[p]
	r.e.POST(p, hs...)
}

func (r *router) called(p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	hs := slices.Concat(ms, []gin.HandlerFunc{h})
	r.e.POST(p, hs...)
}

func (r *router) patched(p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	hs := append(ms, h)
	hs[len(hs)-1] = last
	r.e.POST(p, hs...)
}

// ordered hands a chain with a handler of its own in it to a function.
func (r *router) ordered(p string, ms ...gin.HandlerFunc) {
	n := 3
	gs := make([]gin.HandlerFunc, 4)
	gs[0] = last
	for i := range ms {
		gs[i] = ms[i]
	}
	hs := trimmed(gs, n)
	r.e.POST(p, hs...)
}

func trimmed(hs []gin.HandlerFunc, n int) []gin.HandlerFunc { return hs[:n] }

// rewritten overwrites h between the two chains that name it.
func (r *router) rewritten(p string, h gin.HandlerFunc, b bool) {
	hs := []gin.HandlerFunc{h}
	h = last
	if b {
		hs = []gin.HandlerFunc{auth, h}
	}
	r.e.POST(p, hs...)
}

// overwritten puts its own handler in h before the chain takes it.
func (r *router) overwritten(p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	h = last
	hs := append(ms, h)
	r.e.POST(p, hs...)
}

// aliased replaces the handler through another name for the same slice.
func (r *router) aliased(p string, h gin.HandlerFunc) {
	hs := []gin.HandlerFunc{h}
	tail := hs[len(hs)-1:]
	tail[0] = last
	r.e.POST(p, hs...)
}

// shifted drops the caller's first middleware: h ends the chain of a caller
// that passes just one.
func (r *router) shifted(p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	r.e.POST(p, append([]gin.HandlerFunc{h}, ms[1:]...)...)
}

// handedOn passes a chain of one to a function that leaves the first out.
func (r *router) handedOn(p string, h gin.HandlerFunc) {
	r.shifted(p, last, []gin.HandlerFunc{h}...)
}

// capped registers only the first handler on one path.
func (r *router) capped(p string, ms ...gin.HandlerFunc) {
	hs := ms
	if os.Getenv("FIRST") != "" {
		hs = ms[:1]
	}
	r.e.POST(p, hs...)
}

// counted registers as many handlers as the caller passes, and none of them.
func (r *router) counted(p string, ms ...gin.HandlerFunc) {
	hs := make([]gin.HandlerFunc, len(ms))
	for i := range ms {
		hs[i] = func(c *gin.Context) { last(c) }
	}
	r.e.POST(p, hs...)
}

// closed wraps each of the caller's in a literal of its own.
func (r *router) closed(p string, ms ...gin.HandlerFunc) {
	hs := make([]gin.HandlerFunc, len(ms))
	for i, m := range ms {
		hs[i] = func(c *gin.Context) { m(c) }
	}
	r.e.POST(p, hs...)
}

// shadowed calls an append that is not the builtin.
func (r *router) shadowed(p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	append := func(hs []gin.HandlerFunc, h gin.HandlerFunc) []gin.HandlerFunc { return hs }
	hs := append(ms, h)
	r.e.POST(p, hs...)
}

// listed takes a slice, not a variadic chain: what it ends with is what the
// caller passes for it.
func (r *router) listed(p string, hs []gin.HandlerFunc) {
	r.e.POST(p, hs...)
}

// A chain cut from something the reader cannot follow: which handler it ends
// with is not known, and the path is documented all the same.

func (r *router) array(p string, h gin.HandlerFunc) {
	hs := [2]gin.HandlerFunc{auth, h}
	r.e.POST(p, hs[:]...)
}

func (r *router) front(p string, ms ...gin.HandlerFunc) {
	r.e.POST(p, ms[:1]...)
}

func (r *router) rest(p string, ms ...gin.HandlerFunc) {
	r.e.POST(p, ms[1:]...)
}

func (r *router) passedArray(p string, hs [2]gin.HandlerFunc) {
	r.e.POST(p, hs[:]...)
}

func (r *router) passedPointer(p string, hs *[2]gin.HandlerFunc) {
	r.e.POST(p, hs[:]...)
}

// passedSlice cuts all of what its caller passes, which is followed.
func (r *router) passedSlice(p string, hs []gin.HandlerFunc) {
	r.e.POST(p, hs[:]...)
}

func (r *router) grouped(p string, ms ...gin.HandlerFunc) {
	r.e.POST(p, (ms[:1])...)
}

func (r *router) pointed(p string, ms ...gin.HandlerFunc) {
	hs := &ms
	r.e.POST(p, *hs...)
}

// through passes its middleware on as a slice, which is empty for a caller that
// lists none.
func (r *router) through(p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	r.first(p, h, ms...)
}

// led cuts the first of its own handlers off; the caller's all stay.
func (r *router) led(p string, ms ...gin.HandlerFunc) {
	hs := append([]gin.HandlerFunc{last, auth}, ms...)[1:]
	r.e.POST(p, hs...)
}

// reused writes h over the handler hs has, and drops the result.
func (r *router) reused(p string, h gin.HandlerFunc) {
	hs := []gin.HandlerFunc{auth}
	_ = append(hs[:0], h)
	r.e.POST(p, hs...)
}

// underneath replaces the handler of hs in the slice hs was made from.
func (r *router) underneath(p string, h gin.HandlerFunc) {
	all := []gin.HandlerFunc{auth}
	hs := append(all[:0], h)
	all[0] = last
	r.e.POST(p, hs...)
}

// extended replaces the handler in the room hs and base share.
func (r *router) extended(p string, h gin.HandlerFunc) {
	base := make([]gin.HandlerFunc, 0, 1)
	hs := append(base, h)
	base[:1][0] = last
	r.e.POST(p, hs...)
}

// pastEnd writes behind the end of ms, where hs may have put h.
func (r *router) pastEnd(p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	hs := append(ms, h)
	ms[:cap(ms)][cap(ms)-1] = last
	r.e.POST(p, hs...)
}

// afterwards replaces the handler between two registrations.
func (r *router) afterwards(p string, h gin.HandlerFunc) {
	hs := []gin.HandlerFunc{h}
	r.e.POST(p, hs...)
	hs[0] = last
	r.e.PUT(p, hs...)
}

// otherwise replaces the handler only where it is not registered.
func (r *router) otherwise(p string, h gin.HandlerFunc, b bool) {
	hs := []gin.HandlerFunc{h}
	if b {
		hs[0] = last
	} else {
		r.e.POST(p, hs...)
	}
}

// pointedAt replaces the handler through its address.
func (r *router) pointedAt(p string, h gin.HandlerFunc) {
	end := h
	at := &end
	*at = last
	hs := []gin.HandlerFunc{auth, end}
	r.e.POST(p, hs...)
}

// swapped takes what a call that can fail makes of h.
func (r *router) swapped(p string, h gin.HandlerFunc) {
	h, _ = swap(h)
	hs := []gin.HandlerFunc{auth, h}
	r.e.POST(p, hs...)
}

func swap(gin.HandlerFunc) (gin.HandlerFunc, error) { return last, nil }

// enclosed puts a literal in h that only reads h, which by then is the literal.
func (r *router) enclosed(p string, h gin.HandlerFunc) {
	h = func(c *gin.Context) {
		_ = h
		last(c)
	}
	r.e.POST(p, append(r.ms, h)...)
}

// reversed registers the caller's handlers from the last to the first.
func (r *router) reversed(p string, ms ...gin.HandlerFunc) {
	hs := make([]gin.HandlerFunc, len(ms))
	for i := range ms {
		hs[len(ms)-1-i] = ms[i]
	}
	r.e.POST(p, hs...)
}

// prepended does too, one in front of the other.
func (r *router) prepended(p string, ms ...gin.HandlerFunc) {
	var hs []gin.HandlerFunc
	for _, m := range ms {
		hs = append([]gin.HandlerFunc{logged(m)}, hs...)
	}
	r.e.POST(p, hs...)
}

// cleared takes the handler out of the chain again.
func (r *router) cleared(p string, h gin.HandlerFunc) {
	hs := []gin.HandlerFunc{h}
	clear(hs)
	r.e.POST(p, hs...)
}

// firstOnly leaves its loop before it gets to the caller's last.
func (r *router) firstOnly(p string, ms ...gin.HandlerFunc) {
	var hs []gin.HandlerFunc
	for _, m := range ms {
		hs = append(hs, m)
		break
	}
	r.e.POST(p, hs...)
}

// cramped has room for the first of the caller's only.
func (r *router) cramped(p string, ms ...gin.HandlerFunc) {
	hs := make([]gin.HandlerFunc, 1)
	copy(hs, ms)
	r.e.POST(p, hs...)
}

// chain is a list of handlers with a method that changes it.
type chain []gin.HandlerFunc

func (c *chain) reset() { *c = append(make(chain, 0, 2), auth) }

func refill(hs *[]gin.HandlerFunc) { *hs = []gin.HandlerFunc{auth, last} }

// altered has kit put another handler in its chain.
func (r *router) altered(p string, h gin.HandlerFunc) {
	hs := []gin.HandlerFunc{h}
	kit.Swap(hs)
	r.e.POST(p, hs...)
}

// counting hands its chain to a function that only reads it.
func (r *router) counting(p string, h gin.HandlerFunc) {
	hs := []gin.HandlerFunc{h}
	_ = kit.Count(hs)
	r.e.POST(p, hs...)
}

// roomier appends to a slice whose method gave it room, which is then written.
func (r *router) roomier(p string, h gin.HandlerFunc) {
	all := []gin.HandlerFunc{auth, auth}
	base := chain(all[:1:1])
	base.reset()
	hs := append(base, h)
	base[:2][1] = last
	r.e.POST(p, hs...)
}

// refilled cuts a slice it no longer knows the length of.
func (r *router) refilled(p string, h gin.HandlerFunc) {
	hs := []gin.HandlerFunc{auth}
	refill(&hs)
	r.first(p, h, hs[1:]...)
}

// emptied clears the caller's middleware, which leaves nil behind h.
func (r *router) emptied(p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	clear(ms)
	hs := append([]gin.HandlerFunc{h}, ms...)
	r.e.POST(p, hs...)
}

// fewer copies all but the last of the caller's.
func (r *router) fewer(p string, ms ...gin.HandlerFunc) {
	n := len(ms)
	n--
	hs := make([]gin.HandlerFunc, n)
	copy(hs, ms)
	r.e.POST(p, hs...)
}

// midway registers what it has before it adds the last.
func (r *router) midway(p string, ms ...gin.HandlerFunc) {
	var hs []gin.HandlerFunc
	for i, m := range ms {
		if i == 1 {
			r.e.POST(p, hs...)
		}
		hs = append(hs, m)
	}
}

// allBut leaves the last one out.
func (r *router) allBut(p string, ms ...gin.HandlerFunc) {
	var hs []gin.HandlerFunc
	for i, m := range ms {
		if i == len(ms)-1 {
			continue
		}
		hs = append(hs, m)
	}
	r.e.POST(p, hs...)
}

// everyVerb builds the whole chain again for each registration.
func (r *router) everyVerb(p string, ms ...gin.HandlerFunc) {
	for range 1 {
		var hs []gin.HandlerFunc
		for _, m := range ms {
			hs = append(hs, m)
		}
		r.e.POST(p, hs...)
	}
}

// instead passes on a handler of its own, with the caller's middleware after it.
func (r *router) instead(p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	h = last
	r.first(p, h, ms...)
}

// behind does too, where the caller's middleware goes in front of it.
func (r *router) behind(p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	h = last
	r.single(p, h, ms...)
}

// unsure passes on a handler of its own on one path.
func (r *router) unsure(p string, h gin.HandlerFunc, b bool, ms ...gin.HandlerFunc) {
	if b {
		h = last
	}
	r.first(p, h, ms...)
}

// made makes a chain, and is no handler itself.
func made() *[]gin.HandlerFunc { return &[]gin.HandlerFunc{auth} }

// listing makes one too.
func listing() []gin.HandlerFunc { return []gin.HandlerFunc{auth, create} }

func (r *router) factory(p string) {
	r.e.POST(p, *made()...)
}

func (r *router) factoryCut(p string) {
	r.e.POST(p, (listing)()[:1]...)
}

// relay registers the chain it is passed. What that ends with is up to the
// function that passes it on, and its first handler stands for none of them.
func (r *router) relay(p string, hs ...gin.HandlerFunc) {
	r.e.POST(p, hs...)
}

// converted is relay with the chain under another type.
func (r *router) converted(p string, hs ...gin.HandlerFunc) {
	r.e.POST(p, gin.HandlersChain(hs)...)
}

// guardedOn passes on a chain that ends with the caller's last either way.
func (r *router) guardedOn(p string, b bool, ms ...gin.HandlerFunc) {
	if b {
		ms = append([]gin.HandlerFunc{auth}, ms...)
	}
	r.relay(p, ms...)
}

// closedOn passes on a chain that one path ends with a handler of its own.
func (r *router) closedOn(p string, b bool, ms ...gin.HandlerFunc) {
	if b {
		ms = append(ms, last)
	}
	r.relay(p, ms...)
}

// convertedOn is closedOn by way of converted.
func (r *router) convertedOn(p string, b bool, ms ...gin.HandlerFunc) {
	if b {
		ms = append(ms, last)
	}
	r.converted(p, ms...)
}

// behindOn passes on what another function made of the chain.
func (r *router) behindOn(p string, ms ...gin.HandlerFunc) {
	ms = withAuth(ms)
	r.relay(p, ms...)
}

// The chain passed as a plain slice, as gin's own RouterGroup.handle takes it:
// what it ends with is what its caller passes for it.

func (r *router) sliced(p string, hs []gin.HandlerFunc) { r.e.POST(p, hs...) }

func (r *router) slicedChain(p string, hs gin.HandlersChain) { r.e.POST(p, hs...) }

func (r *router) handleAs(m, p string, hs []gin.HandlerFunc) { r.e.Handle(m, p, hs...) }

func (r *router) slicedGuarded(p string, hs []gin.HandlerFunc) {
	r.e.POST(p, append([]gin.HandlerFunc{guard}, hs...)...)
}

func (r *router) slicedOut(p string, ms ...gin.HandlerFunc) { r.sliced(p, ms) }

func (r *router) slicedChainOut(p string, ms ...gin.HandlerFunc) { r.slicedChain(p, ms) }

func (r *router) handled(p string, ms ...gin.HandlerFunc) { r.handleAs(http.MethodPost, p, ms) }

func (r *router) slicedGuardedOut(p string, ms ...gin.HandlerFunc) { r.slicedGuarded(p, ms) }

func (r *router) slicedAppended(p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	r.sliced(p, append(ms, h))
}

func (r *router) slicedLocal(p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	hs := append(ms, h)
	r.sliced(p, hs)
}

func (r *router) slicedListed(p string, h gin.HandlerFunc) {
	r.sliced(p, []gin.HandlerFunc{guard, h})
}

// slicedMaybe passes on a chain that one path ends with a handler of its own.
func (r *router) slicedMaybe(p string, b bool, ms ...gin.HandlerFunc) {
	if b {
		ms = append(ms, last)
	}
	r.sliced(p, ms)
}

// emptiedOn passes on a chain it has cleared.
func (r *router) emptiedOn(p string, ms ...gin.HandlerFunc) {
	clear(ms)
	r.relay(p, ms...)
}

// emptiedAfter passes on a handler and, behind it, a chain it has cleared.
func (r *router) emptiedAfter(p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	clear(ms)
	r.first(p, h, ms...)
}

func withAuth(hs []gin.HandlerFunc) []gin.HandlerFunc {
	return append([]gin.HandlerFunc{auth}, hs...)
}

func plainSingle(e *gin.Engine, p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	hs := append(ms, h)
	e.POST(p, hs...)
}

func plainInline(e *gin.Engine, p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	e.POST(p, append(ms, h)...)
}

func plainLiteral(e *gin.Engine, p string, h gin.HandlerFunc) {
	hs := []gin.HandlerFunc{auth, h}
	e.POST(p, hs...)
}

func plainSteps(e *gin.Engine, p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	hs := []gin.HandlerFunc{auth}
	hs = append(hs, ms...)
	hs = append(hs, h)
	e.POST(p, hs...)
}

func plainGuarded(e *gin.Engine, p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	hs := []gin.HandlerFunc{h}
	if len(ms) > 0 {
		hs = append(ms, h)
	}
	e.POST(p, hs...)
}

func plainEitherWay(e *gin.Engine, p string, h gin.HandlerFunc, b bool) {
	var hs []gin.HandlerFunc
	if b {
		hs = []gin.HandlerFunc{auth, h}
	} else {
		hs = []gin.HandlerFunc{h}
	}
	e.POST(p, hs...)
}

func plainChain(e *gin.Engine, p string, ms ...gin.HandlerFunc) {
	hs := append([]gin.HandlerFunc{auth}, ms...)
	e.POST(p, hs...)
}

func plainFirst(e *gin.Engine, p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	hs := append([]gin.HandlerFunc{h}, ms...)
	e.POST(p, hs...)
}

func plainOver(e *gin.Engine, p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	hs := append(ms, h)
	hs = append(hs, last)
	e.POST(p, hs...)
}

func plainOverwritten(e *gin.Engine, p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	h = last
	hs := append(ms, h)
	e.POST(p, hs...)
}

func plainAliased(e *gin.Engine, p string, h gin.HandlerFunc) {
	hs := []gin.HandlerFunc{h}
	tail := hs[len(hs)-1:]
	tail[0] = last
	e.POST(p, hs...)
}

func plainShifted(e *gin.Engine, p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	e.POST(p, append([]gin.HandlerFunc{h}, ms[1:]...)...)
}

func plainHandedOn(e *gin.Engine, p string, h gin.HandlerFunc) {
	plainShifted(e, p, last, []gin.HandlerFunc{h}...)
}

func plainBranch(e *gin.Engine, p string, h, g gin.HandlerFunc, b bool) {
	hs := []gin.HandlerFunc{h}
	if b {
		hs = []gin.HandlerFunc{g}
	}
	e.POST(p, hs...)
}

func plainArray(e *gin.Engine, p string, h gin.HandlerFunc) {
	hs := [2]gin.HandlerFunc{auth, h}
	e.POST(p, hs[:]...)
}

func plainFront(e *gin.Engine, p string, ms ...gin.HandlerFunc) {
	e.POST(p, ms[:1]...)
}

func plainRest(e *gin.Engine, p string, ms ...gin.HandlerFunc) {
	e.POST(p, ms[1:]...)
}

func plainPassedArray(e *gin.Engine, p string, hs [2]gin.HandlerFunc) {
	e.POST(p, hs[:]...)
}

func plainPassedPointer(e *gin.Engine, p string, hs *[2]gin.HandlerFunc) {
	e.POST(p, hs[:]...)
}

func plainPassedSlice(e *gin.Engine, p string, hs []gin.HandlerFunc) {
	e.POST(p, hs[:]...)
}

func plainGrouped(e *gin.Engine, p string, ms ...gin.HandlerFunc) {
	e.POST(p, (ms[:1])...)
}

func plainPointed(e *gin.Engine, p string, ms ...gin.HandlerFunc) {
	hs := &ms
	e.POST(p, *hs...)
}

func plainThrough(e *gin.Engine, p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	plainFirst(e, p, h, ms...)
}

func plainLed(e *gin.Engine, p string, ms ...gin.HandlerFunc) {
	hs := append([]gin.HandlerFunc{last, auth}, ms...)[1:]
	e.POST(p, hs...)
}

func plainReused(e *gin.Engine, p string, h gin.HandlerFunc) {
	hs := []gin.HandlerFunc{auth}
	_ = append(hs[:0], h)
	e.POST(p, hs...)
}

func plainUnderneath(e *gin.Engine, p string, h gin.HandlerFunc) {
	all := []gin.HandlerFunc{auth}
	hs := append(all[:0], h)
	all[0] = last
	e.POST(p, hs...)
}

func plainExtended(e *gin.Engine, p string, h gin.HandlerFunc) {
	base := make([]gin.HandlerFunc, 0, 1)
	hs := append(base, h)
	base[:1][0] = last
	e.POST(p, hs...)
}

func plainPastEnd(e *gin.Engine, p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	hs := append(ms, h)
	ms[:cap(ms)][cap(ms)-1] = last
	e.POST(p, hs...)
}

func plainAfterwards(e *gin.Engine, p string, h gin.HandlerFunc) {
	hs := []gin.HandlerFunc{h}
	e.POST(p, hs...)
	hs[0] = last
	e.PUT(p, hs...)
}

func plainOtherwise(e *gin.Engine, p string, h gin.HandlerFunc, b bool) {
	hs := []gin.HandlerFunc{h}
	if b {
		hs[0] = last
	} else {
		e.POST(p, hs...)
	}
}

func plainCleared(e *gin.Engine, p string, h gin.HandlerFunc) {
	hs := []gin.HandlerFunc{h}
	clear(hs)
	e.POST(p, hs...)
}

func plainFirstOnly(e *gin.Engine, p string, ms ...gin.HandlerFunc) {
	var hs []gin.HandlerFunc
	for _, m := range ms {
		hs = append(hs, m)
		break
	}
	e.POST(p, hs...)
}

func plainCramped(e *gin.Engine, p string, ms ...gin.HandlerFunc) {
	hs := make([]gin.HandlerFunc, 1)
	copy(hs, ms)
	e.POST(p, hs...)
}

func plainAltered(e *gin.Engine, p string, h gin.HandlerFunc) {
	hs := []gin.HandlerFunc{h}
	kit.Swap(hs)
	e.POST(p, hs...)
}

func plainCounting(e *gin.Engine, p string, h gin.HandlerFunc) {
	hs := []gin.HandlerFunc{h}
	_ = kit.Count(hs)
	e.POST(p, hs...)
}

func plainRoomier(e *gin.Engine, p string, h gin.HandlerFunc) {
	all := []gin.HandlerFunc{auth, auth}
	base := chain(all[:1:1])
	base.reset()
	hs := append(base, h)
	base[:2][1] = last
	e.POST(p, hs...)
}

func plainRefilled(e *gin.Engine, p string, h gin.HandlerFunc) {
	hs := []gin.HandlerFunc{auth}
	refill(&hs)
	plainFirst(e, p, h, hs[1:]...)
}

func plainEmptied(e *gin.Engine, p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	clear(ms)
	hs := append([]gin.HandlerFunc{h}, ms...)
	e.POST(p, hs...)
}

func plainFewer(e *gin.Engine, p string, ms ...gin.HandlerFunc) {
	n := len(ms)
	n--
	hs := make([]gin.HandlerFunc, n)
	copy(hs, ms)
	e.POST(p, hs...)
}

func plainMidway(e *gin.Engine, p string, ms ...gin.HandlerFunc) {
	var hs []gin.HandlerFunc
	for i, m := range ms {
		if i == 1 {
			e.POST(p, hs...)
		}
		hs = append(hs, m)
	}
}

func plainAllBut(e *gin.Engine, p string, ms ...gin.HandlerFunc) {
	var hs []gin.HandlerFunc
	for i, m := range ms {
		if i == len(ms)-1 {
			continue
		}
		hs = append(hs, m)
	}
	e.POST(p, hs...)
}

func plainEveryVerb(e *gin.Engine, p string, ms ...gin.HandlerFunc) {
	for range 1 {
		var hs []gin.HandlerFunc
		for _, m := range ms {
			hs = append(hs, m)
		}
		e.POST(p, hs...)
	}
}

func plainInstead(e *gin.Engine, p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	h = last
	plainFirst(e, p, h, ms...)
}

func plainBehind(e *gin.Engine, p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	h = last
	plainSingle(e, p, h, ms...)
}

func plainUnsure(e *gin.Engine, p string, h gin.HandlerFunc, b bool, ms ...gin.HandlerFunc) {
	if b {
		h = last
	}
	plainFirst(e, p, h, ms...)
}

func plainPointedAt(e *gin.Engine, p string, h gin.HandlerFunc) {
	end := h
	at := &end
	*at = last
	hs := []gin.HandlerFunc{auth, end}
	e.POST(p, hs...)
}

func plainSwapped(e *gin.Engine, p string, h gin.HandlerFunc) {
	h, _ = swap(h)
	hs := []gin.HandlerFunc{auth, h}
	e.POST(p, hs...)
}

func plainFactory(e *gin.Engine, p string) {
	e.POST(p, *made()...)
}

func plainFactoryCut(e *gin.Engine, p string) {
	e.POST(p, (listing)()[:1]...)
}

func plainRelay(e *gin.Engine, p string, hs ...gin.HandlerFunc) {
	e.POST(p, hs...)
}

func plainConverted(e *gin.Engine, p string, hs ...gin.HandlerFunc) {
	e.POST(p, gin.HandlersChain(hs)...)
}

func plainGuardedOn(e *gin.Engine, p string, b bool, ms ...gin.HandlerFunc) {
	if b {
		ms = append([]gin.HandlerFunc{auth}, ms...)
	}
	plainRelay(e, p, ms...)
}

func plainSliced(e *gin.Engine, p string, hs []gin.HandlerFunc) { e.POST(p, hs...) }

func plainHandleAs(e *gin.Engine, m, p string, hs []gin.HandlerFunc) { e.Handle(m, p, hs...) }

func plainSlicedGuarded(e *gin.Engine, p string, hs []gin.HandlerFunc) {
	e.POST(p, append([]gin.HandlerFunc{guard}, hs...)...)
}

func plainSlicedOut(e *gin.Engine, p string, ms ...gin.HandlerFunc) { plainSliced(e, p, ms) }

// slicedPatched replaces the end of a chain it is handed as a plain slice.
func (r *router) slicedPatched(p string, hs []gin.HandlerFunc) {
	hs[len(hs)-1] = last
	r.e.POST(p, hs...)
}

func (r *router) slicedPatchedOut(p string, ms ...gin.HandlerFunc) { r.slicedPatched(p, ms) }

// refilledOwn gives its variadic chain another slice through its address.
func (r *router) refilledOwn(p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	refill(&ms)
	r.first(p, h, ms...)
}

// handedAny passes the chain as an interface to a function that stores in it.
func (r *router) handedAny(p string, h gin.HandlerFunc) {
	hs := []gin.HandlerFunc{auth, h}
	putLast(hs)
	r.e.POST(p, hs...)
}

func putLast(v any) {
	hs := v.([]gin.HandlerFunc)
	hs[len(hs)-1] = last
}

// carried adds, in each turn, the element the turn before set.
func (r *router) carried(p string, ms ...gin.HandlerFunc) {
	var next gin.HandlerFunc = auth
	var hs []gin.HandlerFunc
	for _, m := range ms {
		hs = append(hs, next)
		next = m
	}
	r.e.POST(p, hs...)
}

func plainSlicedPatched(e *gin.Engine, p string, hs []gin.HandlerFunc) {
	hs[len(hs)-1] = last
	e.POST(p, hs...)
}

func plainSlicedPatchedOut(e *gin.Engine, p string, ms ...gin.HandlerFunc) {
	plainSlicedPatched(e, p, ms)
}

func plainRefilledOwn(e *gin.Engine, p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	refill(&ms)
	plainFirst(e, p, h, ms...)
}

func plainHandedAny(e *gin.Engine, p string, h gin.HandlerFunc) {
	hs := []gin.HandlerFunc{auth, h}
	putLast(hs)
	e.POST(p, hs...)
}

func plainCarried(e *gin.Engine, p string, ms ...gin.HandlerFunc) {
	var next gin.HandlerFunc = auth
	var hs []gin.HandlerFunc
	for _, m := range ms {
		hs = append(hs, next)
		next = m
	}
	e.POST(p, hs...)
}

func plainHandled(e *gin.Engine, p string, ms ...gin.HandlerFunc) {
	plainHandleAs(e, http.MethodPost, p, ms)
}

func plainSlicedGuardedOut(e *gin.Engine, p string, ms ...gin.HandlerFunc) {
	plainSlicedGuarded(e, p, ms)
}

func plainSlicedAppended(e *gin.Engine, p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	plainSliced(e, p, append(ms, h))
}

func plainSlicedLocal(e *gin.Engine, p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	hs := append(ms, h)
	plainSliced(e, p, hs)
}

func plainSlicedListed(e *gin.Engine, p string, h gin.HandlerFunc) {
	plainSliced(e, p, []gin.HandlerFunc{guard, h})
}

func plainSlicedMaybe(e *gin.Engine, p string, b bool, ms ...gin.HandlerFunc) {
	if b {
		ms = append(ms, last)
	}
	plainSliced(e, p, ms)
}

func plainClosedOn(e *gin.Engine, p string, b bool, ms ...gin.HandlerFunc) {
	if b {
		ms = append(ms, last)
	}
	plainRelay(e, p, ms...)
}

func plainConvertedOn(e *gin.Engine, p string, b bool, ms ...gin.HandlerFunc) {
	if b {
		ms = append(ms, last)
	}
	plainConverted(e, p, ms...)
}

func plainBehindOn(e *gin.Engine, p string, ms ...gin.HandlerFunc) {
	ms = withAuth(ms)
	plainRelay(e, p, ms...)
}

func plainEmptiedOn(e *gin.Engine, p string, ms ...gin.HandlerFunc) {
	clear(ms)
	plainRelay(e, p, ms...)
}

func plainEmptiedAfter(e *gin.Engine, p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	clear(ms)
	plainFirst(e, p, h, ms...)
}

func main() {
	e := gin.New()
	r := &router{e: e, ms: []gin.HandlerFunc{auth}}
	r.fieldHeld("/held/alone")
	r.fieldHeld("/held/create", create)
	r.single("/single", create, auth)
	r.single("/single/alone", create)
	r.both("/both", create, auth)
	r.both("/both/alone", create)
	r.inline("/inline", create, auth)
	r.inline("/inline/alone", create)
	r.inlineBoth("/inline-both", create, auth)
	r.declared("/declared", create, auth)
	r.behindAuth("/behind-auth", create)
	r.literal("/literal", create)
	r.steps("/steps", create, auth)
	r.optional("/optional", create, true)
	r.guarded("/guarded", create, auth)
	r.guarded("/guarded/alone", create)
	r.eitherWay("/either-way", create, true)
	r.pinged("/pinged", true)
	r.self("/self", create, auth)
	r.grown("/grown", create, auth)
	r.chain("/chain", auth, create)
	r.chain("/chain/alone")
	r.chainBoth("/chain-both", auth, create)
	r.onward("/onward", auth, create)
	r.adapted("/adapted", auth, create)

	r.over("/over", create, auth)
	r.first("/first", create, auth)
	r.first("/first/alone", create)
	r.firstApart(create, "/first-apart", auth)
	r.firstApart(create, "/first-apart/alone")
	r.branch("/branch", create, auth, true)
	r.replaced("/replaced", auth, create)
	r.mapped("/mapped", create)
	r.called("/called", create, auth)
	r.patched("/patched", create, auth)
	r.ordered("/ordered", auth, create)
	r.rewritten("/rewritten", create, true)
	r.overwritten("/overwritten", create, auth)
	r.aliased("/aliased", create)
	r.shifted("/shifted", create, auth)
	r.shifted("/shifted/more", auth, auth, create)
	r.handedOn("/handed-on", create)
	r.capped("/capped", create, auth)
	r.counted("/counted", auth, create)
	r.closed("/closed", auth, create)
	r.shadowed("/shadowed", create, auth)
	r.listed("/listed", []gin.HandlerFunc{auth, create})
	r.array("/array", create)
	r.front("/front", create, auth)
	r.rest("/rest", create)
	r.passedArray("/passed-array", [2]gin.HandlerFunc{auth, create})
	r.passedPointer("/passed-pointer", &[2]gin.HandlerFunc{auth, create})
	r.passedSlice("/passed-slice", []gin.HandlerFunc{auth, create})
	r.grouped("/grouped", create, auth)
	r.pointed("/pointed", auth, create)

	k := &kit.Kit{E: e}
	k.Add("/kit/add", create, auth)
	k.Add("/kit/add/alone", create)
	k.AddBoth("/kit/add-both", create, auth)
	kit.Add(e, "/kit/plain", create, auth)
	kit.Add(e, "/kit/plain/alone", create)

	plainSingle(e, "/plain/single", create, auth)
	plainSingle(e, "/plain/single/alone", create)
	plainInline(e, "/plain/inline", create, auth)
	plainLiteral(e, "/plain/literal", create)
	plainSteps(e, "/plain/steps", create, auth)
	plainGuarded(e, "/plain/guarded", create, auth)
	plainGuarded(e, "/plain/guarded/alone", create)
	plainEitherWay(e, "/plain/either-way", create, true)
	plainChain(e, "/plain/chain", auth, create)
	plainChain(e, "/plain/chain/alone")
	plainFirst(e, "/plain/first", create, auth)
	plainFirst(e, "/plain/first/alone", create)
	plainOver(e, "/plain/over", create, auth)
	plainOverwritten(e, "/plain/overwritten", create, auth)
	plainAliased(e, "/plain/aliased", create)
	plainShifted(e, "/plain/shifted", create, auth)
	plainShifted(e, "/plain/shifted/more", auth, auth, create)
	plainHandedOn(e, "/plain/handed-on", create)
	plainBranch(e, "/plain/branch", create, auth, true)
	plainArray(e, "/plain/array", create)
	plainFront(e, "/plain/front", create, auth)
	plainRest(e, "/plain/rest", create)
	plainPassedArray(e, "/plain/passed-array", [2]gin.HandlerFunc{auth, create})
	plainPassedPointer(e, "/plain/passed-pointer", &[2]gin.HandlerFunc{auth, create})
	plainPassedSlice(e, "/plain/passed-slice", []gin.HandlerFunc{auth, create})
	plainGrouped(e, "/plain/grouped", create, auth)
	plainPointed(e, "/plain/pointed", auth, create)

	var more []gin.HandlerFunc
	if os.Getenv("MORE") != "" {
		more = []gin.HandlerFunc{auth}
	}
	r.first("/first/none", create, []gin.HandlerFunc{}...)
	r.first("/first/maybe", create, more...)
	r.through("/through", create, auth)
	r.through("/through/alone", create)
	r.led("/led", create)
	r.led("/led/alone")
	r.reused("/reused", create)
	r.underneath("/underneath", create)
	r.pointedAt("/pointed-at", create)
	r.swapped("/swapped", create)
	r.factory("/factory")
	r.factoryCut("/factory-cut")
	plainFirst(e, "/plain/first/none", create, []gin.HandlerFunc{}...)
	plainFirst(e, "/plain/first/maybe", create, more...)
	plainThrough(e, "/plain/through", create, auth)
	plainThrough(e, "/plain/through/alone", create)
	plainLed(e, "/plain/led", create)
	plainLed(e, "/plain/led/alone")
	plainReused(e, "/plain/reused", create)
	plainUnderneath(e, "/plain/underneath", create)
	plainPointedAt(e, "/plain/pointed-at", create)
	plainSwapped(e, "/plain/swapped", create)
	plainFactory(e, "/plain/factory")
	plainFactoryCut(e, "/plain/factory-cut")
	r.enclosed("/enclosed", create)
	r.reversed("/reversed", create, auth)
	r.prepended("/prepended", create, auth)
	r.extended("/extended", create)
	r.pastEnd("/past-end", create, auth)
	r.afterwards("/afterwards", create)
	r.otherwise("/otherwise", create, false)
	r.cleared("/cleared", create)
	r.firstOnly("/first-only", create, auth)
	r.cramped("/cramped", create, auth)
	r.instead("/instead", create)
	r.behind("/behind", create)
	r.unsure("/unsure", create, true)
	r.first("/first/cut", create, []gin.HandlerFunc{auth}[1:]...)
	plainCleared(e, "/plain/cleared", create)
	plainFirstOnly(e, "/plain/first-only", create, auth)
	plainCramped(e, "/plain/cramped", create, auth)
	plainInstead(e, "/plain/instead", create)
	plainBehind(e, "/plain/behind", create)
	plainUnsure(e, "/plain/unsure", create, true)
	plainFirst(e, "/plain/first/cut", create, []gin.HandlerFunc{auth}[1:]...)
	plainExtended(e, "/plain/extended", create)
	plainPastEnd(e, "/plain/past-end", create, auth)
	plainAfterwards(e, "/plain/afterwards", create)
	plainOtherwise(e, "/plain/otherwise", create, false)
	r.altered("/altered", create)
	r.counting("/counting", create)
	r.roomier("/roomier", create)
	r.refilled("/refilled", create)
	r.emptied("/emptied", create, auth)
	r.emptied("/emptied/alone", create)
	r.fewer("/fewer", auth, create, last)
	r.midway("/midway", auth, create)
	r.allBut("/all-but", auth, create)
	r.everyVerb("/every-verb", auth, create)
	plainAltered(e, "/plain/altered", create)
	plainCounting(e, "/plain/counting", create)
	plainRoomier(e, "/plain/roomier", create)
	plainRefilled(e, "/plain/refilled", create)
	plainEmptied(e, "/plain/emptied", create, auth)
	plainEmptied(e, "/plain/emptied/alone", create)
	plainFewer(e, "/plain/fewer", auth, create, last)
	plainMidway(e, "/plain/midway", auth, create)
	plainAllBut(e, "/plain/all-but", auth, create)
	plainEveryVerb(e, "/plain/every-verb", auth, create)
	r.guardedOn("/guarded-on", true, auth, create)
	r.closedOn("/closed-on", true, auth, create)
	r.closedOn("/closed-on/first", true, create, auth)
	r.convertedOn("/converted-on", true, auth, create)
	r.behindOn("/behind-on", auth, create)
	r.emptiedOn("/emptied-on", auth, create)
	r.emptiedAfter("/emptied-after", create, auth)
	r.emptiedAfter("/emptied-after/alone", create)
	r.converted("/converted", auth, create)
	plainGuardedOn(e, "/plain/guarded-on", true, auth, create)
	plainClosedOn(e, "/plain/closed-on", true, auth, create)
	plainClosedOn(e, "/plain/closed-on/first", true, create, auth)
	plainConvertedOn(e, "/plain/converted-on", true, auth, create)
	plainBehindOn(e, "/plain/behind-on", auth, create)
	plainEmptiedOn(e, "/plain/emptied-on", auth, create)
	plainEmptiedAfter(e, "/plain/emptied-after", create, auth)
	plainEmptiedAfter(e, "/plain/emptied-after/alone", create)
	plainConverted(e, "/plain/converted", auth, create)

	r.slicedOut("/sliced", guard, create)
	r.slicedChainOut("/sliced-chain", guard, create)
	r.handled("/handled", guard, create)
	r.slicedGuardedOut("/sliced-guarded", create)
	r.slicedAppended("/sliced-appended", create, guard)
	r.slicedLocal("/sliced-local", create, guard)
	r.slicedListed("/sliced-listed", create)
	r.sliced("/sliced-direct", []gin.HandlerFunc{guard, create})
	r.slicedMaybe("/sliced-maybe", true, guard, create)
	plainSlicedOut(e, "/plain/sliced", guard, create)
	plainHandled(e, "/plain/handled", guard, create)
	plainSlicedGuardedOut(e, "/plain/sliced-guarded", create)
	plainSlicedAppended(e, "/plain/sliced-appended", create, guard)
	plainSlicedLocal(e, "/plain/sliced-local", create, guard)
	plainSlicedListed(e, "/plain/sliced-listed", create)
	plainSliced(e, "/plain/sliced-direct", []gin.HandlerFunc{guard, create})
	plainSlicedMaybe(e, "/plain/sliced-maybe", true, guard, create)

	r.slicedPatchedOut("/sliced-patched", auth, create)
	r.refilledOwn("/refilled-own", create)
	r.handedAny("/handed-any", create)
	r.carried("/carried", auth, create)
	plainSlicedPatchedOut(e, "/plain/sliced-patched", auth, create)
	plainRefilledOwn(e, "/plain/refilled-own", create)
	plainHandedAny(e, "/plain/handed-any", create)
	plainCarried(e, "/plain/carried", auth, create)

	hs := append([]gin.HandlerFunc{auth}, create)
	e.POST("/main", hs...)
	_ = e.Run(":8080")
}
