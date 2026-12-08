/* The harness a host would write: it fills an adapter record from a text
 * message and evaluates one generated rule through the adapter.
 *
 * The generated rules and this harness are compiled in one program, in the same
 * way a ROS 2 node or an Arduino sketch compiles them with its own code. The
 * harness may use stdio; the generated C it links against may not need it.
 *
 * Input line:  <case name>|<rule>|<field list>
 * A field is <attribute>,<state>,<text>,<attempt>,<known> with '-' for an empty
 * text and "true"/"false" for known. Attributes are the numbers the generated
 * header defines.
 *
 * Output line: <result>|<reason>|<status>|<reads>, empty parts when the check
 * did not answer.
 */

#include "adapter.h"
#include "tei_rules.h"

#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#define MAX_FIELDS 8

static tei_adapter_field fields[MAX_FIELDS];
static tei_adapter_outcome outcome;
static char line[1024];

static tei_check_fn rule_check(const char *rule)
{
    if (strcmp(rule, "sales.order_line.quantity_within_limit") == 0) {
        return tei_rules_sales_order_line_quantity_within_limit_check;
    }
    if (strcmp(rule, "sales.order_line.quantity_within_limit_strict") == 0) {
        return tei_rules_sales_order_line_quantity_within_limit_strict_check;
    }
    if (strcmp(rule, "sales.order_line.quantity_positive") == 0) {
        return tei_rules_sales_order_line_quantity_positive_check;
    }
    return NULL;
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

static const char *status_name(tei_status status)
{
    switch (status) {
    case TEI_OK: return "TEI_OK";
    case TEI_REVERSED_BOUNDS: return "TEI_REVERSED_BOUNDS";
    case TEI_MIXED_READ_ATTEMPTS: return "TEI_MIXED_READ_ATTEMPTS";
    case TEI_READER_ERROR: return "TEI_READER_ERROR";
    case TEI_INVALID_READING: return "TEI_INVALID_READING";
    case TEI_DECIMAL_INVALID: return "TEI_DECIMAL_INVALID";
    case TEI_DECIMAL_INEXACT: return "TEI_DECIMAL_INEXACT";
    case TEI_DECIMAL_OVERFLOW: return "TEI_DECIMAL_OVERFLOW";
    case TEI_RANGE_INVALID: return "TEI_RANGE_INVALID";
    }
    return "?";
}

static tei_value_state state_of(const char *text)
{
    if (strcmp(text, "null") == 0) {
        return TEI_NULL;
    }
    if (strcmp(text, "not-fetched") == 0) {
        return TEI_NOT_FETCHED;
    }
    return TEI_PRESENT;
}

int main(void)
{
    while (fgets(line, sizeof line, stdin) != NULL) {
        char *cursor = line;
        char *name = cursor;
        char *rule;
        size_t count = 0;
        tei_check_fn check;
        tei_adapter_record record;
        tei_status status;
        size_t i;

        line[strcspn(line, "\r\n")] = '\0';
        cursor = strchr(cursor, '|');
        if (cursor == NULL) {
            return 2;
        }
        *cursor++ = '\0';
        rule = cursor;
        cursor = strchr(cursor, '|');
        if (cursor == NULL) {
            return 2;
        }
        *cursor++ = '\0';
        check = rule_check(rule);
        if (check == NULL) {
            fprintf(stderr, "unknown rule %s\n", rule);
            return 3;
        }
        while (*cursor != '\0' && count < MAX_FIELDS) {
            char *field = cursor;
            char *next = strchr(cursor, ';');
            char *parts[5];
            int part = 0;
            char *scan;

            if (next != NULL) {
                *next++ = '\0';
            }
            scan = field;
            parts[part++] = scan;
            while (part < 5) {
                char *sep = strchr(scan, ',');
                if (sep == NULL) {
                    break;
                }
                *sep = '\0';
                scan = sep + 1;
                parts[part++] = scan;
            }
            if (part != 5) {
                fprintf(stderr, "case %s: bad field %s\n", name, field);
                return 4;
            }
            fields[count].attribute = (uint32_t)strtoul(parts[0], NULL, 10);
            fields[count].absent_state = state_of(parts[1]);
            fields[count].text = strcmp(parts[2], "-") == 0 ? NULL : parts[2];
            fields[count].length = fields[count].text == NULL ? 0 : strlen(fields[count].text);
            fields[count].attempt = (uint32_t)strtoul(parts[3], NULL, 10);
            fields[count].attempt_known = strcmp(parts[4], "true") == 0;
            ++count;
            cursor = next == NULL ? cursor + strlen(cursor) : next;
        }
        record.fields = fields;
        record.count = count;
        status = tei_adapter_evaluate(check, &record, &outcome);
        printf("%s", status == TEI_OK ? result_name(outcome.result) : "");
        printf("|%s", status == TEI_OK ? reason_name(outcome.reason) : "");
        printf("|%s|", status_name(status));
        for (i = 0; i < outcome.read_count; ++i) {
            printf("%s%lu", i == 0 ? "" : ",", (unsigned long)outcome.reads[i]);
        }
        printf("\n");
    }
    return ferror(stdin) ? 5 : 0;
}

