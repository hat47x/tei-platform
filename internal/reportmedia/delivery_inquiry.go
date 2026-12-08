package reportmedia

import (
	"fmt"
	"sort"
)

// The inquiry contract answers the question an unconfirmed delivery leaves
// open: what do we know, what do we not, and what should happen next?
//
// A delivery recorded as unknown says the handover could not be observed. That
// is honest, but on its own it is not actionable: a caller that follows up on
// undelivered reports needs to know which issuances are affected, how long the
// outcome has been unknown, and whether the recipient ever confirmed something
// else from the same report. The inquiry gathers that from the records the
// caller already keeps, so the follow-up does not re-derive it.

// DeliveryInquiry is what the records say about one unconfirmed delivery.
type DeliveryInquiry struct {
	// Delivery is the delivery whose outcome is not known.
	Delivery Delivery `json:"delivery"`
	// Issuance is the issuance whose bytes were handed over.
	Issuance Issuance `json:"issuance"`
	// KnownFor is how many other deliveries of the same issuance were
	// confirmed. A recipient who confirmed another handover is reachable; one
	// who never confirmed anything may not be.
	ConfirmedElsewhere int `json:"confirmedElsewhere"`
	// Outcome states what the records support: confirmed when the same
	// issuance was confirmed to any recipient, unknown otherwise.
	Outcome string `json:"outcome"`
	// Next says what the records suggest: re-deliver when the outcome is
	// unknown and nobody confirmed, ask when a confirmation exists elsewhere.
	Next string `json:"next"`
}

// InquireDelivery asks the records what is known about one unconfirmed
// delivery.
//
// The chain and the issuance chain are the records the caller already keeps;
// the inquiry reads them rather than asking the caller to restate them. An
// issuance that is not in the chain is refused, because an inquiry about bytes
// nobody issued would invent a handover. When the chain holds several
// deliveries of one issuance, deliveryID names the one being asked about, so
// the inquiry says what is known about that handover and not about the first.
func InquireDelivery(chain DeliveryChain, issuanceID, deliveryID string, issuances IssuanceChain) (DeliveryInquiry, error) {
	var delivery *Delivery
	for i := range chain.Deliveries {
		if chain.Deliveries[i].IssuanceID == issuanceID && chain.Deliveries[i].ID == deliveryID {
			delivery = &chain.Deliveries[i]
			break
		}
	}
	if delivery == nil {
		return DeliveryInquiry{}, fmt.Errorf("%w: no delivery of %s is recorded", ErrInvalidDelivery, issuanceID)
	}
	issuance, ok := issuances.ByID(issuanceID)
	if !ok {
		return DeliveryInquiry{}, fmt.Errorf("%w: the issuance %s is not recorded", ErrInvalidDelivery, issuanceID)
	}
	confirmed := chain.Confirmed(issuanceID)
	inquiry := DeliveryInquiry{
		Delivery:           *delivery,
		Issuance:           issuance,
		ConfirmedElsewhere: len(confirmed),
	}
	if len(confirmed) > 0 {
		inquiry.Outcome = "confirmed"
		inquiry.Next = "ask the recipient what they received"
	} else if delivery.Kind == DeliveryUnknown {
		inquiry.Outcome = "unknown"
		inquiry.Next = "re-deliver"
	} else {
		inquiry.Outcome = "unconfirmed"
		inquiry.Next = "await confirmation"
	}
	return inquiry, nil
}

// InquiryReport gathers the inquiries for every delivery the chain does not
// know the outcome of, ordered by the moment they were attempted. A caller
// that follows up works down the list.
func InquiryReport(chain DeliveryChain, issuances IssuanceChain) ([]DeliveryInquiry, error) {
	var inquiries []DeliveryInquiry
	for _, delivery := range chain.Unknown() {
		inquiry, err := InquireDelivery(chain, delivery.IssuanceID, delivery.ID, issuances)
		if err != nil {
			return nil, err
		}
		inquiries = append(inquiries, inquiry)
	}
	sort.SliceStable(inquiries, func(i, j int) bool {
		return inquiries[i].Delivery.AttemptedAt < inquiries[j].Delivery.AttemptedAt
	})
	return inquiries, nil
}
