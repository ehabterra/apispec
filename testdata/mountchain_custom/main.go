package main

import "net/http"

type App struct{}

func (a *App) Step(p string) *App               { return a }
func (a *App) Sub(p string) *App                { return a }
func (a *App) Get(p string, h http.HandlerFunc) {}

func h(w http.ResponseWriter, r *http.Request) {}

func register(g *App) {
	g.Get("/x", h)
}

func main() {
	app := &App{}
	register(app.Step("/a").Sub("/b"))
	register(app.Step("/c").Step("/d"))
}
