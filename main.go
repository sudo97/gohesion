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

	"ts-cohesion/core"
	"ts-cohesion/frontend"
	"ts-cohesion/languages/haskell"
	"ts-cohesion/languages/php"
	"ts-cohesion/languages/svelte"
	"ts-cohesion/languages/typescript"
)

type outputMember struct {
	ID   int    `json:"id"`
	Decl string `json:"decl"`
	Line int    `json:"line"`
	Col  int    `json:"col"`
}

type outputCutEdge struct {
	FromID   int    `json:"fromId"`
	FromDecl string `json:"fromDecl"`
	FromLine int    `json:"fromLine"`
	FromCol  int    `json:"fromCol"`
	ToID     int    `json:"toId"`
	ToDecl   string `json:"toDecl"`
	ToLine   int    `json:"toLine"`
	ToCol    int    `json:"toCol"`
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

type outputClass struct {
	ClassName string        `json:"className"`
	NumGroups int           `json:"numGroups"`
	Cohesion  float64       `json:"cohesion"`
	Groups    []outputGroup `json:"groups"`
}

type analysisOutput struct {
	NumGroups int           `json:"numGroups"`
	Cohesion  float64       `json:"cohesion"`
	Groups    []outputGroup `json:"groups"`
	Classes   []outputClass `json:"classes"`
}

type cliOptions struct {
	jsonOut     bool
	maxCut      int
	minCluster  int
	tableMaxCol int
	reportOut   string
	path        string
}

type reportOptions struct {
	maxCut     int
	minCluster int
	registry   *frontend.Registry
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

	inputInfo, err := os.Stat(opts.path)
	if err != nil {
		return fmt.Errorf("error reading input path: %w", err)
	}

	if inputInfo.IsDir() {
		return runDirectoryMode(opts, registry)
	}
	return runSingleFileMode(opts, registry)
}

func runDirectoryMode(opts cliOptions, registry *frontend.Registry) error {
	summary, err := generateDirectoryReport(opts.path, opts.reportOut, reportOptions{
		maxCut:     opts.maxCut,
		minCluster: opts.minCluster,
		registry:   registry,
	})
	if err != nil {
		return err
	}

	fmt.Fprintf(os.Stderr, "Done. Processed %d supported source files (%d failed). Report written to: %s\n", summary.Processed, summary.Failed, summary.ReportPath)
	return nil
}

func runSingleFileMode(opts cliOptions, registry *frontend.Registry) error {
	result, err := analyzeFile(opts.path, opts.maxCut, opts.minCluster, registry)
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
	jsonOut := flag.Bool("json", false, "Emit machine-readable JSON (file mode)")
	maxCut := flag.Int("max-cut", 2, "Maximum number of edges to cut when searching for seams")
	minCluster := flag.Int("min-cluster", 3, "Minimum number of entries required on each side of a seam")
	tableMaxCol := flag.Int("table-max-col", 60, "Max width per column in ASCII table output (0 = no wrapping)")
	reportOut := flag.String("report-out", "", "Report output path when input is a directory (default: stdout)")

	configureUsage()
	flag.Parse()

	if err := validateCLI(flag.NArg(), *maxCut, *minCluster); err != nil {
		return cliOptions{}, err
	}

	return cliOptions{
		jsonOut:     *jsonOut,
		maxCut:      *maxCut,
		minCluster:  *minCluster,
		tableMaxCol: *tableMaxCol,
		reportOut:   *reportOut,
		path:        flag.Arg(0),
	}, nil
}

func configureUsage() {
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "Usage: %s [options] <path-to-source-file-or-directory>\n\n", os.Args[0])
		fmt.Fprintf(flag.CommandLine.Output(), "If input is a file, the CLI prints ASCII output by default (or JSON with --json).\n")
		fmt.Fprintf(flag.CommandLine.Output(), "If input is a directory, the CLI writes a combined report to stdout by default (or to a file via -report-out).\n\n")
		fmt.Fprintf(flag.CommandLine.Output(), "Options:\n")
		flag.PrintDefaults()
	}
}

