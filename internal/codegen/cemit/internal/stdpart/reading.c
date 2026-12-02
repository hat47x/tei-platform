static tei_status tei_read_number(tei_read_fn read, void *ctx,
                                  uint32_t attribute, tei_reading *out)
{
    /* A reader must explicitly supply a valid state and a present payload. */
    const tei_reading unset = {(tei_value_state)-1, {0, 0, 0, true}, 0, false};
    bool zero;

    *out = unset;
    if (read == NULL || read(ctx, attribute, out) != TEI_OK) {
        return TEI_READER_ERROR;
    }
    zero = tei_decimal_is_zero(out->value);
    switch (out->state) {
    case TEI_PRESENT:
        return zero && out->value.negative ? TEI_INVALID_READING : TEI_OK;
    case TEI_NULL:
    case TEI_NOT_FETCHED:
        if (!zero) {
            return TEI_INVALID_READING;
        }
        out->value = tei_decimal_zero();
        return TEI_OK;
    default:
        return TEI_INVALID_READING;
    }
}
