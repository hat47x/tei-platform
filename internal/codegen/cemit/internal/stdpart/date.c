/* The calendar-date standard part. It is emitted beside the decimal part when a
   bundle contains a date rule, and it needs no table, no allocation and no
   timezone.

   A day is checked against the calendar: a month's length, and February's
   extra day in a leap year. Refusing 2026-02-30 is the point. Moving it to
   2026-03-02 would decide a rule about a day the author did not write. */

static bool tei_date_is_leap(uint16_t year)
{
    return (year % 4u == 0u && year % 100u != 0u) || year % 400u == 0u;
}

static uint8_t tei_date_month_length(uint16_t year, uint8_t month)
{
    static const uint8_t lengths[12] = {31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31};

    if (month == 2u && tei_date_is_leap(year)) {
        return 29u;
    }
    return lengths[month - 1u];
}

bool tei_date_is_zero(tei_date value)
{
    return value.year == 0u && value.month == 0u && value.day == 0u;
}

int tei_date_compare(tei_date a, tei_date b)
{
    if (a.year != b.year) {
        return a.year < b.year ? -1 : 1;
    }
    if (a.month != b.month) {
        return a.month < b.month ? -1 : 1;
    }
    return (a.day > b.day) - (a.day < b.day);
}

static bool tei_is_digit(char c)
{
    return c >= '0' && c <= '9';
}

static unsigned tei_two_digits(const char *text)
{
    return (unsigned)(text[0] - '0') * 10u + (unsigned)(text[1] - '0');
}

tei_date_status tei_date_from_text(const char *text, size_t length, tei_date *out)
{
    tei_date value;
    uint16_t year;
    uint8_t month, day;

    if (text == NULL || out == NULL || length != 10u) {
        return TEI_DATE_INVALID;
    }
    if (text[4] != '-' || text[7] != '-') {
        return TEI_DATE_INVALID;
    }
    if (!tei_is_digit(text[0]) || !tei_is_digit(text[1]) || !tei_is_digit(text[2]) ||
        !tei_is_digit(text[3]) || !tei_is_digit(text[5]) || !tei_is_digit(text[6]) ||
        !tei_is_digit(text[8]) || !tei_is_digit(text[9])) {
        return TEI_DATE_INVALID;
    }
    year = (uint16_t)(tei_two_digits(text) * 100u + tei_two_digits(text + 2));
    month = (uint8_t)tei_two_digits(text + 5);
    day = (uint8_t)tei_two_digits(text + 8);
    /* The year 0000 is not a date, which the Go parser states as well. */
    if (year == 0u || month < 1u || month > 12u || day < 1u) {
        return TEI_DATE_INVALID;
    }
    if (day > tei_date_month_length(year, month)) {
        /* A day the month does not have. Kept apart from a malformed text so a
           host can tell "you wrote a date the calendar lacks" from "that is
           not a date". */
        return TEI_DATE_DAY_MISSING;
    }
    value.year = year;
    value.month = month;
    value.day = day;
    *out = value;
    return TEI_DATE_OK;
}
