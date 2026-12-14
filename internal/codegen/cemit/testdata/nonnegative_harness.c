/* The harness for a non-negative rule: it reads one value per case and prints
 * what the generated check answered.
 *
 * Input line:  <name>|<value>
 * A value is a decimal text ("300", "0", "-0.01", ...), "NULL" for a value
 * that is not there, or "?" for a value that was not read.
 *
 * Output line: <result>|<reason>, with an empty result when the check did not
 * answer one. The harness computes no expectation: what the answer should be
 * is written in the Go test.
 */

#include "sales_rules.h"

#include <stdio.h>
#include <string.h>

#define ATTRIBUTE TEI_ATTR_SALES_ORDER_LINE_DISCOUNT

static tei_value_state current_state;
static const char *current_text;

static tei_status read_value(void *ctx, uint32_t attribute, tei_reading *out)
{
    (void)ctx;
    if (attribute != ATTRIBUTE) {
        return TEI_READER_ERROR;
    }
    out->attempt = 0u;
    out->attempt_known = true;
    out->state = current_state;
    if (current_state == TEI_PRESENT) {
        return tei_decimal_from_text(current_text, strlen(current_text), &out->value);
    }
    return TEI_OK;
}

static tei_result run_case(const char *value, tei_reason *reason)
{
    tei_result result = TEI_UNDECIDED;
    tei_status status;

    if (strcmp(value, "NULL") == 0) {
        current_state = TEI_NULL;
        current_text = NULL;
    } else if (strcmp(value, "?") == 0) {
        current_state = TEI_NOT_FETCHED;
        current_text = NULL;
    } else {
        current_state = TEI_PRESENT;
        current_text = value;
    }
    *reason = TEI_REASON_NONE;
    status = sales_rules_sales_order_line_discount_non_negative_check(
        read_value, NULL, &result, reason);
    if (status != TEI_OK) {
        printf("|error\n");
        return TEI_UNDECIDED;
    }
    return result;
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

static const char *reason_name(tei_reason reason)
{
    switch (reason) {
    case TEI_REASON_NONE: return "";
    case TEI_REASON_VALUE_NULL: return "value-null";
    case TEI_REASON_VALUE_NOT_FETCHED: return "value-not-fetched";
    /* The reasons of the other rule kinds cannot happen here, but the switch
       must name every value or the compiler warns. */
    case TEI_REASON_READ_ATTEMPT_UNKNOWN: return "read-attempt-unknown";
    case TEI_REASON_RELATION_KEY_NOT_FETCHED: return "relation-key-not-fetched";
    case TEI_REASON_RELATION_PARTIALLY_READ: return "relation-partially-read";
    case TEI_REASON_RELATION_KEY_NULL: return "relation-key-null";
    }
    return "?";
}

int main(void)
{
    char line[256];
    tei_reason reason;

    while (fgets(line, sizeof line, stdin) != NULL) {
        char *separator;
        tei_result result;

        line[strcspn(line, "\r\n")] = '\0';
        separator = strchr(line, '|');
        if (separator == NULL) {
            return 2;
        }
        *separator = '\0';
        result = run_case(separator + 1, &reason);
        printf("%s|%s\n", result_name(result), reason_name(reason));
    }
    return 0;
}
