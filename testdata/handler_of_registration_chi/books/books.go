// Package books has a handler with the name of one in another package.
package books

import "net/http"

// List lists the books.
func List(w http.ResponseWriter, r *http.Request) { _ = r.URL.Query().Get("book_key") }
