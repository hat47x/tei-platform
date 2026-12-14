// Package plancheck holds repository-level consistency checks for the planning
// documents and the entry documents: Issue / ADR numbering and Issue states,
// Markdown relative links and anchors, the ADR index against the ADR files,
// large-document size and their section indexes, example indexes, conflict
// markers, and the documents that state implementation status (docs/status.md):
// that every advertised CLI command is named there, that its table stays three
// columns, and that repository links carry the owner.
//
// The checks are ordinary Go tests so that `go test ./...`, and therefore
// tools/repository-health-check.sh, catches them without CI.
package plancheck
