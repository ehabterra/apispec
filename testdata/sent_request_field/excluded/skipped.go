package excluded

import "net/http"

func (c *client) forward(r *http.Request) { c.req = r }
