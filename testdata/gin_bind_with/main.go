// Fixture for issue #1080: gin's MustBindWith, ShouldBindWith, BindWith,
// ShouldBindBodyWith and their short forms read a request body (or query/header
// parameters when handed binding.Query / binding.Header), with the second
// argument naming the media type.
package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
)

type Item struct {
	Name string `json:"name" xml:"name" yaml:"name" toml:"name" form:"name" binding:"required"`
}

type UploadForm struct {
	Title string `json:"title" form:"title" binding:"required"`
}

type SearchQuery struct {
	Q     string `form:"q" binding:"required"`
	Limit int    `form:"limit"`
}

type TenantHeader struct {
	Tenant string `header:"X-Tenant" binding:"required"`
}

type JSONPayload struct {
	Title string `json:"title" binding:"required"`
}

type FormPayload struct {
	Label string `json:"label" form:"label" binding:"required"`
}

// bind is the issue's reproduction: a helper switching on Content-Type to pick
// between binding.JSON and binding.Form.
func bind(ctx *gin.Context, obj any) error {
	switch ctx.ContentType() {
	case binding.MIMEJSON:
		return ctx.MustBindWith(obj, binding.JSON)
	default:
		return ctx.MustBindWith(obj, binding.Form)
	}
}

func create(c *gin.Context) {
	var in Item
	if err := bind(c, &in); err != nil {
		return
	}
	c.JSON(http.StatusOK, in)
}

func createXML(c *gin.Context) {
	var in Item
	if err := c.ShouldBindWith(&in, binding.XML); err != nil {
		return
	}
	c.JSON(http.StatusOK, in)
}

func createYAML(c *gin.Context) {
	var in Item
	if err := c.MustBindWith(&in, binding.YAML); err != nil {
		return
	}
	c.JSON(http.StatusOK, in)
}

func createTOML(c *gin.Context) {
	var in Item
	if err := c.ShouldBindWith(&in, binding.TOML); err != nil {
		return
	}
	c.JSON(http.StatusOK, in)
}

func createMultipart(c *gin.Context) {
	var in UploadForm
	if err := c.ShouldBindWith(&in, binding.FormMultipart); err != nil {
		return
	}
	c.JSON(http.StatusOK, in)
}

func createFormPost(c *gin.Context) {
	var in Item
	if err := c.MustBindWith(&in, binding.FormPost); err != nil {
		return
	}
	c.JSON(http.StatusOK, in)
}

func createLegacyBindWith(c *gin.Context) {
	var in Item
	if err := c.BindWith(&in, binding.JSON); err != nil {
		return
	}
	c.JSON(http.StatusOK, in)
}

func createBodyWith(c *gin.Context) {
	var in Item
	if err := c.ShouldBindBodyWith(&in, binding.JSON); err != nil {
		return
	}
	c.JSON(http.StatusOK, in)
}

func createBodyWithJSON(c *gin.Context) {
	var in Item
	if err := c.ShouldBindBodyWithJSON(&in); err != nil {
		return
	}
	c.JSON(http.StatusOK, in)
}

func createBodyWithXML(c *gin.Context) {
	var in Item
	if err := c.ShouldBindBodyWithXML(&in); err != nil {
		return
	}
	c.JSON(http.StatusOK, in)
}

func createBodyWithYAML(c *gin.Context) {
	var in Item
	if err := c.ShouldBindBodyWithYAML(&in); err != nil {
		return
	}
	c.JSON(http.StatusOK, in)
}

func createBodyWithTOML(c *gin.Context) {
	var in Item
	if err := c.ShouldBindBodyWithTOML(&in); err != nil {
		return
	}
	c.JSON(http.StatusOK, in)
}

func createShortXML(c *gin.Context) {
	var in Item
	if err := c.ShouldBindXML(&in); err != nil {
		return
	}
	c.JSON(http.StatusOK, in)
}

func createBind(c *gin.Context) {
	var in Item
	if err := c.Bind(&in); err != nil {
		return
	}
	c.JSON(http.StatusOK, in)
}

func searchItems(c *gin.Context) {
	var q SearchQuery
	if err := c.ShouldBindWith(&q, binding.Query); err != nil {
		return
	}
	c.JSON(http.StatusOK, []Item{})
}

func checkHeaders(c *gin.Context) {
	var h TenantHeader
	if err := c.MustBindWith(&h, binding.Header); err != nil {
		return
	}
	c.JSON(http.StatusOK, Item{})
}

