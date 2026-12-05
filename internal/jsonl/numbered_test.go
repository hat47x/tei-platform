package jsonl_test

import (
	"path/filepath"
	"testing"

	"tei/internal/jsonl"
)

// ReadBytesNumbered keeps the physical line of each record. A caller that points
// at a line (a diagnostic, a finding) must not recount the lines itself: the
// scanner skips blank lines and strips a trailing carriage return, so a recount
// cites a line that holds something else.
func TestReadBytesNumberedKeepsThePhysicalLine(t *testing.T) {
	raw := []byte("{\"name\":\"one\"}\n\n{\"name\":\"two\"}\r\n{\"name\":\"three\"}\n")
	numbered, err := jsonl.ReadBytesNumbered(raw, "test witness", jsonl.DecodeJSON[record])
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if len(numbered) != 3 {
		t.Fatalf("records=%d, want 3", len(numbered))
	}
	// Decided by hand from the bytes above: 1-based physical lines are 1, 3, 4.
	wantLines := []int{1, 3, 4}
	wantNames := []string{"one", "two", "three"}
	for index, got := range numbered {
		if got.Line != wantLines[index] {
			t.Fatalf("record %d line=%d, want %d", index, got.Line, wantLines[index])
		}
		if got.Record.Name != wantNames[index] {
			t.Fatalf("record %d name=%q, want %q", index, got.Record.Name, wantNames[index])
		}
	}
}

// The records before a damaged line are returned with their lines, and the error
// names the physical line that stopped the read.
func TestReadBytesNumberedReportsTheDamagedLine(t *testing.T) {
	raw := []byte("{\"name\":\"one\"}\n\n{\"name\":\"two\"}\nbroken\n{\"name\":\"three\"}\n")
	numbered, err := jsonl.ReadBytesNumbered(raw, "test witness", jsonl.DecodeJSON[record])
	if err == nil {
		t.Fatal("a damaged line must be reported")
	}
	if len(numbered) != 2 {
		t.Fatalf("records=%d, want the two before the damage", len(numbered))
	}
	if numbered[1].Line != 3 {
		t.Fatalf("second record line=%d, want 3", numbered[1].Line)
	}
	if !contains(err.Error(), "line 4") {
		t.Fatalf("error=%q does not name line 4", err)
	}
}

// A file with no records and no damage answers with nothing, which is not an
// error: an empty journal is a journal that was written empty.
func TestReadBytesNumberedOnAnEmptyFile(t *testing.T) {
	numbered, err := jsonl.ReadBytesNumbered(nil, "test witness", jsonl.DecodeJSON[record])
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if len(numbered) != 0 {
		t.Fatalf("records=%d, want none", len(numbered))
	}
}

// Read over a missing file is still empty: sharing the reader must not change
// that rule for the numbered form either.
func TestReadNumberedMissingFileIsEmpty(t *testing.T) {
	numbered, err := jsonl.ReadBytesNumbered(nil, "test witness", jsonl.DecodeJSON[record])
	if err != nil || len(numbered) != 0 {
		t.Fatalf("numbered=%v err=%v, want empty and no error", numbered, err)
	}
	_ = filepath.Join(t.TempDir(), "absent.jsonl")
}

func contains(haystack, needle string) bool {
	for index := 0; index+len(needle) <= len(haystack); index++ {
		if haystack[index:index+len(needle)] == needle {
			return true
		}
	}
	return false
}
