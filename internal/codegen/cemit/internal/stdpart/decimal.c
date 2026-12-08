static bool tei_decimal_is_zero(tei_decimal v)
{
    return (v.hi | v.mid | v.lo) == 0;
}

tei_decimal tei_decimal_zero(void)
{
    /* Field writes, not a struct constant: a returned compound literal of the
       whole struct compiles to a memset call on freestanding targets. */
    tei_decimal zero;
    zero.hi = 0;
    zero.mid = 0;
    zero.lo = 0;
    zero.negative = false;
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

/* tei_decimal_append multiplies the 96-bit magnitude by ten and adds digit.
   It is written with 32-bit halves instead of a 64-bit product because a
   Cortex-M0 has no 64-bit multiply: the compiler would call __aeabi_lmul,
   which a freestanding target may not link. The arithmetic is the same one
   the Go path performs with math/big, only on a fixed width. */
static bool tei_decimal_append(tei_decimal *v, unsigned digit)
{
    /* ten = two + eight, so multiplying a limb by ten is two 32-bit shifts
       and one addition. Each shift may drop bits above 32, and the addition
       may carry as well; all three carries are counted so the overflow out of
       the top limb is exact. The carry then moves to the next limb together
       with the digit on the first one.

       A 64-bit product would be shorter, but a Cortex-M0 has no 64-bit
       multiply: the compiler would emit a call to __aeabi_lmul, which a
       freestanding target may not link. This loop uses 32-bit arithmetic
       only. */
    uint32_t limbs[3];
    uint32_t carry = digit;
    bool overflow;
    int i;

    limbs[0] = v->lo;
    limbs[1] = v->mid;
    limbs[2] = v->hi;
    for (i = 0; i < 3; ++i) {
        const uint32_t limb = limbs[i];
        const uint32_t doubled = limb << 1;
        const uint32_t doubled_carry = limb >> 31;
        const uint32_t eightfold = limb << 3;
        const uint32_t eightfold_carry = limb >> 29;
        const uint32_t product = doubled + eightfold;
        uint32_t total_carry = doubled_carry + eightfold_carry;
        uint32_t sum;

        if (product < doubled) {
            total_carry += 1u;
        }
        sum = product + carry;
        if (sum < product) {
            total_carry += 1u;
        }
        limbs[i] = sum;
        carry = total_carry;
    }
    overflow = carry != 0;
    v->lo = limbs[0];
    v->mid = limbs[1];
    v->hi = limbs[2];
    return !overflow;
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
