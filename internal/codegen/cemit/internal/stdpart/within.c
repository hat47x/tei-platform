static tei_status tei_within_undecided(tei_reason why,
                                       tei_result *result, tei_reason *reason)
{
    *result = TEI_UNDECIDED;
    *reason = why;
    return TEI_OK;
}

static tei_reason tei_absence_reason(tei_value_state state)
{
    switch (state) {
    case TEI_NULL:
        return TEI_REASON_VALUE_NULL;
    case TEI_NOT_FETCHED:
        return TEI_REASON_VALUE_NOT_FETCHED;
    default:
        return TEI_REASON_NONE;
    }
}

static tei_status tei_within_high(tei_read_fn read, void *ctx, uint32_t attribute,
                                 tei_reading value, tei_decimal low, bool high_as_zero,
                                 tei_result *result, tei_reason *reason)
{
    tei_reading high;
    tei_status status = tei_read_number(read, ctx, attribute, &high);
    tei_reason absence;

    if (status != TEI_OK) {
        return status;
    }
    absence = tei_absence_reason(high.state);
    /* The absent payload is already zero. Keep the original attempt. */
    if (absence != TEI_REASON_NONE && !(high_as_zero && high.state == TEI_NULL)) {
        return tei_within_undecided(absence, result, reason);
    }
    if (!value.attempt_known || !high.attempt_known) {
        return tei_within_undecided(TEI_REASON_READ_ATTEMPT_UNKNOWN, result, reason);
    }
    if (value.attempt != high.attempt) {
        return TEI_MIXED_READ_ATTEMPTS;
    }
    if (tei_decimal_compare(low, high.value) > 0) {
        return TEI_REVERSED_BOUNDS;
    }
    *result = tei_decimal_compare(value.value, low) >= 0 &&
              tei_decimal_compare(value.value, high.value) <= 0
              ? TEI_SATISFIED : TEI_NOT_SATISFIED;
    *reason = TEI_REASON_NONE;
    return TEI_OK;
}
