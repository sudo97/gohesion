package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gohesion/core"
	"gohesion/frontend"
	"gohesion/languages/golang"
	"gohesion/languages/haskell"
	"gohesion/languages/php"
	"gohesion/languages/svelte"
	"gohesion/languages/typescript"
)

type outputMember struct {
	ID   int    `json:"id"`
	Decl string `json:"decl"`
	Line int    `json:"line"`
	Col  int    `json:"col"`
}

// outputCutEdge reports one edge crossing a seam. From is the referrer and To the
// referent, so the pair carries the dependency direction the frontends found.
// Bidirectional marks the two declarations as depending on each other, which is
// what separates a seam that lifts out cleanly from one that needs a shared module
// extracted first.
type outputCutEdge struct {
	FromID        int    `json:"fromId"`
	FromDecl      string `json:"fromDecl"`
	FromLine      int    `json:"fromLine"`
	FromCol       int    `json:"fromCol"`
	ToID          int    `json:"toId"`
	ToDecl        string `json:"toDecl"`
	ToLine        int    `json:"toLine"`
	ToCol         int    `json:"toCol"`
	Bidirectional bool   `json:"bidirectional"`
}

type outputSeam struct {
	SeamID       int             `json:"seamId"`
	LeftSize     int             `json:"leftSize"`
	RightSize    int             `json:"rightSize"`
	CutSize      int             `json:"cutSize"`
	CutEdges     []outputCutEdge `json:"cutEdges"`
	LeftMembers  []outputMember  `json:"leftMembers"`
	RightMembers []outputMember  `json:"rightMembers"`
}

type outputGroup struct {
	GroupID int            `json:"groupId"`
	Members []outputMember `json:"members"`
	Seams   []outputSeam   `json:"seams"`
}

// outputNormalizedScore is the size-independent score reported next to the raw
// cohesion. A unit with fewer than two nodes is trivial: it has no normalized
// score, which is reported as null so that statistics can exclude it.
type outputNormalizedScore struct {
	NormalizedCohesion *float64 `json:"normalizedCohesion"`
	Trivial            bool     `json:"trivial"`
}

type outputClass struct {
	ClassName string  `json:"className"`
	NumGroups int     `json:"numGroups"`
	Cohesion  float64 `json:"cohesion"`
	outputNormalizedScore
	Groups []outputGroup `json:"groups"`
}

type analysisOutput struct {
	NumGroups int     `json:"numGroups"`
	Cohesion  float64 `json:"cohesion"`
	outputNormalizedScore
	Groups  []outputGroup `json:"groups"`
	Classes []outputClass `json:"classes"`
}

// seamOptions bundles the graph-cut parameters that control seam detection so
// they travel together through the analysis pipeline instead of as a loose
// pair of integers.
type seamOptions struct {
	maxCut     int
	minCluster int
}

type cliOptions struct {
	jsonOut     bool
	maxCut      int
	minCluster  int
	tableMaxCol int
	reportOut   string
	language    string
	mode        string
	ignore      string
	path        string
}

func (o cliOptions) seam() seamOptions {
	return seamOptions{maxCut: o.maxCut, minCluster: o.minCluster}
}

type reportOptions struct {
	seam     seamOptions
	resolve  frontend.ResolveOptions
	fsys     frontend.FS
	frontend frontend.Frontend
}

type usageError struct {
	message   string
	showUsage bool
}

func (e usageError) Error() string {
	return e.message
}

func main() {
	opts, err := parseCLIOptions()
	if err != nil {
		handleUsageError(err)
	}

	if err := runWithOptions(opts); err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		os.Exit(1)
	}
}

func runWithOptions(opts cliOptions) error {
	registry, err := newDefaultFrontendRegistry()
	if err != nil {
		return fmt.Errorf("error initializing language frontends: %w", err)
	}

	languageFrontend, err := selectFrontend(opts.language, registry)
	if err != nil {
		return err
	}

	mode, err := resolveMode(languageFrontend, opts.mode)
	if err != nil {
		return err
	}
	resolveOpts := frontend.ResolveOptions{Mode: mode}

	ignorePatterns, err := parseIgnorePatterns(opts.ignore)
	if err != nil {
		return err
	}
	fsys := frontend.WithIgnore(frontend.OSFileSystem(), ignorePatterns)

	inputInfo, err := fsys.Stat(opts.path)
	if err != nil {
		return fmt.Errorf("error reading input path: %w", err)
	}

	if inputInfo.IsDir() {
		return runDirectoryMode(opts, fsys, languageFrontend, resolveOpts)
	}
	return runSingleFileMode(opts, fsys, languageFrontend, resolveOpts)
}

