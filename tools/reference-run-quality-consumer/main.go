// Command tei-run-quality-consumer reads published ETL/Batch artifacts as a
// consumer (#2604's readback, design §18.5 P1 item 2). It is the reference
// answer to "can a consumer read the published quality columns at all, as its
// own qualification, without re-reading the input?"
//
// What it does, in order, each step a precondition of the next:
//
//  1. read manifest.json from the published directory and verify its digest
//     against its members — through the publisher's exported Manifest type and
//     its Verify, so the digest rule is imported rather than restated (a
//     second copy of the rule would drift);
//  2. verify that run.json, named by the manifest as a member, matches the
//     digest and byte length the manifest claims for it;
//  3. read run.json's quality columns — the row-scope quality, the
//     relation-scope answers, the input-closure assertion, the unchecked list —
//     and report what the consumer read.
//
// What it does not do: re-read the input or recompute the quality answers
// (that is the producer's qualification, and a consumer repeating it would
// make "a consumer read it" and "a producer decided it" the same claim);
// accept the summary as business meaning; or write anything into the
// published directory.
//
// Exit codes: 0 read and verified, 1 read or verification failure, 2
// argument error.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"tei/internal/sourceindex"
	etlbatchslice "tei/tools/reference-etl-batch-slice"
)

// SchemaVersion identifies this command's JSON output.
const SchemaVersion = "tei.reference.run-quality-consumer/v0"

// ConsumerReport is the JSON answer. It carries what the consumer read from
// the published columns and what it verified, so a caller can tell "the
// consumer read it" from "the producer wrote it" — the two qualifications the
// design keeps apart.
type ConsumerReport struct {
	SchemaVersion string `json:"schemaVersion"`
	OK            bool   `json:"ok"`
	Mode          string `json:"mode"`

	// PublishedDirectory is where the consumer read from.
	PublishedDirectory string `json:"publishedDirectory"`
	// ManifestVerified is true only when the manifest's digest recomputes to
	// the digest it carries.
	ManifestVerified bool `json:"manifestVerified"`
	// RunRecordDigestMatches is true only when run.json's bytes re-fingerprint
	// to the digest the manifest claims for the member.
	RunRecordDigestMatches bool `json:"runRecordDigestMatches"`
	// ManifestDigest and RunRecordDigest are what the consumer read and
	// recomputed.
	ManifestDigest  string `json:"manifestDigest"`
	RunRecordDigest string `json:"runRecordDigest"`

	// Verdict is the run's verdict as the consumer read it from run.json.
	Verdict string `json:"verdict"`
	// Quality is the row-scope gate answer, as read.
	Quality qualityColumns `json:"quality"`
	// RelationQuality is the relation-scope answer, as read.
	RelationQuality relationColumns `json:"relationQuality"`
	// InputClosed is the closure assertion, as read.
	InputClosed        bool   `json:"inputClosed"`
	InputClosureReason string `json:"inputClosureReason,omitempty"`
	// Unchecked is the run's named non-claims, as read.
	Unchecked []string `json:"unchecked"`

	// AuthorityLimits repeat the non-claims in the machine-readable answer.
	AuthorityLimits []string `json:"authorityLimits"`
}

// qualityColumns mirrors the published quality answer's shape. It is the
// consumer's own decode, not the producer's type: the consumer reads the
// published JSON contract, and a field the producer adds later does not
// break this reader.
type qualityColumns struct {
	Rules []struct {
		ID           string `json:"id"`
		Attribute    string `json:"attribute"`
		Satisfied    int    `json:"satisfied"`
		NotSatisfied int    `json:"notSatisfied"`
		Undecided    int    `json:"undecided"`
	} `json:"rules"`
	Unchecked []string `json:"unchecked"`
}

// relationColumns mirrors the published relation-scope answers.
type relationColumns struct {
	Rules []struct {
		ID        string `json:"id"`
		Relation  string `json:"relation"`
		Attribute string `json:"attribute"`
		State     string `json:"state"`
		Undecided string `json:"undecided,omitempty"`
	} `json:"rules"`
	Unchecked []string `json:"unchecked"`
}

