package main

import (
	"fmt"
	"strings"

	"tei/internal/sourceindex"
	"tei/tools/internal/rmtevidence"
)

const legacyConditionLimit = "conditional-prose-is-not-executable-constraint"

func sourceNodeToken(artifactSHA256 string, ordinal int) string {
	return digestString(fmt.Sprintf("%s|node-ordinal:%d", artifactSHA256, ordinal))
}

func BuildTranscriptionCandidateEvidence(
	format SourceFormat,
	doc ObservedDocument,
	contractBytes []byte,
	nodeOrdinal int,
) (rmtevidence.Evidence, error) {
	profile, err := validateSourceProfile(format, doc, contractBytes)
	if err != nil {
		return rmtevidence.Evidence{}, err
	}
	if nodeOrdinal < 1 || nodeOrdinal > len(doc.Nodes) {
		return rmtevidence.Evidence{}, fmt.Errorf(
			"source node ordinal %d is outside 1..%d",
			nodeOrdinal,
			len(doc.Nodes),
		)
	}
	mappings, err := parseConstructMappings(format, contractBytes)
	if err != nil {
		return rmtevidence.Evidence{}, err
	}

	node := doc.Nodes[nodeOrdinal-1]
	value := rmtevidence.Evidence{
		Schema:                     rmtevidence.Schema,
		SourceFormat:               string(format),
		SourceFormatVersion:        profile.FormatVersion,
		SourceArtifactDigest:       "sha256:" + doc.ArtifactSHA256,
		SourceToken:                sourceNodeToken(doc.ArtifactSHA256, nodeOrdinal),
		SourceConstructKnown:       node.Known,
		MappingContractFingerprint: sourceindex.Fingerprint(contractBytes),
		MappingStatus:              rmtevidence.MappingUnmapped,
		Classification:             []string{"unresolved"},
		AuthorityLimits: []string{
			"source-observation-is-not-canonical-authority",
			"mapping-is-candidate-not-semantic-acceptance",
			"rmt-evidence-does-not-grant-runtime-authority",
			"rmt-evidence-content-fingerprint-is-not-observer-conformance",
		},
	}
	if node.Known {
		value.SourceConstruct = node.Kind
	}
	if mapping, ok := mappings[node.Kind]; ok && node.Known {
		value.MappingStatus = rmtevidence.MappingMapped
		value.Classification = append([]string(nil), mapping.Classification...)
		value.Extension = mapping.Extension
		value.AuthorityLimits = append(value.AuthorityLimits, mapping.AuthorityLimits...)
		if hasLegacyCondition(node) {
			value.AuthorityLimits = append(value.AuthorityLimits, legacyConditionLimit)
		}
	} else {
		value.AuthorityLimits = append(value.AuthorityLimits,
			"unmapped-source-construct-is-not-semantic-authority",
			"unknown-source-construct-must-not-be-silently-dropped",
		)
	}

	return rmtevidence.Prepare(value)
}

// hasLegacyCondition reports whether a Relationship states a condition. An
// empty attribute states none. The text of the condition stays in the Source.
func hasLegacyCondition(node ObservedNode) bool {
	return node.Kind == "Relationship" &&
		strings.TrimSpace(node.Attributes["ExistWhen1"]+node.Attributes["ExistWhen2"]) != ""
}

func VerifyTranscriptionCandidateEvidence(
	format SourceFormat,
	doc ObservedDocument,
	contractBytes []byte,
	recorded rmtevidence.Evidence,
) error {
	verified, err := rmtevidence.Verify(recorded)
	if err != nil {
		return err
	}
	currentArtifact := "sha256:" + doc.ArtifactSHA256
	if verified.SourceArtifactDigest != currentArtifact {
		return fmt.Errorf(
			"RMT transcription Evidence is stale or belongs to a different source artifact: recorded=%s current=%s",
			verified.SourceArtifactDigest,
			currentArtifact,
		)
	}

	nodeOrdinal := 0
	for i := range doc.Nodes {
		if sourceNodeToken(doc.ArtifactSHA256, i+1) != verified.SourceToken {
			continue
		}
		if nodeOrdinal != 0 {
			return fmt.Errorf("RMT transcription Evidence source token resolves to more than one node")
		}
		nodeOrdinal = i + 1
	}
	if nodeOrdinal == 0 {
		return fmt.Errorf("RMT transcription Evidence source token does not resolve in the exact source artifact")
	}

	current, err := BuildTranscriptionCandidateEvidence(format, doc, contractBytes, nodeOrdinal)
	if err != nil {
		return err
	}
	if verified.EvidenceFingerprint != current.EvidenceFingerprint {
		return fmt.Errorf(
			"RMT transcription Evidence is stale or belongs to a different mapping contract: recorded=%s current=%s",
			verified.EvidenceFingerprint,
			current.EvidenceFingerprint,
		)
	}
	return nil
}
