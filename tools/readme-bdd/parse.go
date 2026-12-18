package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Document is one README whose BDD section was parsed and validated.
type Document struct {
	Path          string
	Root          string
	SectionLine   int
	SectionText   string
	SectionSHA256 string
	Constraints   []Constraint
	Cases         []ParsedCase
}

type fenceBlock struct {
	Start int // 0-based line index of the opening fence
	End   int // 0-based line index of the closing fence
	Info  string
	Lines []string
}

var caseIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
var requiredEnvName = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*$`)

var errNoSection = fmt.Errorf("README駆動BDDの節が無い")

// parseREADME reads and validates one README. It does not execute anything.
func parseREADME(path, root string, defaultTimeoutSeconds int) (*Document, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("rootを絶対パスへできない: %w", err)
	}
	absRoot, err = filepath.EvalSymlinks(absRoot)
	if err != nil {
		return nil, fmt.Errorf("rootを解決できない: %w", err)
	}

	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("READMEを絶対パスへできない: %w", err)
	}
	data, err := os.ReadFile(absPath)
	if err != nil {
		return nil, fmt.Errorf("READMEを読めない (%s): %w", path, err)
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.TrimPrefix(text, "\ufeff")
	lines := strings.Split(text, "\n")

	fences, inFence, err := scanFences(lines)
	if err != nil {
		return nil, err
	}

	headingIndex := -1
	for i, line := range lines {
		if inFence[i] {
			continue
		}
		if strings.TrimSpace(line) != sectionHeading {
			continue
		}
		if headingIndex >= 0 {
			return nil, fmt.Errorf("同じ見出しが複数ある: %d行目と%d行目", headingIndex+1, i+1)
		}
		headingIndex = i
	}
	if headingIndex < 0 {
		return nil, errNoSection
	}

	endIndex := len(lines)
	for i := headingIndex + 1; i < len(lines); i++ {
		if inFence[i] {
			continue
		}
		trimmed := strings.TrimSpace(lines[i])
		if strings.HasPrefix(trimmed, "# ") || strings.HasPrefix(trimmed, "## ") {
			endIndex = i
			break
		}
	}
	sectionText := strings.Join(lines[headingIndex:endIndex], "\n")
	sectionSum := sha256.Sum256([]byte(sectionText))

	doc := &Document{
		Path:          absPath,
		Root:          absRoot,
		SectionLine:   headingIndex + 1,
		SectionText:   sectionText,
		SectionSHA256: hex.EncodeToString(sectionSum[:]),
	}

	// A block tagged tei-readme-bdd outside the section could hide an
	// unchecked case, so it is rejected instead of ignored.
	for _, fence := range fences {
		if fence.Info != blockInfoString {
			continue
		}
		if fence.Start < headingIndex || fence.Start >= endIndex {
			return nil, fmt.Errorf("tei-readme-bddブロックが節の外にある: %d行目", fence.Start+1)
		}
	}

	constraints, err := parseConstraintTable(lines, inFence, headingIndex, endIndex)
	if err != nil {
		return nil, err
	}
	doc.Constraints = constraints
	byID := map[string]bool{}
	for _, c := range constraints {
		byID[c.ID] = true
	}

	caseIDs := map[string]int{}
	usedConstraints := map[string]bool{}
	for _, fence := range fences {
		if fence.Info != blockInfoString {
			continue
		}
		if len(fence.Lines) == 0 {
			return nil, fmt.Errorf("%d行目のブロックが空", fence.Start+1)
		}
		content := strings.Join(fence.Lines, "\n")
		var c Case
		if err := decodeStrictJSON(content, &c); err != nil {
			return nil, fmt.Errorf("%d行目のブロックをJSONとして読めない: %w", fence.Start+1, err)
		}
		if c.TimeoutSeconds < 0 || c.TimeoutSeconds > maxTimeout {
			return nil, fmt.Errorf("%d行目: timeoutSecondsが0以上%d以下でない: %d", fence.Start+1, maxTimeout, c.TimeoutSeconds)
		}
		if c.TimeoutSeconds == 0 {
			c.TimeoutSeconds = defaultTimeoutSeconds
			if c.TimeoutSeconds == 0 {
				c.TimeoutSeconds = defaultTimeout
			}
		}
		if err := validateCase(c); err != nil {
			return nil, fmt.Errorf("%d行目のブロックが不正: %w", fence.Start+1, err)
		}
		if !byID[c.Constraint] {
			return nil, fmt.Errorf("%d行目: 制約ID %q が制約表に無い", fence.Start+1, c.Constraint)
		}
		if prev, ok := caseIDs[c.CaseID]; ok {
			return nil, fmt.Errorf("caseId %q が重複している: %d行目と%d行目", c.CaseID, prev, fence.Start+1)
		}
		caseIDs[c.CaseID] = fence.Start + 1

		cwd, err := resolveCwd(absRoot, c.Cwd)
		if err != nil {
			return nil, fmt.Errorf("%d行目: %w", fence.Start+1, err)
		}
		doc.Cases = append(doc.Cases, ParsedCase{Case: c, Line: fence.Start + 1, CwdAbs: cwd})
		usedConstraints[c.Constraint] = true
	}
	if len(doc.Cases) == 0 {
		return nil, fmt.Errorf("節はあるが、実行できる例が0件")
	}
	var uncovered []string
	for _, c := range constraints {
		if !usedConstraints[c.ID] {
			uncovered = append(uncovered, c.ID)
		}
	}
	if len(uncovered) > 0 {
		return nil, fmt.Errorf("例が無い制約がある: %s", strings.Join(uncovered, ", "))
	}
	return doc, nil
}

// scanFences finds every fenced code block and marks the lines inside them.
func scanFences(lines []string) ([]fenceBlock, map[int]bool, error) {
	inFence := make(map[int]bool, len(lines))
	var blocks []fenceBlock
	var open *fenceBlock
	fenceChar := byte(0)
	fenceLen := 0
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if open == nil {
			char, n, ok := fenceMarker(trimmed)
			if !ok {
				continue
			}
			fenceChar, fenceLen = char, n
			info := strings.TrimSpace(trimmed[n:])
			open = &fenceBlock{Start: i, Info: info}
			inFence[i] = true
			continue
		}
		inFence[i] = true
		if closingFence(trimmed, fenceChar, fenceLen) {
			open.End = i
			blocks = append(blocks, *open)
			open = nil
			continue
		}
		open.Lines = append(open.Lines, line)
	}
	if open != nil {
		return nil, nil, fmt.Errorf("%d行目のフェンスが閉じていない", open.Start+1)
	}
	return blocks, inFence, nil
}

func fenceMarker(trimmed string) (byte, int, bool) {
	for _, char := range []byte{'`', '~'} {
		n := 0
		for n < len(trimmed) && trimmed[n] == char {
			n++
		}
		if n >= 3 {
			return char, n, true
		}
	}
	return 0, 0, false
}

