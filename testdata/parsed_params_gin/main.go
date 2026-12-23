package main

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

// show insists on a numeric id and page (issue #911). The page's fallback is
// text to the accessor and a number to the client.
func show(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id " + idStr})
		return
	}
	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	if err != nil {
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}
	size, err := strconv.ParseUint(c.DefaultQuery("size", "300"), 10, 8)
	if err != nil {
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}
	c.JSON(http.StatusOK, gin.H{"id": id, "page": page, "size": size})
}

// loose documents the id as text: a bad one is read as 0.
func loose(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	c.JSON(http.StatusOK, gin.H{"id": id})
}

func main() {
	r := gin.New()
	r.GET("/items/:id", show)
	r.GET("/loose/:id", loose)
	r.GET("/inline/:id", func(c *gin.Context) {
		if _, err := strconv.ParseBool(c.Param("id")); err != nil {
			c.Status(http.StatusNotFound)
			return
		}
		c.Status(http.StatusNoContent)
	})
	_ = r.Run()
}