func runDirectoryMode(opts cliOptions, fsys frontend.FS, languageFrontend frontend.Frontend, resolveOpts frontend.ResolveOptions) error {
	summary, err := generateDirectoryReport(opts.path, opts.reportOut, reportOptions{
		seam:     opts.seam(),
		resolve:  resolveOpts,
		fsys:     fsys,
		frontend: languageFrontend,
	})
	if err != nil {
		return err
	}

	fmt.Fprintf(os.Stderr, "Done. Processed %d supported modules (%d failed). Report written to: %s\n", summary.Processed, summary.Failed, summary.ReportPath)
	return nil
}

func runSingleFileMode(opts cliOptions, fsys frontend.FS, languageFrontend frontend.Frontend, resolveOpts frontend.ResolveOptions) error {
	modules, err := resolveModules(fsys, languageFrontend, opts.path, resolveOpts)
	if err != nil {
		return err
	}
	if len(modules) == 0 {
		return fmt.Errorf("no analyzable %s module for %q", languageFrontend.LanguageID(), opts.path)
	}

	result, err := analyzeModule(languageFrontend, modules[0], opts.seam())
	if err != nil {
		return err
	}

	if opts.jsonOut {
		if err := writeJSON(result); err != nil {
			return fmt.Errorf("error writing json: %w", err)
		}
		return nil
	}

	printAsciiReport(opts.path, result, opts.tableMaxCol)
	return nil
}

func parseCLIOptions() (cliOptions, error) {
	availableLanguages := "none"
	if registry, err := newDefaultFrontendRegistry(); err == nil {
		availableLanguages = strings.Join(registry.SupportedLanguages(), ", ")
	}

	jsonOut := flag.Bool("json", false, "Emit machine-readable JSON (file mode)")
	maxCut := flag.Int("max-cut", 2, "Maximum number of edges to cut when searching for seams")
	minCluster := flag.Int("min-cluster", 3, "Minimum number of entries required on each side of a seam")
	tableMaxCol := flag.Int("table-max-col", 60, "Max width per column in ASCII table output (0 = no wrapping)")
	reportOut := flag.String("report-out", "", "Report output path when input is a directory (default: stdout)")
	language := flag.String("language", "", "Source language to analyze, required (one of: "+availableLanguages+")")
	mode := flag.String("mode", "", "Resolution mode; defaults to the language's default mode")
	ignore := flag.String("ignore", "", "Comma-separated filename globs to exclude from analysis (e.g. '*_test.go' or '*.test.ts,*.spec.ts')")

	configureUsage()
	flag.Parse()

	if err := validateCLI(flag.NArg(), *maxCut, *minCluster, *language); err != nil {
		return cliOptions{}, err
	}

	return cliOptions{
		jsonOut:     *jsonOut,
		maxCut:      *maxCut,
		minCluster:  *minCluster,
		tableMaxCol: *tableMaxCol,
		reportOut:   *reportOut,
		language:    *language,
		mode:        *mode,
		ignore:      *ignore,
		path:        flag.Arg(0),
	}, nil
}

// parseIgnorePatterns splits the comma-separated -ignore value into globs and
// validates each against filepath.Match syntax.
func parseIgnorePatterns(raw string) ([]string, error) {
	var patterns []string
	for _, part := range strings.Split(raw, ",") {
		pattern := strings.TrimSpace(part)
		if pattern == "" {
			continue
		}
		if _, err := filepath.Match(pattern, ""); err != nil {
			return nil, fmt.Errorf("invalid -ignore pattern %q: %w", pattern, err)
		}
		patterns = append(patterns, pattern)
	}
	return patterns, nil
}

