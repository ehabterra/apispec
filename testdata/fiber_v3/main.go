// fiber v3, where the handler's context is the interface fiber.Ctx rather than
// v2's *fiber.Ctx. Every pattern scoped to the v2 pointer stopped matching, so
// routes were found and each operation came out empty.
//
// Beside the context's methods v3 has: package functions that take the context
// first (fiber.Params[int](c, "id")), the Req and Res halves of the context,
// and a Bind() object whose methods fill a struct from one source.
package main

import (
	"github.com/gofiber/contrib/v3/websocket"
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/basicauth"
	"github.com/gofiber/fiber/v3/middleware/keyauth"
	"github.com/gofiber/fiber/v3/middleware/static"
)

type Item struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type Filter struct {
	Q     string `query:"q"`
	Limit int    `query:"limit"`
	Tag   string // untagged: the binder reads it under its Go name
}

type PathIn struct {
	ID int `uri:"id"`
}

type HeaderIn struct {
	Tenant string `header:"X-Tenant"`
}

type CookieIn struct {
	Session string `cookie:"sid"`
}

type FormIn struct {
	Title string `form:"title"`
	Lang  string `form:"lang"`
}

type Everything struct {
	ID     int    `uri:"id"`
	Search string `query:"search"`
	Trace  string `header:"X-Trace"`
	Name   string `json:"name"`
}

type apiError struct {
	Error string `json:"error"`
}

// createItem binds the body through the Bind object, then answers 201.
func createItem(c fiber.Ctx) error {
	var in Item
	if err := c.Bind().Body(&in); err != nil {
		return c.Status(400).JSON(apiError{Error: "bad body"})
	}
	return c.Status(201).JSON(in)
}

// listItems binds the query string whole.
func listItems(c fiber.Ctx) error {
	var f Filter
	if err := c.Bind().Query(&f); err != nil {
		return err
	}
	return c.JSON([]Item{})
}

// getItem reads parameters through the package functions and the context's
// methods that take a default. The method and the function share names; their
// arguments sit one place apart.
func getItem(c fiber.Ctx) error {
	id := fiber.Params[int](c, "id")
	all := fiber.Query[bool](c, "all")
	page := c.Query("page", "1")
	tenant := c.Get("X-Tenant", "none")
	trace := fiber.GetReqHeader[string](c, "X-Request-Id")
	_ = trace
	_, _ = id, all
	_, _ = page, tenant
	if id == 0 {
		return fiber.ErrNotFound
	}
	return c.JSON(Item{ID: id})
}

// updateItem uses the single-source binders: path, JSON body, header, cookie.
func updateItem(c fiber.Ctx) error {
	var p PathIn
	var in Item
	var h HeaderIn
	var ck CookieIn
	if err := c.Bind().URI(&p); err != nil {
		return err
	}
	if err := c.Bind().JSON(&in); err != nil {
		return c.Status(422).JSON(apiError{Error: "bad json"})
	}
	if err := c.Bind().Header(&h); err != nil {
		return err
	}
	if err := c.Bind().Cookie(&ck); err != nil {
		return err
	}
	return c.JSON(in)
}

// everything binds from every source at once, and goes through WithAutoHandling.
func everything(c fiber.Ctx) error {
	var in Everything
	if err := c.Bind().WithAutoHandling().All(&in); err != nil {
		return err
	}
	return c.Status(200).JSON(in)
}

// viaReq reads through the Req half of the context.
func viaReq(c fiber.Ctx) error {
	_ = c.Req().Query("dry")
	_ = c.Req().Params("id")
	_ = c.Req().Get("X-Req")
	_ = c.Req().Cookies("theme", "light")
	_ = c.Req().GetAll("X-Multi")
	_ = c.Req().HasHeader("X-Flag")
	_ = c.Req().HasHeaderValue("X-Mode", "fast")
	_ = c.Res().Get("X-Reply") // a response header: not a parameter
	return c.Res().Status(202).JSON(Item{})
}

// viaRes writes through the Res half of the context.
func viaRes(c fiber.Ctx) error {
	return c.Res().SendStatus(204)
}

func removeItem(c fiber.Ctx) error {
	_ = c.Params("id")
	if c.Query("force") == "" {
		return c.Status(409).JSON(apiError{Error: "in use"})
	}
	return c.NoContent()
}

