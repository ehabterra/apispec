// A struct field such as response.Page[Item] names the Item of the package the
// field is written in, not the one of package response.
package main

import (
	"encoding/json"
	"net/http"

	"github.com/ehabterra/apispec/testdata/generic_args_across_packages/orders"
	"github.com/ehabterra/apispec/testdata/generic_args_across_packages/response"
)

type Item struct {
	Name string `json:"name"`
}

type Out struct {
	Page   response.Page[Item]                `json:"page"`
	List   response.List[Item]                `json:"list"`
	Nested response.List[response.List[Item]] `json:"nested"`
	Theirs response.List[response.Item]       `json:"theirs"`
	Report orders.Report[Item]                `json:"report"`
}

func main() {
	http.HandleFunc("GET /out", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(Out{})
	})
	_ = http.ListenAndServe(":8080", nil)
}
