package opstimeline_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/command"
	"tei/internal/opstimeline"
)

// writeJournal writes a journal file and returns its path. The content is the
// expected input, written by the test, so the expectations below are decided
// before anything reads it.
func writeJournal(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// The four journals carry four different decisions. The timeline reports them
// The journals carry five different decisions now (four JSON Lines journals and
// the reference operation log). The timeline reports them with the identifiers
// each one actually declares, and does not invent an identifier a record does not
// carry.
func TestReadMergesTheJournalsWithoutInventingIdentifiers(t *testing.T) {
	dir := t.TempDir()
	paths := opstimeline.Paths{
		RunLog: writeJournal(t, dir, "runs.jsonl",
			`{"runKey":"close\u001f2026-10","planId":"sales.monthly_close","attempt":1,"fenceEpoch":1,"status":"running"}`+"\n"),
		EffectJournal: writeJournal(t, dir, "effects.jsonl",
			`{"ruleId":"sales.tax_rate","stage":"after-commit","capability":"tei.number.round","succeeded":true,"observed":false}`+"\n"),
		AccessJournal: writeJournal(t, dir, "access.jsonl",
			`{"capability":"migration.atlas","allowed":false,"missing":["filesystem:write /tei/migration"]}`+"\n"),
		IssueLog: writeJournal(t, dir, "issues.jsonl",
			`{"runKey":"close\u001f2026-10","issuer":"owner-a","capability":"migration.atlas","permission":{"kind":"filesystem","access":"write","scope":"/tei/migration"},"basis":"the rollout needs the migration workdir"}`+"\n"),
		OperationLog: writeOperationLog(t, dir, "operations.json", []command.OperationRecord{{
			Request: command.Request{
				Application: "order_entry",
				Pattern:     "order_entry.submit_order",
				Capability:  "sales.order.submit",
			},
		}}),
	}

	timeline, err := opstimeline.Read(paths)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if len(timeline.Journals) != len(opstimeline.Sources) {
		t.Fatalf("journals=%d, want %d (one answer per source)", len(timeline.Journals), len(opstimeline.Sources))
	}
	for _, journal := range timeline.Journals {
		if journal.Status != opstimeline.StatusRead {
			t.Fatalf("%s status=%q, want read", journal.Source, journal.Status)
		}
		if journal.Records != 1 {
			t.Fatalf("%s records=%d, want 1", journal.Source, journal.Records)
		}
	}

	// Decided by hand from the inputs above: the run log declares a run key and a
	// plan, the effect journal a capability and a rule, the access journal a
	// capability, the issue log a run key and a capability, and the operation log
	// an application, a pattern, and a capability.
	want := map[opstimeline.Source][]string{
		opstimeline.SourceRunLog:        {"run-key:close\x1f2026-10", "plan:sales.monthly_close"},
		opstimeline.SourceEffectJournal: {"capability:tei.number.round", "rule:sales.tax_rate"},
		opstimeline.SourceAccessJournal: {"capability:migration.atlas"},
		opstimeline.SourceIssueLog:      {"run-key:close\x1f2026-10", "capability:migration.atlas"},
		opstimeline.SourceOperationLog:  {"capability:sales.order.submit", "application:order_entry", "pattern:order_entry.submit_order"},
	}
	for _, event := range timeline.Events {
		got := describe(event.Correlations)
		if strings.Join(got, "|") != strings.Join(want[event.Source], "|") {
			t.Fatalf("%s line %d correlations=%v, want %v", event.Source, event.Line, got, want[event.Source])
		}
	}
}

// describe renders correlations as kind:value pairs, keeping the run-key's unit
// separator visible so a forged key cannot hide inside the rendering.
func describe(correlations []opstimeline.Correlation) []string {
	var out []string
	for _, correlation := range correlations {
		out = append(out, string(correlation.Kind)+":"+correlation.Value)
	}
	return out
}

// "Not supplied", "named but missing", and "read" are three answers. A caller
// that named no path must not be shown the same thing as a caller whose file
// was absent: the first is not evidence that nothing happened.
func TestTheThreeJournalStatesStayDistinct(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "absent.jsonl")
	timeline, err := opstimeline.Read(opstimeline.Paths{RunLog: missing})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	cases := []struct {
		source opstimeline.Source
		want   opstimeline.JournalStatus
	}{
		{opstimeline.SourceRunLog, opstimeline.StatusMissing},
		{opstimeline.SourceEffectJournal, opstimeline.StatusNotSupplied},
		{opstimeline.SourceAccessJournal, opstimeline.StatusNotSupplied},
		{opstimeline.SourceIssueLog, opstimeline.StatusNotSupplied},
	}
	for _, tc := range cases {
		journal, ok := timeline.Journal(tc.source)
		if !ok {
			t.Fatalf("%s has no journal answer", tc.source)
		}
		if journal.Status != tc.want {
			t.Fatalf("%s status=%q, want %q", tc.source, journal.Status, tc.want)
		}
	}
	// A missing file is a gap; a journal nobody named is not a gap, because
	// nothing was asked and nothing can be claimed about it either way.
	if len(timeline.Gaps) != 1 || !strings.Contains(timeline.Gaps[0], "no file was there") {
		t.Fatalf("gaps=%v, want exactly the missing journal", timeline.Gaps)
	}
}

