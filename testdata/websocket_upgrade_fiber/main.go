// The connection upgrades of issue #371, on fiber.
//
// fiber's websocket middleware is not called from a handler body: the
// registration's argument list builds the handler, websocket.New(func(c
// *websocket.Conn) {...}), and the middleware upgrades before it calls the
// function. So the upgrading call sits beside the route, not under it.
package main

import (
	"github.com/gofiber/contrib/websocket"
	"github.com/gofiber/fiber/v2"
)

type Item struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// echo reads and writes frames over the upgraded connection; there is no HTTP
// response body to document.
func echo(c *websocket.Conn) {
	for {
		mt, msg, err := c.ReadMessage()
		if err != nil {
			return
		}
		if err := c.WriteMessage(mt, msg); err != nil {
			return
		}
	}
}

// listItems is an ordinary route beside the WebSocket ones; it must keep its
// JSON body and say nothing about a WebSocket.
func listItems(c *fiber.Ctx) error {
	return c.JSON([]Item{{ID: "1", Name: "one"}})
}

// upgradeRequired is the guard the middleware docs suggest. It only asks
// whether the request wants an upgrade, and answers 426 when it does not; the
// route it guards is not itself an upgrade.
func upgradeRequired(c *fiber.Ctx) error {
	if websocket.IsWebSocketUpgrade(c) {
		return c.Next()
	}
	return c.Status(fiber.StatusUpgradeRequired).JSON(fiber.Map{"error": "upgrade required"})
}

// pkgWS is assigned in init and registered by name in main.
var pkgWS fiber.Handler

func init() {
	pkgWS = websocket.New(echo)
}

// registerChat builds its handler into a local before registering it.
func registerChat(app *fiber.App) {
	chat := websocket.New(echo)
	app.Get("/ws/chat", chat)
}

func main() {
	app := fiber.New()

	// The handler built inline in the registration.
	app.Get("/ws", websocket.New(echo))

	// The same middleware over a closure.
	app.Get("/ws/closure", websocket.New(func(c *websocket.Conn) {
		_ = c.WriteJSON(Item{ID: "1"})
	}))

	// Under a group, so the upgrade survives a mount prefix.
	api := app.Group("/api")
	api.Get("/ws/:room", websocket.New(echo))

	// The handler built first and registered by variable. websocket.New has
	// no body in the analysed code, so the route carries the call itself.
	wsHandler := websocket.New(echo)
	app.Get("/ws/var", wsHandler)
	api.Get("/ws/var/:room", wsHandler)
	app.Get("/ws/pkg", pkgWS)

	// The same, with the variable made and registered inside a helper.
	registerChat(app)

	// Negative: the IsWebSocketUpgrade guard alone, in front of a REST handler.
	app.Get("/guarded", upgradeRequired, listItems)

	app.Get("/items", listItems)

	// Negatives: a variable that held a WebSocket handler and is reassigned a
	// plain one before it is registered, and a factory that is handed a
	// WebSocket handler but returns a plain one.
	reassigned := websocket.New(echo)
	reassigned = listItems
	app.Get("/reassigned", reassigned)
	plain := plainHandler(websocket.New(echo))
	app.Get("/factory", plain)

	_ = app.Listen(":3000")
}

// plainHandler ignores the handler it is given.
func plainHandler(_ fiber.Handler) fiber.Handler { return listItems }
