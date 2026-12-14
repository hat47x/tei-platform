/* The harness for a date rule: it holds the states of the two dates as text
 * and reports what the generated check answered.
 *
 * Input line:  <name>|<start>|<end>|<if present>
 * A date is "YYYY-MM-DD", "-" for a null value, or "?" for a value that was
 * not read.
 *
 * Output line: <result>|<reason>|<about attribute>, with empty parts when the
 * check did not answer a result. The harness computes no expectation: what the
 * answer should be is written in the Go test.
 */

#include "period_rules.h"

#include <stdio.h>
#include <string.h>

#define START TEI_ATTR_ORGANIZATION_MEMBERSHIP_STARTS_ON
#define END TEI_ATTR_ORGANIZATION_MEMBERSHIP_ENDS_ON

typedef struct {
    const char *start;
    const char *end;
} case_input;

static case_input current;

static tei_status read_date(void *ctx, uint32_t attribute, tei_date_reading *out)
{
    const char *text;

    (void)ctx;
    out->state = TEI_NOT_FETCHED;
    out->value.year = 0u;
    out->value.month = 0u;
    out->value.day = 0u;
    if (attribute == START) {
        text = current.start;
    } else if (attribute == END) {
        text = current.end;
    } else {
        return TEI_READER_ERROR;
    }
    if (strcmp(text, "-") == 0) {
        out->state = TEI_NULL;
        return TEI_OK;
    }
    if (strcmp(text, "?") == 0) {
        out->state = TEI_NOT_FETCHED;
        return TEI_OK;
    }
    out->state = TEI_PRESENT;
    if (tei_date_from_text(text, strlen(text), &out->value) != TEI_DATE_OK) {
        return TEI_INVALID_READING;
    }
    return TEI_OK;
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
    case TEI_REASON_READ_ATTEMPT_UNKNOWN: return "read-attempt-unknown";
    case TEI_REASON_RELATION_KEY_NOT_FETCHED: return "relation-key-not-fetched";
    case TEI_REASON_RELATION_PARTIALLY_READ: return "relation-partially-read";
    case TEI_REASON_RELATION_KEY_NULL: return "relation-key-null";
    }
    return "?";
}

int main(void)
{
    char line[512];

    while (fgets(line, sizeof line, stdin) != NULL) {
        /* The last field has no separator after it, so the splitter stops
           writing terminators once the three earlier fields are cut. */
        char *fields[4];
        char *cursor = line;
        size_t index;
        tei_result result = TEI_UNDECIDED;
        tei_reason reason = TEI_REASON_NONE;
        uint32_t about = 0;
        tei_status status;
        tei_date_check_fn check;

        line[strcspn(line, "\r\n")] = '\0';
        fields[0] = cursor;
        for (index = 1; index < 4; ++index) {
            char *separator = strchr(cursor, '|');
            if (separator == NULL) {
                return 2;
            }
            *separator = '\0';
            cursor = separator + 1;
            fields[index] = cursor;
        }
        current.start = fields[1];
        current.end = fields[2];
        /* The table has a record for each rule: the one that speaks only about
           records whose end has a value, and the one that does not. The
           harness selects the generated check by that declaration. */
        check = strcmp(fields[3], "true") == 0
                    ? period_rules_organization_membership_period_in_order_check
                    : period_rules_organization_membership_period_in_order_strict_check;
        status = check(read_date, NULL, &result, &reason, &about);
        if (status != TEI_OK) {
            printf("|error|\n");
            continue;
        }
        printf("%s|%s|", result_name(result), reason_name(reason));
        if (result == TEI_UNDECIDED) {
            printf("%u", (unsigned)about);
        }
        printf("\n");
    }
    return ferror(stdin) ? 3 : 0;
}

