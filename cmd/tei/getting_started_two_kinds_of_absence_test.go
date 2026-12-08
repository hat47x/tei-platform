package main

import (
	"os"
	"strings"
	"testing"
)

// Issue #6676 found that a response field can be absent in two ways: the key is
// omitted (omitempty) or the key is present with a null value. A consumer that reads
// both as "nullable" cannot tell a version difference from an empty collection.
//
// The design doc records it for authors; the getting-started guide is what a
// CONSUMER reads. Both must say it, and the guide's numbered-rule count has to
// follow. These expectations keep the consumer-facing warning in place.

// The guide's eighth reading rule covers the two kinds of absence.
func TestGettingStartedWarnsAboutTheTwoKindsOfAbsence(t *testing.T) {
	section := threeElementGuideSection(t, readGettingStarted(t))

	for _, need := range []struct {
		text string
		why  string
	}{
		{"キーが無い", "the omitted-key case must be named"},
		{"値が `null`", "the present-null case must be named"},
		{"この2つは別物です", "the reader must be told they differ"},
		{"#6676", "the issue that records the gap must be cited"},
		{"§34.2b", "the design section must be pointed at"},
	} {
		if !strings.Contains(section, need.text) {
			t.Errorf("the guide's three-element section does not contain %q (%s)", need.text, need.why)
		}
	}
}

// The design doc and the guide agree that the distinction is unexpressible in the
// model, so a consumer has to read it out. If one document starts claiming the model
// expresses it, this fails.
func TestAbsenceDocumentsAgreeItIsConsumerSideKnowledge(t *testing.T) {
	raw, err := os.ReadFile(designDocPath)
	if err != nil {
		t.Fatalf("read design doc: %v", err)
	}
	design := string(raw)
	if !strings.Contains(design, "どちらを意味するかを書く欄が無い") {
		t.Errorf("the design doc no longer states that the model has no field for the distinction")
	}

	guide := threeElementGuideSection(t, readGettingStarted(t))
	if !strings.Contains(guide, "Consumer 側で読み分ける必要があります") {
		t.Errorf("the guide does not tell a consumer to read the distinction itself")
	}
}
