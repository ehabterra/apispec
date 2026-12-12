// Fixture for issue #358 on gin: method handlers on a struct, the dominant
// shape in real projects. The deprecation is read from the handler's doc
// comment, so the router is irrelevant — this proves it.
package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// Profile is a user profile.
type Profile struct {
	// Name is the display name.
	Name string `json:"name"`

	// Nick is the old display name.
	//
	// Deprecated: use Name.
	Nick string `json:"nick"`
}

// LegacyProfile is the v1 profile.
//
// Deprecated: use Profile.
type LegacyProfile struct {
	Handle string `json:"handle"`
}

type Users struct{}

// GetProfileV1 returns the v1 profile.
//
// Deprecated: use GET /profile.
func (u *Users) GetProfileV1(c *gin.Context) {
	c.JSON(http.StatusOK, LegacyProfile{})
}

// GetProfile returns the profile. This replaces the deprecated v1 endpoint.
func (u *Users) GetProfile(c *gin.Context) {
	c.JSON(http.StatusOK, Profile{})
}

// UpdateProfile updates the profile.
func (u *Users) UpdateProfile(c *gin.Context) {
	var p Profile
	_ = c.ShouldBindJSON(&p)
	c.JSON(http.StatusOK, p)
}

// DeleteProfile godoc
// @Summary  Delete the profile
// @deprecated
func (u *Users) DeleteProfile(c *gin.Context) {
	c.Status(http.StatusNoContent)
}

func main() {
	r := gin.Default()
	u := &Users{}
	r.GET("/v1/profile", u.GetProfileV1)
	r.GET("/profile", u.GetProfile)
	r.PUT("/profile", u.UpdateProfile)
	r.DELETE("/profile", u.DeleteProfile)
	_ = r.Run()
}
