// Fixture for issue #358: a Go `Deprecated:` doc paragraph marks the operation,
// property or component schema deprecated. net/http with package-level func
// handlers; deprecated_handlers_gin covers method handlers on a struct.
//
// Each negative handler carries a shape that mentions deprecation without being
// the convention, and must stay current.
package main

import (
	"encoding/json"
	"net/http"
)

// CreateOrder is the order request body.
type CreateOrder struct {
	// Item is the catalogue item to order.
	Item string `json:"item"`

	// Coupon is a discount code.
	//
	// Deprecated: discounts are applied at checkout; this field is ignored.
	Coupon string `json:"coupon"`

	// Notes replace the deprecated `comment` field. Not itself deprecated.
	Notes string `json:"notes"`

	// Legacy is an embedded legacy record, documented as a $ref property.
	//
	// Deprecated: use Item.
	Legacy *LegacyOrder `json:"legacy,omitempty"`

	// Current reuses the deprecated type without deprecating the field: the
	// component carries the flag, this property must not.
	Current *LegacyOrder `json:"current,omitempty"`

	// Shipping is a tagged embed: one property, documented like a named field.
	//
	// Deprecated: use the address on the customer.
	Address `json:"shipping"`

	// Deprecated: an untagged struct embed is promoted; it has no property of
	// its own, so this flags nothing and its fields stay current.
	Audit

	// Deprecated: send the reference in the path.
	OrderRef
}

// Address is a delivery address, current in its own right.
type Address struct {
	Street string `json:"street"`
}

// Audit records who placed an order.
type Audit struct {
	CreatedBy string `json:"created_by"`
}

// OrderRef is an external order reference.
type OrderRef string

// LegacyOrder is the v1 order shape.
//
// Deprecated: use CreateOrder.
type LegacyOrder struct {
	SKU string `json:"sku"`
}

// Order is a placed order.
type Order struct {
	ID string `json:"id"`
}

// listOrdersV1 lists every order.
//
// Deprecated: use GET /orders, which paginates.
func listOrdersV1(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode([]Order{})
}

// Deprecated: use POST /orders.
func createOrderV1(w http.ResponseWriter, r *http.Request) {
	var in LegacyOrder
	_ = json.NewDecoder(r.Body).Decode(&in)
	_ = json.NewEncoder(w).Encode(Order{})
}

// listOrders returns items. This replaces the deprecated ListV1.
func listOrders(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode([]Order{})
}

// createOrder places an order.
//
// deprecated: lowercase is not the convention.
func createOrder(w http.ResponseWriter, r *http.Request) {
	var in CreateOrder
	_ = json.NewDecoder(r.Body).Decode(&in)
	_ = json.NewEncoder(w).Encode(Order{})
}

// getOrder is not Deprecated: here, because the marker is mid-line.
func getOrder(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Order{})
}

// deleteOrder godoc
// @Summary     Cancel an order
// @Deprecated
// @Router      /orders/{id} [delete]
func deleteOrder(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/orders", listOrdersV1)
	mux.HandleFunc("POST /v1/orders", createOrderV1)
	mux.HandleFunc("GET /orders", listOrders)
	mux.HandleFunc("POST /orders", createOrder)
	mux.HandleFunc("GET /orders/{id}", getOrder)
	mux.HandleFunc("DELETE /orders/{id}", deleteOrder)
	_ = http.ListenAndServe(":8080", mux)
}
