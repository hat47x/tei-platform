/* The node fixture for relation rules over the ROS 2 delivery: messages arrive
 * one row at a time, the node accumulates them in the relation wrapper that
 * matches the rule's kind, and when the node says the relation is complete it
 * judges it with the generated check.
 *
 * The two kinds have their own wrappers (ros2_overlap_adapter.h for no-overlap,
 * ros2_unique_adapter.h for relation-unique), so the node holds one accumulator
 * of each. A node that carries only one kind includes only that wrapper.
 *
 * Input line:  <mode>|<a>|<b>|<c>|<complete>
 *   mode=overlap: a=start day index, b=end day index, c ignored
 *   mode=group:   a=start day index, b=end day index, c=group value
 *   mode=unique:  a=key, b and c ignored
 *   complete: "1" ends the relation, "2" evaluates it as not complete
 * A value is a number or text, "-" for one the message read and found empty,
 * "?" for one it did not carry.
 *
 * Output line: <result>|<reason>|<about>|<addStatus>
 *   about is "relation", "start", "end", "key", "group" or "-".
 */

#include "tei_rules.h"

#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#include "adapter.h"
#include "ros2_overlap_adapter.h"
#include "ros2_unique_adapter.h"

#include <rclc/rclc.h>

static tei_ros2_overlap overlap_rows;
static tei_ros2_unique unique_rows;
static char key_buffers[TEI_ROS2_UNIQUE_MAX_KEYS][24];
static char group_buffers[TEI_ROS2_OVERLAP_MAX_ROWS][24];
static size_t buffer_index;

static const char *result_name(tei_result result)
{
    switch (result) {
    case TEI_SATISFIED: return "satisfied";
    case TEI_NOT_SATISFIED: return "not-satisfied";
    case TEI_UNDECIDED: return "undecided";
    }
    return "";
}

static const char *reason_name(tei_reason reason)
{
    switch (reason) {
    case TEI_REASON_VALUE_NULL: return "value-null";
    case TEI_REASON_VALUE_NOT_FETCHED: return "value-not-fetched";
    case TEI_REASON_RELATION_KEY_NOT_FETCHED: return "relation-key-not-fetched";
    case TEI_REASON_RELATION_PARTIALLY_READ: return "relation-partially-read";
    case TEI_REASON_RELATION_KEY_NULL: return "relation-key-null";
    case TEI_REASON_NONE: return "none";
    default: return "other";
    }
}

static const char *about_name(uint32_t about)
{
    if (about == TEI_ATTR_ORGANIZATION_MEMBERS) {
        return "relation";
    }
    if (about == TEI_ATTR_SALES_ORDER_LINES) {
        return "relation";
    }
    if (about == TEI_ATTR_ORGANIZATION_MEMBERSHIP_STARTS_ON) {
        return "start";
    }
    if (about == TEI_ATTR_ORGANIZATION_MEMBERSHIP_ENDS_ON) {
        return "end";
    }
    if (about == TEI_ATTR_SALES_ORDER_LINE_LINE_NUMBER) {
        return "key";
    }
    if (about == TEI_ATTR_ORGANIZATION_MEMBERSHIP_PERSON) {
        return "group";
    }
    return "-";
}

static tei_value_state state_of(const char *text, int *has_text)
{
    *has_text = 0;
    if (text[0] == '-' && text[1] == '\0') {
        return TEI_NULL;
    }
    if (text[0] == '?' && text[1] == '\0') {
        return TEI_NOT_FETCHED;
    }
    *has_text = 1;
    return TEI_PRESENT;
}

static const char *status_name(tei_status status)
{
    switch (status) {
    case TEI_OK: return "ok";
    case TEI_READER_ERROR: return "reader-error";
    case TEI_INVALID_READING: return "invalid-reading";
    case TEI_RANGE_INVALID: return "range-invalid";
    default: return "other";
    }
}

/* mode 0: the ungrouped no-overlap rule. mode 1: the relation-unique rule.
   mode 2: the grouped no-overlap rule, whose rows carry a group value. */
