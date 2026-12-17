package main

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// declaredReader is one entry of `tei target-readers`.
type declaredReader struct {
	ID       string `json:"id"`
	Query    string `json:"query"`
	Database string `json:"database"`
	Provider string `json:"provider"`
	Inputs   []struct {
		Parameter string `json:"parameter"`
		Nullable  bool   `json:"nullable"`
	} `json:"inputs"`
	Attributes []string `json:"attributes"`
}

// The first change must point to the Reader listed by target-readers and
// supply the query parameters its generated Web page actually accepts.
func TestTheFirstChangeNamesAReaderTheWorkspaceDeclares(t *testing.T) {
	binary := buildCLIForLifecycle(t)
	workspace := filepath.Join("..", "..", "reference", "workspace")
	if _, err := os.Stat(filepath.Join(workspace, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}

	guide, err := os.ReadFile(filepath.Join("..", "..", "docs", "first-change.md"))
	if err != nil {
		t.Fatalf("read the guide: %v", err)
	}
	_, step, found := strings.Cut(strings.ReplaceAll(string(guide), "\r\n", "\n"), "\n## 5. ")
	if !found {
		t.Fatal("cannot locate step 5 in the first-change guide")
	}
	step, _, _ = strings.Cut(step, "\n## ")
	prose, fenced, found := strings.Cut(step, "\n```bash\n")
	if !found {
		t.Fatal("step 5 must contain a bash block")
	}
	command, examples, found := strings.Cut(fenced, "\n```\n")
	if !found {
		t.Fatal("step 5 bash block is not closed")
	}
	matches := regexp.MustCompile(`(?m)^[ \t]*-reader[ \t]+([^\s\\]+)`).FindAllStringSubmatch(command, -1)
	if len(matches) != 1 {
		t.Fatalf("step 5 must select exactly one -reader, got %v", matches)
	}
	guideID := strings.Trim(matches[0][1], `"'`)
	const discovery = `./tei target-readers -workspace "$TEI_FIRST_WORKSPACE"`
	var hasDiscovery bool
	for _, paragraph := range strings.Split(prose, "\n\n") {
		if strings.Contains(paragraph, "`"+discovery+"`") && strings.Contains(paragraph, "`"+guideID+"`") {
			hasDiscovery = true
			break
		}
	}
	if !hasDiscovery {
		t.Fatalf("step 5 must name %s in the paragraph that shows how to list Readers", guideID)
	}

	// Read the actual links, not an order_id constant from the CLI example
	// in a different step. The generated page looks up Parameter, not Input.
	links := regexp.MustCompile(`\]\((https?://[^\s)]+)\)`).FindAllStringSubmatch(examples, -1)
	queries := map[string]url.Values{}
	for _, link := range links {
		u, err := url.Parse(link[1])
		if err != nil {
			t.Fatalf("parse link %q: %v", link[1], err)
		}
		if u.Hostname() != "127.0.0.1" || u.Path != "/" {
			continue
		}
		params, err := url.ParseQuery(u.RawQuery)
		if err != nil || len(params) == 0 {
			t.Fatalf("step 5 browser example %q has invalid or empty query parameters: %v", link[1], err)
		}
		for key, values := range params {
			if len(values) != 1 || values[0] == "" {
				t.Fatalf("step 5 browser example %q must give one non-empty value for %q", link[1], key)
			}
		}
		queries[link[1]] = params
	}
	if len(queries) != 3 {
		t.Fatalf("step 5 must have three distinct browser examples, got %v", queries)
	}

	run := runCLIProcessWithStreams(t, binary, "target-readers", "-workspace", workspace)
	if run.code != 0 {
		t.Fatalf("target-readers failed: code=%d stdout=%s stderr=%s", run.code, run.stdout, run.stderr)
	}
	var report struct {
		OK     bool   `json:"ok"`
		Mode   string `json:"mode"`
		Result struct {
			Readers []declaredReader `json:"readers"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(run.stdout), &report); err != nil {
		t.Fatalf("target-readers did not answer JSON: %v (%s)", err, run.stdout)
	}
	if !report.OK || report.Mode != "declared" {
		t.Fatalf("target-readers did not answer a declared list: ok=%t mode=%q", report.OK, report.Mode)
	}
	byID := map[string]declaredReader{}
	for _, reader := range report.Result.Readers {
		byID[reader.ID] = reader
	}
	reader, declared := byID[guideID]
	if !declared {
		t.Fatalf("step 5 selects %q, which target-readers did not list", guideID)
	}
	for link, params := range queries {
		missing, unknown := readerQueryDifferences(reader, params)
		if len(missing) != 0 || len(unknown) != 0 {
			t.Fatalf("step 5 URL %s does not match Reader %s: missing required inputs=%v; undeclared parameters=%v",
				link, guideID, missing, unknown)
		}
	}

	// The fixture must include a competing Reader which needs a further
	// parameter, not just another ID for the same request shape.
	var hasCompetingReader bool
	for id, other := range byID {
		if id == guideID {
			continue
		}
		for _, params := range queries {
			missing, _ := readerQueryDifferences(other, params)
			if len(missing) != 0 {
				hasCompetingReader = true
			}
		}
	}
	if !hasCompetingReader {
		t.Fatal("no other Reader requires a parameter not given in the step 5 URLs")
	}

	attributes := map[string]bool{}
	for _, attribute := range reader.Attributes {
		attributes[attribute] = true
	}
	for _, ruleAttribute := range []string{"sales.order_line.quantity", "sales.order_line.unit_price"} {
		if !attributes[ruleAttribute] {
			t.Fatalf("the guide's Reader %s does not fill %s, which a selected Rule reads", guideID, ruleAttribute)
		}
	}
	if reader.Database == "" || reader.Query == "" || reader.Provider == "" {
		t.Fatalf("the guide's Reader %s does not state its database, query and provider: %+v", guideID, reader)
	}
}

func readerQueryDifferences(reader declaredReader, params url.Values) (missing, unknown []string) {
	known := map[string]bool{}
	for _, input := range reader.Inputs {
		known[input.Parameter] = true
		if !input.Nullable && !params.Has(input.Parameter) {
			missing = append(missing, input.Parameter)
		}
	}
	for parameter := range params {
		if !known[parameter] {
			unknown = append(unknown, parameter)
		}
	}
	return missing, unknown
}
