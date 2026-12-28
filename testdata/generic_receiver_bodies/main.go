package main

import (
	"github.com/ehabterra/apispec/testdata/generic_receiver_bodies/api"
	"github.com/gin-gonic/gin"
)

type User struct {
	Name string `json:"name"`
}

type Order struct {
	ID int `json:"id"`
}

type Page[T any] struct {
	Items []T `json:"items"`
}

type Crud[T any] struct{}

func New[T any]() *Crud[T] { return &Crud[T]{} }

func (m *Crud[T]) create(c *gin.Context) {
	var in T
	_ = c.ShouldBindJSON(&in)
	c.JSON(201, in)
}

func (m Crud[S]) list(c *gin.Context) {
	var out []S
	c.JSON(200, out)
}

func (m *Crud[T]) page(c *gin.Context) {
	var out Page[T]
	c.JSON(200, out)
}

func (m *Crud[T]) register(e *gin.Engine) { e.POST("/registered", m.create) }

func (m *Crud[T]) factory() gin.HandlerFunc {
	return func(c *gin.Context) {
		var out T
		c.JSON(200, out)
	}
}

func (m *Crud[T]) show(c *gin.Context) { m.reply(c) }

func (m *Crud[U]) reply(c *gin.Context) {
	var out U
	c.JSON(200, out)
}

func (m *Crud[T]) delegate(c *gin.Context) { (&Repo[T]{}).all(c) }

func (m *Crud[T]) report(c *gin.Context) {
	var out T
	c.JSON(200, gin.H{"one": out, "many": []T{}})
}

func (m *Crud[T]) reuse(c *gin.Context) {
	var out T
	m.send(c, out)
}

func (m *Crud[V]) send(c *gin.Context, v V) { c.JSON(200, v) }

func (m *Crud[T]) emit(c *gin.Context) {
	var out []T
	write(c, out)
}

func write(c *gin.Context, v any) { c.JSON(200, v) }

func (m *Crud[T]) deferred(c *gin.Context) {
	func() {
		var out T
		c.JSON(200, out)
	}()
}

func (m *Crud[T]) other(c *gin.Context) { (&Crud[Order]{}).show(c) }

type Repo[E any] struct{}

func (r *Repo[E]) all(c *gin.Context) {
	var out []E
	c.JSON(200, out)
}

type Pair[K any, V any] struct{}

func (p *Pair[K, V]) swap(c *gin.Context) {
	var in K
	var out V
	_ = c.ShouldBindJSON(&in)
	c.JSON(200, out)
}

type Users struct{ Crud[User] }

type Wrap[T any] struct{ *Crud[T] }

func wire[T any](e *gin.Engine, path string) {
	e.POST(path, New[T]().create)
}

type Response struct {
	Healthy bool `json:"healthy"`
}

type Handler[Request, Response any] struct{}

func (h *Handler[Request, Response]) create(c *gin.Context) {
	var in Request
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(400, api.Response{})
		return
	}
	var out Response
	c.JSON(201, out)
}

func (h *Handler[Request, Response]) status(c *gin.Context) {
	var in api.Request
	_ = c.ShouldBindJSON(&in)
	c.JSON(200, api.Response{})
}

func (h *Handler[Request, Response]) many(c *gin.Context) {
	c.JSON(200, []api.Response{})
}

func (h *Handler[Request, Response]) keyed(c *gin.Context) {
	var out map[string]api.Response
	c.JSON(200, out)
}

func (h *Handler[Request, Response]) wrapped(c *gin.Context) {
	var out api.List[api.Response]
	c.JSON(200, out)
}

func (h *Handler[Request, Response]) routes(e *gin.Engine) {
	e.GET("/handler/health", health)
	e.GET("/handler/closure", func(c *gin.Context) { c.JSON(200, api.Response{}) })
	e.GET("/handler/probe", h.probe)
	e.GET("/handler/health-boxed", healthBoxed)
}

func (h *Handler[Request, Response]) probe(c *gin.Context) { health(c) }

func (h *Handler[Request, Response]) literal(c *gin.Context) {
	c.JSON(200, api.Result[Response, api.Response]{})
}

func (h *Handler[Request, Response]) literalPointer(c *gin.Context) {
	c.JSON(200, &api.Result[Response, api.Response]{})
}

func (h *Handler[Request, Response]) literalSwapped(c *gin.Context) {
	c.JSON(200, api.Result[api.Response, Response]{})
}

func (h *Handler[Request, Response]) literalSlice(c *gin.Context) {
	c.JSON(200, []api.Result[Response, api.Response]{})
}

func (h *Handler[Request, Response]) declared(c *gin.Context) {
	var out api.Result[Response, api.Response]
	c.JSON(200, out)
}

func (h *Handler[Request, Response]) assigned(c *gin.Context) {
	out := api.Result[Response, api.Response]{}
	c.JSON(200, out)
}

func (h *Handler[Request, Response]) literalBound(c *gin.Context) {
	_ = c.ShouldBindJSON(&api.Result[Response, api.Response]{})
}

func newResult[T any]() api.Result[T, api.Response] { return api.Result[T, api.Response]{} }

func (h *Handler[Request, Response]) returned(c *gin.Context) {
	c.JSON(200, newResult[Response]())
}

func newMixed[T any]() api.Result[T, Response] { return api.Result[T, Response]{} }

func (h *Handler[Request, Response]) mixed(c *gin.Context) {
	c.JSON(200, newMixed[Response]())
}

