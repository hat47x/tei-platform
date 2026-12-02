static bool tei_decimal_is_zero(tei_decimal v)
{
    return (v.hi | v.mid | v.lo) == 0;
}

tei_decimal tei_decimal_zero(void)
{
    const tei_decimal zero = {0, 0, 0, false};
    return zero;
}

bool tei_decimal_is_positive(tei_decimal v)
{
    return !v.negative && !tei_decimal_is_zero(v);
}

static int tei_compare_magnitude(tei_decimal a, tei_decimal b)
{
    if (a.hi != b.hi) {
        return a.hi < b.hi ? -1 : 1;
    }
    if (a.mid != b.mid) {
        return a.mid < b.mid ? -1 : 1;
    }
    return (a.lo > b.lo) - (a.lo < b.lo);
}

int tei_decimal_compare(tei_decimal a, tei_decimal b)
{
    bool a_negative = a.negative && !tei_decimal_is_zero(a);
    bool b_negative = b.negative && !tei_decimal_is_zero(b);
    int magnitude = tei_compare_magnitude(a, b);

    if (a_negative != b_negative) {
        return a_negative ? -1 : 1;
    }
    return a_negative ? -magnitude : magnitude;
}

static bool tei_decimal_append(tei_decimal *v, unsigned digit)
{
    uint_least64_t product = (uint_least64_t)v->lo * 10 + digit;
    v->lo = (uint32_t)product;
    product = (uint_least64_t)v->mid * 10 + (product >> 32);
    v->mid = (uint32_t)product;
    product = (uint_least64_t)v->hi * 10 + (product >> 32);
    v->hi = (uint32_t)product;
    return (product >> 32) == 0;
}

static bool tei_is_digit(char c)
{
    return c >= '0' && c <= '9';
}

tei_status tei_decimal_from_text(const char *text, size_t length, tei_decimal *out)
{
    tei_decimal v = tei_decimal_zero();
    size_t start, integer_end, fraction, kept, i;

    if (text == NULL || out == NULL || length == 0) {
        return TEI_DECIMAL_INVALID;
    }
    start = text[0] == '-' ? 1u : 0u;
    integer_end = start;
    while (integer_end < length && tei_is_digit(text[integer_end])) {
        ++integer_end;
    }
    if (integer_end == start ||
        (text[start] == '0' && integer_end - start > 1)) {
        return TEI_DECIMAL_INVALID;
    }
    fraction = integer_end;
    if (fraction < length) {
        if (text[fraction] != '.' || ++fraction == length) {
            return TEI_DECIMAL_INVALID;
        }
        for (i = fraction; i < length; ++i) {
            if (!tei_is_digit(text[i])) {
                return TEI_DECIMAL_INVALID;
            }
        }
    }

    kept = length - fraction;
    if (kept > TEI_DECIMAL_SCALE) {
        kept = TEI_DECIMAL_SCALE;
        for (i = fraction + kept; i < length; ++i) {
            if (text[i] != '0') {
                return TEI_DECIMAL_INEXACT;
            }
        }
    }
    for (i = start; i < integer_end; ++i) {
        if (!tei_decimal_append(&v, (unsigned)(text[i] - '0'))) {
            return TEI_DECIMAL_OVERFLOW;
        }
    }
    for (i = 0; i < TEI_DECIMAL_SCALE; ++i) {
        unsigned digit = i < kept ? (unsigned)(text[fraction + i] - '0') : 0;
        if (!tei_decimal_append(&v, digit)) {
            return TEI_DECIMAL_OVERFLOW;
        }
    }

    v.negative = start != 0 && !tei_decimal_is_zero(v);
    *out = v;
    return TEI_OK;
}
