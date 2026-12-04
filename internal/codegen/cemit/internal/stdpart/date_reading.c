/* The reader a date rule uses. It mirrors the decimal reader's checks: an
   absent reading may not carry a date, a present reading must, and a state the
   header does not declare is refused rather than treated as one of the three. */

static tei_status tei_read_date(tei_date_read_fn read, void *ctx,
                                uint32_t attribute, tei_date_reading *out)
{
    /* A date reading must say which state it is in and carry a date exactly
       when it is present, the same rule the decimal reader follows. The fields
       are written one at a time: a struct-wide constant assignment becomes a
       memset call on freestanding targets. */
    if (out == NULL) {
        return TEI_INVALID_READING;
    }
    out->state = (tei_value_state)-1;
    out->value.year = 0u;
    out->value.month = 0u;
    out->value.day = 0u;
    if (read == NULL || read(ctx, attribute, out) != TEI_OK) {
        return TEI_READER_ERROR;
    }
    switch (out->state) {
    case TEI_PRESENT:
        return tei_date_is_zero(out->value) ? TEI_INVALID_READING : TEI_OK;
    case TEI_NULL:
    case TEI_NOT_FETCHED:
        return tei_date_is_zero(out->value) ? TEI_OK : TEI_INVALID_READING;
    default:
        return TEI_INVALID_READING;
    }
}

static tei_status tei_date_undecided(tei_reason why, uint32_t attribute,
                                     tei_result *result, tei_reason *reason,
                                     uint32_t *about)
{
    *result = TEI_UNDECIDED;
    *reason = why;
    *about = attribute;
    return TEI_OK;
}

/* tei_check_not_after is the not-after rule's body. The order of the checks is
   part of the rule's meaning and follows the evaluator:

     1. an absent end with `if present` satisfies the rule, before any absence
        is reported;
     2. a value that was not read is reported before a null one, because
        reading more could still settle it;
     3. the subject is reported before the compared attribute.

   The low-level `about` cannot be a constant per rule: both attributes can be
   the one that stopped the rule. */
static tei_status tei_check_not_after(tei_date_read_fn read, void *ctx,
                                      uint32_t subject_attribute, uint32_t compared_attribute,
                                      bool if_present,
                                      tei_result *result, tei_reason *reason, uint32_t *about)
{
    tei_date_reading subject, compared;
    tei_status status;

    if (result == NULL || reason == NULL || about == NULL) {
        return TEI_RANGE_INVALID;
    }
    status = tei_read_date(read, ctx, subject_attribute, &subject);
    if (status != TEI_OK) {
        return status;
    }
    status = tei_read_date(read, ctx, compared_attribute, &compared);
    if (status != TEI_OK) {
        return status;
    }
    if (compared.state == TEI_NULL && if_present) {
        *result = TEI_SATISFIED;
        *reason = TEI_REASON_NONE;
        return TEI_OK;
    }
    if (subject.state == TEI_NOT_FETCHED) {
        return tei_date_undecided(TEI_REASON_VALUE_NOT_FETCHED, subject_attribute, result, reason, about);
    }
    if (compared.state == TEI_NOT_FETCHED) {
        return tei_date_undecided(TEI_REASON_VALUE_NOT_FETCHED, compared_attribute, result, reason, about);
    }
    if (subject.state == TEI_NULL) {
        return tei_date_undecided(TEI_REASON_VALUE_NULL, subject_attribute, result, reason, about);
    }
    if (compared.state == TEI_NULL) {
        return tei_date_undecided(TEI_REASON_VALUE_NULL, compared_attribute, result, reason, about);
    }
    *result = tei_date_compare(subject.value, compared.value) <= 0 ? TEI_SATISFIED : TEI_NOT_SATISFIED;
    *reason = TEI_REASON_NONE;
    return TEI_OK;
}