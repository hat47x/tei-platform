package transform

import "tei/internal/jsonunicode"

func rejectUnpairedJSONSurrogates(raw []byte) error {
	return jsonunicode.RejectUnpairedSurrogates(raw)
}
