package auth

import "github.com/gin-gonic/gin"

func Bearer() gin.HandlerFunc  { return func(c *gin.Context) { c.Next() } }
func Bearer2() gin.HandlerFunc { return func(c *gin.Context) { c.Next() } }
func Alt1() gin.HandlerFunc    { return func(c *gin.Context) { c.Next() } }
func Alt2() gin.HandlerFunc    { return func(c *gin.Context) { c.Next() } }
