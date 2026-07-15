package typescript

import (
	"fmt"
	"path/filepath"
	"strings"

	"gohesion/core"
	"gohesion/frontend"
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

const (
	modeFile   = "file"
	modeBarrel = "barrel"
)

func (TSXFrontend) Modes() []string {
	return []string{modeFile, modeBarrel}
}

// Resolve turns the input path into modules.
//
//   - "file" (the default): every source file is its own module.
//   - "barrel": try to recognize barrel files — an index that re-exports from
//     local siblings — and group a barrel with the files it re-exports. Any file
//     that is not part of a barrel falls back to its own single-file module, so
//     a tree with no barrels resolves exactly like file mode.
//
// A resolved module (single- or multi-file) is analyzed as a whole by Analyze.
func (f TSXFrontend) Resolve(fsys frontend.FS, path string, opts frontend.ResolveOptions) ([]frontend.Module, error) {
	if opts.Mode == modeBarrel {
		return f.resolveBarrel(fsys, path)
	}
	return f.resolveFile(fsys, path)
}

// resolveFile treats every TypeScript source file as its own module.
func (f TSXFrontend) resolveFile(fsys frontend.FS, path string) ([]frontend.Module, error) {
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
			Mode:  modeFile,
			Files: []frontend.SourceFile{{Path: p, Src: string(data)}},
		})
		return nil
	})
	if walkErr != nil {
		return nil, walkErr
	}
	return modules, nil
}

func (TSXFrontend) Analyze(m frontend.Module) ([]core.Entry, error) {
	return analyzeModuleFiles(m.Files)
}

func (TSXFrontend) AnalyzeUnits(m frontend.Module, opts frontend.AnalysisOptions) ([]frontend.UnitAnalysis, error) {
	units := make([]frontend.UnitAnalysis, 0)
	for _, file := range m.Files {
		classes, err := AnalyzeClassesFromString(file.Src, opts.MaxCutSize, opts.MinClusterSize)
		if err != nil {
			return nil, err
		}
		for _, class := range classes {
			units = append(units, frontend.UnitAnalysis{
				Kind:    frontend.UnitKindClass,
				Name:    class.ClassName,
				Entries: class.Members,
				Islands: class.Islands,
				Seams:   class.Seams,
			})
		}
	}
	return units, nil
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
