#ifndef TEI_CALENDAR_DATE_H
#define TEI_CALENDAR_DATE_H

/* A calendar date as std.date defines it: a day without a time of day and
   without a zone. Two dates order the same way everywhere, which a moment in
   time does not until a zone is stated.

   The year, month and day are kept apart instead of being turned into a day
   number. A day number needs the calendar's leap rule and a timezone-free
   epoch; keeping the three fields needs only a lexicographic comparison, and
   the same three fields are what the Go evaluator compares. The zero value is
   not a date, so an absent reading carries it and the state says why. */

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

typedef struct {
    uint16_t year;
    uint8_t month;
    uint8_t day;
} tei_date;

/* A date rule's reading is its own shape: a date, not a decimal. Keeping the
   two apart stops a date from being passed where a decimal is expected. */
typedef struct {
    tei_value_state state;
    tei_date value;
} tei_date_reading;

typedef tei_status (*tei_date_read_fn)(void *context, uint32_t attribute,
                                       tei_date_reading *out);

/* A date rule's check has one more output than a decimal rule's: which
   attribute the undecided reason is about. A record holds two dates that can
   each be absent, and the reason alone does not say which one stopped the
   rule. */
typedef tei_status (*tei_date_check_fn)(tei_date_read_fn read, void *context,
                                        tei_result *result, tei_reason *reason,
                                        uint32_t *about);

typedef enum {
    TEI_DATE_OK, TEI_DATE_INVALID, TEI_DATE_DAY_MISSING
} tei_date_status;

/* tei_date_from_text reads a date written YYYY-MM-DD and nothing else: no
   time, no zone, another separator or a missing leading zero are refused, and
   a day the calendar does not have is refused rather than moved to a nearby
   day. */
tei_date_status tei_date_from_text(const char *text, size_t length, tei_date *out);

/* tei_date_is_zero reports whether the date is the zero value, which is not a
   date. */
bool tei_date_is_zero(tei_date value);

/* tei_date_compare returns -1, 0 or 1 as a is before, the same day as, or after
   b. */
int tei_date_compare(tei_date a, tei_date b);

#endif
