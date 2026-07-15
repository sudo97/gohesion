package svelte

import (
	"fmt"
	"path/filepath"
	"strings"

	"gohesion/core"
	"gohesion/frontend"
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

func (Frontend) Modes() []string {
	return []string{"file"}
}

// Resolve treats every Svelte component file as its own module.
func (f Frontend) Resolve(fsys frontend.FS, path string, _ frontend.ResolveOptions) ([]frontend.Module, error) {
	var modules []frontend.Module
	walkErr := fsys.WalkFiles(path, func(p string) error {
		if !matchesExtension(p, f.Extensions()) {
			return nil
		}
		data, err := fsys.ReadFile(p)
		if err != nil {
			return fmt.Errorf("error reading %q: %w", p, err)
		}
		modules = append(modules, frontend.Module{
			Name:  p,
			Mode:  "file",
			Files: []frontend.SourceFile{{Path: p, Src: string(data)}},
		})
		return nil
	})
	if walkErr != nil {
		return nil, walkErr
	}
	return modules, nil
}

func (Frontend) Analyze(m frontend.Module) ([]core.Entry, error) {
	return ParseEntries(m.Source())
}

func (Frontend) AnalyzeUnits(m frontend.Module, opts frontend.AnalysisOptions) ([]frontend.UnitAnalysis, error) {
	return AnalyzeUnitsFromString(m.Source(), opts)
}

func matchesExtension(path string, extensions []string) bool {
	got := strings.ToLower(filepath.Ext(path))
	for _, ext := range extensions {
		if got == strings.ToLower(ext) {
			return true
		}
	}
	return false
}
