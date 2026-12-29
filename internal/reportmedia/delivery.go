package reportmedia

import (
	"fmt"
	"sort"
	"strings"
)

// The delivery contract records what happened to an issued report after the
// act that issued it: who it was handed to, whether they confirmed receiving
// it, and what is known when nobody confirmed.
//
// An issuance says the report was produced. A delivery says it moved. The two
// are separate because they fail separately: a report can be issued and never
// delivered, delivered and never confirmed, or delivered to a recipient who
// cannot say what they received. A record that treats "issued" as "delivered"
// would report a handover that never happened.

// DeliveryKind names what happened to an issued report.
type DeliveryKind string

const (
	// DeliveryAttempted records that the report was handed to a recipient, with
	// no confirmation yet.
	DeliveryAttempted DeliveryKind = "attempted"
	// DeliveryConfirmed records that the recipient confirmed receiving the
	// report, and named what they received.
	DeliveryConfirmed DeliveryKind = "confirmed"
	// DeliveryUnknown records that the handover could not be observed. The
	// report may or may not have arrived; the record says it does not know
	// rather than guessing.
	DeliveryUnknown DeliveryKind = "unknown"
)

// ErrInvalidDelivery reports a delivery record that cannot be true. The
// refusals are separate because they mean different things to the caller: a
// confirmation without a recipient names nobody, and an unknown delivery that
// claims a receipt is a guess wearing the wrong name.
var ErrInvalidDelivery = fmt.Errorf("report delivery is not consistent")

// Delivery records one handover of one issued report.
type Delivery struct {
	// ID identifies this delivery within the chain, so an inquiry about one
	// handover names the handover rather than the first delivery of the
	// issuance. It is derived from the recipient and the moment.
	ID string `json:"id"`
	// Kind is what happened to the issued report.
	Kind DeliveryKind `json:"kind"`
	// Report is the business identity of the report that was delivered.
	Report string `json:"report"`
	// IssuanceID names the issuance whose bytes were handed over.
	IssuanceID string `json:"issuanceId"`
	// Recipient is who the report was handed to. A delivery without a
	// recipient is not a delivery to anyone.
	Recipient string `json:"recipient"`
	// AttemptedAt is when the handover was made.
	AttemptedAt string `json:"attemptedAt"`
	// ConfirmedAt is when the recipient confirmed receiving it, when they did.
	ConfirmedAt string `json:"confirmedAt,omitempty"`
	// ReceivedDigest is the digest of the bytes the recipient named, when they
	// named any. A confirmation that matches the issuance's content digest is
	// a confirmed delivery of those bytes; one that does not match is a
	// confirmation of something else, and the record says so rather than
	// quietly accepting it.
	ReceivedDigest string `json:"receivedDigest,omitempty"`
}

