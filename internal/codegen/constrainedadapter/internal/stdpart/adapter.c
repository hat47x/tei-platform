#include "adapter.h"

/* The adapter is deliberately small: it finds a field by number, converts the
   text once, and answers the rule's reads from the converted copies. The work
   is bounded by TEI_ADAPTER_MAX_FIELDS and TEI_ADAPTER_MAX_READS, so no call
   depends on the message size.

   This file sits beside api.h and the other standard parts of cemit rather than
   in the Go package directory: a .c file in a package directory makes the Go
   tool treat the package as cgo, and the repository's vet and vulnerability
   scan do not enable cgo. */

typedef struct {
    uint32_t attribute;
    tei_reading reading;
    bool present;
} tei_adapter_entry;

typedef struct {
    const tei_adapter_record *record;
    tei_adapter_entry entries[TEI_ADAPTER_MAX_FIELDS];
    size_t count;
    tei_adapter_outcome *outcome;
} tei_adapter_state;

static tei_adapter_entry *tei_adapter_lookup(tei_adapter_state *state, uint32_t attribute)
{
    size_t i;

    for (i = 0; i < state->count; ++i) {
        if (state->entries[i].attribute == attribute) {
            return &state->entries[i];
        }
    }
    return NULL;
}

static tei_status tei_adapter_read(void *context, uint32_t attribute, tei_reading *out)
{
    tei_adapter_state *state = context;
    tei_adapter_entry *entry;

    if (state == NULL || out == NULL) {
        return TEI_READER_ERROR;
    }
    if (state->outcome->read_count == TEI_ADAPTER_MAX_READS) {
        /* More reads than any supported rule causes: the rule is not one this
           adapter was written for, and guessing would hide that. */
        return TEI_READER_ERROR;
    }
    state->outcome->reads[state->outcome->read_count++] = attribute;
    entry = tei_adapter_lookup(state, attribute);
    if (entry == NULL) {
        /* The rule asked for an Attribute the host did not pass. That is an
           unread value, not a failed reader: the rule decides whether it can
           still answer. */
        out->state = TEI_NOT_FETCHED;
        out->value = tei_decimal_zero();
        out->attempt = 0;
        out->attempt_known = false;
        return TEI_OK;
    }
    *out = entry->reading;
    out->value = tei_decimal_zero();
    if (entry->reading.state == TEI_PRESENT) {
        out->value = entry->reading.value;
    }
    return TEI_OK;
}

tei_status tei_adapter_evaluate(tei_check_fn check, const tei_adapter_record *record,
                                tei_adapter_outcome *outcome)
{
    tei_adapter_state state;
    tei_status status;
    size_t i;

    if (check == NULL || record == NULL || outcome == NULL) {
        return TEI_RANGE_INVALID;
    }
    if (record->count > TEI_ADAPTER_MAX_FIELDS) {
        return TEI_RANGE_INVALID;
    }
    outcome->result = TEI_UNDECIDED;
    outcome->reason = TEI_REASON_NONE;
    outcome->read_count = 0;
    state.record = record;
    state.count = record->count;
    state.outcome = outcome;

    /* Convert first, so a broken value is reported even when the rule stops
       before it would have read that Attribute. */
    for (i = 0; i < record->count; ++i) {
        const tei_adapter_field *field = &record->fields[i];
        tei_adapter_entry *entry = &state.entries[i];

        entry->attribute = field->attribute;
        entry->reading.state = field->absent_state;
        entry->reading.attempt = field->attempt;
        entry->reading.attempt_known = field->attempt_known;
        entry->reading.value = tei_decimal_zero();
        entry->present = true;
        if (field->text == NULL) {
            if (field->absent_state == TEI_PRESENT) {
                return TEI_INVALID_READING;
            }
            continue;
        }
        if (field->absent_state != TEI_PRESENT) {
            /* A value and an absent state together contradict each other. */
            return TEI_INVALID_READING;
        }
        status = tei_decimal_from_text(field->text, field->length, &entry->reading.value);
        if (status != TEI_OK) {
            return status;
        }
    }
    status = check(tei_adapter_read, &state, &outcome->result, &outcome->reason);
    outcome->status = status;
    return status;
}

tei_result tei_adapter_evaluate_decision(tei_decision_fn decision, tei_decimal value)
{
    if (decision == NULL) {
        return TEI_UNDECIDED;
    }
    return decision(value);
}