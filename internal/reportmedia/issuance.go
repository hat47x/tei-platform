package reportmedia

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"
)

// The issuance contract answers a question the document itself cannot: was this
// file issued once and handed over again, or was it issued again?
//
// Those are different acts with different consequences. Handing the same issued
// file over again returns the bytes that were issued. Issuing again produces a
// new issuance, even when the content is identical, because the act happened
// again at a later time and under whatever authority then held.
//
// So the issuance identity is not the content digest. The content digest says
// the bytes are the same; the issuance identity says whether this was the same
// act. A record that conflates them would report a re-issue as a re-delivery,
// and a reader who corrects a report would lose the record of the first issue.

// IssuanceKind names what happened.
type IssuanceKind string

const (
	// IssuanceInitial is the first issue of a report.
	IssuanceInitial IssuanceKind = "initial"
	// IssuanceRedelivery hands an already-issued report over again. It names
	// the issuance it hands over, and it carries no new content.
	IssuanceRedelivery IssuanceKind = "redelivery"
	// IssuanceRevision issues a report again because the content changed. It
	// names the issuance it replaces.
	IssuanceRevision IssuanceKind = "revision"
)

// Issuance identifies one issue of one report.
//
// ID is the identity of this act. It is derived from the report, the content
// digest and the moment of issue, so two issues of the same bytes are two acts
// with two identities, while the same act recorded twice keeps one identity.
type Issuance struct {
	Kind IssuanceKind `json:"kind"`
	// Report is the business identity of the report that was issued. It is not
	// a file name and not a Pattern: the same report may be issued as several
	// media.
	Report string `json:"report"`
	// ID is the identity of this act.
	ID string `json:"id"`
	// ContentDigest is the digest of the bytes this act issued.
	ContentDigest string `json:"contentDigest"`
	// Replaces names the issuance this act supersedes, when it supersedes one.
	// A redelivery names the issuance it hands over; a revision names the one it
	// replaces. An initial issuance has none.
	Replaces string `json:"replaces,omitempty"`
	// IssuedAt is when this act happened. It is part of the identity, so the
	// same bytes issued at two different times are two issuances.
	IssuedAt string `json:"issuedAt"`
	// Media is the medium this act produced. The same report issued as XLSX and
	// as PDF is two issuances of one report.
	Media string `json:"media"`
}

// ErrInvalidIssuance reports an issuance that cannot be true. The refusals are
// separate because they mean different things to the caller: a revision with
// no prior issuance names nobody, and a redelivery with new content is a
// revision wearing the wrong name.
var ErrInvalidIssuance = fmt.Errorf("report issuance is not consistent")

// NewIssuance builds an issuance.
//
// prior is the issuance this act continues, if any: the one a redelivery hands
// over, or the one a revision replaces. It is empty for an initial issuance.
//
// The content digest is computed from the bytes, so a caller cannot declare one
// issuance to have content that differs from another.
func NewIssuance(
	kind IssuanceKind,
	report string,
	media string,
	content []byte,
	issuedAt string,
	prior *Issuance,
) (Issuance, error) {
	if strings.TrimSpace(report) == "" {
		return Issuance{}, fmt.Errorf("%w: the report identity is required", ErrInvalidIssuance)
	}
	if strings.TrimSpace(media) == "" {
		return Issuance{}, fmt.Errorf("%w: the medium is required", ErrInvalidIssuance)
	}
	if strings.TrimSpace(issuedAt) == "" {
		return Issuance{}, fmt.Errorf("%w: the moment of issue is required", ErrInvalidIssuance)
	}
	sum := sha256.Sum256(content)
	digest := "sha256:" + hex.EncodeToString(sum[:])
	issuance := Issuance{
		Kind:          kind,
		Report:        report,
		ContentDigest: digest,
		IssuedAt:      issuedAt,
		Media:         media,
	}
	switch kind {
	case IssuanceInitial:
		if prior != nil {
			return Issuance{}, fmt.Errorf("%w: an initial issuance supersedes nothing", ErrInvalidIssuance)
		}
	case IssuanceRedelivery:
		if prior == nil {
			return Issuance{}, fmt.Errorf("%w: a redelivery names the issuance it hands over", ErrInvalidIssuance)
		}
		if prior.ContentDigest != digest {
			return Issuance{}, fmt.Errorf("%w: a redelivery carries the bytes it hands over", ErrInvalidIssuance)
		}
		if prior.Report != report {
			return Issuance{}, fmt.Errorf("%w: a redelivery belongs to the report it hands over", ErrInvalidIssuance)
		}
		issuance.Replaces = prior.ID
	case IssuanceRevision:
		if prior == nil {
			return Issuance{}, fmt.Errorf("%w: a revision names the issuance it replaces", ErrInvalidIssuance)
		}
		if prior.Report != report {
			return Issuance{}, fmt.Errorf("%w: a revision belongs to the report it replaces", ErrInvalidIssuance)
		}
		if prior.ContentDigest == digest {
			return Issuance{}, fmt.Errorf("%w: a revision carries content that differs from what it replaces", ErrInvalidIssuance)
		}
		issuance.Replaces = prior.ID
	default:
		return Issuance{}, fmt.Errorf("%w: unknown issuance kind %q", ErrInvalidIssuance, kind)
	}
	issuance.ID = issuanceIdentity(issuance)
	return issuance, nil
}

