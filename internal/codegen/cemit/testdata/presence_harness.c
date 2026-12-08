/* The harness for a presence rule: it holds the states of the two attributes
 * and reports what the generated check answered.
 *
 * Input line:  <name>|<trigger>|<required>
 * A state is "present", "null" or "?" for a value that was not read.
 *
 * Output line: <result>|<status>, with an empty result when the check did not
 * answer one. The harness computes no expectation: what the answer should be
 * is written in the Go test.
 */

#include "staff_rules.h"

#include <stdio.h>
#include <string.h>

#define TRIGGER TEI_ATTR_SALES_ORDER_LINE_DISCOUNT
#define REQUIRED TEI_ATTR_SALES_ORDER_LINE_DISCOUNT_REASON

static tei_value_state current_trigger;
static tei_value_state current_required;

static tei_status read_presence(void *ctx, uint32_t attribute, tei_presence_reading *out)
{
    (void)ctx;
    out->state = (tei_value_state)-1;
    out->attempt = 0u;
    out->attempt_known = false;
    if (attribute == TRIGGER) {
        out->state = current_trigger;
    } else if (attribute == REQUIRED) {
        out->state = current_required;
    } else {
        return TEI_READER_ERROR;
    }
    return TEI_OK;
}

static tei_value_state state_of(const char *text)
{
    /* The shared table uses the words the evaluator's own test uses, so both
       spellings of an absent value are accepted. */
    if (strcmp(text, "null") == 0 || strcmp(text, "NULL") == 0) {
        return TEI_NULL;
    }
    if (strcmp(text, "?") == 0) {
        return TEI_NOT_FETCHED;
    }
    return TEI_PRESENT;
}

static const char *result_name(tei_result result)
{
    switch (result) {
    case TEI_SATISFIED: return "satisfied";
    case TEI_NOT_SATISFIED: return "not-satisfied";
    case TEI_UNDECIDED: return "undecided";
    }
    return "?";
}

static const char *status_name(tei_status status)
{
    switch (status) {
    case TEI_OK: return "TEI_OK";
    case TEI_READER_ERROR: return "TEI_READER_ERROR";
    case TEI_INVALID_READING: return "TEI_INVALID_READING";
    case TEI_RANGE_INVALID: return "TEI_RANGE_INVALID";
    /* The statuses of the other rule kinds cannot happen here, but the switch
       must name every value or the compiler warns. */
    case TEI_REVERSED_BOUNDS: return "TEI_REVERSED_BOUNDS";
    case TEI_MIXED_READ_ATTEMPTS: return "TEI_MIXED_READ_ATTEMPTS";
    case TEI_DECIMAL_INVALID: return "TEI_DECIMAL_INVALID";
    case TEI_DECIMAL_INEXACT: return "TEI_DECIMAL_INEXACT";
    case TEI_DECIMAL_OVERFLOW: return "TEI_DECIMAL_OVERFLOW";
    }
    return "?";
}

int main(void)
{
    char line[512];

    while (fgets(line, sizeof line, stdin) != NULL) {
        char *fields[3];
        char *cursor = line;
        size_t index;
        tei_result result = TEI_UNDECIDED;
        tei_reason reason = TEI_REASON_NONE;
        uint32_t about = 0;
        tei_status status;

        line[strcspn(line, "\r\n")] = '\0';
        fields[0] = cursor;
        for (index = 1; index < 3; ++index) {
            char *separator = strchr(cursor, '|');
            if (separator == NULL) {
                return 2;
            }
            *separator = '\0';
            cursor = separator + 1;
            fields[index] = cursor;
        }
        current_trigger = state_of(fields[1]);
        current_required = state_of(fields[2]);
        status = staff_rules_sales_order_line_discount_reason_required_check(
            read_presence, NULL, &result, &reason, &about);
        if (status != TEI_OK) {
            printf("|%s\n", status_name(status));
            continue;
        }
        printf("%s|%s\n", result_name(result), status_name(status));
    }
    return 0;
}