func configureUsage() {
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "Usage: %s -language <lang> [options] <path-to-source-file-or-directory>\n\n", os.Args[0])
		fmt.Fprintf(flag.CommandLine.Output(), "The language is selected explicitly with -language; the file extension is not auto-detected.\n")
		fmt.Fprintf(flag.CommandLine.Output(), "If input is a file, the CLI prints ASCII output by default (or JSON with --json).\n")
		fmt.Fprintf(flag.CommandLine.Output(), "If input is a directory, the CLI writes a combined report to stdout by default (or to a file via -report-out).\n\n")
		fmt.Fprintf(flag.CommandLine.Output(), "Options:\n")
		flag.PrintDefaults()
	}
}

func validateCLI(argCount int, maxCut int, minCluster int, language string) error {
	if argCount != 1 {
		return usageError{showUsage: true}
	}
	if strings.TrimSpace(language) == "" {
		return usageError{message: "error: -language is required"}
	}
	if maxCut <= 0 {
		return usageError{message: "error: -max-cut must be > 0"}
	}
	if minCluster <= 0 {
		return usageError{message: "error: -min-cluster must be > 0"}
	}
	return nil
}

func handleUsageError(err error) {
	if useErr, ok := err.(usageError); ok {
		if useErr.showUsage {
			flag.Usage()
		} else {
			fmt.Fprintln(os.Stderr, useErr.Error())
		}
		os.Exit(2)
	}

	fmt.Fprintf(os.Stderr, "%v\n", err)
	os.Exit(2)
}

func analyzeModule(languageFrontend frontend.Frontend, module frontend.Module, seam seamOptions) (analysisOutput, error) {
	entries, err := languageFrontend.Analyze(module)
	if err != nil {
		return analysisOutput{}, fmt.Errorf("error parsing module entries: %w", err)
	}

	unitAnalyses, err := analyzeNestedUnits(languageFrontend, module, seam)
	if err != nil {
		return analysisOutput{}, fmt.Errorf("error analyzing nested units: %w", err)
	}

	islands := core.GroupIslands(entries)
	return analysisOutput{
		NumGroups:             len(islands),
		Cohesion:              islands.Cohesion(),
		outputNormalizedScore: normalizedScore(islands),
		Groups:                buildOutputGroups(entries, islands, seam),
		Classes:               buildOutputClasses(classUnitAnalyses(unitAnalyses), seam),
	}, nil
}

func normalizedScore(islands core.Islands) outputNormalizedScore {
	score, ok := islands.NormalizedCohesion()
	if !ok {
		return outputNormalizedScore{Trivial: true}
	}
	return outputNormalizedScore{NormalizedCohesion: &score}
}

// resolveMode returns the concrete mode to pass to a frontend's Resolve. An
// empty request selects the language's declared default; a non-empty request is
// validated against the language's supported modes and rejected if unknown.
func resolveMode(languageFrontend frontend.Frontend, requested string) (string, error) {
	modes := languageFrontend.Modes()
	requested = strings.TrimSpace(requested)
	if requested == "" {
		return defaultMode(modes), nil
	}
	if containsString(modes, requested) {
		return requested, nil
	}
	return "", fmt.Errorf("language %q does not support mode %q (available: %s)", languageFrontend.LanguageID(), requested, strings.Join(modes, ", "))
}

func defaultMode(modes []string) string {
	if len(modes) > 0 {
		return modes[0]
	}
	return ""
}

func containsString(values []string, target string) bool {
	for _, v := range values {
		if v == target {
			return true
		}
	}
	return false
}

// selectFrontend looks up the frontend for an explicitly requested language.
func selectFrontend(language string, registry *frontend.Registry) (frontend.Frontend, error) {
	languageFrontend, ok := registry.ByLanguage(language)
	if !ok {
		return nil, fmt.Errorf("unknown language %q (available: %s)", language, strings.Join(registry.SupportedLanguages(), ", "))
	}
	return languageFrontend, nil
}

func newDefaultFrontendRegistry() (*frontend.Registry, error) {
	registry := frontend.NewRegistry()
	if err := registry.Register(typescript.NewFrontend()); err != nil {
		return nil, err
	}
	if err := registry.Register(svelte.NewFrontend()); err != nil {
		return nil, err
	}
	if err := registry.Register(php.NewFrontend()); err != nil {
		return nil, err
	}
	if err := registry.Register(haskell.NewFrontend()); err != nil {
		return nil, err
	}
	if err := registry.Register(golang.NewFrontend()); err != nil {
		return nil, err
	}
	return registry, nil
}

