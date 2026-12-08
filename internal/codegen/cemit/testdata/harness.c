#include "tei_rules.h"
#include <inttypes.h>
#include <stdio.h>
#include <string.h>

#define VALUE TEI_ATTR_SALES_ORDER_LINE_QUANTITY
#define HIGH TEI_ATTR_SALES_ORDER_LINE_MAX_QUANTITY

typedef struct {
    tei_reading value, high;
    uint32_t reads[8];
    size_t count;
    const char *value_text;
} test_input;

static tei_status read_attribute(void *ctx, uint32_t attribute, tei_reading *out)
{
    test_input *input = ctx;
    tei_reading reading;
    if (input->count == sizeof input->reads / sizeof input->reads[0]) {
        return TEI_READER_ERROR;
    }
    input->reads[input->count++] = attribute;
    if (attribute == VALUE) {
        if (strcmp(input->value_text, "reader-error") == 0) {
            return TEI_DECIMAL_INVALID;
        }
        if (strcmp(input->value_text, "missing-payload") == 0) {
            out->state = TEI_PRESENT;
            return TEI_OK;
        }
        reading = input->value;
    } else if (attribute == HIGH) {
        reading = input->high;
    } else {
        return TEI_READER_ERROR;
    }
    out->state = reading.state;
    out->attempt = reading.attempt;
    out->attempt_known = reading.attempt_known;
    if (reading.state == TEI_PRESENT) {
        out->value = reading.value;
    }
    return TEI_OK;
}

static tei_status set_reading(const char *state, const char *text,
                              uint32_t attempt, bool known, tei_reading *out)
{
    out->value = tei_decimal_zero();
    out->attempt = attempt;
    out->attempt_known = known;
    if (strcmp(state, "present") == 0) {
        out->state = TEI_PRESENT;
        return tei_decimal_from_text(text, strlen(text), &out->value);
    }
    if (strcmp(state, "null") == 0) {
        out->state = TEI_NULL;
    } else if (strcmp(state, "not-fetched") == 0) {
        out->state = TEI_NOT_FETCHED;
    } else {
        out->state = (tei_value_state)99;
    }
    return TEI_OK;
}

static const char *status_name(tei_status status)
{
#define STATUS(name) case name: return #name
    switch (status) {
    STATUS(TEI_OK);
    STATUS(TEI_REVERSED_BOUNDS);
    STATUS(TEI_MIXED_READ_ATTEMPTS);
    STATUS(TEI_READER_ERROR);
    STATUS(TEI_INVALID_READING);
    STATUS(TEI_DECIMAL_INVALID);
    STATUS(TEI_DECIMAL_INEXACT);
    STATUS(TEI_DECIMAL_OVERFLOW);
    STATUS(TEI_RANGE_INVALID);
    }
#undef STATUS
    return "unknown status";
}

static int run_case(char *fields[7])
{
    static const char *results[] = {"satisfied", "not-satisfied", "undecided"};
    static const char *reasons[] = {"", "value-null", "value-not-fetched", "read-attempt-unknown"};
    const char *rule = fields[1], *text = fields[2], *value_state = "present";
    const bool positive = strcmp(rule, "sales.order_line.quantity_positive") == 0;
    tei_status status;
    tei_result result = TEI_SATISFIED;
    tei_reason reason = TEI_REASON_READ_ATTEMPT_UNKNOWN;
    test_input input = {0};
    size_t i;

    if (strcmp(rule, "decimal") == 0) {
        tei_decimal value = tei_decimal_zero();
        status = tei_decimal_from_text(text, strlen(text), &value);
        const char *sign = "";
        if (status == TEI_OK) {
            int cmp = tei_decimal_compare(value, tei_decimal_zero());
            sign = cmp < 0 ? "negative" : (cmp > 0 ? "positive" : "zero");
            if (cmp == 0 && value.negative) {
                return 2;
            }
        }
        printf("%s||%s|\n", sign, status_name(status));
        return 0;
    }
    input.value_text = text;
    if (strcmp(text, "null") == 0 || strcmp(text, "not-fetched") == 0 ||
        strcmp(text, "invalid-state") == 0 || strcmp(text, "missing-payload") == 0 ||
        strcmp(text, "reader-error") == 0) {
        value_state = text;
    }
    if (set_reading(value_state, text, 'a', true, &input.value) != TEI_OK) {
        return 3;
    }
    if (positive) {
        status = tei_rules_sales_order_line_quantity_positive_check(read_attribute, &input, &result, &reason);
        if (status == TEI_OK && input.value.state == TEI_PRESENT &&
            result != tei_rules_sales_order_line_quantity_positive_decision(input.value.value)) {
            return 4;
        }
    } else {
        if (set_reading(fields[3], fields[4], (unsigned char)fields[6][0],
                        strcmp(fields[5], "true") == 0, &input.high) != TEI_OK) {
            return 5;
        }
        if (strcmp(rule, "sales.order_line.quantity_within_limit") == 0) {
            status = tei_rules_sales_order_line_quantity_within_limit_check(read_attribute, &input, &result, &reason);
        } else if (strcmp(rule, "sales.order_line.quantity_within_limit_strict") == 0) {
            status = tei_rules_sales_order_line_quantity_within_limit_strict_check(read_attribute, &input, &result, &reason);
        } else {
            return 6;
        }
    }
    if (status != TEI_OK && (result != TEI_SATISFIED || reason != TEI_REASON_READ_ATTEMPT_UNKNOWN)) {
        return 7;
    }
    if (status == TEI_OK && ((unsigned)result >= sizeof results / sizeof results[0] ||
                             (unsigned)reason >= sizeof reasons / sizeof reasons[0])) {
        return 8;
    }
    printf("%s|%s|%s|", status == TEI_OK ? results[result] : "",
           status == TEI_OK ? reasons[reason] : "", status_name(status));
    for (i = 0; i < input.count; ++i) {
        printf("%s%" PRIu32, i == 0 ? "" : ",", input.reads[i]);
    }
    putchar('\n');
    return 0;
}

int main(void)
{
    char line[512];
    while (fgets(line, sizeof line, stdin) != NULL) {
        char *fields[7] = {line};
        char *cursor = line;
        size_t i;
        int status;

        line[strcspn(line, "\r\n")] = '\0';
        for (i = 1; i < sizeof fields / sizeof fields[0]; ++i) {
            cursor = strchr(cursor, '|');
            if (cursor == NULL) {
                return 9;
            }
            *cursor++ = '\0';
            fields[i] = cursor;
        }
        status = run_case(fields);
        if (status != 0) {
            fprintf(stderr, "case %s: harness failure %d\n", fields[0], status);
            return status;
        }
    }
    return ferror(stdin) ? 10 : 0;
}

