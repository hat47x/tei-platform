package workspace

import (
	"fmt"
	"math/big"

	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// Record is one record's attribute values, keyed by canonical attribute id.
//
// A key that is present with an empty value means the record was read and holds
// no value (null); a key that is absent means the value was not read. The
// difference matters to a rule: a null value can decide a rule, and an unread
// value cannot.
type Record map[core.CanonicalID]string

// RecordSource reads a Record for rule evaluation.
//
// It reports what it read instead of turning every absence into the same nil,
// and it refuses a value it cannot read as the requested kind instead of
// guessing: a rule over dates is not decided from a number, and a truth that is
// not written `true` or `false` is refused.
type RecordSource struct {
	Values Record
}

var (
	_ validationeval.Source                 = RecordSource{}
	_ validationeval.StatefulSource         = RecordSource{}
	_ validationeval.StatefulDateSource     = RecordSource{}
	_ validationeval.StatefulTextSource     = RecordSource{}
	_ validationeval.StatefulTruthSource    = RecordSource{}
	_ validationeval.StatefulPresenceSource = RecordSource{}
	_ validationeval.StatefulAnySource      = RecordSource{}
	_ validationeval.AttributedSource       = RecordSource{}
)

// ReadAny reads one attribute as a value whose type the declaration does not
// fix. The record holds text, so the value is read as text: this source does not
// guess a number or a date out of a spelling.
func (s RecordSource) ReadAny(attribute core.CanonicalID) (validationeval.AnyReading, error) {
	text, state := s.value(attribute)
	if state != validationeval.ValuePresent {
		return validationeval.AnyReading{State: state}, nil
	}
	value := text
	return validationeval.AnyReading{
		State: validationeval.ValuePresent,
		Value: semantic.AnyValue{Type: semantic.OperatorInputText, Text: &value},
	}, nil
}

// ReadPresence reads whether the record holds a value for one attribute. A
// value the record does not hold is not fetched, which is not "the record holds
// nothing".
func (s RecordSource) ReadPresence(attribute core.CanonicalID) (validationeval.PresenceReading, error) {
	text, state := s.value(attribute)
	_ = text
	return validationeval.PresenceReading{State: state}, nil
}

// ReadAttempt names where the value would come from, for a message.
func (s RecordSource) ReadAttempt(core.CanonicalID) (string, bool) { return "the record", true }

// Number reads one attribute as a number.
func (s RecordSource) Number(attribute core.CanonicalID) (*big.Rat, error) {
	reading, err := s.ReadNumber(attribute)
	if err != nil {
		return nil, err
	}
	if reading.State != validationeval.ValuePresent {
		return nil, nil
	}
	return reading.Value, nil
}

// RelationKeys reads one attribute over the rows of a relation. A record holds
// one record, not a relation, so the rows are not read: the reading says so
// instead of reporting an empty relation.
func (s RecordSource) RelationKeys(relation, attribute core.CanonicalID) ([]string, error) {
	reading, err := s.ReadRelationKeys(relation, attribute)
	if err != nil {
		return nil, err
	}
	if reading.Coverage != validationeval.CoverageComplete {
		return nil, nil
	}
	keys := make([]string, 0, len(reading.Keys))
	for _, key := range reading.Keys {
		if key.State == validationeval.ValuePresent {
			keys = append(keys, key.Key)
		}
	}
	return keys, nil
}

// ReadRelationKeys reads one attribute over the rows of a relation.
func (s RecordSource) ReadRelationKeys(relation, attribute core.CanonicalID) (validationeval.RelationReading, error) {
	return validationeval.RelationReading{Coverage: validationeval.CoveragePartial}, nil
}

// ReadNumber reads one attribute as a number.
func (s RecordSource) ReadNumber(attribute core.CanonicalID) (validationeval.NumberReading, error) {
	text, state := s.value(attribute)
	if state != validationeval.ValuePresent {
		return validationeval.NumberReading{State: state}, nil
	}
	value, ok := new(big.Rat).SetString(text)
	if !ok {
		return validationeval.NumberReading{}, fmt.Errorf("the record's %s is %q, which is not a number; the record reader does not guess one", attribute, text)
	}
	return validationeval.NumberReading{State: validationeval.ValuePresent, Value: value}, nil
}

// ReadDate reads one attribute as a calendar date.
func (s RecordSource) ReadDate(attribute core.CanonicalID) (validationeval.DateReading, error) {
	text, state := s.value(attribute)
	if state != validationeval.ValuePresent {
		return validationeval.DateReading{State: state}, nil
	}
	date, err := semantic.ParseCalendarDate(text)
	if err != nil {
		return validationeval.DateReading{}, fmt.Errorf("the record's %s is %q; the record reader does not read it as a date: %w", attribute, text, err)
	}
	return validationeval.DateReading{State: validationeval.ValuePresent, Value: date}, nil
}

// ReadText reads one attribute as text.
func (s RecordSource) ReadText(attribute core.CanonicalID) (validationeval.TextReading, error) {
	text, state := s.value(attribute)
	if state != validationeval.ValuePresent {
		return validationeval.TextReading{State: state}, nil
	}
	return validationeval.TextReading{State: validationeval.ValuePresent, Value: text}, nil
}

// ReadTruth reads one attribute as a truth. Only `true` and `false` are read;
// another spelling is refused instead of being read as false.
func (s RecordSource) ReadTruth(attribute core.CanonicalID) (validationeval.TruthReading, error) {
	text, state := s.value(attribute)
	if state != validationeval.ValuePresent {
		return validationeval.TruthReading{State: state}, nil
	}
	switch text {
	case "true":
		return validationeval.TruthReading{State: validationeval.ValuePresent, Value: true}, nil
	case "false":
		return validationeval.TruthReading{State: validationeval.ValuePresent, Value: false}, nil
	}
	return validationeval.TruthReading{}, fmt.Errorf("the record's %s is %q, which is not true or false; the record reader does not guess a truth", attribute, text)
}

// value returns the attribute's written value and the state of the reading.
func (s RecordSource) value(attribute core.CanonicalID) (string, validationeval.ValueState) {
	text, read := s.Values[attribute]
	if !read {
		return "", validationeval.ValueNotFetched
	}
	if text == "" {
		return "", validationeval.ValueNull
	}
	return text, validationeval.ValuePresent
}
