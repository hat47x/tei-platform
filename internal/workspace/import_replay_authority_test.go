package workspace

import (
	"bytes"
	"errors"
	"testing"

	"tei/internal/sourceindex"
)

// replaySourceRef describes the exact disclosure in the reference test.
// Production authority and storage are outside this fixture.
type replaySourceRef struct {
	provider    string
	inputDigest string
	consumer    string
}

type replaySource struct {
	ref  replaySourceRef
	read func() ([]byte, error)
}

var errReplaySourceUnavailable = errors.New("REPLAY_SOURCE_UNAVAILABLE: required provider input could not be obtained")

// readReplaySources verifies a proposed restore handoff in a synthetic fixture.
// Staging represents the trusted side of the boundary. The receiver gets a
// complete set or nothing, including when authorization changes during a read.
func readReplaySources(requests []replaySource, allowed func(replaySourceRef) bool) ([][]byte, error) {
	for _, request := range requests {
		if !allowed(request.ref) {
			return nil, errReplaySourceUnavailable
		}
	}
	staged := make([][]byte, 0, len(requests))
	for _, request := range requests {
		if !allowed(request.ref) {
			return nil, errReplaySourceUnavailable
		}
		raw, err := request.read()
		if err != nil || sourceindex.Fingerprint(raw) != request.ref.inputDigest {
			return nil, errReplaySourceUnavailable
		}
		staged = append(staged, bytes.Clone(raw))
	}
	for _, request := range requests {
		if !allowed(request.ref) {
			return nil, errReplaySourceUnavailable
		}
	}
	return staged, nil
}

func TestImportReplayRequiresDisclosureForEveryProviderInput(t *testing.T) {
	const forwardName = "provider-picked-by-consumer"
	const upstreamName = "provider-picked-by-provider"
	const recipient = "isolated-replay"
	artifacts := [][]byte{[]byte("synthetic first input\n"), []byte("synthetic upstream input\n")}
	refs := []replaySourceRef{
		{provider: forwardName, inputDigest: sourceindex.Fingerprint(artifacts[0]), consumer: recipient},
		{provider: upstreamName, inputDigest: sourceindex.Fingerprint(artifacts[1]), consumer: recipient},
	}

	for _, test := range []struct {
		name      string
		condition string
		wantReads int
		wantOK    bool
	}{
		{name: "complete current grant", wantReads: 2, wantOK: true},
		{name: "upstream metadata-only grant", condition: "metadata only"},
		{name: "upstream grant names another recipient", condition: "wrong consumer"},
		{name: "upstream grant names another version", condition: "wrong version"},
		{name: "upstream grant revoked before its read", condition: "revoked before", wantReads: 1},
		{name: "upstream grant revoked during read", condition: "revoked", wantReads: 2},
		{name: "upstream content differs from granted input", condition: "changed", wantReads: 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			const (
				rawSource = "source"
				metadata  = "metadata"
			)
			grants := map[replaySourceRef]string{refs[0]: rawSource, refs[1]: rawSource}
			switch test.condition {
			case "metadata only":
				grants[refs[1]] = metadata
			case "wrong consumer":
				delete(grants, refs[1])
				other := refs[1]
				other.consumer = "different-receiver"
				grants[other] = rawSource
			case "wrong version":
				delete(grants, refs[1])
				other := refs[1]
				other.inputDigest = sourceindex.Fingerprint([]byte("older upstream bytes"))
				grants[other] = rawSource
			}
			var reads int
			requests := make([]replaySource, 0, len(refs))
			for index, ref := range refs {
				requests = append(requests, replaySource{
					ref: ref,
					read: func() ([]byte, error) {
						reads++
						if index == 0 && test.condition == "revoked before" {
							delete(grants, refs[1])
						}
						if index == 1 && test.condition == "revoked" {
							delete(grants, ref)
						}
						if index == 1 && test.condition == "changed" {
							return []byte("wrong bytes"), nil
						}
						return artifacts[index], nil
					},
				})
			}
			result, err := readReplaySources(requests, func(ref replaySourceRef) bool { return grants[ref] == rawSource })
			if reads != test.wantReads {
				t.Fatalf("read attempts = %d, want %d", reads, test.wantReads)
			}
			if test.wantOK {
				if err != nil || len(result) != len(artifacts) {
					t.Fatalf("fully granted replay returned %d inputs, err=%v", len(result), err)
				}
				for i := range artifacts {
					if !bytes.Equal(result[i], artifacts[i]) {
						t.Fatal("the receiver was given different bytes")
					}
				}
			} else if result != nil || err != errReplaySourceUnavailable {
				t.Fatalf("an unavailable input produced a partial result or provider details: files=%d err=%v",
					len(result), err)
			}
		})
	}
}
