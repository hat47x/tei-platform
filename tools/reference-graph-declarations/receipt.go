package graphdecls

// This file adds the receipt the declarations document travels with.
//
// The declared values a declaration-driven layout draws with — the coordinate
// reference system, the axis order, the clock, the positions and the instants —
// reach the layout as run-time arguments: the CLI takes them as flags, the Studio
// host takes them as a call argument, and nothing keeps them afterwards. So after
// a picture is drawn there is no way to say which declaration values it used, or
// to check that the ones written down are the ones drawn with.
//
// The receipt answers that question without changing where the product keeps
// meaning: it is a separate document that records the digests of the declarations
// document and of the rows it came from, plus the declared values themselves, so
// a later reader can recompute both digests and compare. Adding a field to
// semantic.Type (or to a Contract) is a different question, owned elsewhere; this
// receipt does not touch it.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// ReceiptVersion names the receipt's shape so a reader can refuse a version it
// does not understand instead of half-reading one.
const ReceiptVersion = "tei.reference.graph-declarations.receipt/v0"

// SourceKind names where the rows came from.
type SourceKind string

const (
	// SourceTSV is a tab-separated file.
	SourceTSV SourceKind = "tsv"
	// SourcePostgres is a relation in a PostgreSQL database.
	SourcePostgres SourceKind = "postgres"
)

// SourceIdentity is what a receipt needs to name the rows it recorded: what kind
// of source, which one, and the digest of the rows' content.
//
// The name is recorded so a person can go and look; the digest is what makes the
// record checkable. A name that changed while the values did not is a different
// file with the same content, and the digest says so rather than the name.
type SourceIdentity struct {
	Kind SourceKind `json:"kind"`
	Name string     `json:"name"`
	// RowsDigest is the digest of the canonical row text (see RowsDigest).
	RowsDigest string `json:"rowsDigest"`
}

// Receipt records what one declarations document was made from.
type Receipt struct {
	SchemaVersion string `json:"schemaVersion"`
	// DocumentDigest is the digest of the document's canonical bytes, so a reader
	// can recompute it from the file the layout actually read.
	DocumentDigest string         `json:"documentDigest"`
	Source         SourceIdentity `json:"source"`
	// Declarations are the declared values themselves. They are the answer to
	// "which CRS, axis order and clock did this picture use" and are recorded
	// here in full, not as a digest, because a digest of them could not be
	// compared with the values a person is looking at.
	Declarations struct {
		CRS       string `json:"crs,omitempty"`
		AxisOrder string `json:"axisOrder,omitempty"`
		Clock     string `json:"clock,omitempty"`
	} `json:"declarations"`
	Counts struct {
		Positions int `json:"positions"`
		Instants  int `json:"instants"`
	} `json:"counts"`
}

// RowsDigest names the rows by their content: the canonical text of every
// position and instant, sorted by qualified key, regardless of which source
// (file or relation) produced them. Two runs over the same values therefore share
// a digest even when the rows came from a different place, and a run whose values
// changed cannot keep the old digest.
//
// The formatting is fixed here, not delegated to a general JSON encoder: a digest
// is only checkable if the exact bytes are part of the contract. Floats use
// strconv's shortest round-trip form, so the same number always writes the same
// text.
func RowsDigest(document Document) string {
	var builder strings.Builder
	builder.WriteString("tei.reference.graph-declarations.rows/v0\n")
	canonical := document
	canonical.Sort()
	for _, position := range canonical.Positions {
		builder.WriteString("position\t")
		builder.WriteString(rowFields(position.Scope, position.Kind, position.ID))
		builder.WriteString("\t")
		builder.WriteString(canonicalFloat(position.X))
		builder.WriteString("\t")
		builder.WriteString(canonicalFloat(position.Y))
		builder.WriteString("\n")
	}
	for _, instant := range canonical.Instants {
		builder.WriteString("instant\t")
		builder.WriteString(rowFields(instant.Scope, instant.Kind, instant.ID))
		builder.WriteString("\t")
		builder.WriteString(canonicalFloat(instant.At))
		builder.WriteString("\n")
	}
	return fingerprint([]byte(builder.String()))
}

func rowFields(scope, kind, id string) string {
	return scope + "\t" + kind + "\t" + id
}

// canonicalFloat writes a float the same way every time. %.17g is not used: it
// writes trailing noise for values that have a short form, and noise is a
// different digest for the same number.
func canonicalFloat(value float64) string {
	return strconv.FormatFloat(value, 'g', -1, 64)
}

