// Fixture: router groups held in package-level variables, set up by one
// function and registered on by another (issue #582).
//
//	/api/inline        Setup registers on the group it just assigned
//	/api/same          RegisterLocal, another file of package server, reads API
//	/api/cross         routes.Register reads server.API across packages
//	/admin/dash        admin has its own package var API — not server's
//	/admin/cross       routes.Register reads admin.API
//	/local/shadow      a local named API shadows the package var
//	/api/method        a method reads server.API
//	/api/helped        server.API is passed to a helper that registers on it
//	/api/helped-local  the same, read bare inside package server
//	/api/forwarded     the same, through a helper forwarding it to another;
//	/loc/forwarded     a local through that helper, beside it
//	/p1, /p2, /with    Plugin and RegisterWith read their own parameters: the
//	                   calls keep their invocation, and with it no prefix (see
//	                   the test)
//	/ambig             Ambig is assigned two different groups: no prefix is
//	                   honest, either one would be a guess
//	/twice, /inited    the same for a var assigned twice in one function, and
//	                   for one reassigned after its declaration's initializer
//	/tuple-inited      and for one declared as one result of a multi-value call
//	/v1/ret/direct     Ret holds the group newRet builds on V1 and returns:
//	/v1/ret/forwarded  read directly, through the forwarding helper, and as a
//	/v1/ret/local-ret  local assigned newRet's result
//	/api/at            server.API handed, with a path and a handler, to a
//	/api/at-local      helper registering all three; and read bare
//	/api/identity      server.API returned through a helper returning its
//	/api/identity-local argument; and read bare
//	/at-field, /field  the same two helpers handed a group held in a field:
//	                   never server.API's prefix
//	/paren             Paren is written twice, once as `(Paren) = …`
//	/second/second-route Second holds the second result of a call made in
//	                   another package
package main

import (
	"github.com/ehabterra/apispec/testdata/package_var_group/admin"
	"github.com/ehabterra/apispec/testdata/package_var_group/routes"
	"github.com/ehabterra/apispec/testdata/package_var_group/server"
)

func main() {
	server.Setup()
	server.SetupA()
	server.SetupB()
	server.SetupTwice()
	server.SetupInited()
	server.SetupTupleInited()
	server.SetupReturned()
	admin.Setup()
	server.SetupParenA()
	server.SetupParenB()
	routes.SetupPair()

	server.RegisterLocal()
	server.Shadow()
	routes.Register()
	admin.Register()
	routes.RegisterPlugins()
	h := &routes.Handlers{}
	h.Mount()
	routes.RegisterWith(h)
	routes.Pass()
	server.PassLocal()
	server.RegisterReturned()
	routes.PassAt()
	routes.RegisterIdentity()
	routes.RegisterField()
	server.RegisterMore()
	server.PassAtLocal()

	_ = server.Engine.Run(":8080")
}