func (h *Handler[Request, Response]) literalRelay(c *gin.Context) {
	respond(c, api.Result[Response, api.Response]{})
}

func (h *Handler[Request, Response]) literalNested(c *gin.Context) {
	c.JSON(200, api.List[api.Result[Response, api.Response]]{})
}

func newLocal() Response { return Response{} }

func respond(c *gin.Context, v any) { c.JSON(200, v) }

func (h *Handler[Request, Response]) built(c *gin.Context) {
	c.JSON(200, newLocal())
}

func (h *Handler[Request, Response]) relay(c *gin.Context) {
	var out Response
	respond(c, out)
}

func (h *Handler[Request, Response]) relayConcrete(c *gin.Context) {
	respond(c, api.Response{})
}

func (h *Handler[Request, Response]) boxed(c *gin.Context) {
	var v any = api.Response{}
	c.JSON(200, v)
}

func (h *Handler[Request, Response]) errorMap(c *gin.Context) {
	c.JSON(200, gin.H{"error": api.Response{}})
}

func healthBoxed(c *gin.Context) {
	var v any = Response{}
	c.JSON(200, v)
}

func health(c *gin.Context) { c.JSON(200, Response{}) }

func generic[Response any](c *gin.Context) { c.JSON(200, api.Response{}) }

type Feed[T any] struct{}

func NewFeed[T any]() *Feed[T] { return &Feed[T]{} }

func (f *Feed[T]) items(c *gin.Context) {
	var out []T
	c.JSON(200, out)
}

type Endpoint[Req, Res any] struct{ fn func(Req) Res }

func NewEndpoint[Req, Res any](fn func(Req) Res) *Endpoint[Req, Res] {
	return &Endpoint[Req, Res]{fn: fn}
}

func (p *Endpoint[Req, Res]) handle(c *gin.Context) {
	var in Req
	_ = c.ShouldBindJSON(&in)
	var out Res
	c.JSON(200, out)
}

func makeUser(Order) User { return User{} }

func wrapFunc(h gin.HandlerFunc) gin.HandlerFunc { return h }

type creator interface{ create(*gin.Context) }

func main() {
	e := gin.New()

	e.POST("/users", (&Crud[User]{}).create)
	e.POST("/orders", (&Crud[Order]{}).create)
	e.GET("/users/list", Crud[User]{}.list)
	e.GET("/orders/list", Crud[Order]{}.list)
	e.GET("/users/page", (&Crud[User]{}).page)
	e.GET("/orders/page", (&Crud[Order]{}).page)
	e.POST("/slice", (&Crud[[]Order]{}).create)
	e.POST("/nested", (&Crud[Page[User]]{}).create)
	New[Order]().register(e)
	users := &Crud[User]{}
	e.GET("/users/report", users.report)
	e.GET("/users/reuse", users.reuse)
	e.GET("/users/emit", users.emit)
	e.GET("/users/deferred", users.deferred)
	e.GET("/users/other", users.other)
	e.GET("/users/factory", (&Crud[User]{}).factory())
	e.GET("/orders/factory", (&Crud[Order]{}).factory())
	e.GET("/users/show", (&Crud[User]{}).show)
	e.GET("/orders/show", (&Crud[Order]{}).show)
	e.GET("/users/delegate", (&Crud[User]{}).delegate)
	e.GET("/orders/delegate", (&Crud[Order]{}).delegate)
	e.POST("/pair", (&Pair[User, Order]{}).swap)
	e.POST("/pair/swapped", (&Pair[Order, User]{}).swap)
	e.POST("/embedded", (&Users{}).create)
	e.POST("/wrapped", (&Wrap[Order]{}).create)
	wire[User](e, "/wired")

	var hidden creator = &Crud[User]{}
	e.POST("/hidden", hidden.create)

	h := &Handler[Order, User]{}
	e.POST("/handler/create", h.create)
	e.POST("/handler/status", h.status)
	e.GET("/handler/many", h.many)
	e.GET("/handler/keyed", h.keyed)
	e.GET("/handler/wrapped", h.wrapped)
	h.routes(e)
	e.GET("/handler/built", h.built)
	e.GET("/handler/relay", h.relay)
	e.GET("/handler/relay-concrete", h.relayConcrete)
	e.GET("/handler/boxed", h.boxed)
	e.GET("/handler/error-map", h.errorMap)
	e.GET("/handler/literal", h.literal)
	e.GET("/handler/literal-pointer", h.literalPointer)
	e.GET("/handler/literal-swapped", h.literalSwapped)
	e.GET("/handler/literal-slice", h.literalSlice)
	e.GET("/handler/declared", h.declared)
	e.GET("/handler/assigned", h.assigned)
	e.POST("/handler/literal-bound", h.literalBound)
	e.GET("/handler/returned", h.returned)
	e.GET("/handler/mixed", h.mixed)
	e.GET("/handler/literal-relay", h.literalRelay)
	e.GET("/handler/literal-nested", h.literalNested)
	e.GET("/plain/health", health)
	e.GET("/handler/generic", generic[User])

	e.GET("/made/feed", NewFeed[User]().items)
	e.POST("/made/inferred", NewEndpoint(makeUser).handle)
	e.POST("/made/explicit", NewEndpoint[Order, User](makeUser).handle)
	e.GET("/made/wrapped", wrapFunc(NewFeed[User]().items))

	_ = e.Run()
}
