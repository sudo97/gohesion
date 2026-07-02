package svelte

import (
	"ts-cohesion/core"
	"ts-cohesion/frontend"
)

type Frontend struct{}

func NewFrontend() frontend.Frontend {
	return Frontend{}
}

func (Frontend) LanguageID() string {
	return "svelte"
}

func (Frontend) Extensions() []string {
	return []string{".svelte"}
}

func (Frontend) ParseEntries(src string) ([]core.Entry, error) {
	return ParseEntries(src)
}

func (Frontend) AnalyzeUnitsFromString(src string, opts frontend.AnalysisOptions) ([]frontend.UnitAnalysis, error) {
	return AnalyzeUnitsFromString(src, opts)
}
