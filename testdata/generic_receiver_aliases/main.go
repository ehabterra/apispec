package main

import (
	"encoding/json"
	"net/http"

	"github.com/ehabterra/apispec/testdata/generic_receiver_aliases/names"
)

type User struct {
	Name string `json:"name"`
}

type Mapped = string

type Account = User

type Accounts = []User

type AccountPointer = *User

type Listed[T any] = []T

type Field struct {
	M Mapped `json:"m"`
}

type Page[T any] struct {
	Items []T `json:"items"`
}

type Crud[T any] struct{}

func (c *Crud[T]) create(w http.ResponseWriter, r *http.Request) {
	var in T
	_ = json.NewDecoder(r.Body).Decode(&in)
	_ = json.NewEncoder(w).Encode(in)
}

func (c *Crud[T]) page(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Page[T]{})
}

func field(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Field{})
}

func directRaw(w http.ResponseWriter, r *http.Request) {
	var in json.RawMessage
	_ = json.NewDecoder(r.Body).Decode(&in)
	_ = json.NewEncoder(w).Encode(in)
}

func directAccount(w http.ResponseWriter, r *http.Request) {
	var in Account
	_ = json.NewDecoder(r.Body).Decode(&in)
	_ = json.NewEncoder(w).Encode(in)
}

func directAccounts(w http.ResponseWriter, r *http.Request) {
	var in Accounts
	_ = json.NewDecoder(r.Body).Decode(&in)
	_ = json.NewEncoder(w).Encode(in)
}

func directPointer(w http.ResponseWriter, r *http.Request) {
	var in AccountPointer
	_ = json.NewDecoder(r.Body).Decode(&in)
	_ = json.NewEncoder(w).Encode(in)
}

func main() {
	type Local = User

	m := http.NewServeMux()
	m.HandleFunc("GET /field", field)
	m.HandleFunc("POST /mapped", (&Crud[Mapped]{}).create)
	m.HandleFunc("POST /mapped/imported", (&Crud[names.Mapped]{}).create)
	m.HandleFunc("GET /mapped/page", (&Crud[Mapped]{}).page)
	m.HandleFunc("POST /raw", (&Crud[json.RawMessage]{}).create)
	m.HandleFunc("POST /raw/direct", directRaw)
	m.HandleFunc("POST /account", (&Crud[Account]{}).create)
	m.HandleFunc("POST /account/direct", directAccount)
	m.HandleFunc("POST /accounts", (&Crud[Accounts]{}).create)
	m.HandleFunc("POST /accounts/direct", directAccounts)
	m.HandleFunc("POST /pointer", (&Crud[AccountPointer]{}).create)
	m.HandleFunc("POST /pointer/direct", directPointer)
	m.HandleFunc("POST /local", (&Crud[Local]{}).create)
	m.HandleFunc("POST /generic", (&Crud[Listed[User]]{}).create)

	_ = http.ListenAndServe(":8080", m)
}
