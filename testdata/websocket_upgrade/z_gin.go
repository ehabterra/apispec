package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

// wsConnection is a package-level Upgrader, the way a gin service usually
// keeps one.
var wsConnection = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

// Item is the body of the ordinary REST route.
type Item struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

func listItems(c *gin.Context) {
	c.JSON(http.StatusOK, []Item{})
}

func main() {
	router := gin.New()
	api := router.Group("/api/v1")
	// A closure handler that upgrades through gin's writer and request.
	api.GET("/ws", func(c *gin.Context) {
		ws, err := wsConnection.Upgrade(c.Writer, c.Request, nil)
		if err != nil {
			return
		}
		defer ws.Close()
		_ = ws.WriteMessage(websocket.TextMessage, []byte("hello"))
	})
	api.GET("/items", listItems)

	go func() { _ = http.ListenAndServe(":9091", muxRouter()) }()
	_ = router.Run(":8080")
}