func writeJSON(result analysisOutput) error {
	return writeJSONTo(os.Stdout, result)
}

func writeJSONTo(w io.Writer, result analysisOutput) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	return encoder.Encode(result)
}

type reportSummary struct {
	Processed  int
	Failed     int
	ReportPath string
}

func generateDirectoryReport(inputDir string, reportOut string, opts reportOptions) (reportSummary, error) {
	targetDir, err := filepath.Abs(inputDir)
	if err != nil {
		return reportSummary{}, fmt.Errorf("error resolving input directory: %w", err)
	}

	writer, reportLabel, closeFn, err := reportDestination(reportOut)
	if err != nil {
		return reportSummary{}, err
	}
	defer closeFn()

	modules, err := resolveModules(fileSystemOrDefault(opts.fsys), opts.frontend, targetDir, opts.resolve)
	if err != nil {
		return reportSummary{}, fmt.Errorf("error resolving source modules: %w", err)
	}

	if err := writeReportHeader(writer, targetDir); err != nil {
		return reportSummary{}, err
	}

	summary := reportSummary{Processed: len(modules), ReportPath: reportLabel}
	if err := writeDirectoryReportSections(writer, modules, opts, &summary); err != nil {
		return reportSummary{}, err
	}

	if err := writeEmptyReportNotice(writer, targetDir, len(modules)); err != nil {
		return reportSummary{}, err
	}

	return summary, nil
}

func fileSystemOrDefault(fsys frontend.FS) frontend.FS {
	if fsys != nil {
		return fsys
	}
	return frontend.OSFileSystem()
}

func writeEmptyReportNotice(writer io.Writer, targetDir string, moduleCount int) error {
	if moduleCount > 0 {
		return nil
	}
	if _, err := io.WriteString(writer, "No supported source files found under: "+targetDir+"\n"); err != nil {
		return fmt.Errorf("error writing empty report message: %w", err)
	}
	return nil
}

// resolveModules asks the selected language to resolve the input directory into
// its modules, then sorts them by name so the report has a stable,
// path-ordered layout.
func resolveModules(fsys frontend.FS, languageFrontend frontend.Frontend, dir string, opts frontend.ResolveOptions) ([]frontend.Module, error) {
	modules, err := languageFrontend.Resolve(fsys, dir, opts)
	if err != nil {
		return nil, err
	}

	sort.Slice(modules, func(i, j int) bool {
		return modules[i].Name < modules[j].Name
	})
	return modules, nil
}

func writeDirectoryReportSections(writer io.Writer, modules []frontend.Module, opts reportOptions, summary *reportSummary) error {
	for _, module := range modules {
		failed, err := writeReportSectionForModule(writer, module, opts)
		if err != nil {
			return err
		}
		if failed {
			summary.Failed++
		}
	}
	return nil
}

func writeReportSectionForModule(writer io.Writer, module frontend.Module, opts reportOptions) (bool, error) {
	if err := writeReportFileHeader(writer, module.Name); err != nil {
		return false, err
	}

	result, err := analyzeModule(opts.frontend, module, opts.seam)
	if err != nil {
		if writeErr := writeReportFileError(writer, module.Name, err); writeErr != nil {
			return true, writeErr
		}
		return true, nil
	}

	if err := writeJSONTo(writer, result); err != nil {
		return false, fmt.Errorf("error writing report json for %q: %w", module.Name, err)
	}
	if _, err := io.WriteString(writer, "\n"); err != nil {
		return false, fmt.Errorf("error finalizing report section for %q: %w", module.Name, err)
	}

	return false, nil
}

func reportDestination(reportOut string) (io.Writer, string, func(), error) {
	if strings.TrimSpace(reportOut) == "" {
		return os.Stdout, "stdout", func() {}, nil
	}

	reportPath, err := filepath.Abs(reportOut)
	if err != nil {
		return nil, "", nil, fmt.Errorf("error resolving report output path: %w", err)
	}

	f, err := os.Create(reportPath)
	if err != nil {
		return nil, "", nil, fmt.Errorf("error creating report file: %w", err)
	}

	closeFn := func() {
		_ = f.Close()
	}
	return f, reportPath, closeFn, nil
}

