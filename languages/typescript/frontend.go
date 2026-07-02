package typescript

import (
	"ts-cohesion/core"
	"ts-cohesion/frontend"
)

type TSXFrontend struct{}

func NewFrontend() frontend.Frontend {
	return TSXFrontend{}
}

func (TSXFrontend) LanguageID() string {
	return "typescript"
}

func (TSXFrontend) Extensions() []string {
	return []string{".ts", ".tsx", ".mts", ".cts"}
}

func (TSXFrontend) ParseEntries(src string) ([]core.Entry, error) {
	return ParseEntries(src)
}

func (TSXFrontend) AnalyzeUnitsFromString(src string, opts frontend.AnalysisOptions) ([]frontend.UnitAnalysis, error) {
	classes, err := AnalyzeClassesFromString(src, opts.MaxCutSize, opts.MinClusterSize)
	if err != nil {
		return nil, err
	}

	units := make([]frontend.UnitAnalysis, 0, len(classes))
	for _, class := range classes {
		units = append(units, frontend.UnitAnalysis{
			Kind:    frontend.UnitKindClass,
			Name:    class.ClassName,
			Entries: class.Members,
			Islands: class.Islands,
			Seams:   class.Seams,
		})
	}
	return units, nil
}
