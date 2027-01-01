package externalcall

import (
	"fmt"
	"strings"

	"tei/internal/operations"
)

// The same-key resend rests on a claim about the receiver: that it recognises
// the caller's idempotency key and can therefore answer "nothing was sent under
// this identity". That claim has two possible sources, and they are not the
// same evidence:
//
//   - the published contract declares the key header as a parameter of the
//     operation, so the receiver is documented to read it;
//   - the contract declares no such header, and the key exists only because the
//     caller's Binding names one. The receiver may ignore it, and then
//     `lookup-not-found` does not mean "nothing was sent".
//
// This projection states which source a call has. It decides nothing: the
// boundary does not refuse a resend because the document is silent (a document
// can be narrower than the API), and it does not treat the caller's assertion
// as a declaration. The caller reads the basis and chooses.

// KeyBasis values are the closed set of answers this projection gives.
const (
	// KeyBasisDeclared means the operation declares the header the caller's
	// Binding uses, so the receiver is documented to read the identity.
	KeyBasisDeclared = "declared-by-contract"
	// KeyBasisCallerAsserted means the contract declares no idempotency header;
	// the identity is the caller's assertion, not the document's statement.
	KeyBasisCallerAsserted = "caller-asserted"
	// KeyBasisContractNamesOther means the contract declares an idempotency
	// header, but a different one than the caller's Binding uses. The resend
	// identity would be one the receiver is not documented to read.
	KeyBasisContractNamesOther = "contract-names-another-key"
	// KeyBasisNoCallerKey means the caller's Binding declares no idempotency
	// header, so there is nothing for either side to recognise.
	KeyBasisNoCallerKey = "no-caller-key"
)

// KeyDeclaration is what the imported contract says about the identity a
// resend would reuse. Basis is one of the four values above; the other fields
// are the evidence for it.
type KeyDeclaration struct {
	// Header is the header the caller's Binding uses for the idempotency key.
	Header string `json:"header,omitempty"`
	// Operation names the imported operation the declaration was read from.
	Operation string `json:"operation,omitempty"`
	// Basis is the answer. It is not a permission: BasisCallerAsserted still
	// means "we cannot confirm from the contract that the receiver reads this
	// header".
	Basis string `json:"basis"`
	// DeclaredHeaders lists every header parameter the operation declares, so
	// the reader can check the evidence instead of trusting the basis.
	DeclaredHeaders []string `json:"declaredHeaders,omitempty"`
	// Detail says why the basis is what it is, in the reader's words.
	Detail string `json:"detail"`
}

// KeyDeclarationFor answers what the operation's contract says about the caller's
// idempotency header. The selector names the operation the same way BuildPlan
// does.
//
// A contract read failure is returned as an error rather than as
// "caller-asserted": "we did not read the document" is not "the document is
// silent".
func KeyDeclarationFor(contract operations.ExternalContract, selector, header string) (KeyDeclaration, error) {
	operation, err := resolveOperation(contract, selector)
	if err != nil {
		return KeyDeclaration{}, err
	}
	declaration := KeyDeclaration{
		Header:          header,
		Operation:       operationName(operation),
		DeclaredHeaders: append([]string(nil), operation.HeaderParameters...),
	}
	if header == "" {
		declaration.Basis = KeyBasisNoCallerKey
		declaration.Detail = "the call's Binding names no idempotency header, so neither the caller nor the receiver has an identity to recognise"
		return declaration, nil
	}
	for _, declared := range operation.HeaderParameters {
		if strings.EqualFold(declared, header) {
			declaration.Basis = KeyBasisDeclared
			declaration.Detail = fmt.Sprintf("the operation declares the header %q the Binding uses", header)
			return declaration, nil
		}
	}
	if other := idempotencyHeaderAmong(operation.HeaderParameters); other != "" {
		declaration.Basis = KeyBasisContractNamesOther
		declaration.Detail = fmt.Sprintf("the operation declares %q as its idempotency header, but the Binding uses %q; a resend under %q would use an identity the receiver is not documented to read",
			other, header, header)
		return declaration, nil
	}
	declaration.Basis = KeyBasisCallerAsserted
	if len(operation.HeaderParameters) == 0 {
		declaration.Detail = fmt.Sprintf("the operation declares no header parameters, so %q is the caller's assertion rather than the contract's statement", header)
	} else {
		declaration.Detail = fmt.Sprintf("the operation declares headers %s but no idempotency header, so %q is the caller's assertion rather than the contract's statement",
			strings.Join(operation.HeaderParameters, ", "), header)
	}
	return declaration, nil
}

// operationName spells the imported operation the way a reader names it.
func operationName(operation operations.ExternalOperation) string {
	if operation.OperationID != "" {
		return operation.OperationID
	}
	return strings.ToUpper(operation.Method) + ":" + operation.Path
}

// idempotencyHeaderAmong returns the first declared header that names itself as
// an idempotency key. The test is on the declared name, not on its position.
func idempotencyHeaderAmong(headers []string) string {
	for _, header := range headers {
		if strings.Contains(strings.ToLower(header), "idempotency") {
			return header
		}
	}
	return ""
}
