// Package lab holds what the experiments share: file selection, running the
// gohesion CLI, decoding its JSON and simple statistics. It contains no analysis
// logic of its own.
package lab

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
)

type Member struct {
	ID   int    `json:"id"`
	Decl string `json:"decl"`
	Line int    `json:"line"`
	Col  int    `json:"col"`
}

type CutEdge struct {
	FromDecl      string `json:"fromDecl"`
	FromLine      int    `json:"fromLine"`
	ToDecl        string `json:"toDecl"`
	ToLine        int    `json:"toLine"`
	Bidirectional bool   `json:"bidirectional"`
}

type Seam struct {
	LeftSize  int       `json:"leftSize"`
	RightSize int       `json:"rightSize"`
	CutSize   int       `json:"cutSize"`
	CutEdges  []CutEdge `json:"cutEdges"`
}

type Group struct {
	Members []Member `json:"members"`
	Seams   []Seam   `json:"seams"`
}

// Analysis is the part of the CLI's JSON document the experiments read.
type Analysis struct {
	NumGroups  int      `json:"numGroups"`
	Cohesion   float64  `json:"cohesion"`
	Normalized *float64 `json:"normalizedCohesion"`
	Trivial    bool     `json:"trivial"`
	Groups     []Group  `json:"groups"`
}

// Module is one analysed file. Raw is the CLI's JSON, untouched.
type Module struct {
	File string          `json:"file"`
	Raw  json.RawMessage `json:"analysis"`
	A    Analysis        `json:"-"`
}

func (m Module) N() int {
	n := 0
	for _, g := range m.A.Groups {
		n += len(g.Members)
	}
	return n
}

func (m Module) Seams() []Seam {
	var out []Seam
	for _, g := range m.A.Groups {
		out = append(out, g.Seams...)
	}
	return out
}

// Isolated counts the declarations that form an island of their own.
func (m Module) Isolated() int {
	n := 0
	for _, g := range m.A.Groups {
		if len(g.Members) == 1 {
			n++
		}
	}
	return n
}

// Run is one project's raw output file.
type Run struct {
	Project    string   `json:"project"`
	Commit     string   `json:"commit"`
	Language   string   `json:"language"`
	MaxCut     int      `json:"maxCut"`
	MinCluster int      `json:"minCluster"`
	Modules    []Module `json:"modules"`
}

// Dir is paper/results, located from this source file so that experiments can
// be started from any directory inside the repository.
func Dir() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Dir(filepath.Dir(file))
}

func Src(project string) string { return filepath.Join(Dir(), ".work", "src", project) }
func Binary() string            { return filepath.Join(Dir(), ".work", "gohesion") }

func Check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func Commit(project string) string {
	out, err := exec.Command("git", "-C", Src(project), "rev-parse", "HEAD").Output()
	Check(err)
	return strings.TrimSpace(string(out))
}

// Files lists the project's files under sub that keep accepts, as sorted
// slash-separated paths relative to the project root.
func Files(project, sub string, keep func(path string) bool) []string {
	root := Src(project)
	var files []string
	Check(filepath.WalkDir(filepath.Join(root, sub), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == "node_modules" {
			return filepath.SkipDir
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.Type().IsRegular() && keep(rel) {
			files = append(files, rel)
		}
		return nil
	}))
	sort.Strings(files)
	return files
}

// AnalyzeFile runs the CLI in single-file JSON mode.
func AnalyzeFile(language, path string, maxCut, minCluster int) (json.RawMessage, error) {
	cmd := exec.Command(Binary(), "-language", language, "-json",
		"-max-cut", fmt.Sprint(maxCut), "-min-cluster", fmt.Sprint(minCluster), path)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("%s: %w: %s", path, err, stderr.String())
	}
	return Compact(out), nil
}

func Compact(raw []byte) json.RawMessage {
	var buf bytes.Buffer
	Check(json.Compact(&buf, raw))
	return buf.Bytes()
}

func (m *Module) Decode() { Check(json.Unmarshal(m.Raw, &m.A)) }

// Parallel calls fn(0..n-1) on a bounded number of workers.
func Parallel(n, workers int, fn func(i int)) {
	jobs := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				fn(i)
			}
		}()
	}
	for i := 0; i < n; i++ {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
}

// WriteRun stores a run with one module per line, which keeps diffs readable.
func WriteRun(name string, run Run) {
	var b bytes.Buffer
	fmt.Fprintf(&b, "{\"project\":%q,\"commit\":%q,\"language\":%q,\"maxCut\":%d,\"minCluster\":%d,\"modules\":[\n",
		run.Project, run.Commit, run.Language, run.MaxCut, run.MinCluster)
	for i, m := range run.Modules {
		name, err := json.Marshal(m.File)
		Check(err)
		sep := ","
		if i == len(run.Modules)-1 {
			sep = ""
		}
		fmt.Fprintf(&b, "{\"file\":%s,\"analysis\":%s}%s\n", name, m.Raw, sep)
	}
	b.WriteString("]}\n")
	Check(os.WriteFile(filepath.Join(Dir(), "raw", name), b.Bytes(), 0o644))
}

func ReadRun(name string) Run {
	data, err := os.ReadFile(filepath.Join(Dir(), "raw", name))
	Check(err)
	var run Run
	Check(json.Unmarshal(data, &run))
	for i := range run.Modules {
		run.Modules[i].Decode()
	}
	return run
}

func Select(ms []Module, keep func(Module) bool) []Module {
	var out []Module
	for _, m := range ms {
		if keep(m) {
			out = append(out, m)
		}
	}
	return out
}

func NonTrivial(m Module) bool { return !m.A.Trivial }
func Whole(m Module) bool      { return m.A.NumGroups == 1 }
func Tail(m Module) bool       { return !m.A.Trivial && m.A.NumGroups > 1 }
func HasSeam(m Module) bool    { return len(m.Seams()) > 0 }

func C(m Module) float64 { return m.A.Cohesion }
func Norm(m Module) float64 {
	if m.A.Normalized == nil {
		panic("normalized cohesion requested for trivial module " + m.File)
	}
	return *m.A.Normalized
}
func Size(m Module) float64 { return float64(m.N()) }

func Values(ms []Module, f func(Module) float64) []float64 {
	out := make([]float64, 0, len(ms))
	for _, m := range ms {
		out = append(out, f(m))
	}
	return out
}

func Mean(v []float64) string {
	if len(v) == 0 {
		return "–"
	}
	sum := 0.0
	for _, x := range v {
		sum += x
	}
	return fmt.Sprintf("%.4f", sum/float64(len(v)))
}

func median(v []float64) float64 {
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	if len(s)%2 == 1 {
		return s[len(s)/2]
	}
	return (s[len(s)/2-1] + s[len(s)/2]) / 2
}

func Median(v []float64) string {
	if len(v) == 0 {
		return "–"
	}
	return fmt.Sprintf("%.4f", median(v))
}

// MedianCount formats a median of whole numbers.
func MedianCount(v []float64) string {
	if len(v) == 0 {
		return "–"
	}
	return fmt.Sprintf("%g", median(v))
}

// Share formats "k of n (p%)".
func Share(k, n int) string {
	if n == 0 {
		return "0 of 0"
	}
	return fmt.Sprintf("%d of %d (%.1f%%)", k, n, 100*float64(k)/float64(n))
}