// publishedRecord is the slice of run.json the consumer reads. It carries no
// producer behavior — a field the producer adds later does not break this
// reader, and the consumer's answer names only what it read.
type publishedRecord struct {
	SchemaVersion      string          `json:"schemaVersion"`
	Verdict            string          `json:"verdict"`
	Quality            qualityColumns  `json:"quality"`
	RelationQuality    relationColumns `json:"relationQuality"`
	InputClosed        bool            `json:"inputClosed"`
	InputClosureReason string          `json:"inputClosureReason,omitempty"`
	Unchecked          []string        `json:"unchecked"`
}

func main() {
	dir := flag.String("dir", "", "published output directory containing manifest.json and run.json")
	asJSON := flag.Bool("json", true, "write one JSON report on stdout")
	flag.Parse()
	if strings.TrimSpace(*dir) == "" {
		fail(fmt.Errorf("-dir, the published output directory, is required"), 2)
	}
	if flag.NArg() != 0 {
		fail(fmt.Errorf("positional arguments are not accepted: %s", strings.Join(flag.Args(), " ")), 2)
	}

	report := ConsumerReport{
		SchemaVersion:      SchemaVersion,
		OK:                 false,
		Mode:               "consumer-readback",
		PublishedDirectory: *dir,
		AuthorityLimits: []string{
			"a-consumer-read-is-not-a-recomputation",
			"digest-equality-is-not-meaning-acceptance",
			"the-consumer-wrote-nothing-into-the-published-directory",
		},
	}

	// Step 1: the manifest, verified through the publisher's exported rule.
	manifestRaw, err := os.ReadFile(filepath.Join(*dir, "manifest.json"))
	if err != nil {
		fail(err, 1)
	}
	var manifest etlbatchslice.Manifest
	if err := json.Unmarshal(manifestRaw, &manifest); err != nil {
		fail(fmt.Errorf("manifest.json is not decodable as the published manifest shape: %w", err), 1)
	}
	if err := manifest.Verify(); err != nil {
		fail(err, 1)
	}
	report.ManifestVerified = true
	report.ManifestDigest = manifest.Digest

	// Step 2: run.json as a manifest member — digest and byte length as the
	// manifest claims them.
	runRaw, err := os.ReadFile(filepath.Join(*dir, "run.json"))
	if err != nil {
		fail(err, 1)
	}
	member, named := manifestMember(manifest, "run.json")
	if !named {
		fail(fmt.Errorf("the manifest does not name run.json as a member"), 1)
	}
	runDigest := sourceindex.Fingerprint(runRaw)
	report.RunRecordDigest = runDigest
	if runDigest != member.Digest || len(runRaw) != member.Bytes {
		fail(fmt.Errorf("run.json does not match the manifest's claim: digest %s vs %s, bytes %d vs %d",
			runDigest, member.Digest, len(runRaw), member.Bytes), 1)
	}
	report.RunRecordDigestMatches = true

	// Step 3: the quality columns, read as the consumer's own decode.
	var record publishedRecord
	if err := json.Unmarshal(runRaw, &record); err != nil {
		fail(fmt.Errorf("run.json is not decodable as the published record shape: %w", err), 1)
	}
	report.Verdict = record.Verdict
	report.Quality = record.Quality
	report.RelationQuality = record.RelationQuality
	report.InputClosed = record.InputClosed
	report.InputClosureReason = record.InputClosureReason
	report.Unchecked = record.Unchecked
	report.OK = report.ManifestVerified && report.RunRecordDigestMatches

	if *asJSON {
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		encoder.SetEscapeHTML(false)
		if err := encoder.Encode(report); err != nil {
			fail(err, 1)
		}
	} else {
		fmt.Fprintf(os.Stdout, "manifest-verified=%t run-record-matches=%t verdict=%s quality-rules=%d relation-rules=%d input-closed=%t\n",
			report.ManifestVerified, report.RunRecordDigestMatches, report.Verdict,
			len(report.Quality.Rules), len(report.RelationQuality.Rules), report.InputClosed)
	}
	os.Exit(0)
}

// manifestMember finds the named member in the verified manifest.
func manifestMember(manifest etlbatchslice.Manifest, name string) (etlbatchslice.ManifestMember, bool) {
	for _, member := range manifest.Members {
		if member.Name == name {
			return member, true
		}
	}
	return etlbatchslice.ManifestMember{}, false
}

func fail(err error, code int) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(code)
}
