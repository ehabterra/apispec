package lib

import "net/http"

type B struct{ f http.Handler }

func New(f http.Handler) *B                   { return &B{f} }
func (b *B) Name(s string) *B                 { return b }
func (b *B) Build() http.Handler              { return b.f }
func (b *B) Then(h http.Handler) http.Handler { return h }
