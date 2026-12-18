package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type stringList []string

func (s *stringList) String() string { return strings.Join(*s, ",") }
func (s *stringList) Set(v string) error {
	if v == "" {
		return fmt.Errorf("空のreadmeは指定できない")
	}
	*s = append(*s, v)
	return nil
}

func main() {
	var readmes, changedPaths, cases, sectionPins stringList
	flag.Var(&sectionPins, "expect-section-sha256", "-case の実行前に照合する一覧の sectionSha256")
	flag.Var(&cases, "case", "1つの -readme 内で再実行する例の完全一致ID")
	flag.Var(&changedPaths, "changed-path", "-list の再検証候補と照合するリポジトリ相対パス（複数指定可）")
	flag.Var(&readmes, "readme", "検査するREADME（複数回指定できる。cwdはリポジトリのルートを基準にする）")
	jsonOut := flag.Bool("json", false, "機械可読な結果をstdoutへ出す")
	list := flag.Bool("list", false, "例を実行せず、制約と例の位置をJSONで列挙する")
	requireMatch := flag.Bool("require-match", false, "-list で、-changed-path の各パスが少なくとも一つの例と一致することを要求する")
	discover := flag.Bool("discover", false, "リポジトリ内で「振る舞い仕様」節を持つREADMEを探して検査する")
	requireAll := flag.Bool("require-all", false, "NOT RUN があれば終了コード1にする（実環境の受入用）")
	root := flag.String("root", "", "リポジトリのルート（省略時はgo.modを上へ探す）")
	defaultTimeoutFlag := flag.Int("default-timeout", defaultTimeout, "timeoutSecondsを省略した例の制限秒数")
	flag.Parse()

	var caseID string
	if len(cases) > 0 {
		if len(cases) != 1 || len(readmes) != 1 || *discover || *list || !caseIDPattern.MatchString(cases[0]) {
			fmt.Fprintln(os.Stderr, "readme-bdd: -case には有効なID一つと -readme 一つが必要（-list と -discover は併用不可）")
			os.Exit(2)
		}
		caseID = cases[0]
	}
	var sectionPin string
	if len(sectionPins) > 0 {
		pin := sectionPins[0]
		_, err := hex.DecodeString(pin)
		if len(sectionPins) != 1 || caseID == "" || len(pin) != sha256.Size*2 || err != nil || pin != strings.ToLower(pin) {
			fmt.Fprintln(os.Stderr, "readme-bdd: -expect-section-sha256 には -case と小文字のSHA-256一つが必要")
			os.Exit(2)
		}
		sectionPin = pin
	}
	if caseID != "" && sectionPin == "" {
		fmt.Fprintln(os.Stderr, "readme-bdd: -case には -expect-section-sha256 の指定が必要")
		os.Exit(2)
	}
	if *requireMatch && (!*list || len(changedPaths) == 0) {
		fmt.Fprintln(os.Stderr, "readme-bdd: -require-match には -list と -changed-path が必要")
		os.Exit(2)
	}
	if len(changedPaths) > 0 && !*list {
		fmt.Fprintln(os.Stderr, "readme-bdd: -changed-path には -list が必要")
		os.Exit(2)
	}
	if err := validateChangedPaths(changedPaths); err != nil {
		fmt.Fprintln(os.Stderr, "readme-bdd:", err)
		os.Exit(2)
	}
	if len(readmes) == 0 && !*discover {
		fmt.Fprintln(os.Stderr, "readme-bdd: -readme か -discover のどちらかを指定する")
		flag.Usage()
		os.Exit(2)
	}
	if *defaultTimeoutFlag <= 0 || *defaultTimeoutFlag > maxTimeout {
		fmt.Fprintf(os.Stderr, "readme-bdd: -default-timeout は1以上%d以下\n", maxTimeout)
		os.Exit(2)
	}
	resolvedRoot := *root
	if resolvedRoot == "" {
		var err error
		resolvedRoot, err = findRoot()
		if err != nil {
			fmt.Fprintf(os.Stderr, "readme-bdd: %v\n", err)
			os.Exit(2)
		}
	}

	readmeErrors := make([]readmeError, 0, len(readmes)+1)
	var failures []string
	selected := make([]string, 0, len(readmes))
	seen := map[string]bool{}
	add := func(path string) {
		abs, err := filepath.Abs(path)
		if err != nil {
			abs = path
		}
		if seen[abs] {
			return
		}
		seen[abs] = true
		selected = append(selected, path)
	}
	if *discover {
		discovered, err := discoverReadmes(resolvedRoot)
		if err != nil {
			readmeErrors = append(readmeErrors, readmeError{Readme: "(discover)", Error: err.Error()})
			failures = append(failures, fmt.Sprintf("(discover): %v", err))
			fmt.Fprintf(os.Stderr, "readme-bdd: discover: %v\n", err)
		}
		for _, path := range discovered {
			add(path)
		}
	}
	for _, readme := range readmes {
		add(readme)
	}

	if *list {
		if err := writeCatalog(os.Stdout, resolvedRoot, selected, *defaultTimeoutFlag, readmeErrors, changedPaths, *requireMatch); err != nil {
			fmt.Fprintf(os.Stderr, "readme-bdd: %v\n", err)
			os.Exit(1)
		}
		return
	}

	reports := make([]Report, 0, len(selected))
	for _, readme := range selected {
		report, err := checkREADMECase(context.Background(), readme, resolvedRoot, *defaultTimeoutFlag, caseID, sectionPin)
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", readme, err))
			readmeErrors = append(readmeErrors, readmeError{Readme: readme, Error: err.Error()})
			if !*jsonOut {
				fmt.Fprintf(os.Stderr, "readme-bdd: %s: %v\n", readme, err)
			}
			continue
		}
		reports = append(reports, *report)
		if !*jsonOut {
			if report.SelectedCase != "" {
				fmt.Printf("selected case: %s (%d other cases excluded)\n", report.SelectedCase, report.ExcludedCases)
			}
			printHuman(*report)
		}
		if report.Summary.Failed > 0 || report.Summary.Errored > 0 {
			message := fmt.Sprintf("%s: %d failed, %d errored", readme, report.Summary.Failed, report.Summary.Errored)
			failures = append(failures, message)
			if !*jsonOut {
				fmt.Fprintf(os.Stderr, "readme-bdd: %s\n", message)
			}
		}
	}

	summaries := make([]Summary, 0, len(reports))
	for _, r := range reports {
		summaries = append(summaries, r.Summary)
	}
	summary := mergeSummaries(summaries)
	if *requireAll && summary.NotRun > 0 {
		failures = append(failures, fmt.Sprintf("-require-all: %d cases not run", summary.NotRun))
	}
	status := aggregateStatus(summary, len(failures) != 0)
	if *jsonOut {
		combined := multiReport{
			Format:    reportsFormat,
			Reports:   reports,
			Errors:    readmeErrors,
			Authority: authorityNote,
			Summary:   summary,
		}
		if combined.Reports == nil {
			combined.Reports = []Report{}
		}
		if combined.Errors == nil {
			combined.Errors = []readmeError{}
		}
		out, err := json.MarshalIndent(combined, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "readme-bdd: 結果をJSONにできない: %v\n", err)
			os.Exit(2)
		}
		fmt.Println(string(out))
	}

	if !*jsonOut {
		fmt.Printf("readme-bdd: %s (%d README; %s)\n", status, len(reports), summaryText(summary))
	}
	if status == "FAIL" {
		if !*jsonOut {
			for _, failure := range failures {
				fmt.Fprintf(os.Stderr, "  %s\n", failure)
			}
		}
		os.Exit(1)
	}
}