// DocumentDigest is the digest of the canonical bytes of the document: the same
// bytes a reader who received the JSON file can recompute after formatting it the
// canonical way.
//
// It is deliberately not the digest of the file as written: indentation is a
// presentation choice, and two files that declare the same values must share the
// digest. The canonical form is defined here so the receipt is checkable by
// anyone who reads this function.
func DocumentDigest(document Document) (string, error) {
	canonical := document
	canonical.Sort()
	raw, err := json.Marshal(canonical)
	if err != nil {
		return "", fmt.Errorf("graphdecls: canonicalize the declarations document: %w", err)
	}
	return fingerprint(raw), nil
}

// MakeReceipt records one document and its source.
func MakeReceipt(document Document, source SourceIdentity) (Receipt, error) {
	digest, err := DocumentDigest(document)
	if err != nil {
		return Receipt{}, err
	}
	receipt := Receipt{
		SchemaVersion:  ReceiptVersion,
		DocumentDigest: digest,
		Source:         source,
	}
	receipt.Declarations.CRS = document.CRS
	receipt.Declarations.AxisOrder = document.AxisOrder
	receipt.Declarations.Clock = document.Clock
	receipt.Counts.Positions = len(document.Positions)
	receipt.Counts.Instants = len(document.Instants)
	// The rows digest is part of the record, and it is computed from the document
	// rather than taken from the caller: a caller-supplied digest would record
	// what the caller believed, not what the document says.
	receipt.Source.RowsDigest = RowsDigest(document)
	return receipt, nil
}

// VerifyReceipt checks a receipt against the document and source a later reader
// has. It refuses by naming the first field that disagrees: a receipt that does
// not match is not evidence about this document.
//
// It does not compare the source name: a file may have been moved or copied, and
// the content is what the digest is about. It does compare the source kind, because
// "the same values arrived from a different kind of place" is a change in how the
// run was made, which the receipt is supposed to record.
func VerifyReceipt(receipt Receipt, document Document, source SourceIdentity) error {
	if receipt.SchemaVersion != ReceiptVersion {
		return fmt.Errorf("graphdecls: the receipt's schemaVersion is %q, want %q",
			receipt.SchemaVersion, ReceiptVersion)
	}
	digest, err := DocumentDigest(document)
	if err != nil {
		return err
	}
	// The human-readable fields are compared before the digests: a person
	// checking a receipt wants "the CRS changed", not two hashes. The digests are
	// the backstop for every remaining difference (a coordinate, an instant).
	if receipt.Declarations.CRS != document.CRS {
		return fmt.Errorf("graphdecls: the receipt declared CRS %q, the document declares %q",
			receipt.Declarations.CRS, document.CRS)
	}
	if receipt.Declarations.AxisOrder != document.AxisOrder {
		return fmt.Errorf("graphdecls: the receipt declared axis order %q, the document declares %q",
			receipt.Declarations.AxisOrder, document.AxisOrder)
	}
	if receipt.Declarations.Clock != document.Clock {
		return fmt.Errorf("graphdecls: the receipt declared clock %q, the document declares %q",
			receipt.Declarations.Clock, document.Clock)
	}
	if receipt.Source.Kind != source.Kind {
		return fmt.Errorf("graphdecls: the receipt records a %q source, the caller has a %q source",
			receipt.Source.Kind, source.Kind)
	}
	if receipt.DocumentDigest != digest {
		return fmt.Errorf("graphdecls: the receipt was made from a different declarations document (receipt %s, document %s)",
			receipt.DocumentDigest, digest)
	}
	if receipt.Source.RowsDigest != RowsDigest(document) {
		return fmt.Errorf("graphdecls: the receipt's rows digest does not match the document's rows (receipt %s, document %s)",
			receipt.Source.RowsDigest, RowsDigest(document))
	}
	if receipt.Counts.Positions != len(document.Positions) {
		return fmt.Errorf("graphdecls: the receipt recorded %d positions, the document carries %d",
			receipt.Counts.Positions, len(document.Positions))
	}
	if receipt.Counts.Instants != len(document.Instants) {
		return fmt.Errorf("graphdecls: the receipt recorded %d instants, the document carries %d",
			receipt.Counts.Instants, len(document.Instants))
	}
	return nil
}

// sortReceiptCounts exists so the receipt's own key order is stable to read; the
// struct already serializes in field order, so this is only a compile-time guard
// that no map was introduced into the shape.
// fingerprint is the digest form the repository uses: sha256 with the algorithm
// named in the value, so a reader never has to guess which hash it is.
func fingerprint(content []byte) string {
	sum := sha256.Sum256(content)
	return "sha256:" + hex.EncodeToString(sum[:])
}

var _ = sort.Strings