func closingFence(trimmed string, char byte, n int) bool {
	count := 0
	for count < len(trimmed) && trimmed[count] == char {
		count++
	}
	if count < n {
		return false
	}
	return strings.TrimSpace(trimmed[count:]) == ""
}

var skippedDiscoveryDirs = map[string]bool{
	".git": true, "node_modules": true, ".scratch": true, ".scratch-quarantine": true,
	".tmp": true, ".local": true,
}

// discoverReadmes returns every README under root that has an actual
// "振る舞い仕様（README駆動BDD）" heading outside a fenced block. The caller
// parses each one; a malformed section is reported as a failure, not skipped.
func discoverReadmes(root string) ([]string, error) {
	var paths []string
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if skippedDiscoveryDirs[entry.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(entry.Name(), ".md") {
			return nil
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("discovery refuses non-regular Markdown file: %s", path)
		}
		has, err := hasBDDSection(path)
		if err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
		if has {
			paths = append(paths, path)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("「%s」を持つREADMEが0件（探索範囲か節の書き方を確かめる）", strings.TrimPrefix(sectionHeading, "## "))
	}
	sort.Strings(paths)
	return paths, nil
}

// hasBDDSection reports whether path has the section heading outside a fence.
func hasBDDSection(path string) (bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.TrimPrefix(text, "\ufeff")
	lines := strings.Split(text, "\n")
	_, inFence, err := scanFences(lines)
	if err != nil {
		return false, err
	}
	for i, line := range lines {
		if !inFence[i] && strings.TrimSpace(line) == sectionHeading {
			return true, nil
		}
	}
	return false, nil
}

func parseConstraintTable(lines []string, inFence map[int]bool, start, end int) ([]Constraint, error) {
	var constraints []Constraint
	inTable := false
	ids := map[string]bool{}
	for i := start; i < end; i++ {
		if inFence[i] {
			continue
		}
		trimmed := strings.TrimSpace(lines[i])
		if !strings.HasPrefix(trimmed, "|") {
			inTable = false
			continue
		}
		cells := splitTableRow(trimmed)
		if !inTable {
			if len(cells) >= 3 && cells[0] == "制約ID" {
				inTable = true
			}
			continue
		}
		if isTableSeparator(cells) {
			continue
		}
		if len(cells) < 3 {
			return nil, fmt.Errorf("%d行目の制約表が3列未満", i+1)
		}
		id := cells[0]
		if id == "" || strings.ContainsAny(id, " \t") {
			return nil, fmt.Errorf("%d行目の制約IDが空か空白を含む: %q", i+1, id)
		}
		if ids[id] {
			return nil, fmt.Errorf("制約ID %q が重複している (%d行目)", id, i+1)
		}
		if cells[1] == "" || cells[2] == "" {
			return nil, fmt.Errorf("%d行目の制約文か独立Expectedの由来が空", i+1)
		}
		ids[id] = true
		constraints = append(constraints, Constraint{ID: id, Statement: cells[1], Provenance: cells[2]})
	}
	if len(constraints) == 0 {
		return nil, fmt.Errorf("制約表が無い（見出し直後に | 制約ID | 業務上の制約 | 独立Expectedの由来 | を置く）")
	}
	return constraints, nil
}

func splitTableRow(line string) []string {
	line = strings.TrimSpace(line)
	line = strings.TrimPrefix(line, "|")
	line = strings.TrimSuffix(line, "|")
	parts := strings.Split(line, "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

func isTableSeparator(cells []string) bool {
	for _, cell := range cells {
		cell = strings.TrimSpace(cell)
		if cell == "" {
			return false
		}
		for _, r := range cell {
			if r != '-' && r != ':' {
				return false
			}
		}
	}
	return true
}

func decodeStrictJSON(content string, out any) error {
	dec := json.NewDecoder(strings.NewReader(content))
	dec.DisallowUnknownFields()
	dec.UseNumber()
	if err := dec.Decode(out); err != nil {
		return err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return fmt.Errorf("JSONの後に別の値がある")
		}
		return fmt.Errorf("JSONの後に余分なデータがある: %w", err)
	}
	return nil
}

func validateCase(c Case) error {
	if c.Format != caseFormat {
		return fmt.Errorf("formatが%qでない: %q", caseFormat, c.Format)
	}
	if !caseIDPattern.MatchString(c.CaseID) {
		return fmt.Errorf("caseIdが不正: %q", c.CaseID)
	}
	if c.Constraint == "" {
		return fmt.Errorf("constraintが空")
	}
	switch c.Kind {
	case "normal", "boundary", "error":
	default:
		return fmt.Errorf("kindがnormal/boundary/errorでない: %q", c.Kind)
	}
	if len(c.Argv) == 0 || c.Argv[0] == "" {
		return fmt.Errorf("argvが空")
	}
	if strings.ContainsAny(c.Argv[0], `/\`) {
		return fmt.Errorf("argv[0]にパス区切りを含めない: %q", c.Argv[0])
	}
	base := strings.ToLower(filepath.Base(c.Argv[0]))
	base = strings.TrimSuffix(base, ".exe")
	switch base {
	case "go", "node", "python", "python3":
	default:
		return fmt.Errorf("argv[0]が許可された実行ファイルでない: %q", c.Argv[0])
	}
	if c.Expect.ExitCode == nil && !c.Expect.ExitNonZero {
		return fmt.Errorf("expect.exitCodeかexpect.exitNonZeroのどちらかが要る")
	}
	if c.Expect.ExitCode != nil && c.Expect.ExitNonZero {
		return fmt.Errorf("expect.exitCodeとexpect.exitNonZeroを同時に指定しない")
	}
	if !c.Expect.hasOutputAssertion() {
		return fmt.Errorf("終了コードだけの期待は拒否する（出力の期待を一つ以上置く）")
	}
	if err := validateRequires(c.Requires); err != nil {
		return err
	}
	for _, a := range c.Expect.StdoutJSONArrayContains {
		if err := validateJSONArrayContains(a); err != nil {
			return err
		}
	}
	for _, s := range c.Expect.StdoutContains {
		if s == "" {
			return fmt.Errorf("stdoutContainsに空文字を置かない")
		}
	}
	for _, s := range c.Expect.StdoutNotContains {
		if s == "" {
			return fmt.Errorf("stdoutNotContainsに空文字を置かない")
		}
	}
	for _, s := range c.Expect.StderrContains {
		if s == "" {
			return fmt.Errorf("stderrContainsに空文字を置かない")
		}
	}
	return nil
}

// validateRequires refuses a declaration that could not be acted on. A case
// that declares no environment keeps its former meaning (it runs, or fails),
// so an empty Requires is valid.
func validateRequires(r Requires) error {
	if len(r.Env) == 0 {
		if r.Reason != "" {
			return fmt.Errorf("requires.reasonはrequires.envがあるときだけ書く（環境変数を一つも宣言していない）")
		}
		return nil
	}
	if strings.TrimSpace(r.Reason) == "" {
		return fmt.Errorf("requires.reasonが空（環境変数を宣言したら、何のための環境かを書く）")
	}
	seen := map[string]bool{}
	for _, name := range r.Env {
		if !requiredEnvName.MatchString(name) {
			return fmt.Errorf("requires.envは[A-Z_][A-Z0-9_]*形式の環境変数名だけを受理する")
		}
		if seen[name] {
			return fmt.Errorf("requires.envが重複している: %q", name)
		}
		seen[name] = true
	}
	return nil
}

func validateJSONArrayContains(a JSONArrayContains) error {
	if a.Path == "" {
		return fmt.Errorf("stdoutJSONArrayContainsのpathが空")
	}
	if strings.ContainsAny(a.Path, "[]") {
		return fmt.Errorf("stdoutJSONArrayContainsのpathに配列索引やワイルドカードを書かない: %q", a.Path)
	}
	for _, segment := range strings.Split(a.Path, ".") {
		if segment == "" {
			return fmt.Errorf("stdoutJSONArrayContainsのpathに空の区切りがある: %q", a.Path)
		}
	}
	if len(a.Match) == 0 {
		return fmt.Errorf("stdoutJSONArrayContainsのmatchが空（path %q）", a.Path)
	}
	return nil
}

func resolveCwd(root, cwd string) (string, error) {
	if cwd == "" {
		cwd = "."
	}
	if filepath.IsAbs(cwd) {
		return "", fmt.Errorf("cwdはリポジトリのルートからの相対パスにする: %q", cwd)
	}
	joined := filepath.Join(root, cwd)
	resolved, err := filepath.EvalSymlinks(joined)
	if err != nil {
		return "", fmt.Errorf("cwdを解決できない: %w", err)
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", fmt.Errorf("cwdを調べられない: %w", err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("cwdがディレクトリでない: %q", cwd)
	}
	rel, err := filepath.Rel(root, resolved) // root is already symlink-resolved by parseREADME
	if err != nil {
		return "", fmt.Errorf("cwdとrootの関係を求められない: %w", err)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("cwdがリポジトリの外を指す: %q", cwd)
	}
	return resolved, nil
}