static void evaluate(int mode)
{
    tei_result result = TEI_UNDECIDED;
    tei_reason reason = TEI_REASON_NONE;
    uint32_t about = 0;
    tei_status status;

    if (mode == 1) {
        status = tei_rules_sales_order_line_line_number_unique_check(
            tei_ros2_unique_read, &unique_rows, TEI_ATTR_SALES_ORDER_LINES,
            TEI_ATTR_SALES_ORDER_LINE_LINE_NUMBER, &result, &reason, &about);
    } else if (mode == 2) {
        status = tei_rules_organization_membership_periods_do_not_overlap_per_person_check(
            tei_ros2_overlap_read, &overlap_rows, &result, &reason, &about);
    } else {
        status = tei_rules_organization_membership_periods_do_not_overlap_check(
            tei_ros2_overlap_read, &overlap_rows, &result, &reason, &about);
    }
    if (status != TEI_OK) {
        printf("error|%s|-|%s\n", status_name(status), status_name(status));
        return;
    }
    printf("%s|%s|%s|ok\n", result_name(result), reason_name(reason), about_name(about));
}

int main(void)
{
    char line[512];

    tei_stub_reset();
    tei_ros2_overlap_reset(&overlap_rows);
    tei_ros2_unique_reset(&unique_rows);

    while (fgets(line, sizeof line, stdin) != NULL) {
        char *fields[5];
        char *cursor = line;
        size_t index;
        int mode;
        tei_status added;

        line[strcspn(line, "\r\n")] = '\0';
        fields[0] = cursor;
        for (index = 1; index < 5; ++index) {
            char *separator = strchr(cursor, '|');
            if (separator == NULL) {
                return 4;
            }
            *separator = '\0';
            cursor = separator + 1;
            fields[index] = cursor;
        }
        mode = strcmp(fields[0], "unique") == 0 ? 1
               : strcmp(fields[0], "group") == 0 ? 2 : 0;

        if (buffer_index >= TEI_ROS2_OVERLAP_MAX_ROWS) {
            buffer_index = 0u;
        }
        if (mode == 1) {
            tei_ros2_unique_key key;
            int has_text;
            size_t length = 0u;

            memset(&key, 0, sizeof key);
            key.state = state_of(fields[1], &has_text);
            key.text = NULL;
            key.length = 0u;
            if (has_text) {
                while (fields[1][length] != '\0' && length + 1u < 24u) {
                    key_buffers[buffer_index][length] = fields[1][length];
                    ++length;
                }
                key_buffers[buffer_index][length] = '\0';
                key.text = key_buffers[buffer_index];
                key.length = length;
            }
            ++buffer_index;
            added = tei_ros2_unique_add(&unique_rows, &key);
        } else {
            tei_ros2_overlap_row row;
            int has_text;

            memset(&row, 0, sizeof row);
            row.start_state = state_of(fields[1], &has_text);
            row.start_day = has_text ? atoi(fields[1]) : 0;
            row.end_state = state_of(fields[2], &has_text);
            row.end_day = has_text ? atoi(fields[2]) : 0;
            if (mode == 2) {
                size_t length = 0u;
                row.group_state = state_of(fields[3], &has_text);
                row.group_text = NULL;
                if (has_text) {
                    while (fields[3][length] != '\0' && length + 1u < 24u) {
                        group_buffers[buffer_index][length] = fields[3][length];
                        ++length;
                    }
                    group_buffers[buffer_index][length] = '\0';
                    row.group_text = group_buffers[buffer_index];
                }
            }
            ++buffer_index;
            added = tei_ros2_overlap_add(&overlap_rows, &row);
        }

        if (added != TEI_OK) {
            /* A row the wrapper refused: the node reports it and does not
               evaluate, because an incomplete relation is not an answer. */
            printf("error|%s|-|%s\n", status_name(added), status_name(added));
            tei_ros2_overlap_reset(&overlap_rows);
            tei_ros2_unique_reset(&unique_rows);
            buffer_index = 0u;
            continue;
        }
        if (strcmp(fields[4], "1") == 0 || strcmp(fields[4], "2") == 0) {
            /* "1" ends the relation; "2" evaluates a relation the node knows
               is not complete, which is what a subscription that cannot see
               the end must do. */
            bool complete = fields[4][0] == '1';
            if (mode == 1) {
                tei_ros2_unique_mark(&unique_rows, complete);
            } else {
                tei_ros2_overlap_mark(&overlap_rows, complete);
            }
            evaluate(mode);
            tei_ros2_overlap_reset(&overlap_rows);
            tei_ros2_unique_reset(&unique_rows);
            buffer_index = 0u;
        }
    }
    return 0;
}