// bindWith forwards both the destination and the binder from the caller.
func bindWith(c *gin.Context, obj any, b binding.Binding) error {
	return c.ShouldBindWith(obj, b)
}

func wrappedQuery(c *gin.Context) {
	var q SearchQuery
	if err := bindWith(c, &q, binding.Query); err != nil {
		return
	}
	c.JSON(http.StatusOK, []Item{})
}

func wrappedXML(c *gin.Context) {
	var in Item
	if err := bindWith(c, &in, binding.XML); err != nil {
		return
	}
	c.JSON(http.StatusOK, in)
}

type customBinder struct{}

func (customBinder) Name() string                  { return "custom" }
func (customBinder) Bind(*http.Request, any) error { return nil }

func createCustom(c *gin.Context) {
	var in Item
	if err := c.ShouldBindWith(&in, customBinder{}); err != nil {
		return
	}
	c.JSON(http.StatusOK, in)
}

// Binder tests method-receiver wrapper detection alongside explicit binders.
type Binder struct{}

func (b *Binder) BindQuery(c *gin.Context, dst any) error {
	return c.ShouldBindWith(dst, binding.Query)
}

func (b *Binder) BindXML(c *gin.Context, dst any) error {
	return c.ShouldBindWith(dst, binding.XML)
}

func (b *Binder) BindDynamic(c *gin.Context, dst any, bb binding.Binding) error {
	return c.ShouldBindWith(dst, bb)
}

func (b *Binder) BindEither(c *gin.Context, dst any) error {
	switch c.ContentType() {
	case binding.MIMEJSON:
		return c.MustBindWith(dst, binding.JSON)
	default:
		return c.MustBindWith(dst, binding.Form)
	}
}

func methodQuery(c *gin.Context) {
	var q SearchQuery
	if err := (&Binder{}).BindQuery(c, &q); err != nil {
		return
	}
	c.JSON(http.StatusOK, []Item{})
}

func methodXML(c *gin.Context) {
	var in Item
	if err := (&Binder{}).BindXML(c, &in); err != nil {
		return
	}
	c.JSON(http.StatusOK, in)
}

func methodDynamicQuery(c *gin.Context) {
	var q SearchQuery
	if err := (&Binder{}).BindDynamic(c, &q, binding.Query); err != nil {
		return
	}
	c.JSON(http.StatusOK, []Item{})
}

func methodDynamicXML(c *gin.Context) {
	var in Item
	if err := (&Binder{}).BindDynamic(c, &in, binding.XML); err != nil {
		return
	}
	c.JSON(http.StatusOK, in)
}

func methodEither(c *gin.Context) {
	var in Item
	if err := (&Binder{}).BindEither(c, &in); err != nil {
		return
	}
	c.JSON(http.StatusOK, in)
}

func localVarBinder(c *gin.Context) {
	var in Item
	b := binding.XML
	if err := c.ShouldBindWith(&in, b); err != nil {
		return
	}
	c.JSON(http.StatusOK, in)
}

func distinctMultiFormat(c *gin.Context) {
	if c.ContentType() == binding.MIMEJSON {
		var jp JSONPayload
		if err := c.ShouldBindWith(&jp, binding.JSON); err != nil {
			return
		}
		c.JSON(http.StatusOK, jp)
		return
	}
	var fp FormPayload
	if err := c.ShouldBindWith(&fp, binding.Form); err != nil {
		return
	}
	c.JSON(http.StatusOK, fp)
}

type Base struct {
	ID int `json:"id" form:"base_id" xml:"base_id"`
}

type Count struct {
	Value int `json:"value,string" xml:"value"`
}

func shadowed(c *gin.Context) {
	var in Count
	var chosen binding.Binding = binding.XML
	{
		chosen := binding.Query
		_ = chosen
	}
	_ = c.ShouldBindWith(&in, chosen)
}

type Tagged struct {
	Base
	Title  string `json:"title" form:"item" xml:"entry" binding:"required"`
	Hidden string `json:"hidden" form:"-" xml:"-"`
}

func tagged(c *gin.Context) {
	var in Tagged
	switch c.ContentType() {
	case binding.MIMEJSON:
		_ = c.ShouldBindWith(&in, binding.JSON)
	case binding.MIMEXML:
		_ = c.ShouldBindWith(&in, binding.XML)
	case binding.MIMEMultipartPOSTForm:
		_ = c.ShouldBindWith(&in, binding.FormMultipart)
	default:
		_ = c.ShouldBindWith(&in, binding.Form)
	}
	c.JSON(http.StatusOK, in)
}

