package frontend

import "ts-cohesion/core"

type ClassAnalysis struct {
	ClassName string
	Members   []core.Entry
	Islands   core.Islands
	Seams     []core.Islands
}

func (c ClassAnalysis) Cohesion() float64 {
	return c.Islands.Cohesion()
}

type Frontend interface {
	LanguageID() string
	Extensions() []string
	ParseEntries(src string) ([]core.Entry, error)
	AnalyzeClassesFromString(src string, maxCutSize int, minClusterSize int) ([]ClassAnalysis, error)
}
