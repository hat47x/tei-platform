package remotesupply

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"unicode/utf8"

	"tei/internal/jsonunicode"
)

// captureLookupTransport captures only bytes actually read by PerformLookup.
// Its response limits and redirect handling still govern that observation.
type captureLookupTransport struct {
	body bytes.Buffer
}

type capturedLookupBody struct {
	io.Reader
	io.Closer
}

func (c *captureLookupTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	response, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	response.Body = capturedLookupBody{Reader: io.TeeReader(response.Body, &c.body), Closer: response.Body}
	return response, nil
}

// readSupplyAnswer uses the exact observed bytes, not a second HTTP response.
// This is the consumer's local answer contract, not an OpenAPI or Core rule.
func readSupplyAnswer(raw []byte, digest, item string) (supplyAnswer, error) {
	var answer supplyAnswer
	sum := sha256.Sum256(raw)
	if digest != "sha256:"+hex.EncodeToString(sum[:]) {
		return answer, fmt.Errorf("answer observation digest mismatch")
	}
	if !utf8.Valid(raw) {
		return answer, fmt.Errorf("answer is not valid UTF-8")
	}
	if err := jsonunicode.RejectUnpairedSurrogates(raw); err != nil {
		return answer, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	start, err := dec.Token()
	if err != nil || start != json.Delim('{') {
		return answer, fmt.Errorf("answer is not a JSON object")
	}
	fields := map[string]json.RawMessage{}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return answer, fmt.Errorf("invalid answer member")
		}
		name, ok := key.(string)
		if !ok {
			return answer, fmt.Errorf("invalid answer member")
		}
		if _, duplicate := fields[name]; duplicate {
			return answer, fmt.Errorf("duplicate answer member")
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return answer, fmt.Errorf("invalid answer value")
		}
		fields[name] = value
	}
	if end, err := dec.Token(); err != nil || end != json.Delim('}') {
		return answer, fmt.Errorf("invalid answer object")
	}
	if _, err := dec.Token(); err != io.EOF {
		return answer, fmt.Errorf("trailing answer content")
	}
	for _, name := range []string{"item_code", "available_quantity", "ship_on"} {
		value, present := fields[name]
		if !present || bytes.Equal(value, []byte("null")) {
			return answer, fmt.Errorf("missing answer member %s", name)
		}
	}
	if err := json.Unmarshal(fields["item_code"], &answer.ItemCode); err != nil {
		return supplyAnswer{}, fmt.Errorf("invalid item_code type")
	}
	if err := json.Unmarshal(fields["available_quantity"], &answer.AvailableQuantity); err != nil {
		return supplyAnswer{}, fmt.Errorf("invalid available_quantity type")
	}
	if err := json.Unmarshal(fields["ship_on"], &answer.ShipOn); err != nil {
		return supplyAnswer{}, fmt.Errorf("invalid answer types")
	}
	if answer.ItemCode != item {
		return supplyAnswer{}, fmt.Errorf("answer item differs from inquiry")
	}
	return answer, nil
}

func TestObservedAnswer(t *testing.T) {
	valid := `{"item_code":"A-100","available_quantity":5,"ship_on":"2026-12-18"}`
	for _, tc := range []struct {
		name, raw            string
		wrongDigest, wantErr bool
	}{
		{"valid", valid, false, false},
		{"valid Unicode", `{"item_code":"A-100","available_quantity":5,"ship_on":"日本語\ufffd"}`, false, false},
		{"invalid UTF-8", "{\"item_code\":\"A-100\",\"available_quantity\":5,\"ship_on\":\"\xff\"}", false, true},
		{"mismatch", valid, true, true},
		{"missing", `{}`, false, true},
		{"null", `null`, false, true},
		{"null quantity", `{"item_code":"A-100","available_quantity":null,"ship_on":"2026-12-18"}`, false, true},
		{"other item", `{"item_code":"B-200","available_quantity":5,"ship_on":"2026-12-18"}`, false, true},
		{"trailing", valid + `{}`, false, true},
		{"duplicate", `{"item_code":"B-200","item_code":"A-100","available_quantity":5,"ship_on":"2026-12-18"}`, false, true},
		{"wrong type", `{"item_code":"A-100","available_quantity":"5","ship_on":"2026-12-18"}`, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var hits atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				hits.Add(1)
				fmt.Fprint(w, tc.raw)
			}))
			defer srv.Close()
			capture := &captureLookupTransport{}
			response, err := (&http.Client{Transport: capture}).Get(srv.URL)
			if err != nil {
				t.Fatal(err)
			}
			observed, err := io.ReadAll(response.Body)
			response.Body.Close()
			if err != nil {
				t.Fatal(err)
			}
			digest := fmt.Sprintf("sha256:%x", sha256.Sum256(observed))
			if tc.wrongDigest {
				digest = "sha256:wrong"
			}
			got, err := readSupplyAnswer(capture.body.Bytes(), digest, "A-100")
			if (err != nil) != tc.wantErr {
				t.Fatalf("got %+v err %v", got, err)
			}
			if !tc.wantErr && got.AvailableQuantity != 5 {
				t.Fatal(got)
			}
			if hits.Load() != 1 {
				t.Fatal(hits.Load())
			}
		})
	}
}

// Distinct wire strings must not alias an otherwise valid inquiry item.
func TestObservedAnswerUnicodeIdentity(t *testing.T) {
	for _, tc := range []struct {
		name, encoded, item string
		wantErr             bool
	}{
		{"explicit replacement", `"\ufffd"`, "�", false},
		{"unpaired high", `"\ud800"`, "�", true},
		{"unpaired low", `"\udc00"`, "�", true},
		{"paired", `"\ud83d\ude00"`, "😀", false},
		{"literal escape", `"\\ud800"`, `\ud800`, false},
		{"high then scalar", `"\ud800\u0041"`, "�A", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := []byte(fmt.Sprintf(`{"item_code":%s,"available_quantity":5,"ship_on":"2026-12-18"}`, tc.encoded))
			digest := fmt.Sprintf("sha256:%x", sha256.Sum256(raw))
			got, err := readSupplyAnswer(raw, digest, tc.item)
			if (err != nil) != tc.wantErr {
				t.Fatalf("answer = %+v, err = %v, want error %v", got, err, tc.wantErr)
			}
			if !tc.wantErr && got.ItemCode != tc.item {
				t.Fatalf("item = %q, want %q", got.ItemCode, tc.item)
			}
		})
	}
}