func aggregateStatus(summary Summary, hasErrors bool) string {
	switch {
	case hasErrors || summary.Failed > 0 || summary.Errored > 0:
		return "FAIL"
	case summary.Executed == 0:
		return "NOT RUN"
	case summary.NotRun > 0:
		return "PARTIAL"
	default:
		return "PASS"
	}
}

func summaryText(s Summary) string {
	return fmt.Sprintf("%d cases: %d executed, %d pass, %d fail, %d error, %d not run",
		s.Total, s.Executed, s.Passed, s.Failed, s.Errored, s.NotRun)
}

func printHuman(report Report) {
	fmt.Printf("%s (section line %d, sha256 %s)\n", report.Readme, report.SectionLine, shortDigest(report.SectionSHA256))
	for _, c := range report.Cases {
		fmt.Printf("%-7s %s (%s, %s, line %d, %dms)\n", c.Status, c.CaseID, c.Constraint, c.Kind, c.Line, c.DurationMs)
		for _, failure := range c.Failures {
			fmt.Printf("      %s\n", failure)
		}
		if c.Error != "" {
			fmt.Printf("      %s\n", c.Error)
		}
		if c.Status == "NOT RUN" {
			fmt.Printf("      not run: %s\n", c.NotRunReason)
		}
	}
	fmt.Printf("%d cases: %d executed, %d pass, %d fail, %d error, %d not run\n",
		report.Summary.Total, report.Summary.Executed, report.Summary.Passed,
		report.Summary.Failed, report.Summary.Errored, report.Summary.NotRun)
}

func shortDigest(digest string) string {
	if len(digest) <= 12 {
		return digest
	}
	return digest[:12]
}

func findRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("カレントディレクトリからgo.modを持つディレクトリが見つからない")
		}
		dir = parent
	}
}
