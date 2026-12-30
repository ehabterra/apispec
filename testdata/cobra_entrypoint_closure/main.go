// Fixture for #1086: a cobra command whose Run literal starts a server through
// a function that returns a closure, which mounts a router with a helper. The
// closure is handed to a function and never called by name, so the only way
// from the command to the mount is that the closure's body belongs to the
// function that wrote it. Nothing in this module calls the command: cobra
// does.
package main

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/spf13/cobra"
)

func ok(w http.ResponseWriter, r *http.Request) {}

type Server struct{ router chi.Router }

func NewServer() *Server {
	s := &Server{router: chi.NewRouter()}
	return s
}

func (s *Server) MountRouter(prefix string, sub http.Handler) {
	s.router.Group(func(r chi.Router) {
		r.Mount(prefix, sub)
	})
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.router.ServeHTTP(w, r) }

func api() http.Handler {
	r := chi.NewRouter()
	r.Get("/ping", ok)
	r.Post("/items", ok)
	return r
}

// startServer returns the closure that runs the server.
func startServer() func() error {
	return func() error {
		s := NewServer()
		s.MountRouter("/api", api())
		return http.ListenAndServe(":8080", s)
	}
}

// runAfter calls f later, as an error group does.
func runAfter(f func() error) {
	time.AfterFunc(time.Second, func() { _ = f() })
}

var serveCmd = &cobra.Command{
	Use: "serve",
	Run: func(cmd *cobra.Command, args []string) {
		runAfter(startServer())
	},
}

// versionCmd registers nothing: it must not become a root.
var versionCmd = &cobra.Command{
	Use: "version",
	Run: func(cmd *cobra.Command, args []string) { println("v1") },
}

func main() {
	root := &cobra.Command{Use: "app"}
	root.AddCommand(serveCmd, versionCmd)
	_ = root.Execute()
}
