// Package remotesupply is a reference HTTP server that implements ONLY the
// contract the supplier publishes for one TEI business operation.
//
// It is deliberately NOT a TEI component. It does not read a TEI Workspace, a
// TEI semantic model, or any TEI package: the supplier's internal inventory is
// its own private model, and what it discloses is the published document at
// examples/remote-supply/published/supply-answers.openapi.json. The point of
// the reference is that a counterparty can serve a TEI-derived contract with an
// ordinary HTTP implementation of its own, disclosing only the published shape.
//
// Request and response shapes are checked against the published document at
// request time, so a document change this server does not implement is caught
// by the tests instead of drifting silently.
package remotesupply

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
)

// publishedDocumentPath is the published contract this server implements,
// resolved relative to this file.
const publishedDocumentPath = "../../examples/remote-supply/published/supply-answers.openapi.json"

// Item is one entry of the supplier's private inventory. Its fields are the
// supplier's own model: the published document never states availability
// calculation, cost, other customers' orders or replenishment.
type Item struct {
	Available int
	ShipOn    string
}

// Inventory is the supplier's private assortment. The published document
// discloses none of it; only item codes reach a caller, as refusals.
type Inventory map[string]Item

// Server answers inquiries per the published contract. The token is the value
// the caller reads from its own credential environment; the supplier never
// publishes it.
type Server struct {
	token     string
	inventory Inventory
	// An explicitly provided disclosure is validated once, before serving.
	requestFields *publishedFields
	// identity is the supplier's own vocabulary: who answered, which revision
	// of its offer, and until when the quotation holds. It rides in the result
	// inquiry's body, whose shape the published document does not declare.
	identity SupplierIdentity

	mu       sync.Mutex
	received map[string]inquiryRecord
	hits     int
}

// SupplierIdentity is one supplier's self-description for its quotations.
// The zero value omits the fields from the answer body, keeping the behavior
// the earlier tests pinned.
type SupplierIdentity struct {
	Name            string
	Revision        string
	QuoteValidUntil string
}

// WithSupplier records who answers and until when its quotation holds.
func (s *Server) WithSupplier(identity SupplierIdentity) *Server {
	s.identity = identity
	return s
}

type inquiryRecord struct {
	inquiryID string
	itemCode  string
	quantity  int
}

// NewServer prepares a supplier for one credential value and one private
// inventory.
func NewServer(token string, inventory Inventory) *Server {
	return &Server{
		token:     token,
		inventory: inventory,
		received:  map[string]inquiryRecord{},
	}
}

// newServerFromDisclosure prepares a supplier from an explicitly supplied
// public document, without relying on the source checkout at request time.
func newServerFromDisclosure(token string, inventory Inventory, document []byte) (*Server, error) {
	fields, err := publishedRequestFields(document)
	if err != nil {
		return nil, err
	}
	supplier := NewServer(token, inventory)
	supplier.requestFields = &fields
	return supplier, nil
}

// Handler returns the HTTP handler implementing the published contract:
//
//	POST /supply/answers              accept an inquiry (202, idempotent)
//	GET  /supply/answers/{key}        result inquiry (200 answer / 404 unknown)
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /supply/answers", s.handlePost)
	mux.HandleFunc("GET /supply/answers/{key}", s.handleLookup)
	return s.authorize(mux)
}

// Hits reports how many requests reached the handler. Tests use it to prove a
// dry run contacted nothing and a refusal before send contacted nothing.
func (s *Server) Hits() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.hits
}