func writeReportHeader(w io.Writer, targetDir string) error {
	if _, err := io.WriteString(w, "gohesion report\n"); err != nil {
		return fmt.Errorf("error writing report header: %w", err)
	}
	if _, err := io.WriteString(w, "generated_at: "+time.Now().UTC().Format(time.RFC3339)+"\n"); err != nil {
		return fmt.Errorf("error writing report timestamp: %w", err)
	}
	if _, err := io.WriteString(w, "target_dir: "+targetDir+"\n\n"); err != nil {
		return fmt.Errorf("error writing report target dir: %w", err)
	}
	return nil
}

func writeReportFileHeader(w io.Writer, path string) error {
	if _, err := io.WriteString(w, "================================================================================\n"); err != nil {
		return fmt.Errorf("error writing report file separator: %w", err)
	}
	if _, err := io.WriteString(w, "FILE: "+path+"\n"); err != nil {
		return fmt.Errorf("error writing report file title: %w", err)
	}
	if _, err := io.WriteString(w, "================================================================================\n"); err != nil {
		return fmt.Errorf("error writing report file separator: %w", err)
	}
	return nil
}

func writeReportFileError(w io.Writer, path string, fileErr error) error {
	if _, err := io.WriteString(w, "\n[ERROR] analysis failed for: "+path+"\n"); err != nil {
		return fmt.Errorf("error writing report file failure header: %w", err)
	}
	if _, err := io.WriteString(w, fileErr.Error()+"\n\n"); err != nil {
		return fmt.Errorf("error writing report file failure details: %w", err)
	}
	return nil
}

func analyzeNestedUnits(languageFrontend frontend.Frontend, module frontend.Module, seam seamOptions) ([]frontend.UnitAnalysis, error) {
	nestedAnalyzer, ok := languageFrontend.(frontend.NestedUnitAnalyzer)
	if !ok {
		return nil, nil
	}

	return nestedAnalyzer.AnalyzeUnits(module, frontend.AnalysisOptions{
		MaxCutSize:     seam.maxCut,
		MinClusterSize: seam.minCluster,
	})
}

func classUnitAnalyses(units []frontend.UnitAnalysis) []frontend.UnitAnalysis {
	classes := make([]frontend.UnitAnalysis, 0)
	for _, unit := range units {
		if unit.Kind != frontend.UnitKindClass {
			continue
		}
		classes = append(classes, unit)
	}
	return classes
}

func buildOutputClasses(classes []frontend.UnitAnalysis, seam seamOptions) []outputClass {
	out := make([]outputClass, 0, len(classes))
	for _, c := range classes {
		out = append(out, outputClass{
			ClassName:             c.Name,
			NumGroups:             len(c.Islands),
			Cohesion:              c.Cohesion(),
			outputNormalizedScore: normalizedScore(c.Islands),
			Groups:                buildOutputGroups(c.Entries, c.Islands, seam),
		})
	}
	return out
}

func buildOutputGroups(entries []core.Entry, islands core.Islands, seam seamOptions) []outputGroup {
	groups := make([]outputGroup, 0, len(islands))
	for i, group := range islands {
		groups = append(groups, outputGroup{
			GroupID: i + 1,
			Members: toOutputMembers(group),
			Seams:   []outputSeam{},
		})
	}

	for i, island := range islands {
		seams := core.FindEdgeSeams(island, seam.maxCut, seam.minCluster)
		for seamIndex, partition := range seams {
			if len(partition) != 2 {
				continue
			}
			left := toOutputMembers(partition[0])
			right := toOutputMembers(partition[1])
			cutEdges := seamCutEdges(entries, left, right)

			groups[i].Seams = append(groups[i].Seams, outputSeam{
				SeamID:       seamIndex + 1,
				LeftSize:     len(left),
				RightSize:    len(right),
				CutSize:      len(cutEdges),
				CutEdges:     cutEdges,
				LeftMembers:  left,
				RightMembers: right,
			})
		}
	}

	return groups
}

func toOutputMembers(group []core.Entry) []outputMember {
	items := append([]core.Entry{}, group...)
	sort.Slice(items, func(i, j int) bool { return items[i].Id < items[j].Id })

	members := make([]outputMember, 0, len(items))
	for _, e := range items {
		members = append(members, outputMember{
			ID:   e.Id,
			Decl: e.Decl,
			Line: e.Line,
			Col:  e.Col,
		})
	}
	return members
}

