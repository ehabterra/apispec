package main

import (
	"encoding/json"
	"net/http"
	"time"
)

type Cents int

func (c Cents) MarshalText() ([]byte, error) { return []byte("1"), nil }

type Price struct{ Cents }

type Stamp struct{ time.Time }

type StampPointer struct{ *time.Time }

type Nested struct{ Price }

type Opaque struct{ json.Marshaler }

// Envelope carries an event body.
type Envelope struct{ json.RawMessage }

type Code string

func (c Code) MarshalJSON() ([]byte, error) { return []byte(`"c"`), nil }

type Coded struct{ Code }

type Own struct {
	Cents
	Name string `json:"name"`
}

func (o Own) MarshalText() ([]byte, error) { return []byte("own"), nil }

type Event struct {
	time.Time
	Name string `json:"name"`
}

func (e *Event) MarshalJSON() ([]byte, error) { return []byte(`{}`), nil }

type PtrJSON struct {
	Cents
	Name string `json:"name"`
}

func (p *PtrJSON) MarshalJSON() ([]byte, error) { return []byte(`{}`), nil }

type PtrText struct {
	Cents
	Name string `json:"name"`
}

func (p *PtrText) MarshalText() ([]byte, error) { return []byte("own"), nil }

type Left struct{}

func (Left) MarshalText() ([]byte, error) { return nil, nil }

type Right struct{}

func (Right) MarshalText() ([]byte, error) { return nil, nil }

type Both struct {
	Left
	Right
	Name string `json:"name"`
}

// Public writes itself, but is read from its fields.
type Public struct {
	ID int `json:"id"`
}

func (p Public) MarshalJSON() ([]byte, error) { return []byte(`{}`), nil }

// Create is a request body: Name is read although Create would not write it.
type Create struct {
	Public
	Name string `json:"name"`
}

type Holder struct {
	Price        Price        `json:"price"`
	Stamp        Stamp        `json:"stamp"`
	StampPointer StampPointer `json:"stampPointer"`
	Nested       Nested       `json:"nested"`
	Opaque       Opaque       `json:"opaque"`
	Coded        Coded        `json:"coded"`
	Own          Own          `json:"own"`
	Both         Both         `json:"both"`
	Event        Event        `json:"event"`
	PtrJSON      PtrJSON      `json:"ptrJSON"`
	PtrText      PtrText      `json:"ptrText"`
	Envelope     Envelope     `json:"envelope"`
}

func holder(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(Holder{})
}

func create(w http.ResponseWriter, r *http.Request) {
	var in Create
	_ = json.NewDecoder(r.Body).Decode(&in)
}

func main() {
	http.HandleFunc("POST /create", create)
	http.HandleFunc("GET /holder", holder)
	http.ListenAndServe(":8080", nil)
}