func validateCLI(argCount int, maxCut int, minCluster int) error {
	if argCount != 1 {
		return usageError{showUsage: true}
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

func analyzeFile(path string, maxCut int, minCluster int, registry *frontend.Registry) (analysisOutput, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return analysisOutput{}, fmt.Errorf("error reading file: %w", err)
	}

	src := string(data)
	languageFrontend, ok := registry.ByPath(path)
	if !ok {
		supported := strings.Join(registry.SupportedLanguages(), ", ")
		if supported == "" {
			supported = "none"
		}
		return analysisOutput{}, fmt.Errorf("unsupported file type for %q (available languages: %s)", path, supported)
	}

	entries, err := languageFrontend.ParseEntries(src)
	if err != nil {
		return analysisOutput{}, fmt.Errorf("error parsing module entries: %w", err)
	}

	unitAnalyses, err := analyzeNestedUnits(languageFrontend, src, maxCut, minCluster)
	if err != nil {
		return analysisOutput{}, fmt.Errorf("error analyzing nested units: %w", err)
	}

	islands := core.GroupIslands(entries)
	return analysisOutput{
		NumGroups: len(islands),
		Cohesion:  islands.Cohesion(),
		Groups:    buildOutputGroups(entries, islands, maxCut, minCluster),
		Classes:   buildOutputClasses(classUnitAnalyses(unitAnalyses), maxCut, minCluster),
	}, nil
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

	files, err := collectSupportedFiles(targetDir, opts.registry)
	if err != nil {
		return reportSummary{}, fmt.Errorf("error collecting source files: %w", err)
	}

	if err := writeReportHeader(writer, targetDir); err != nil {
		return reportSummary{}, err
	}

	summary := reportSummary{Processed: len(files), ReportPath: reportLabel}
	if err := writeDirectoryReportSections(writer, files, opts, &summary); err != nil {
		return reportSummary{}, err
	}

	if len(files) == 0 {
		if _, err := io.WriteString(writer, "No supported source files found under: "+targetDir+"\n"); err != nil {
			return reportSummary{}, fmt.Errorf("error writing empty report message: %w", err)
		}
	}

	return summary, nil
}

func writeDirectoryReportSections(writer io.Writer, files []string, opts reportOptions, summary *reportSummary) error {
	for _, filePath := range files {
		failed, err := writeReportSectionForFile(writer, filePath, opts)
		if err != nil {
			return err
		}
		if failed {
			summary.Failed++
		}
	}
	return nil
}

func writeReportSectionForFile(writer io.Writer, filePath string, opts reportOptions) (bool, error) {
	if err := writeReportFileHeader(writer, filePath); err != nil {
		return false, err
	}

	result, err := analyzeFile(filePath, opts.maxCut, opts.minCluster, opts.registry)
	if err != nil {
		if writeErr := writeReportFileError(writer, filePath, err); writeErr != nil {
			return true, writeErr
		}
		return true, nil
	}

	if err := writeJSONTo(writer, result); err != nil {
		return false, fmt.Errorf("error writing report json for %q: %w", filePath, err)
	}
	if _, err := io.WriteString(writer, "\n"); err != nil {
		return false, fmt.Errorf("error finalizing report section for %q: %w", filePath, err)
	}

	return false, nil
}

func collectSupportedFiles(dir string, registry *frontend.Registry) ([]string, error) {
	supportedExts := supportedExtensions(registry)
	files := make([]string, 0)

	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}

		ext := strings.ToLower(filepath.Ext(path))
		if _, ok := supportedExts[ext]; !ok {
			return nil
		}

		files = append(files, path)
		return nil
	})
	if err != nil {
		return nil, err
	}

	sort.Strings(files)
	return files, nil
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

func supportedExtensions(registry *frontend.Registry) map[string]struct{} {
	extensions := map[string]struct{}{}
	for _, languageID := range registry.SupportedLanguages() {
		f, ok := registry.ByLanguage(languageID)
		if !ok {
			continue
		}
		for _, ext := range f.Extensions() {
			normalized := strings.ToLower(strings.TrimSpace(ext))
			if normalized == "" {
				continue
			}
			if !strings.HasPrefix(normalized, ".") {
				normalized = "." + normalized
			}
			extensions[normalized] = struct{}{}
		}
	}
	return extensions
}

func writeReportHeader(w io.Writer, targetDir string) error {
	if _, err := io.WriteString(w, "go-rough report\n"); err != nil {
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

func analyzeNestedUnits(languageFrontend frontend.Frontend, src string, maxCut int, minCluster int) ([]frontend.UnitAnalysis, error) {
	nestedAnalyzer, ok := languageFrontend.(frontend.NestedUnitAnalyzer)
	if !ok {
		return nil, nil
	}

	return nestedAnalyzer.AnalyzeUnitsFromString(src, frontend.AnalysisOptions{
		MaxCutSize:     maxCut,
		MinClusterSize: minCluster,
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

func buildOutputClasses(classes []frontend.UnitAnalysis, maxCutSize int, minClusterSize int) []outputClass {
	out := make([]outputClass, 0, len(classes))
	for _, c := range classes {
		out = append(out, outputClass{
			ClassName: c.Name,
			NumGroups: len(c.Islands),
			Cohesion:  c.Cohesion(),
			Groups:    buildOutputGroups(c.Entries, c.Islands, maxCutSize, minClusterSize),
		})
	}
	return out
}

func buildOutputGroups(entries []core.Entry, islands core.Islands, maxCutSize int, minClusterSize int) []outputGroup {
	groups := make([]outputGroup, 0, len(islands))
	for i, group := range islands {
		groups = append(groups, outputGroup{
			GroupID: i + 1,
			Members: toOutputMembers(group),
			Seams:   []outputSeam{},
		})
	}

	for i, island := range islands {
		seams := core.FindEdgeSeams(island, maxCutSize, minClusterSize)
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
		printTable(tableMaxCol, []string{"groupId", "size", "members"}, islandRowsForGroups(class.Groups))
		printTable(tableMaxCol, []string{"groupId", "seamId", "leftSize", "rightSize", "cutSize", "cutEdges", "leftMembers", "rightMembers"}, seamRowsForGroups(class.Groups))
		fmt.Println()
	}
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
		labels = append(labels, fmt.Sprintf("%s (#%d) [%d:%d] <-> %s (#%d) [%d:%d]", edge.FromDecl, edge.FromID, edge.FromLine, edge.FromCol, edge.ToDecl, edge.ToID, edge.ToLine, edge.ToCol))
	}
	return strings.Join(labels, ", ")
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

func (c *cutEdgeCollector) register(idA int, idB int) {
	a, b := orderedPair(idA, idB)
	key := edgeKey{a: a, b: b}
	if _, exists := c.unique[key]; exists {
		return
	}
	from := c.idToPresentation[a]
	to := c.idToPresentation[b]
	c.unique[key] = outputCutEdge{
		FromID:   a,
		FromDecl: from.decl,
		FromLine: from.line,
		FromCol:  from.col,
		ToID:     b,
		ToDecl:   to.decl,
		ToLine:   to.line,
		ToCol:    to.col,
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