func printAsciiReport(path string, result analysisOutput, tableMaxCol int) {
	fmt.Println("Analysis")
	fmt.Printf("file: %s\n", path)
	fmt.Printf("numGroups: %d\n", result.NumGroups)
	fmt.Printf("cohesion: %.4f\n", result.Cohesion)
	fmt.Printf("normalizedCohesion: %s\n", normalizedScoreLabel(result.outputNormalizedScore))
	fmt.Println()

	fmt.Println("Module islands")
	printTable(tableMaxCol, []string{"groupId", "size", "members"}, islandRowsForGroups(result.Groups))
	fmt.Println()

	fmt.Println("Module potential bridges (seams)")
	printTable(tableMaxCol, []string{"groupId", "seamId", "leftSize", "rightSize", "cutSize", "cutEdges", "leftMembers", "rightMembers"}, seamRowsForGroups(result.Groups))
	fmt.Println()

	fmt.Println("Classes")
	if len(result.Classes) == 0 {
		fmt.Println("none")
		return
	}

	for _, class := range result.Classes {
		fmt.Printf("class: %s\n", class.ClassName)
		fmt.Printf("numGroups: %d\n", class.NumGroups)
		fmt.Printf("cohesion: %.4f\n", class.Cohesion)
		fmt.Printf("normalizedCohesion: %s\n", normalizedScoreLabel(class.outputNormalizedScore))
		printTable(tableMaxCol, []string{"groupId", "size", "members"}, islandRowsForGroups(class.Groups))
		printTable(tableMaxCol, []string{"groupId", "seamId", "leftSize", "rightSize", "cutSize", "cutEdges", "leftMembers", "rightMembers"}, seamRowsForGroups(class.Groups))
		fmt.Println()
	}
}

func normalizedScoreLabel(score outputNormalizedScore) string {
	if score.NormalizedCohesion == nil {
		return "n/a (trivial: fewer than 2 nodes)"
	}
	return fmt.Sprintf("%.4f", *score.NormalizedCohesion)
}

func islandRowsForGroups(groups []outputGroup) [][]string {
	rows := make([][]string, 0, len(groups))
	for _, group := range groups {
		memberLines := make([]string, 0, len(group.Members))
		for _, member := range group.Members {
			memberLines = append(memberLines, fmt.Sprintf("%s (#%d) [%d:%d]", member.Decl, member.ID, member.Line, member.Col))
		}
		membersCell := "none"
		if len(memberLines) > 0 {
			membersCell = strings.Join(memberLines, "\n")
		}

		rows = append(rows, []string{
			fmt.Sprintf("%d", group.GroupID),
			fmt.Sprintf("%d", len(group.Members)),
			membersCell,
		})
	}
	if len(rows) == 0 {
		rows = append(rows, []string{"-", "0", "none"})
	}
	return rows
}

func seamRowsForGroups(groups []outputGroup) [][]string {
	rows := make([][]string, 0)
	for _, group := range groups {
		for _, seam := range group.Seams {
			rows = append(rows, []string{
				fmt.Sprintf("%d", group.GroupID),
				fmt.Sprintf("%d", seam.SeamID),
				fmt.Sprintf("%d", seam.LeftSize),
				fmt.Sprintf("%d", seam.RightSize),
				fmt.Sprintf("%d", seam.CutSize),
				joinCutEdges(seam.CutEdges),
				joinMemberLabels(seam.LeftMembers),
				joinMemberLabels(seam.RightMembers),
			})
		}
	}
	if len(rows) == 0 {
		rows = append(rows, []string{"-", "-", "0", "0", "0", "none", "none", "none"})
	}
	return rows
}

func joinCutEdges(edges []outputCutEdge) string {
	if len(edges) == 0 {
		return "none"
	}
	labels := make([]string, 0, len(edges))
	for _, edge := range edges {
		labels = append(labels, fmt.Sprintf("%s (#%d) [%d:%d] %s %s (#%d) [%d:%d]", edge.FromDecl, edge.FromID, edge.FromLine, edge.FromCol, cutEdgeArrow(edge), edge.ToDecl, edge.ToID, edge.ToLine, edge.ToCol))
	}
	return strings.Join(labels, ", ")
}

