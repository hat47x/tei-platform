// Command workflow-inventory renders .github/workflows/README.md from the
// workflow files, and verifies that the committed copy matches.
//
// The index exists because 110 workflow files with no index meant finding the
// workflow that covers a path required opening files. It drifted twice within a
// day of being added: one session added a workflow, another changed a trigger,
// and both left the table describing the previous tree. A check that only asks
// "is this file named in the README" catches the first drift and misses the
// second, because a renamed `name:` or an added `on:` keeps the row present while
// making it wrong.
//
// So the README is generated, not maintained by hand: Render produces it from the
// files, and the package's test fails when the committed README differs from what
// Render produces. Neither a new workflow nor a changed name or trigger can pass
// without regenerating.
//
// Usage:
//
//	go run ./tools/repository-workflow-inventory            # print the README
//	go run ./tools/repository-workflow-inventory -write     # rewrite it
//	go run ./tools/repository-workflow-inventory -check      # exit 1 on drift
//
// The generator writes only what it can read: the file name, the `name:` field,
// the `on:` events, and whether the file filters by `paths:`. It does not invent
// a description of what each check proves, because that cannot be derived from
// the file and a guessed sentence is worse than none.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	workflowDir    = ".github/workflows"
	readmeName     = "README.md"
	tableStart     = "| ファイル | 名前 | 実行契機 | パスで絞る |"
	tableDivider   = "| --- | --- | --- | --- |"
	workflowSuffix = ".yml"
)

// workflow is one workflow file and the facts the table shows.
type workflow struct {
	File   string
	Name   string
	Events []string
	Paths  bool
}

// Render returns the README text for the workflows under root.
func Render(root string) (string, error) {
	dir := filepath.Join(root, filepath.FromSlash(workflowDir))
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	var workflows []workflow
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), workflowSuffix) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return "", err
		}
		text := string(raw)
		workflows = append(workflows, workflow{
			File:   entry.Name(),
			Name:   fieldValue(text, "name"),
			Events: eventsOf(text),
			Paths:  strings.Contains(text, "paths:"),
		})
	}
	sort.Slice(workflows, func(i, j int) bool { return workflows[i].File < workflows[j].File })

	var out []string
	out = append(out, "# GitHub Actions のワークフロー")
	out = append(out, "")
	out = append(out, fmt.Sprintf(
		"このリポジトリの CI は、ここに置いた %d 本のワークフローで構成しています。"+
			"**この表は各ファイルの `name:` と `on:` から生成しています。**"+
			"各ワークフローが何を検査するかは、ファイル本体とその検査対象の文書を正とします。", len(workflows)))
	out = append(out, "")
	out = append(out, "**この表は手で編集しません。** `go run ./tools/repository-workflow-inventory -write` で作り直し、"+
		"`TestWorkflowReadmeMatchesTheWorkflowFiles` が生成物との一致を検査します。")
	out = append(out, "")
	out = append(out, "## 一覧")
	out = append(out, "")
	out = append(out, tableStart)
	out = append(out, tableDivider)
	for _, item := range workflows {
		events := "(不明)"
		if len(item.Events) > 0 {
			quoted := make([]string, 0, len(item.Events))
			for _, event := range item.Events {
				quoted = append(quoted, "`"+event+"`")
			}
			events = strings.Join(quoted, ", ")
		}
		paths := "いいえ"
		if item.Paths {
			paths = "はい"
		}
		out = append(out, fmt.Sprintf("| [`%s`](%s) | %s | %s | %s |", item.File, item.File, item.Name, events, paths))
	}
	out = append(out, "")
	out = append(out, "## 絞り込みの意味")
	out = append(out, "")
	out = append(out, "「パスで絞る」がはいのワークフローは、`paths:` を持つため**変更されたファイルに応じてだけ起動**します。"+
		"**そのワークフローが読む fixture や設定を変えたときは、`paths:` に入っているかを確かめてください。**"+
		"入っていないと、変更したのに起動せず、検査が静かに古いまま通ります。")
	out = append(out, "")
	return strings.Join(out, "\n") + "\n", nil
}

// fieldValue reads a top-level `key: value` field.
func fieldValue(text, key string) string {
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, key+": ") {
			return strings.TrimSpace(strings.TrimPrefix(line, key+": "))
		}
	}
	return "(no name field)"
}

// eventsOf returns the event names under the top-level `on:` key, including the
// one-line list form.
func eventsOf(text string) []string {
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "on: [") {
			inner := strings.TrimSuffix(strings.TrimPrefix(line, "on: ["), "]")
			var events []string
			for _, part := range strings.Split(inner, ",") {
				if trimmed := strings.TrimSpace(part); trimmed != "" {
					events = append(events, trimmed)
				}
			}
			return events
		}
	}
	var events []string
	inOn := false
	for _, line := range strings.Split(text, "\n") {
		if line == "on:" || strings.HasPrefix(line, "on:") && !strings.HasPrefix(line, "on: [") {
			inOn = true
			continue
		}
		if !inOn {
			continue
		}
		if len(line) > 0 && line[0] != ' ' && line != "" {
			break
		}
		// An event key sits at exactly two spaces. A key nested under it (the
		// `paths:` of a `pull_request:` block) is at four or more and is not an
		// event.
		if !strings.HasPrefix(line, "  ") || strings.HasPrefix(line, "    ") {
			continue
		}
		trimmed := strings.TrimSpace(line)
		if !strings.HasSuffix(trimmed, ":") {
			continue
		}
		events = append(events, strings.TrimSuffix(trimmed, ":"))
	}
	return events
}

func main() {
	write := flag.Bool("write", false, "rewrite the README")
	check := flag.Bool("check", false, "exit 1 when the README differs")
	root := flag.String("repo", ".", "repository root")
	flag.Parse()

	rendered, err := Render(*root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(2)
	}

	path := filepath.Join(*root, filepath.FromSlash(workflowDir), readmeName)
	switch {
	case *write:
		if err := os.WriteFile(path, []byte(rendered), 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(2)
		}
		fmt.Println("wrote", path)
	case *check:
		committed, err := os.ReadFile(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(2)
		}
		if !matches(committed, rendered) {
			fmt.Fprintf(os.Stderr, "%s does not match the workflow files; run go run ./tools/repository-workflow-inventory -write\n", path)
			os.Exit(1)
		}
		fmt.Println("ok")
	default:
		fmt.Print(rendered)
	}
}

// matches reports whether the committed bytes describe the rendered index.
// A CRLF copy of the same text compares equal: the repository is checked out on
// Windows as well, and line endings are not drift.
func matches(committed []byte, rendered string) bool {
	return normalize(string(committed)) == normalize(rendered)
}

// normalize makes a CRLF copy compare equal to an LF one.
func normalize(text string) string {
	return strings.ReplaceAll(text, "\r\n", "\n")
}