func (s *Server) authorize(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.hits++
		s.mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer "+s.token {
			writeJSON(w, http.StatusUnauthorized, map[string]string{
				"code": "unauthorized", "message": "credential rejected",
			})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handlePost(w http.ResponseWriter, r *http.Request) {
	key := r.Header.Get("Idempotency-Key")
	if strings.TrimSpace(key) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"code": "missing-idempotency-key", "message": "the inquiry needs an Idempotency-Key header",
		})
		return
	}

	body, err := decodeInquiryBody(r.Body)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"code": "invalid-body", "message": "the request body must be one JSON object with unique field names",
		})
		return
	}
	// The disclosure supplies the required and allowed field names. The
	// supplier's own inquiry decoder below checks the fields it consumes.
	fields := s.requestFields
	if fields == nil {
		loaded, err := loadPublishedRequestFields()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{
				"code": "published-document-unreadable", "message": err.Error(),
			})
			return
		}
		fields = &loaded
	}
	for _, name := range fields.Required {
		if _, present := body[name]; !present {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"code": "missing-field", "message": "the published contract requires " + name,
			})
			return
		}
	}
	for name := range body {
		if _, declared := fields.Types[name]; !declared {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"code": "unknown-field", "message": "the published contract declares no field " + name,
			})
			return
		}
	}
	itemCode, ok := body["item_code"].(string)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"code": "invalid-field", "message": "item_code is declared string",
		})
		return
	}
	quantity, ok := jsonInteger(body["requested_quantity"])
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"code": "invalid-field", "message": "requested_quantity is declared integer",
		})
		return
	}
	inquiryID, ok := body["inquiry_id"].(string)
	if !ok || strings.TrimSpace(inquiryID) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"code": "invalid-field", "message": "inquiry_id is declared string and required",
		})
		return
	}

	record := inquiryRecord{inquiryID: inquiryID, itemCode: itemCode, quantity: quantity}
	s.mu.Lock()
	if previous, seen := s.received[key]; seen {
		s.mu.Unlock()
		// Only the same inquiry is a replay. A different record must not
		// receive a receipt that describes an inquiry we never accepted.
		if previous != record {
			writeJSON(w, http.StatusConflict, map[string]string{
				"code": "idempotency-conflict", "message": "the key already identifies a different inquiry",
			})
			return
		}
		w.Header().Set("X-Idempotent-Replayed", "true")
		writeJSON(w, http.StatusAccepted, inquiryEcho(previous.inquiryID, previous.itemCode, previous.quantity))
		return
	}
	// The supplier's own business check lives here, undisclosed: whether the
	// item exists is internal knowledge, and the refusal does not name stock.
	if _, known := s.inventory[itemCode]; !known {
		s.mu.Unlock()
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"code": "unknown-item", "message": "the item is not in the published assortment",
		})
		return
	}
	s.received[key] = record
	s.mu.Unlock()

	// 202 is the acceptance of the inquiry. It is not the business answer: the
	// body echoes the published response shape (the operation's own declared
	// attributes). The availability answer is observed through the result
	// inquiry, whose shape the published document does not declare.
	writeJSON(w, http.StatusAccepted, inquiryEcho(inquiryID, itemCode, quantity))
}

func (s *Server) handleLookup(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	s.mu.Lock()
	record, known := s.received[key]
	s.mu.Unlock()
	if !known {
		writeJSON(w, http.StatusNotFound, map[string]string{
			"code": "unknown-inquiry", "message": "no inquiry is recorded for this key",
		})
		return
	}
	// The confirmed result carries the supplier's own answer shape. The
	// published document declares no schema for this inquiry result, so the
	// caller checks nothing here beyond the HTTP status and its own reading.
	item := s.inventory[record.itemCode]
	answer := map[string]any{
		"item_code":          record.itemCode,
		"available_quantity": item.Available,
		"ship_on":            item.ShipOn,
	}
	// The quotation's identity rides in the supplier's own vocabulary: which
	// supplier answered, which revision of its offer, and until when the
	// quotation holds. The caller decides what an expired quotation means.
	if s.identity.Name != "" {
		answer["supplier_name"] = s.identity.Name
	}
	if s.identity.Revision != "" {
		answer["quote_revision"] = s.identity.Revision
	}
	if s.identity.QuoteValidUntil != "" {
		answer["quote_valid_until"] = s.identity.QuoteValidUntil
	}
	writeJSON(w, http.StatusOK, answer)
}

// inquiryEcho is the published response shape: the operation's own declared
// attributes. The document answers with the inquiry record, not with the
// supplier's availability; that stays undisclosed until the result inquiry.
func inquiryEcho(inquiryID, itemCode string, quantity int) map[string]any {
	return map[string]any{
		"inquiry_id":         inquiryID,
		"item_code":          itemCode,
		"requested_quantity": quantity,
	}
}