// The journals carry no time, so the order between two journals is unknown. The
// timeline says so in the output instead of leaving a reader to assume that the
// order of the fields is the order of events.
func TestCrossJournalOrderIsReportedAsUnknown(t *testing.T) {
	dir := t.TempDir()
	timeline, err := opstimeline.Read(opstimeline.Paths{
		RunLog:        writeJournal(t, dir, "runs.jsonl", `{"runKey":"k","planId":"p","attempt":1,"fenceEpoch":1,"status":"running"}`+"\n"),
		AccessJournal: writeJournal(t, dir, "access.jsonl", `{"capability":"c","allowed":true}`+"\n"),
	})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if timeline.Ordering.Within == "" || timeline.Ordering.Across != "unknown" || timeline.Ordering.Why == "" {
		t.Fatalf("ordering=%+v, want a stated within-rule and an unknown across-rule with a reason", timeline.Ordering)
	}
}

// A damaged line is reported and the records before it are kept. Dropping the
// rest silently would turn corruption into "nothing after this happened".
func TestADamagedLineIsReportedAndEarlierRecordsSurvive(t *testing.T) {
	dir := t.TempDir()
	path := writeJournal(t, dir, "effects.jsonl",
		`{"ruleId":"a","stage":"after-commit","capability":"c1","succeeded":true}`+"\n"+
			"not json\n"+
			`{"ruleId":"b","stage":"after-commit","capability":"c2","succeeded":true}`+"\n")
	timeline, err := opstimeline.Read(opstimeline.Paths{EffectJournal: path})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	journal, _ := timeline.Journal(opstimeline.SourceEffectJournal)
	if journal.Records != 1 {
		t.Fatalf("records=%d, want 1 (the record before the damage)", journal.Records)
	}
	if journal.Detail == "" {
		t.Fatal("the damage was not reported")
	}
	if len(timeline.Gaps) != 1 || !strings.Contains(timeline.Gaps[0], "not in this timeline") {
		t.Fatalf("gaps=%v, want one gap naming the unread tail", timeline.Gaps)
	}
	if got := timeline.Find(opstimeline.CorrelationCapability, "c2"); len(got) != 0 {
		t.Fatalf("a record after the damage was reported as read: %+v", got)
	}
	if got := timeline.Find(opstimeline.CorrelationCapability, "c1"); len(got) != 1 {
		t.Fatalf("the record before the damage was lost: %+v", got)
	}
}

// A line that is valid JSON but not the journal's record is a damaged line. A
// record this package cannot read is not one it may skip: the next line might be
// the one that says what happened.
func TestAWellFormedLineOfTheWrongShapeIsDamaged(t *testing.T) {
	dir := t.TempDir()
	path := writeJournal(t, dir, "runs.jsonl", `{"runKey":42}`+"\n")
	timeline, err := opstimeline.Read(opstimeline.Paths{RunLog: path})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	journal, _ := timeline.Journal(opstimeline.SourceRunLog)
	if journal.Detail == "" || journal.Records != 0 {
		t.Fatalf("journal=%+v, want a reported damage and no records", journal)
	}
}