func savedBinder(c *gin.Context) {
	var in Item
	var b binding.Binding = binding.XML
	saved := b
	b = binding.Query
	_ = b
	_ = c.ShouldBindWith(&in, saved)
}

func normalize(binding.Binding) binding.Binding { return binding.JSON }

func (b *Binder) BindNormalized(c *gin.Context, dst any, bb binding.Binding) error {
	return c.ShouldBindWith(dst, normalize(bb))
}

func normalizedBinder(c *gin.Context) {
	var in Item
	_ = (&Binder{}).BindNormalized(c, &in, binding.XML)
}

type Code string

type WithCode struct {
	Code
	Name string `json:"item_name" xml:"name" form:"name"`
}

// Deprecated: use WithCode instead.
type LegacyInput struct {
	Count int `json:"count,string" xml:"count"`
}

func dynamicBinding(c *gin.Context) {
	var in Item
	var b binding.Binding
	switch c.ContentType() {
	case binding.MIMEJSON:
		b = binding.JSON
	default:
		b = binding.Form
	}
	_ = c.ShouldBindWith(&in, b)
}

func conditionalBinding(c *gin.Context) {
	var in Item
	var b binding.Binding = binding.JSON
	if c.Request.ContentLength == 0 {
		b = binding.Query
	}
	_ = c.ShouldBindWith(&in, b)
}

func mapOrStruct(c *gin.Context) {
	if c.ContentType() == binding.MIMEJSON {
		var m map[string]string
		_ = c.ShouldBindJSON(&m)
	} else {
		var in Item
		_ = c.ShouldBindXML(&in)
	}
}