// decodeInquiryBody reads one complete object. Token reads decode escaped
// member names before comparison, so two spellings of one key cannot
// overwrite each other. The published inquiry's values are scalar; their
// declared types are checked by handlePost before any record is stored.
func decodeInquiryBody(reader io.Reader) (map[string]any, error) {
	decoder := json.NewDecoder(reader)
	open, err := decoder.Token()
	if err != nil || open != json.Delim('{') {
		return nil, fmt.Errorf("expected a JSON object")
	}
	body := map[string]any{}
	for decoder.More() {
		token, err := decoder.Token()
		name, ok := token.(string)
		if err != nil || !ok {
			return nil, fmt.Errorf("expected a JSON member name")
		}
		if _, exists := body[name]; exists {
			return nil, fmt.Errorf("duplicate JSON member")
		}
		var value any
		if err := decoder.Decode(&value); err != nil {
			return nil, fmt.Errorf("invalid JSON member value")
		}
		body[name] = value
	}
	closeToken, err := decoder.Token()
	if err != nil || closeToken != json.Delim('}') {
		return nil, fmt.Errorf("expected the end of a JSON object")
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, fmt.Errorf("unexpected content after the JSON object")
	}
	return body, nil
}

func jsonInteger(value any) (int, bool) {
	number, ok := value.(float64)
	if !ok || number != float64(int(number)) {
		return 0, false
	}
	return int(number), true
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// publishedFields is the disclosed request/response shape, read from the
// published document by the loader. Required names the fields the document
// marks required; Types carries each declared JSON type.
type publishedFields struct {
	Required []string
	Types    map[string]string
}

// loadPublishedRequestFields reads the disclosed request shape from the
// published document. A reader that guessed the shape could serve a different
// contract than the counterparty published; this loader cannot.
func loadPublishedRequestFields() (publishedFields, error) {
	document, err := publishedDocument()
	if err != nil {
		return publishedFields{}, err
	}
	return publishedRequestFields(document)
}

func publishedRequestFields(document []byte) (publishedFields, error) {
	var parsed struct {
		Components struct {
			Schemas map[string]struct {
				Properties map[string]struct {
					Type string `json:"type"`
				} `json:"properties"`
				Required []string `json:"required"`
			} `json:"schemas"`
		} `json:"components"`
		Paths map[string]map[string]struct {
			RequestBody struct {
				Content map[string]struct {
					Schema struct {
						Ref string `json:"$ref"`
					} `json:"schema"`
				} `json:"content"`
			} `json:"requestBody"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(document, &parsed); err != nil {
		return publishedFields{}, fmt.Errorf("the published document is not JSON: %w", err)
	}
	const prefix = "#/components/schemas/"
	ref := parsed.Paths["/supply/answers"]["post"].RequestBody.Content["application/json"].Schema.Ref
	name, local := strings.CutPrefix(ref, prefix)
	// This reference host implements the direct component references that the
	// example derives. It does not resolve remote documents or nested pointers.
	if !local || name == "" || strings.ContainsAny(name, "/~%") {
		return publishedFields{}, fmt.Errorf("POST /supply/answers must reference a local JSON request schema component")
	}
	input, hasInput := parsed.Components.Schemas[name]
	if !hasInput || input.Properties == nil {
		return publishedFields{}, fmt.Errorf("POST /supply/answers references a missing or unsupported request schema")
	}
	out := publishedFields{Required: input.Required, Types: map[string]string{}}
	for name, property := range input.Properties {
		out.Types[name] = property.Type
	}
	// The reference decoder is deliberately fixed. A changed disclosure is
	// not permission to accept fields the supplier does not interpret.
	if len(out.Types) != 3 || out.Types["inquiry_id"] != "string" ||
		out.Types["item_code"] != "string" || out.Types["requested_quantity"] != "integer" {
		return publishedFields{}, fmt.Errorf("POST /supply/answers request fields or types do not match the supplier decoder")
	}
	required := make(map[string]bool, len(out.Required))
	for _, field := range out.Required {
		required[field] = true
	}
	if len(out.Required) != 3 || !required["inquiry_id"] || !required["item_code"] || !required["requested_quantity"] {
		return publishedFields{}, fmt.Errorf("POST /supply/answers required fields do not match the supplier decoder")
	}
	return out, nil
}
