// Copyright 2026 Ehab Terra
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package overwritten

import "net/http"

type client struct{ req *http.Request }

type direct struct{ req *http.Request }

func newClient() *client {
	req, _ := http.NewRequest("GET", "http://billing.internal/invoices", nil)
	return &client{req: req}
}

func Handle(w http.ResponseWriter, r *http.Request) {
	o := &direct{}
	o.req, _ = http.NewRequest("GET", "http://billing.internal/invoices", nil)
	*o.req = *r
	_ = o.req.URL.Query().Get("field")

	c := newClient()
	p := c.req
	*p = *r
	_ = c.req.URL.Query().Get("pointer")

	resp, err := http.Get("http://billing.internal/invoices")
	if err != nil {
		return
	}
	alias := resp
	*alias = http.Response{Request: r}
	_ = resp.Request.URL.Query().Get("response")
	w.WriteHeader(204)
}

type holder interface{ Req() *http.Request }

func Restore(to holder, r *http.Request) {
	*to.Req() = *r
}
