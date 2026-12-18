package main

import (
	"context"
	"encoding/json"
	"net/http"

	coderws "github.com/coder/websocket"
	"github.com/gorilla/mux"
	"github.com/gorilla/websocket"
)

// This file sorts first on purpose: detection makes the first framework it
// sees the primary one, so gorilla/mux leads and gin merges in as a secondary.

var upgrader = websocket.Upgrader{ReadBufferSize: 1024, WriteBufferSize: 1024}

// muxWS upgrades straight in the handler: the endpoint answers 101 and then
// speaks WebSocket, so it has no HTTP response body to document.
func muxWS(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	for {
		mt, msg, err := conn.ReadMessage()
		if err != nil {
			return
		}
		_ = conn.WriteMessage(mt, msg)
	}
}

// muxWSGuarded refuses a request before upgrading it: the 400 is a real HTTP
// response the endpoint sends, beside the 101.
func muxWSGuarded(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("token") == "" {
		http.Error(w, "missing token", http.StatusBadRequest)
		return
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	_ = conn.Close()
}

// serveWS is the helper the handler delegates the upgrade to.
func serveWS(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	_ = conn.Close()
}

// muxWSHelper upgrades one call deeper, through serveWS.
func muxWSHelper(w http.ResponseWriter, r *http.Request) {
	serveWS(w, r)
}

// coderWS accepts the connection with github.com/coder/websocket, a package
// function rather than a method.
func coderWS(w http.ResponseWriter, r *http.Request) {
	c, err := coderws.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer c.CloseNow()
	_ = c.Write(context.Background(), coderws.MessageText, []byte("hi"))
}

// Status is the plain JSON body of the ordinary routes.
type Status struct {
	OK bool `json:"ok"`
}

// mentionsUpgrader holds an Upgrader but never upgrades: the type alone says
// nothing about what the endpoint does.
func mentionsUpgrader(w http.ResponseWriter, _ *http.Request) {
	u := websocket.Upgrader{}
	_ = u.ReadBufferSize
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(Status{OK: true})
}

// protocolSwitch is a house type with a method that happens to be named
// Upgrade. It is not a WebSocket upgrader.
type protocolSwitch struct{ version int }

func (p *protocolSwitch) Upgrade(w http.ResponseWriter, r *http.Request, _ http.Header) error {
	p.version++
	return nil
}

// houseUpgrade calls the unrelated Upgrade and answers with JSON.
func houseUpgrade(w http.ResponseWriter, r *http.Request) {
	p := &protocolSwitch{}
	_ = p.Upgrade(w, r, nil)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(Status{OK: true})
}

// unusedUpgrade upgrades, but nothing calls it from a route.
func unusedUpgrade(w http.ResponseWriter, r *http.Request) {
	conn, _ := upgrader.Upgrade(w, r, nil)
	_ = conn
}

// notUpgrading sits beside unusedUpgrade and never invokes it.
func notUpgrading(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(Status{OK: true})
}

var _ = unusedUpgrade

// muxWSDispatch serves both verbs from one handler: GET upgrades, POST
// creates. The upgrade is the GET arm's, so only the GET operation is a
// WebSocket.
func muxWSDispatch(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		_ = conn.Close()
	case http.MethodPost:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(Status{OK: true})
	}
}

// muxWSDispatchHelper is muxWSDispatch with the upgrade one call deeper: the
// arm holds the call into serveWS, not the Upgrade itself.
func muxWSDispatchHelper(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		serveWS(w, r)
	case http.MethodPost:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(Status{OK: true})
	}
}

// muxWSDispatchDefault upgrades in the default arm, which POST never reaches.
func muxWSDispatchDefault(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(Status{OK: true})
	default:
		serveWS(w, r)
	}
}

// muxWSDispatchEarly upgrades in two places: ahead of the switch, for any
// verb that asks for it, and again in the GET arm. POST can still reach the
// first, so it upgrades too.
func muxWSDispatchEarly(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("stream") == "1" {
		serveWS(w, r)
		return
	}
	switch r.Method {
	case http.MethodGet:
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		_ = conn.Close()
	case http.MethodPost:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(Status{OK: true})
	}
}

// muxWSExplicit is registered once per verb. GET upgrades in the r.Method
// guard and returns; POST falls through to the create, so it is no
// WebSocket even though no arm names it.
func muxWSExplicit(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		_ = conn.Close()
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(Status{OK: true})
}

// muxWSExplicitElse is muxWSExplicit with the create in an else arm.
func muxWSExplicitElse(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		serveWS(w, r)
	} else {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(Status{OK: true})
	}
}

func muxRouter() *mux.Router {
	m := mux.NewRouter()
	m.HandleFunc("/mux/ws", muxWS).Methods(http.MethodGet)
	m.HandleFunc("/mux/ws/guarded", muxWSGuarded).Methods(http.MethodGet)
	m.HandleFunc("/mux/ws/helper", muxWSHelper).Methods(http.MethodGet)
	m.HandleFunc("/coder/ws", coderWS).Methods(http.MethodGet)
	m.HandleFunc("/mux/mentions", mentionsUpgrader).Methods(http.MethodGet)
	m.HandleFunc("/mux/house", houseUpgrade).Methods(http.MethodGet)
	m.HandleFunc("/mux/plain", notUpgrading).Methods(http.MethodGet)
	// No verb: the stock gorilla example. A handshake is always GET (RFC
	// 6455), so the upgrade outranks the POST default.
	m.HandleFunc("/mux/ws/noverb", muxWS)
	// The same through net/http's default mux.
	http.HandleFunc("/std/ws", muxWS)
	// Explicit POST stays POST even on an upgrading handler, and a verb-less
	// handler that never upgrades keeps the POST default.
	m.HandleFunc("/mux/ws/post", muxWS).Methods(http.MethodPost)
	m.HandleFunc("/mux/plain/noverb", notUpgrading)
	// One handler registered both verb-less and with an explicit POST, in
	// either order: both start as POST and must not merge before the upgrade
	// verb settles (the guess becomes GET, the explicit POST stays).
	m.HandleFunc("/mux/ws/both", muxWS)
	m.HandleFunc("/mux/ws/both", muxWS).Methods(http.MethodPost)
	m.HandleFunc("/mux/ws/both/rev", muxWS).Methods(http.MethodPost)
	m.HandleFunc("/mux/ws/both/rev", muxWS)
	// No verb either, but r.Method dispatch splits these per arm.
	m.HandleFunc("/mux/ws/dispatch", muxWSDispatch)
	m.HandleFunc("/mux/ws/dispatch/helper", muxWSDispatchHelper)
	m.HandleFunc("/mux/ws/dispatch/default", muxWSDispatchDefault)
	m.HandleFunc("/mux/ws/dispatch/early", muxWSDispatchEarly)
	// One handler per verb: each registration names its verb, so the
	// handler's dispatch scopes rather than splits.
	m.HandleFunc("/mux/ws/explicit", muxWSExplicit).Methods(http.MethodGet)
	m.HandleFunc("/mux/ws/explicit", muxWSExplicit).Methods(http.MethodPost)
	m.HandleFunc("/mux/ws/explicit/else", muxWSExplicitElse).Methods(http.MethodGet)
	m.HandleFunc("/mux/ws/explicit/else", muxWSExplicitElse).Methods(http.MethodPost)
	return m
}
