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

func (TSXFrontend) AnalyzeClassesFromString(src string, maxCutSize int, minClusterSize int) ([]frontend.ClassAnalysis, error) {
	return AnalyzeClassesFromString(src, maxCutSize, minClusterSize)
}
