// Package json shares its name with encoding/json.
package json

// RawMessage is written as an object, not as arbitrary JSON.
type RawMessage struct {
	Text string `json:"text"`
}