// One identifier finds every event that carries it, across the journals that
// declare it, and nothing else.
func TestFindReturnsOnlyEventsThatDeclareTheIdentifier(t *testing.T) {
	dir := t.TempDir()
	timeline, err := opstimeline.Read(opstimeline.Paths{
		EffectJournal: writeJournal(t, dir, "effects.jsonl",
			`{"ruleId":"r1","stage":"after-commit","capability":"cap.a","succeeded":true}`+"\n"+
				`{"ruleId":"r2","stage":"after-commit","capability":"cap.b","succeeded":false}`+"\n"),
		AccessJournal: writeJournal(t, dir, "access.jsonl",
			`{"capability":"cap.a","allowed":true}`+"\n"),
	})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	events := timeline.Find(opstimeline.CorrelationCapability, "cap.a")
	if len(events) != 2 {
		t.Fatalf("events=%d, want 2 (one effect, one access check)", len(events))
	}
	// The order is the read order of the sources, which Sources fixes, so the
	// effect journal's record comes first. This is not a claim about when the
	// two decisions were made.
	if events[0].Source != opstimeline.SourceEffectJournal || events[1].Source != opstimeline.SourceAccessJournal {
		t.Fatalf("order=%s,%s; want the fixed source order", events[0].Source, events[1].Source)
	}
	if got := timeline.Find(opstimeline.CorrelationRule, "r2"); len(got) != 1 || got[0].Line != 2 {
		t.Fatalf("rule search=%+v, want the second effect line", got)
	}
	if got := timeline.Find(opstimeline.CorrelationCapability, ""); len(got) != 0 {
		t.Fatalf("an empty identifier matched %d events", len(got))
	}
}

// An event's line number is its physical line in the file, not its index among
// the decoded records. The shared reader skips blank lines, so a journal with a
// blank line in it would otherwise report later records at earlier line numbers,
// and a finding would point at the wrong line.
func TestEventLineNumbersArePhysicalLines(t *testing.T) {
	dir := t.TempDir()
	path := writeJournal(t, dir, "effects.jsonl",
		`{"ruleId":"a","stage":"after-commit","capability":"c1","succeeded":true}`+"\n"+
			"\n"+
			"\n"+
			`{"ruleId":"b","stage":"after-commit","capability":"c2","succeeded":true}`+"\n")
	timeline, err := opstimeline.Read(opstimeline.Paths{EffectJournal: path})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if len(timeline.Events) != 2 {
		t.Fatalf("events=%d, want 2", len(timeline.Events))
	}
	// Decided by hand from the content above: the second record is on line 4.
	if timeline.Events[0].Line != 1 {
		t.Fatalf("first record line=%d, want 1", timeline.Events[0].Line)
	}
	if timeline.Events[1].Line != 4 {
		t.Fatalf("second record line=%d, want 4 (the physical line, not the record index)", timeline.Events[1].Line)
	}
	// The finding a diagnosis reports must carry the same physical line, so a
	// reader opening the file lands on the record.
	diagnosis := timeline.Diagnose(opstimeline.CorrelationRule, "b")
	if len(diagnosis.Findings) != 1 || diagnosis.Findings[0].Line != 4 {
		t.Fatalf("findings=%+v, want the second record's physical line 4", diagnosis.Findings)
	}
}

// A journal with no trailing newline still numbers its last record correctly.
func TestTheLastRecordWithoutATrailingNewlineKeepsItsLine(t *testing.T) {
	dir := t.TempDir()
	path := writeJournal(t, dir, "effects.jsonl",
		`{"ruleId":"a","stage":"after-commit","capability":"c1","succeeded":true}`+"\n"+
			`{"ruleId":"b","stage":"after-commit","capability":"c2","succeeded":true}`)
	timeline, err := opstimeline.Read(opstimeline.Paths{EffectJournal: path})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if len(timeline.Events) != 2 || timeline.Events[1].Line != 2 {
		t.Fatalf("events=%+v, want the second record on line 2", timeline.Events)
	}
}

// A CRLF journal is numbered by the reader's own count. The scanner strips the
// trailing carriage return before handing the line over, so a caller that counts
// newlines itself can disagree with what the decoder saw; taking the number from
// the reader keeps the report and the parse on the same line.
func TestCRLFJournalKeepsPhysicalLines(t *testing.T) {
	dir := t.TempDir()
	path := writeJournal(t, dir, "effects.jsonl",
		`{"ruleId":"a","stage":"after-commit","capability":"c1","succeeded":true}`+"\r\n"+
			"\r\n"+
			`{"ruleId":"b","stage":"after-commit","capability":"c2","succeeded":true}`+"\r\n")
	timeline, err := opstimeline.Read(opstimeline.Paths{EffectJournal: path})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if len(timeline.Events) != 2 {
		t.Fatalf("events=%d, want 2 (the blank CRLF line is skipped)", len(timeline.Events))
	}
	if timeline.Events[0].Line != 1 || timeline.Events[1].Line != 3 {
		t.Fatalf("lines=%d,%d, want 1 and 3", timeline.Events[0].Line, timeline.Events[1].Line)
	}
}

