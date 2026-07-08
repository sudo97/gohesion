package php

import (
	"ts-cohesion/core"
	"ts-cohesion/frontend"
)

type Frontend struct{}

func NewFrontend() frontend.Frontend {
	return Frontend{}
}

func (Frontend) LanguageID() string {
	return "php"
}

func (Frontend) Extensions() []string {
	return []string{".php"}
}

func (Frontend) ParseEntries(src string) ([]core.Entry, error) {
	return ParseEntries(src)
}

func (Frontend) AnalyzeUnitsFromString(src string, opts frontend.AnalysisOptions) ([]frontend.UnitAnalysis, error) {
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
