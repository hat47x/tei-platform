package main

import (
	"context"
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
	var readmes stringList
	flag.Var(&readmes, "readme", "検査するREADME（複数回指定できる。cwdはリポジトリのルートを基準にする）")
	jsonOut := flag.Bool("json", false, "機械可読な結果をstdoutへ出す")
	root := flag.String("root", "", "リポジトリのルート（省略時はgo.modを上へ探す）")
	defaultTimeoutFlag := flag.Int("default-timeout", defaultTimeout, "timeoutSecondsを省略した例の制限秒数")
	flag.Parse()

	if len(readmes) == 0 {
		fmt.Fprintln(os.Stderr, "readme-bdd: -readme を一つ以上指定する")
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

	reports := make([]Report, 0, len(readmes))
	readmeErrors := make([]readmeError, 0, len(readmes))
	var failures []string
	for _, readme := range readmes {
		report, err := checkREADME(context.Background(), readme, resolvedRoot, *defaultTimeoutFlag)
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", readme, err))
			readmeErrors = append(readmeErrors, readmeError{Readme: readme, Error: err.Error()})
			fmt.Fprintf(os.Stderr, "readme-bdd: %s: %v\n", readme, err)
			continue
		}
		reports = append(reports, *report)
		if !*jsonOut {
			printHuman(*report)
		}
		if report.Summary.Failed > 0 || report.Summary.Errored > 0 {
			failures = append(failures, fmt.Sprintf("%s: %d failed, %d errored", readme, report.Summary.Failed, report.Summary.Errored))
		}
	}

	if *jsonOut {
		combined := multiReport{
			Format:    reportsFormat,
			Reports:   reports,
			Errors:    readmeErrors,
			Authority: authorityNote,
		}
		summaries := make([]Summary, 0, len(reports))
		for _, r := range reports {
			summaries = append(summaries, r.Summary)
		}
		combined.Summary = mergeSummaries(summaries)
		out, err := json.MarshalIndent(combined, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "readme-bdd: 結果をJSONにできない: %v\n", err)
			os.Exit(2)
		}
		fmt.Println(string(out))
	}

	if len(failures) > 0 {
		if !*jsonOut {
			fmt.Fprintf(os.Stderr, "readme-bdd: FAIL\n")
			for _, failure := range failures {
				fmt.Fprintf(os.Stderr, "  %s\n", failure)
			}
		}
		os.Exit(1)
	}
	if !*jsonOut {
		fmt.Printf("readme-bdd: PASS (%d README)\n", len(reports))
	}
}

func printHuman(report Report) {
	fmt.Printf("%s (section line %d, sha256 %s)\n", report.Readme, report.SectionLine, shortDigest(report.SectionSHA256))
	for _, c := range report.Cases {
		fmt.Printf("%-5s %s (%s, %s, line %d, %dms)\n", c.Status, c.CaseID, c.Constraint, c.Kind, c.Line, c.DurationMs)
		for _, failure := range c.Failures {
			fmt.Printf("      %s\n", failure)
		}
		if c.Error != "" {
			fmt.Printf("      %s\n", c.Error)
		}
	}
	fmt.Printf("%d cases: %d pass, %d fail, %d error\n", report.Summary.Total, report.Summary.Passed, report.Summary.Failed, report.Summary.Errored)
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