func cutEdgeArrow(edge outputCutEdge) string {
	if edge.Bidirectional {
		return "<->"
	}
	return "->"
}

func joinMemberLabels(members []outputMember) string {
	labels := make([]string, 0, len(members))
	for _, m := range members {
		labels = append(labels, fmt.Sprintf("%s (#%d)", m.Decl, m.ID))
	}
	return strings.Join(labels, ", ")
}

type edgeKey struct {
	a int
	b int
}

func seamCutEdges(entries []core.Entry, left []outputMember, right []outputMember) []outputCutEdge {
	leftSet := memberIDSet(left)
	rightSet := memberIDSet(right)
	idToPresentation := entryPresentationMap(entries)
	unique := collectCrossCutEdges(entries, leftSet, rightSet, idToPresentation)
	return sortedCutEdges(unique)
}

func memberIDSet(members []outputMember) map[int]struct{} {
	set := make(map[int]struct{}, len(members))
	for _, m := range members {
		set[m.ID] = struct{}{}
	}
	return set
}

type entryPresentation struct {
	decl string
	line int
	col  int
}

func entryPresentationMap(entries []core.Entry) map[int]entryPresentation {
	idToPresentation := make(map[int]entryPresentation, len(entries))
	for _, e := range entries {
		idToPresentation[e.Id] = entryPresentation{decl: e.Decl, line: e.Line, col: e.Col}
	}
	return idToPresentation
}

func collectCrossCutEdges(entries []core.Entry, leftSet map[int]struct{}, rightSet map[int]struct{}, idToPresentation map[int]entryPresentation) map[edgeKey]outputCutEdge {
	collector := newCutEdgeCollector(leftSet, rightSet, idToPresentation)
	for _, entry := range entries {
		collector.collectFromEntry(entry)
	}
	return collector.unique
}

type cutEdgeCollector struct {
	leftSet          map[int]struct{}
	rightSet         map[int]struct{}
	idToPresentation map[int]entryPresentation
	unique           map[edgeKey]outputCutEdge
}

func newCutEdgeCollector(leftSet map[int]struct{}, rightSet map[int]struct{}, idToPresentation map[int]entryPresentation) cutEdgeCollector {
	return cutEdgeCollector{
		leftSet:          leftSet,
		rightSet:         rightSet,
		idToPresentation: idToPresentation,
		unique:           map[edgeKey]outputCutEdge{},
	}
}

func (c *cutEdgeCollector) collectFromEntry(entry core.Entry) {
	inLeft, inRight := c.sideMembership(entry.Id)
	if !inLeft && !inRight {
		return
	}

	for _, dep := range entry.Deps {
		depInLeft, depInRight := c.sideMembership(dep)
		if !isCrossEdge(inLeft, inRight, depInLeft, depInRight) {
			continue
		}
		c.register(entry.Id, dep)
	}
}

func (c *cutEdgeCollector) sideMembership(id int) (bool, bool) {
	_, inLeft := c.leftSet[id]
	_, inRight := c.rightSet[id]
	return inLeft, inRight
}

func isCrossEdge(inLeft bool, inRight bool, depInLeft bool, depInRight bool) bool {
	return (inLeft && depInRight) || (inRight && depInLeft)
}

// register records that referrer depends on referent. One undirected edge stays
// one cut edge so cutSize keeps matching the graph cut, but seeing the same pair
// from both sides means the two declarations are mutually dependent.
func (c *cutEdgeCollector) register(referrer int, referent int) {
	a, b := orderedPair(referrer, referent)
	key := edgeKey{a: a, b: b}

	existing, seen := c.unique[key]
	if !seen {
		c.unique[key] = c.edge(referrer, referent, false)
		return
	}
	if existing.Bidirectional || existing.FromID == referrer {
		return
	}
	c.unique[key] = c.edge(a, b, true)
}

func (c *cutEdgeCollector) edge(fromID int, toID int, bidirectional bool) outputCutEdge {
	from := c.idToPresentation[fromID]
	to := c.idToPresentation[toID]
	return outputCutEdge{
		FromID:        fromID,
		FromDecl:      from.decl,
		FromLine:      from.line,
		FromCol:       from.col,
		ToID:          toID,
		ToDecl:        to.decl,
		ToLine:        to.line,
		ToCol:         to.col,
		Bidirectional: bidirectional,
	}
}

