// Package main implements the README-driven BDD checker.
//
// The checker reads one execute-only section from a README, runs every case
// without a shell, and compares the observed output with expectations written
// in the same README. It never writes the README and never derives an
// expectation from observed output.
package main

const (
	caseFormat      = "tei.readme-bdd/v0"
	resultFormat    = "tei.readme-bdd.result/v0"
	reportsFormat   = "tei.readme-bdd.reports/v0"
	sectionHeading  = "## 振る舞い仕様（README駆動BDD）"
	blockInfoString = "tei-readme-bdd"
	defaultTimeout  = 120
	maxTimeout      = 600
)

// Case is one machine-readable example block.
type Case struct {
	Format         string   `json:"format"`
	CaseID         string   `json:"caseId"`
	Constraint     string   `json:"constraint"`
	Kind           string   `json:"kind"`
	Cwd            string   `json:"cwd"`
	Argv           []string `json:"argv"`
	TimeoutSeconds int      `json:"timeoutSeconds"`
	Expect         Expect   `json:"expect"`
}

// JSONArrayContains asserts that an array at Path has at least one element
// matching Match. It exists for business examples whose JSON field is a
// naturally ordered list: pinning the whole list would make the example
// fail when an unrelated element is added, while pinning only a scalar would
// lose the association between fields.
type JSONArrayContains struct {
	Path  string         `json:"path"`
	Match map[string]any `json:"match"`
}

// Expect is the independent expected observation. At least one output
// expectation is required; an exit status alone proves no behaviour.
type Expect struct {
	ExitCode                *int                `json:"exitCode"`
	ExitNonZero             bool                `json:"exitNonZero"`
	StdoutJSONSubset        map[string]any      `json:"stdoutJSONSubset"`
	StdoutJSONArrayContains []JSONArrayContains `json:"stdoutJSONArrayContains"`
	StdoutContains          []string            `json:"stdoutContains"`
	StdoutNotContains       []string            `json:"stdoutNotContains"`
	StdoutEndsWith          string              `json:"stdoutEndsWith"`
	StdoutEmpty             bool                `json:"stdoutEmpty"`
	StderrContains          []string            `json:"stderrContains"`
}

func (e Expect) hasOutputAssertion() bool {
	return len(e.StdoutJSONSubset) > 0 ||
		len(e.StdoutJSONArrayContains) > 0 ||
		len(e.StdoutContains) > 0 ||
		len(e.StdoutNotContains) > 0 ||
		e.StdoutEndsWith != "" ||
		e.StdoutEmpty ||
		len(e.StderrContains) > 0
}

// Constraint is one row of the business-constraint table.
type Constraint struct {
	ID         string
	Statement  string
	Provenance string
}

// ParsedCase is a validated case with its location.
type ParsedCase struct {
	Case
	Line   int
	CwdAbs string
}