func main() {
	r := gin.Default()
	r.POST("/tagged", tagged)
	r.POST("/shadowed", shadowed)
	r.POST("/saved", savedBinder)
	r.POST("/normalized", normalizedBinder)
	r.POST("/items", create)
	r.POST("/xml", createXML)
	r.POST("/yaml", createYAML)
	r.POST("/toml", createTOML)
	r.POST("/multipart", createMultipart)
	r.POST("/form-post", createFormPost)
	r.POST("/legacy-bind-with", createLegacyBindWith)
	r.POST("/body-with", createBodyWith)
	r.POST("/body-with-json", createBodyWithJSON)
	r.POST("/body-with-xml", createBodyWithXML)
	r.POST("/body-with-yaml", createBodyWithYAML)
	r.POST("/body-with-toml", createBodyWithTOML)
	r.POST("/short-xml", createShortXML)
	r.POST("/bind", createBind)
	r.GET("/search", searchItems)
	r.GET("/headers", checkHeaders)
	r.GET("/wrapped-query", wrappedQuery)
	r.POST("/wrapped-xml", wrappedXML)
	r.POST("/custom", createCustom)
	r.GET("/method-query", methodQuery)
	r.POST("/method-xml", methodXML)
	r.GET("/method-dynamic-query", methodDynamicQuery)
	r.POST("/method-dynamic-xml", methodDynamicXML)
	r.POST("/method-either", methodEither)
	r.POST("/local-var-binder", localVarBinder)
	r.POST("/distinct-multi", distinctMultiFormat)
	r.GET("/auto-get", func(c *gin.Context) { var q SearchQuery; _ = c.Bind(&q) })
	r.GET("/should-get", func(c *gin.Context) { var q SearchQuery; _ = c.ShouldBind(&q) })
	r.GET("/form-get", func(c *gin.Context) { var q SearchQuery; _ = c.ShouldBindWith(&q, binding.Form) })
	r.POST("/dynamic-binder", dynamicBinding)
	r.POST("/conditional-binder", conditionalBinding)
	r.POST("/map-or-struct", mapOrStruct)
	r.POST("/scalar-xml", func(c *gin.Context) { var in WithCode; _ = c.ShouldBindXML(&in) })
	r.POST("/scalar-form", func(c *gin.Context) { var in WithCode; _ = c.ShouldBindWith(&in, binding.Form) })
	r.POST("/old-input", func(c *gin.Context) { var in LegacyInput; _ = c.ShouldBindXML(&in) })

	// One registration, several verbs: gin reads no body for Bind or ShouldBind
	// on GET, and does for the others.
	r.Match([]string{"GET", "POST"}, "/match-get-post", verbsBound)
	r.Match([]string{http.MethodGet, http.MethodPatch}, "/match-get-patch", verbsShouldBind)
	r.Match([]string{http.MethodPatch, http.MethodGet}, "/match-patch-get", verbsShouldBind)
	r.Any("/any-body", verbsAny)
	// The same through a method that wraps the call.
	var reader Reader
	r.Match([]string{"GET", "PUT"}, "/wrapped-match", reader.handle)
	r.GET("/wrapped-get", reader.get)
	r.GET("/form-post-get", func(c *gin.Context) { var q SearchQuery; _ = c.ShouldBindWith(&q, binding.FormPost) })

	// XML and YAML bodies list no field names, only their shape, except under
	// BindXML and BindYAML. A form lists them where it lays out as JSON does.
	r.POST("/nested-xml", func(c *gin.Context) { var in Nested; _ = c.ShouldBindXML(&in) })
	r.POST("/nested-form", func(c *gin.Context) { var in Nested; _ = c.ShouldBindWith(&in, binding.Form) })
	r.POST("/nested-yaml", func(c *gin.Context) { var in Nested; _ = c.ShouldBindYAML(&in) })
	r.POST("/list-yaml", func(c *gin.Context) { var in []FormPayload; _ = c.ShouldBindYAML(&in) })
	r.POST("/map-yaml", func(c *gin.Context) { var in map[string]int; _ = c.ShouldBindYAML(&in) })
	r.POST("/named-list-yaml", func(c *gin.Context) { var in Payloads; _ = c.ShouldBindYAML(&in) })
	r.POST("/custom-yaml", func(c *gin.Context) { var in Scalar; _ = c.ShouldBindYAML(&in) })
	r.POST("/old-yaml", func(c *gin.Context) { var in Nested; _ = c.BindYAML(&in) })
	r.POST("/old-xml", func(c *gin.Context) { var in Nested; _ = c.BindXML(&in) })

	// TOML has names of its own; a struct nested in it has too.
	r.POST("/tagged-toml", func(c *gin.Context) { var in Quoted; _ = c.ShouldBindWith(&in, binding.TOML) })
	r.POST("/nested-toml", func(c *gin.Context) { var in Nested; _ = c.ShouldBindTOML(&in) })
	r.POST("/list-toml", func(c *gin.Context) { var in WithList; _ = c.ShouldBindTOML(&in) })
	r.POST("/one-toml", func(c *gin.Context) { var in WithChild; _ = c.ShouldBindTOML(&in) })
	// json's ",string" says nothing about a form.
	r.POST("/quoted-form", func(c *gin.Context) { var in Quoted; _ = c.ShouldBindWith(&in, binding.Form) })
	// The same path for GET alone in one branch, and for two verbs in the other.
	if gin.Mode() == gin.TestMode {
		r.GET("/maybe-post", verbsBound)
	} else {
		r.Match([]string{"GET", "POST"}, "/maybe-post", verbsBound)
	}
	// Any value can be decoded into an interface.
	r.POST("/payload-yaml", func(c *gin.Context) { var in Payload; _ = c.ShouldBindWith(&in, binding.YAML) })
	_ = r.Run()
}

type Payload interface{}

type Quoted struct {
	EmbeddedBase
	Count int    `json:"count,string" form:"count" toml:"total"`
	Plain string `json:"plain"`
}

type WithChild struct {
	Child Child `json:"child" toml:"kid"`
}

type WithList struct {
	Items []Child `toml:"items"`
}

func verbsBound(c *gin.Context)      { var in FormPayload; _ = c.Bind(&in) }
func verbsShouldBind(c *gin.Context) { var in FormPayload; _ = c.ShouldBind(&in) }
func verbsAny(c *gin.Context)        { var in FormPayload; _ = c.ShouldBind(&in) }

type EmbeddedBase struct {
	ID string `json:"id" form:"base_id" xml:"base_id"`
}

type Child struct {
	Value string `json:"json_value" form:"value" xml:"value"`
}

type Nested struct {
	EmbeddedBase `form:"base" xml:"base"`
	Child        Child `json:"child" form:"child" xml:"child"`
}

type Payloads []FormPayload

// Scalar reads itself from a YAML scalar.
type Scalar struct{ Value string }

func (s *Scalar) UnmarshalYAML(decode func(any) error) error { return decode(&s.Value) }

type Reader struct{}

func (Reader) read(c *gin.Context, v any) error { return c.ShouldBind(v) }
func (r Reader) handle(c *gin.Context)          { var in FormPayload; _ = r.read(c, &in) }
func (r Reader) get(c *gin.Context)             { var in FormPayload; _ = r.read(c, &in) }
