package frontend

import (
	"io/fs"
	"os"
	"path/filepath"

	"gohesion/core"
)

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

// SourceFile is a single source file: its path and contents.
type SourceFile struct {
	Path string
	Src  string
}

// Module is one unit of analysis: a named set of source files. Languages that
// treat one file as one module produce modules holding exactly one file; a
// language whose module model spans several files (e.g. a package or a barrel)
// produces modules holding many.
type Module struct {
	Name  string // display label: a file path, or a package/directory name
	Mode  string // the resolution mode that produced this module
	Files []SourceFile
}

// Source returns the contents of the module's first (and, for one-file-per-module
// languages, only) file, or "" when the module holds no files.
func (m Module) Source() string {
	if len(m.Files) == 0 {
		return ""
	}
	return m.Files[0].Src
}

// FS is the filesystem seam used by Resolve. Production code uses OSFileSystem;
// tests can supply an in-memory implementation. It carries file reading and
// traversal only — grouping files into modules is each language's own job.
type FS interface {
	ReadFile(name string) ([]byte, error)
	Stat(name string) (fs.FileInfo, error)
	// WalkFiles invokes fn for every regular file under root, recursively.
	// When root is itself a regular file, fn is invoked once for root.
	WalkFiles(root string, fn func(path string) error) error
}

// OSFileSystem returns an FS backed by the local operating system.
func OSFileSystem() FS { return osFS{} }

// WithIgnore wraps an FS so that WalkFiles skips any file whose base name
// matches one of the given globs (filepath.Match syntax, e.g. "*_test.go").
// ReadFile and Stat pass through unchanged. It applies to every language for
// free, since each frontend discovers its files via WalkFiles. With no patterns
// the original FS is returned unchanged.
func WithIgnore(fsys FS, patterns []string) FS {
	if len(patterns) == 0 {
		return fsys
	}
	return ignoreFS{FS: fsys, patterns: patterns}
}

type ignoreFS struct {
	FS
	patterns []string
}

func (f ignoreFS) WalkFiles(root string, fn func(path string) error) error {
	return f.FS.WalkFiles(root, func(path string) error {
		if f.ignored(path) {
			return nil
		}
		return fn(path)
	})
}

func (f ignoreFS) ignored(path string) bool {
	base := filepath.Base(path)
	for _, pattern := range f.patterns {
		if ok, _ := filepath.Match(pattern, base); ok {
			return true
		}
	}
	return false
}

type osFS struct{}

func (osFS) ReadFile(name string) ([]byte, error) { return os.ReadFile(name) }

func (osFS) Stat(name string) (fs.FileInfo, error) { return os.Stat(name) }

func (osFS) WalkFiles(root string, fn func(path string) error) error {
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		return fn(path)
	})
}

// ResolveOptions configures how an input path is turned into modules.
type ResolveOptions struct {
	// Mode is the language-specific resolution mode; empty selects the default.
	Mode string
}

type Frontend interface {
	LanguageID() string
	Extensions() []string
	// Modes lists the resolution modes this language supports. Modes()[0] is the
	// default used when no specific mode is requested.
	Modes() []string
	// Resolve turns an input path (a file or a directory) into the modules to
	// analyze. Each language owns this end to end: it selects the files that
	// belong to it and groups them into modules according to its own model and
	// the requested options.
	Resolve(fsys FS, path string, opts ResolveOptions) ([]Module, error)
	// Analyze parses one resolved module into its declaration-dependency graph.
	Analyze(m Module) ([]core.Entry, error)
}

type NestedUnitAnalyzer interface {
	AnalyzeUnits(m Module, opts AnalysisOptions) ([]UnitAnalysis, error)
}