// NewDelivery records one handover.
//
// issuance is the issuance whose bytes are being delivered. The delivery is
// checked against it, so a record cannot say a report was delivered when the
// bytes belong to another report.
func NewDelivery(kind DeliveryKind, issuance Issuance, recipient, attemptedAt, confirmedAt, receivedDigest string) (Delivery, error) {
	if strings.TrimSpace(recipient) == "" {
		return Delivery{}, fmt.Errorf("%w: a delivery names its recipient", ErrInvalidDelivery)
	}
	if strings.TrimSpace(attemptedAt) == "" {
		return Delivery{}, fmt.Errorf("%w: a delivery names when it was made", ErrInvalidDelivery)
	}
	if issuance.ID == "" {
		return Delivery{}, fmt.Errorf("%w: a delivery names the issuance it hands over", ErrInvalidDelivery)
	}
	delivery := Delivery{
		ID:          deliveryID(recipient, attemptedAt),
		Kind:        kind,
		Report:      issuance.Report,
		IssuanceID:  issuance.ID,
		Recipient:   recipient,
		AttemptedAt: attemptedAt,
	}
	switch kind {
	case DeliveryAttempted:
		if confirmedAt != "" || receivedDigest != "" {
			return Delivery{}, fmt.Errorf("%w: an attempted delivery carries no confirmation", ErrInvalidDelivery)
		}
	case DeliveryConfirmed:
		if strings.TrimSpace(confirmedAt) == "" {
			return Delivery{}, fmt.Errorf("%w: a confirmed delivery names when it was confirmed", ErrInvalidDelivery)
		}
		if strings.TrimSpace(receivedDigest) == "" {
			return Delivery{}, fmt.Errorf("%w: a confirmed delivery names what was received", ErrInvalidDelivery)
		}
		if receivedDigest != issuance.ContentDigest {
			return Delivery{}, fmt.Errorf("%w: the confirmation names bytes the issuance did not issue", ErrInvalidDelivery)
		}
		delivery.ConfirmedAt = confirmedAt
		delivery.ReceivedDigest = receivedDigest
	case DeliveryUnknown:
		if confirmedAt != "" || receivedDigest != "" {
			return Delivery{}, fmt.Errorf("%w: an unknown delivery carries no confirmation", ErrInvalidDelivery)
		}
	default:
		return Delivery{}, fmt.Errorf("%w: unknown delivery kind %q", ErrInvalidDelivery, kind)
	}
	return delivery, nil
}

// DeliveryChain is the record of one report's deliveries, in the order they
// were attempted.
type DeliveryChain struct {
	Report     string     `json:"report"`
	Deliveries []Delivery `json:"deliveries"`
}

// Append records a delivery. It refuses a delivery that belongs to another
// report.
func (c *DeliveryChain) Append(delivery Delivery) error {
	if c.Report == "" {
		c.Report = delivery.Report
	}
	if delivery.Report != c.Report {
		return fmt.Errorf("%w: the delivery belongs to another report", ErrInvalidDelivery)
	}
	c.Deliveries = append(c.Deliveries, delivery)
	return nil
}

// Confirmed returns every confirmed delivery for one issuance, ordered by the
// moment they were confirmed. A reader who asks "did anyone confirm this"
// gets every answer, not just the first.
func (c DeliveryChain) Confirmed(issuanceID string) []Delivery {
	var confirmed []Delivery
	for _, delivery := range c.Deliveries {
		if delivery.IssuanceID == issuanceID && delivery.Kind == DeliveryConfirmed {
			confirmed = append(confirmed, delivery)
		}
	}
	sort.SliceStable(confirmed, func(i, j int) bool {
		return confirmed[i].ConfirmedAt < confirmed[j].ConfirmedAt
	})
	return confirmed
}

// Unknown returns every delivery whose outcome is not known, so a caller that
// follows up on unconfirmed handovers has the list.
func (c DeliveryChain) Unknown() []Delivery {
	var unknown []Delivery
	for _, delivery := range c.Deliveries {
		if delivery.Kind == DeliveryUnknown {
			unknown = append(unknown, delivery)
		}
	}
	return unknown
}

// deliveryID derives the identity of one delivery from the recipient and the
// moment, so the same handover recorded twice keeps one identity.
func deliveryID(recipient, attemptedAt string) string {
	return fingerprintOfBytes([]byte(recipient + " at " + attemptedAt))
}

// Find returns the delivery with this identity, so an inquiry names the
// handover it asks about rather than the first delivery of the issuance.
//
// The identity covers only the recipient and the moment, so deliveries of two
// issuances can share it. Such an identity is refused rather than answered with
// whichever is recorded first.
func (c DeliveryChain) Find(id string) (Delivery, bool, error) {
	var found Delivery
	ok := false
	for _, delivery := range c.Deliveries {
		switch {
		case delivery.ID != id:
		case !ok:
			found, ok = delivery, true
		case delivery.IssuanceID != found.IssuanceID:
			return Delivery{}, false, fmt.Errorf("%w: the delivery %s names more than one issuance (%s, %s)",
				ErrInvalidDelivery, id, found.IssuanceID, delivery.IssuanceID)
		}
	}
	return found, ok, nil
}
