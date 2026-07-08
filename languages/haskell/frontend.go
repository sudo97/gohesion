package haskell

import (
	"ts-cohesion/core"
	"ts-cohesion/frontend"
)

type Frontend struct{}

func NewFrontend() frontend.Frontend {
	return Frontend{}
}

func (Frontend) LanguageID() string {
	return "haskell"
}

func (Frontend) Extensions() []string {
	return []string{".hs", ".lhs"}
}

func (Frontend) ParseEntries(src string) ([]core.Entry, error) {
	return ParseEntries(src)
}
