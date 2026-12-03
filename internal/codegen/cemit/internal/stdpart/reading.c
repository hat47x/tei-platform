static tei_status tei_read_number(tei_read_fn read, void *ctx,
                                  uint32_t attribute, tei_reading *out)
{
    /* A reader must explicitly supply a valid state and a present payload.
       Each field is written separately: on freestanding targets a struct
       assignment of a whole constant becomes a memset call, which the
       decision path must not need. */
    bool zero;

    out->state = (tei_value_state)-1;
    out->value.hi = 0;
    out->value.mid = 0;
    out->value.lo = 0;
    out->value.negative = true;
    out->attempt = 0;
    out->attempt_known = false;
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
