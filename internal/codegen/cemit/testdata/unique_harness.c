/* The harness for a relation-unique rule: it holds the keys of the relation as
 * the reader reports them and prints what the generated check answered.
 *
 * Input line:  <name>|<partial>|<keys>
 * A key is its text ("1", "2", ...), "NULL" for a row that holds no value, or
 * "?" for a key that was not read. partial is "true" or "false".
 *
 * Output line: <result>|<reason>, with an empty result when the check did not
 * answer one. The harness computes no expectation: what the answer should be
 * is written in the Go test.
 */

#include "order_rules.h"

#include <stdio.h>
#include <string.h>

#define RELATION TEI_ATTR_SALES_ORDER_LINES
#define ATTRIBUTE TEI_ATTR_SALES_ORDER_LINE_LINE_NUMBER

#define MAX_KEYS 16

static const char *key_text[MAX_KEYS];
static tei_value_state key_state[MAX_KEYS];
static size_t key_count;
static bool relation_partial;
static size_t read_position;

static tei_unique_read_state read_relation(void *ctx, uint32_t relation,
                                           uint32_t attribute,
                                           tei_unique_key *out, bool *coverage)
{
    (void)ctx;
    if (relation != RELATION || attribute != ATTRIBUTE) {
        return TEI_UNIQUE_DONE_KEYS;
    }
    if (read_position >= key_count) {
        *coverage = !relation_partial;
        return TEI_UNIQUE_DONE_KEYS;
    }
    out->state = key_state[read_position];
    out->text = key_text[read_position];
    out->length = key_text[read_position] == NULL ? 0u : strlen(key_text[read_position]);
    ++read_position;
    *coverage = !relation_partial;
    return TEI_UNIQUE_MORE_KEYS;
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
    case TEI_REASON_RELATION_KEY_NOT_FETCHED: return "relation-key-not-fetched";
    case TEI_REASON_RELATION_PARTIALLY_READ: return "relation-partially-read";
    case TEI_REASON_RELATION_KEY_NULL: return "relation-key-null";
    /* The reasons of the other rule kinds cannot happen here, but the switch
       must name every value or the compiler warns. */
    case TEI_REASON_VALUE_NULL: return "value-null";
    case TEI_REASON_VALUE_NOT_FETCHED: return "value-not-fetched";
    case TEI_REASON_READ_ATTEMPT_UNKNOWN: return "read-attempt-unknown";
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
        relation_partial = strcmp(fields[1], "true") == 0;
        /* The keys are comma-separated in the third field. */
        key_count = 0;
        read_position = 0;
        cursor = fields[2];
        while (*cursor != '\0' && key_count < MAX_KEYS) {
            char *separator = strchr(cursor, ',');
            char *entry = cursor;
            if (separator != NULL) {
                *separator = '\0';
            }
            if (strcmp(entry, "NULL") == 0) {
                key_text[key_count] = NULL;
                key_state[key_count] = TEI_NULL;
            } else if (strcmp(entry, "?") == 0) {
                key_text[key_count] = NULL;
                key_state[key_count] = TEI_NOT_FETCHED;
            } else {
                key_text[key_count] = entry;
                key_state[key_count] = TEI_PRESENT;
            }
            ++key_count;
            cursor = separator == NULL ? cursor + strlen(cursor) : separator + 1;
        }
        status = order_rules_sales_order_lines_line_number_unique_check(
            read_relation, NULL, RELATION, ATTRIBUTE, &result, &reason, &about);
        if (status != TEI_OK) {
            printf("|%s|\n", "error");
            continue;
        }
        printf("%s|%s\n", result_name(result), reason_name(reason));
    }
    return 0;
}