func upload(c fiber.Ctx) error {
	_ = c.FormValue("title")
	_, _ = c.FormFile("file")
	return c.Status(201).SendString("stored")
}

func formBound(c fiber.Ctx) error {
	var in FormIn
	if err := c.Bind().Form(&in); err != nil {
		return err
	}
	return c.SendStatus(202)
}

func moved(c fiber.Ctx) error {
	return c.Redirect().To("/api/items")
}

func movedForGood(c fiber.Ctx) error {
	return c.Redirect().Status(301).To("/api/items")
}

func teapot(c fiber.Ctx) error {
	return c.Error(418, "short and stout")
}

func status(c fiber.Ctx) error {
	return c.JSON(fiber.Map{"ok": true})
}

func packed(c fiber.Ctx) error {
	if c.Query("format") == "cbor" {
		return c.CBOR(Item{})
	}
	return c.MsgPack(Item{})
}

func conflict(c fiber.Ctx) error {
	return fiber.NewError(fiber.StatusConflict, "already exists")
}

func ping(c fiber.Ctx) error { return c.SendString("pong") }

// notAContext has the names of fiber's accessors on a type that is not fiber's.
type notAContext struct{}

func (notAContext) Query(key string, def ...string) string { return key }
func (notAContext) Params(key string) string               { return key }

func lookalike(c fiber.Ctx) error {
	var n notAContext
	_ = n.Query("ghost")
	_ = n.Params("phantom")
	return c.SendStatus(200)
}

func echoSocket(c *websocket.Conn) {
	for {
		mt, msg, err := c.ReadMessage()
		if err != nil {
			return
		}
		_ = c.WriteMessage(mt, msg)
	}
}

func guard(c fiber.Ctx) error { return c.Next() }

// newShop builds a sub-app with one of its own mounted inside.
func newShop() *fiber.App {
	orders := fiber.New()
	orders.Get("/latest", ping)
	shop := fiber.New()
	shop.Get("/open", ping)
	shop.Use("/orders", orders)
	return shop
}

func main() {
	app := fiber.New()

	app.Get("/health", ping)
	app.Get("/lookalike", lookalike)
	app.Use("/files", static.New("./public"))

	api := app.Group("/api")
	api.Get("/items", listItems)
	api.Post("/items", createItem)
	api.Get("/items/:id", getItem)
	api.Put("/items/:id", updateItem)
	api.Get("/search/:id", everything)
	api.Get("/via-req/:id", viaReq)
	api.Delete("/via-res", viaRes)
	api.Post("/upload", upload)
	api.Post("/form", formBound)
	api.Get("/old", moved)
	api.Post("/conflict", conflict)
	api.Get("/moved", movedForGood)
	api.Get("/teapot", teapot)
	api.Get("/status", status)
	api.Get("/packed", packed)

	admin := app.Group("/admin", keyauth.New(keyauth.Config{}))
	admin.Delete("/items/:id", removeItem)

	basic := app.Group("/basic", basicauth.New(basicauth.Config{Users: map[string]string{"a": "b"}}))
	basic.Get("/me", ping)

	app.Route("/v1", func(r fiber.Router) {
		r.Get("/ping", ping)
	})
	app.RouteChain("/chain").Get(ping).Post(createItem)
	app.RouteChain("/chain/:id").Get(getItem)
	chain := app.RouteChain("/assigned")
	chain.Get(ping)
	chain.Post(createItem)
	api.RouteChain("/grouped").Get(ping)
	app.RouteChain("/nest").Get(ping).RouteChain("/inner").Get(ping)
	nested := app.RouteChain("/nestvar")
	nested.RouteChain("/inner").Post(createItem)
	app.RouteChain("/added").Add([]string{"PUT"}, ping)
	app.RouteChain("/alled").All(ping)
	app.Add([]string{"GET", "HEAD"}, "/multi", ping)
	app.All("/any", ping)
	app.Get("/ws", websocket.New(echoSocket))

	// v3 mounts a sub-app with Use; with a handler the same call is middleware.
	app.Use("/shop", newShop())
	app.Use("/guarded", guard)
	app.Get("/guarded/ping", ping)

	_ = app.Listen(":8080")
}
