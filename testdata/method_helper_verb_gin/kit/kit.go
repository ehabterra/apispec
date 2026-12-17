// Package kit holds a registrar declared away from main, so every call to it
// and every registration inside it is a cross-package selector call.
package kit

import "github.com/gin-gonic/gin"

type Kit struct{ E *gin.Engine }

type Extra struct {
	Extra string `json:"extra"`
}

// Remove registers one route with a fixed verb.
func (k *Kit) Remove(p string, h gin.HandlerFunc) { k.E.DELETE(p, h) }

// Pair registers the caller's route and one of its own.
func (k *Kit) Pair(p string, h gin.HandlerFunc) {
	k.E.PUT(p, h)
	k.E.GET(p+"/extra", extra)
}

func extra(c *gin.Context) { c.JSON(200, Extra{}) }