// A damaged line stops the read. The records before it must keep the right
// physical lines even when a blank line sits among them: the line numbers come
// from the reader's count, not from a recount over every non-blank line.
func TestLinesBeforeADamagedLineStayPhysical(t *testing.T) {
	dir := t.TempDir()
	path := writeJournal(t, dir, "effects.jsonl",
		`{"ruleId":"a","stage":"after-commit","capability":"c1","succeeded":true}`+"\n"+
			"\n"+
			`{"ruleId":"b","stage":"after-commit","capability":"c2","succeeded":true}`+"\n"+
			"\n"+
			"not json\n")
	timeline, err := opstimeline.Read(opstimeline.Paths{EffectJournal: path})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	journal, _ := timeline.Journal(opstimeline.SourceEffectJournal)
	if journal.Records != 2 {
		t.Fatalf("records=%d, want the two before the damage", journal.Records)
	}
	if timeline.Events[0].Line != 1 || timeline.Events[1].Line != 3 {
		t.Fatalf("lines=%d,%d, want 1 and 3", timeline.Events[0].Line, timeline.Events[1].Line)
	}
	if !strings.Contains(journal.Detail, "line 5") {
		t.Fatalf("detail=%q does not name line 5 as the damaged line", journal.Detail)
	}
}

// Every event keeps the journal line byte for byte, so a field this package does
// not interpret is still available to a reader.
func TestEveryEventKeepsTheJournalLine(t *testing.T) {
	dir := t.TempDir()
	line := `{"ruleId":"r1","stage":"after-commit","capability":"cap.a","succeeded":true,"observed":true,"detail":"confirmed by an independent read"}`
	path := writeJournal(t, dir, "effects.jsonl", line+"\n")
	timeline, err := opstimeline.Read(opstimeline.Paths{EffectJournal: path})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if len(timeline.Events) != 1 {
		t.Fatalf("events=%d, want 1", len(timeline.Events))
	}
	if string(timeline.Events[0].Raw) != line {
		t.Fatalf("raw=%s, want the line as written", timeline.Events[0].Raw)
	}
}

// The identifiers a caller can search by are listed, sorted, and deduplicated,
// so two reads of the same journals answer the same way.
func TestIdentifiersAreSortedAndUnique(t *testing.T) {
	dir := t.TempDir()
	timeline, err := opstimeline.Read(opstimeline.Paths{
		EffectJournal: writeJournal(t, dir, "effects.jsonl",
			`{"ruleId":"r1","stage":"after-commit","capability":"cap.b","succeeded":true}`+"\n"+
				`{"ruleId":"r1","stage":"after-commit","capability":"cap.a","succeeded":true}`+"\n"),
	})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	got := describe(timeline.Identifiers())
	want := []string{"capability:cap.a", "capability:cap.b", "rule:r1"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("identifiers=%v, want %v", got, want)
	}
}

// An empty journal is not the same as a missing one: the file exists and holds
// no records, so it was read and answered.
func TestAnEmptyJournalIsReadAndAnswers(t *testing.T) {
	dir := t.TempDir()
	timeline, err := opstimeline.Read(opstimeline.Paths{AccessJournal: writeJournal(t, dir, "access.jsonl", "")})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	journal, _ := timeline.Journal(opstimeline.SourceAccessJournal)
	if journal.Status != opstimeline.StatusRead || journal.Records != 0 || journal.Detail != "" {
		t.Fatalf("journal=%+v, want a read journal with no records and no damage", journal)
	}
	if len(timeline.Gaps) != 0 {
		t.Fatalf("gaps=%v, want none", timeline.Gaps)
	}
}

