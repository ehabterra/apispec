package main

import "github.com/gin-gonic/gin"

type Item struct {
	ID   int    `json:"id" xml:"id"`
	Name string `json:"name" xml:"name"`
}

func getItemJSON(c *gin.Context) { c.JSON(200, Item{}) }

func getItemXML(c *gin.Context) { c.XML(200, Item{}) }

func getItemYAML(c *gin.Context) { c.YAML(200, Item{}) }

func plain(c *gin.Context) {
	// Text is primary at both statuses. The JSON bodies (Item and an
	// arbitrary value from middleware) arrive in opposite orders.
	payload, _ := c.Get("payload")
	switch c.Query("mode") {
	case "created":
		c.String(201, "created")
	case "created-item":
		c.JSON(201, Item{})
	case "created-payload":
		c.JSON(201, payload)
	case "accepted":
		c.String(202, "accepted")
	case "accepted-payload":
		c.JSON(202, payload)
	case "accepted-item":
		c.JSON(202, Item{})
	default:
		c.String(200, "ok")
	}
}

func page(c *gin.Context) { c.HTML(200, "index.tmpl", nil) }

func main() {
	r := gin.Default()
	r.GET("/items/json", getItemJSON)
	r.GET("/items/xml", getItemXML)
	r.GET("/items/yaml", getItemYAML)
	r.GET("/plain", plain)
	r.GET("/page", page)
	_ = r.Run(":8080")
}