// issuanceIdentity derives the identity of the act. It covers the report, the
// medium, the content, the moment and the issuance it continues, so no two
// different acts share one identity and the same act keeps one identity.
func issuanceIdentity(issuance Issuance) string {
	var b strings.Builder
	b.WriteString("tei.reportmedia.issuance/v0\n")
	b.WriteString(string(issuance.Kind) + "\n")
	b.WriteString(issuance.Report + "\n")
	b.WriteString(issuance.Media + "\n")
	b.WriteString(issuance.ContentDigest + "\n")
	b.WriteString(issuance.IssuedAt + "\n")
	b.WriteString(issuance.Replaces + "\n")
	sum := sha256.Sum256([]byte(b.String()))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// Verify recomputes the identity and reports whether it matches. A stored
// issuance whose identity does not match was changed after the fact.
func (i Issuance) Verify() error {
	if i.ID == "" {
		return fmt.Errorf("%w: the issuance has no identity", ErrInvalidIssuance)
	}
	if i.ID != issuanceIdentity(i) {
		return fmt.Errorf("%w: the issuance identity does not match its content", ErrInvalidIssuance)
	}
	return nil
}

// IssuanceChain is the record of one report's issuances, in the order they
// happened.
//
// It answers the two questions a reader of an issued report has: was this file
// issued before, and does it supersede an earlier issue? It answers them from
// the record rather than from the file's name or its timestamp on disk, because
// neither of those survives a copy.
type IssuanceChain struct {
	Report string     `json:"report"`
	Issues []Issuance `json:"issues"`
}

// Append records an issuance. It refuses an issuance that belongs to another
// report, and it refuses an identity that is already recorded: the same act
// recorded twice is one act, not two.
func (c *IssuanceChain) Append(issuance Issuance) error {
	if c.Report == "" {
		c.Report = issuance.Report
	}
	if issuance.Report != c.Report {
		return fmt.Errorf("%w: the issuance belongs to another report", ErrInvalidIssuance)
	}
	if err := issuance.Verify(); err != nil {
		return err
	}
	for _, existing := range c.Issues {
		if existing.ID == issuance.ID {
			return nil
		}
	}
	c.Issues = append(c.Issues, issuance)
	return nil
}

// Latest returns the issuance that is currently in force for a medium, and
// whether one can be told. A report issued as XLSX and as PDF has one in force
// for each; the chain does not answer for the other. Only an initial issue and
// a revision can be in force: a redelivery hands an issue over again, and an
// unknown kind is not an issuance this contract builds.
//
// Moments are compared as instants, so an offset does not reorder them, and the
// later record wins at one instant. Records that are all in another form keep
// being compared as text. A mix of the two has no order that holds across the
// chain, so it is not answered.
func (c IssuanceChain) Latest(media string) (Issuance, bool) {
	var latest Issuance
	var latestAt time.Time
	found, instants := false, false
	for _, issuance := range c.Issues {
		if issuance.Media != media || (issuance.Kind != IssuanceInitial && issuance.Kind != IssuanceRevision) {
			continue
		}
		at, err := time.Parse(time.RFC3339, issuance.IssuedAt)
		isInstant := err == nil
		if found && isInstant != instants {
			return Issuance{}, false
		}
		older := isInstant && at.Before(latestAt) || !isInstant && issuance.IssuedAt < latest.IssuedAt
		if !found || !older {
			latest, latestAt, found, instants = issuance, at, true, isInstant
		}
	}
	return latest, found
}

// ByID returns one recorded issuance.
func (c IssuanceChain) ByID(id string) (Issuance, bool) {
	for _, issuance := range c.Issues {
		if issuance.ID == id {
			return issuance, true
		}
	}
	return Issuance{}, false
}

// Kinds returns the recorded issuance kinds in a stable order, so a report of
// the chain does not depend on the order the acts happened in.
func (c IssuanceChain) Kinds() []string {
	kinds := make([]string, 0, len(c.Issues))
	for _, issuance := range c.Issues {
		kinds = append(kinds, string(issuance.Kind))
	}
	sort.Strings(kinds)
	return kinds
}
