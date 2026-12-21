package models

type Article struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
}

var Default = Article{}
