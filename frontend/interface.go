package frontend

import "ts-cohesion/core"

type UnitKind string

const (
	UnitKindClass UnitKind = "class"
)

type AnalysisOptions struct {
	MaxCutSize     int
	MinClusterSize int
}

type UnitAnalysis struct {
	Kind    UnitKind
	Name    string
	Entries []core.Entry
	Islands core.Islands
	Seams   []core.Islands
}

func (u UnitAnalysis) Cohesion() float64 {
	return u.Islands.Cohesion()
}

type Frontend interface {
	LanguageID() string
	Extensions() []string
	ParseEntries(src string) ([]core.Entry, error)
}

type NestedUnitAnalyzer interface {
	AnalyzeUnitsFromString(src string, opts AnalysisOptions) ([]UnitAnalysis, error)
}