// A partial read must say where the read ended, not only that it ended early.
// #8157 (the Owner's decision that a partial read shows the range it read and the
// range it did not) needs this machine-readable, because the range used to exist
// only inside the gap sentence, which a caller would have to parse.
func TestAJournalSaysThePositionItReadThrough(t *testing.T) {
	dir := t.TempDir()
	// Three lines: the first two read, the third is damaged.
	path := writeJournal(t, dir, "effects.jsonl",
		`{"ruleId":"a","stage":"after-commit","capability":"c1","succeeded":true}`+"\n"+
			`{"ruleId":"b","stage":"after-commit","capability":"c2","succeeded":true}`+"\n"+
			"not json\n")
	timeline, err := opstimeline.Read(opstimeline.Paths{EffectJournal: path})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	journal, _ := timeline.Journal(opstimeline.SourceEffectJournal)
	if journal.ReadThrough != 2 {
		t.Fatalf("readThrough=%d, want 2 (the last line read before the damage)", journal.ReadThrough)
	}
	if journal.Records != 2 {
		t.Fatalf("records=%d, want 2", journal.Records)
	}
	if journal.Detail == "" {
		t.Fatal("the damage was not reported beside the range")
	}
	if len(timeline.Gaps) != 1 {
		t.Fatalf("gaps=%v, want one", timeline.Gaps)
	}
}

// A journal that was not read at all contributes no position: 0 means "nothing
// from this journal is in the timeline", which a caller must not read as "line 0".
func TestAMissingOrUnsuppliedJournalReadsThroughNothing(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "absent-effects.jsonl")
	timeline, err := opstimeline.Read(opstimeline.Paths{EffectJournal: missing})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	journal, ok := timeline.Journal(opstimeline.SourceEffectJournal)
	if !ok {
		t.Fatal("the missing journal was not reported")
	}
	if journal.ReadThrough != 0 || journal.Records != 0 {
		t.Fatalf("readThrough=%d records=%d, want 0/0", journal.ReadThrough, journal.Records)
	}
	if journal.Status != opstimeline.StatusMissing {
		t.Fatalf("status=%q, want missing", journal.Status)
	}
}

// The operation log is one JSON array, so its position is the array index; a
// complete read reports the index of the last record.
func TestTheOperationLogReportsItsArrayPosition(t *testing.T) {
	dir := t.TempDir()
	path := writeJournal(t, dir, "operations.json", "[]")
	timeline, err := opstimeline.Read(opstimeline.Paths{OperationLog: path})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	journal, ok := timeline.Journal(opstimeline.SourceOperationLog)
	if !ok {
		t.Fatal("the operation log was not reported")
	}
	// An empty array is a read with no records, so no position is claimed.
	if journal.ReadThrough != 0 || journal.Status != opstimeline.StatusRead {
		t.Fatalf("readThrough=%d status=%q, want 0/read", journal.ReadThrough, journal.Status)
	}
}

// The Owner decided (#8157, the "partial read vocabulary" follow-up) that the
// read's coverage uses the vocabulary internal/semantic already carries
// (complete / partial / unestablished), and that a second word for the same
// fact is not created. These tests fix the three outcomes.
func TestTheReadReportsItsCoverageInSemanticVocabulary(t *testing.T) {
	dir := t.TempDir()

	// complete: one journal, read to the end.
	full := writeJournal(t, dir, "effects.jsonl",
		`{"ruleId":"r1","stage":"after-commit","capability":"c1","succeeded":true}`+"\n")
	tl, err := opstimeline.Read(opstimeline.Paths{EffectJournal: full})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(tl.Coverage) != "complete" {
		t.Fatalf("coverage=%q, want complete", tl.Coverage)
	}

	// partial: one journal read to the end, one damaged.
	damaged := writeJournal(t, dir, "runs.jsonl",
		`{"runKey":"k1"}`+"\n"+"not json\n")
	tl2, err := opstimeline.Read(opstimeline.Paths{EffectJournal: full, RunLog: damaged})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(tl2.Coverage) != "partial" {
		t.Fatalf("coverage=%q, want partial", tl2.Coverage)
	}

	// unestablished: the only named journal is absent, so nothing was read.
	absent := filepath.Join(dir, "absent.jsonl")
	tl3, err := opstimeline.Read(opstimeline.Paths{RunLog: absent})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(tl3.Coverage) != "unestablished" {
		t.Fatalf("coverage=%q, want unestablished", tl3.Coverage)
	}

	// Nothing named at all: no journal was asked for, so nothing was measured.
	tl4, err := opstimeline.Read(opstimeline.Paths{})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(tl4.Coverage) != "unestablished" {
		t.Fatalf("coverage=%q, want unestablished for no named journal", tl4.Coverage)
	}
}