func orderedPair(a int, b int) (int, int) {
	if a <= b {
		return a, b
	}
	return b, a
}

func sortedCutEdges(unique map[edgeKey]outputCutEdge) []outputCutEdge {
	edges := make([]outputCutEdge, 0, len(unique))
	for _, edge := range unique {
		edges = append(edges, edge)
	}
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].FromID != edges[j].FromID {
			return edges[i].FromID < edges[j].FromID
		}
		return edges[i].ToID < edges[j].ToID
	})
	return edges
}

func wrapForTable(s string, max int) []string {
	rawLines := strings.Split(s, "\n")
	if len(rawLines) == 0 {
		return []string{""}
	}
	if max <= 0 {
		return rawLines
	}

	wrapped := make([]string, 0, len(rawLines))
	for _, raw := range rawLines {
		wrapped = append(wrapped, wrapLine(raw, max)...)
	}
	if len(wrapped) == 0 {
		return []string{""}
	}
	return wrapped
}

func wrapLine(raw string, max int) []string {
	runes := []rune(raw)
	if len(runes) == 0 {
		return []string{""}
	}

	lines := make([]string, 0, 1)
	for len(runes) > max {
		lines = append(lines, string(runes[:max]))
		runes = runes[max:]
	}
	return append(lines, string(runes))
}

func printTable(maxColWidth int, headers []string, rows [][]string) {
	widths := computeColumnWidths(headers, rows, maxColWidth)
	printTableSeparator(widths)
	printRow(widths, maxColWidth, headers)
	printTableSeparator(widths)
	for _, row := range rows {
		printRow(widths, maxColWidth, row)
	}
	printTableSeparator(widths)
}

func computeColumnWidths(headers []string, rows [][]string, maxColWidth int) []int {
	widths := make([]int, len(headers))
	for i, h := range headers {
		widths[i] = len(h)
	}

	for _, row := range rows {
		applyRowWidths(widths, row, maxColWidth)
	}

	return widths
}

func applyRowWidths(widths []int, row []string, maxColWidth int) {
	limit := sharedColumnCount(widths, row)
	for i := 0; i < limit; i++ {
		widths[i] = maxInt(widths[i], maxWrappedWidth(row[i], maxColWidth))
	}
}

func sharedColumnCount(widths []int, row []string) int {
	if len(row) < len(widths) {
		return len(row)
	}
	return len(widths)
}

func maxWrappedWidth(cell string, maxColWidth int) int {
	maxWidth := 0
	for _, line := range wrapForTable(cell, maxColWidth) {
		maxWidth = maxInt(maxWidth, len(line))
	}
	return maxWidth
}

func maxInt(a int, b int) int {
	if a > b {
		return a
	}
	return b
}

func printTableSeparator(widths []int) {
	fmt.Print("+")
	for _, w := range widths {
		fmt.Print(strings.Repeat("-", w+2))
		fmt.Print("+")
	}
	fmt.Println()
}

func printRow(widths []int, maxColWidth int, cols []string) {
	wrappedCols, maxLines := wrapColumns(cols, len(widths), maxColWidth)
	for lineIndex := 0; lineIndex < maxLines; lineIndex++ {
		printRowLine(widths, wrappedCols, lineIndex)
	}
}

func wrapColumns(cols []string, widthCount int, maxColWidth int) ([][]string, int) {
	wrappedCols := make([][]string, widthCount)
	maxLines := 1

	for i := 0; i < widthCount; i++ {
		cell := ""
		if i < len(cols) {
			cell = cols[i]
		}
		wrappedCols[i] = wrapForTable(cell, maxColWidth)
		if len(wrappedCols[i]) > maxLines {
			maxLines = len(wrappedCols[i])
		}
	}

	return wrappedCols, maxLines
}

func printRowLine(widths []int, wrappedCols [][]string, lineIndex int) {
	fmt.Print("|")
	for i, w := range widths {
		cellLine := wrappedLineAt(wrappedCols[i], lineIndex)
		fmt.Printf(" %-*s |", w, cellLine)
	}
	fmt.Println()
}

func wrappedLineAt(lines []string, index int) string {
	if index < len(lines) {
		return lines[index]
	}
	return ""
}
