package okf

import "testing"

// A diagnostic code is a contract word: a reader branches on it and a report
// carries it to an operator. The repository's coverage ratchet
// (TestEveryDiagnosticCodeIsMentionedByATest) asks that every declared code be
// named by a test, so this test pins each constant to the literal the contract
// states. A rename in diagnostics.go then fails here rather than reaching a
// reader as an unexplained code.
func TestDiagnosticCodesAreTheContractWords(t *testing.T) {
	for _, tc := range []struct {
		name string
		code string
		want string
	}{
		{"FRONTMATTER_MISSING", CodeFrontmatterMissing, "FRONTMATTER_MISSING"},
		{"FRONTMATTER_UNTERMINATED", CodeFrontmatterUnterminat, "FRONTMATTER_UNTERMINATED"},
		{"YAML_INVALID", CodeYAMLInvalid, "YAML_INVALID"},
		{"YAML_DUPLICATE_KEY", CodeYAMLDuplicateKey, "YAML_DUPLICATE_KEY"},
		{"YAML_MULTI_DOCUMENT", CodeYAMLMultiDocument, "YAML_MULTI_DOCUMENT"},
		{"YAML_NOT_MAPPING", CodeYAMLNotMapping, "YAML_NOT_MAPPING"},
		{"TYPE_MISSING", CodeTypeMissing, "TYPE_MISSING"},
		{"TYPE_EMPTY", CodeTypeEmpty, "TYPE_EMPTY"},
		{"TYPE_BLANK", CodeTypeBlank, "TYPE_BLANK"},
		{"TYPE_NOT_STRING", CodeTypeNotString, "TYPE_NOT_STRING"},
		{"INDEX_FRONTMATTER_NOT_ROOT", CodeIndexFrontmatterRoot, "INDEX_FRONTMATTER_NOT_ROOT"},
		{"FILE_NOT_UTF8", CodeFileNotUTF8, "FILE_NOT_UTF8"},
		{"NUL_BYTE_IN_DOCUMENT", CodeNULByteInDocument, "NUL_BYTE_IN_DOCUMENT"},
		{"FILE_TOO_LARGE", CodeFileTooLarge, "FILE_TOO_LARGE"},
		{"BUNDLE_TOO_LARGE", CodeBundleTooLarge, "BUNDLE_TOO_LARGE"},
		{"TOO_MANY_CONCEPTS", CodeTooManyConcepts, "TOO_MANY_CONCEPTS"},
		{"PATH_ESCAPES_BUNDLE", CodePathEscapesBundle, "PATH_ESCAPES_BUNDLE"},
		{"READ_FAILED", CodeReadFailed, "READ_FAILED"},
		{"WALK_DEPTH_EXCEEDED", CodeWalkDepthExceeded, "WALK_DEPTH_EXCEEDED"},
		{"WALK_ENTRIES_EXCEEDED", CodeWalkEntriesExceeded, "WALK_ENTRIES_EXCEEDED"},
		{"NON_REGULAR_ENTRY", CodeNonRegularEntry, "NON_REGULAR_ENTRY"},
		{"SYMLINK_NOT_FOLLOWED", CodeSymlinkNotFollowed, "SYMLINK_NOT_FOLLOWED"},
		{"LINK_UNRESOLVED", CodeLinkUnresolved, "LINK_UNRESOLVED"},
		{"INDEX_MISSING", CodeIndexMissing, "INDEX_MISSING"},
		{"CONCEPT_NOT_INDEXED", CodeConceptNotIndexed, "CONCEPT_NOT_INDEXED"},
		{"INDEX_ENTRY_TARGET_MISSING", CodeIndexEntryTargetMissing, "INDEX_ENTRY_TARGET_MISSING"},
		{"INDEX_ENTRY_TARGET_ESCAPES", CodeIndexEntryTargetEscapes, "INDEX_ENTRY_TARGET_ESCAPES"},
		{"INDEX_ENTRY_TARGET_NOT_CONCEPT", CodeIndexEntryTargetNotConcept, "INDEX_ENTRY_TARGET_NOT_CONCEPT"},
		{"LOG_DATE_NOT_ISO", CodeLogDateNotISO, "LOG_DATE_NOT_ISO"},
		{"LOG_HEADING_NOT_DATE", CodeLogHeadingNotDate, "LOG_HEADING_NOT_DATE"},
		{"LOG_FRONTMATTER_PRESENT", CodeLogFrontmatterPresent, "LOG_FRONTMATTER_PRESENT"},
		{"STATUS_ABSENT", CodeStatusAbsent, "STATUS_ABSENT"},
		{"STATUS_UNKNOWN", CodeStatusUnknown, "STATUS_UNKNOWN"},
		{"FOOTNOTE_WITHOUT_SOURCE_ID", CodeFootnoteWithoutSourceID, "FOOTNOTE_WITHOUT_SOURCE_ID"},
		{"SOURCE_ID_WITHOUT_FOOTNOTE", CodeSourceIDWithoutFootnote, "SOURCE_ID_WITHOUT_FOOTNOTE"},
		{"STALE_AFTER_WITHOUT_OFFSET", CodeStaleAfterWithoutOffset, "STALE_AFTER_WITHOUT_OFFSET"},
		{"STALE_AFTER_INVALID", CodeStaleAfterInvalid, "STALE_AFTER_INVALID"},
		{"GENERATED_WITHOUT_BY", CodeGeneratedWithoutBy, "GENERATED_WITHOUT_BY"},
		{"GENERATED_WITHOUT_AT", CodeGeneratedWithoutAt, "GENERATED_WITHOUT_AT"},
		{"VERIFIED_ENTRY_NOT_MAPPING", CodeVerifiedEntryNotMapping, "VERIFIED_ENTRY_NOT_MAPPING"},
		{"VERIFIED_ENTRY_WITHOUT_BY", CodeVerifiedEntryWithoutBy, "VERIFIED_ENTRY_WITHOUT_BY"},
		{"VERIFIED_EMPTY_MAPPING", CodeVerifiedEmptyMapping, "VERIFIED_EMPTY_MAPPING"},
		{"LEGACY_TIMESTAMP_PRESENT", CodeLegacyTimestampPresent, "LEGACY_TIMESTAMP_PRESENT"},
		{"LEGACY_CITATIONS_SECTION_PRESENT", CodeLegacyCitationsSection, "LEGACY_CITATIONS_SECTION_PRESENT"},
		{"ROOT_INDEX_OKF_VERSION_INVALID", CodeRootIndexOkfVersionInvalid, "ROOT_INDEX_OKF_VERSION_INVALID"},
		{"ROOT_INDEX_OKF_VERSION_MISSING", CodeRootIndexOkfVersionMissing, "ROOT_INDEX_OKF_VERSION_MISSING"},
		{"RELATIVE_RESOLVED_FROM_BUNDLE_ROOT", CodeResolvedFromBundleRoot, "RELATIVE_RESOLVED_FROM_BUNDLE_ROOT"},
		{"PATH_AMBIGUOUS_BASE", CodePathAmbiguousBase, "PATH_AMBIGUOUS_BASE"},
		{"URL_NOT_FETCHED", CodeURLNotFetched, "URL_NOT_FETCHED"},
		{"SCOPE_DESCRIPTOR_NOT_FETCHED", CodeScopeDescriptorNotFetched, "SCOPE_DESCRIPTOR_NOT_FETCHED"},
		{"BOM_PRESENT", CodeBOMPresent, "BOM_PRESENT"},
		{"CRLF_LINE_ENDINGS", CodeCRLFLineEndings, "CRLF_LINE_ENDINGS"},
		{"ATTESTED_COMPUTATION_DECLARED_ONLY", CodeAttestedComputationDeclared, "ATTESTED_COMPUTATION_DECLARED_ONLY"},
		{"EXECUTOR_NOT_OPENED", CodeExecutorNotOpened, "EXECUTOR_NOT_OPENED"},
		{"ATTESTER_NOT_OPENED", CodeAttesterNotOpened, "ATTESTER_NOT_OPENED"},
		{"COMPUTATION_NOT_OPENED", CodeComputationNotOpened, "COMPUTATION_NOT_OPENED"},
		{"DUPLICATED_CONCEPT_ID", CodeDuplicatedConceptID, "DUPLICATED_CONCEPT_ID"},
		{"CONCEPT_ID_NOT_ASCII", CodeConceptIDNotASCII, "CONCEPT_ID_NOT_ASCII"},
		{"SOURCE_MISSING_RESOURCE", CodeSourceMissingResource, "SOURCE_MISSING_RESOURCE"},
		{"SOURCE_COMPONENT_NOT_DERIVABLE", CodeSourceComponentNotDerivable, "SOURCE_COMPONENT_NOT_DERIVABLE"},
		{"LINKS_NOT_ENUMERATED", CodeLinksNotEnumerated, "LINKS_NOT_ENUMERATED"},
		{"HISTORY_NOT_ASSESSED", CodeHistoryNotAssessed, "HISTORY_NOT_ASSESSED"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.code != tc.want {
				t.Fatalf("code = %q, want %q", tc.code, tc.want)
			}
		})
	}
}

// A link resolution is what a reader reports after it looks at a link target.
func TestResolutionKindsAreTheDeclaredWords(t *testing.T) {
	for _, tc := range []struct {
		name string
		kind Resolution
		want string
	}{
		{"invalid", ResolutionInvalid, "invalid"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if string(tc.kind) != tc.want {
				t.Fatalf("kind = %q, want %q", string(tc.kind), tc.want)
			}
		})
	}
}
