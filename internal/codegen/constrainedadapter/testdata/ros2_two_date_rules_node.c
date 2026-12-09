/* The node fixture for two date rules over the same message fields: the
 * movement's moved_on_not_after_counted_on, and its `if present` sibling that
 * satisfies when counted-on is missing. Each rule carries its own wrapper,
 * and the same message is judged by both.
 *
 * Input line:  <name>|<moved-on>|<counted-on>
 * A date is YYYY-MM-DD text, "-" for one the message read and found empty,
 * "?" for one the message did not carry at all.
 *
 * Output line: <strict decision>|<lenient decision>
 */

#include "tei_rules.h"

#include <stdio.h>
#include <string.h>

#include "adapter.h"
#include "ros2_rule_adapter.h"
#include "ros2_date_adapter.h"

#include <rclc/rclc.h>

typedef struct {
    const char *moved_on;
    tei_value_state moved_on_state;
    const char *counted_on;
    tei_value_state counted_on_state;
} test_message;

static tei_ros2_date_adapter strict_adapter;
static tei_ros2_date_adapter lenient_adapter;

/* result_name names what a rule answered, for the output line. */
static const char *result_name(tei_result result)
{
    switch (result) {
    case TEI_SATISFIED: return "satisfied";
    case TEI_NOT_SATISFIED: return "not-satisfied";
    case TEI_UNDECIDED: return "undecided";
    }
    return "";
}

/* judge runs one of the two checks through its own wrapper, whose fields are
   filled from the message. */
static tei_result judge(const test_message *message, tei_ros2_date_adapter *adapter,
                        tei_date_check_fn check)
{
    tei_result result = TEI_UNDECIDED;
    tei_reason reason = TEI_REASON_NONE;
    uint32_t about = 0;
    tei_status status;

    adapter->fields.start.attribute = TEI_ATTR_STOCK_MOVEMENT_MOVED_ON;
    adapter->fields.start.text = message->moved_on;
    adapter->fields.start.absent_state = message->moved_on_state;
    adapter->fields.end.attribute = TEI_ATTR_STOCK_MOVEMENT_COUNTED_ON;
    adapter->fields.end.text = message->counted_on;
    adapter->fields.end.absent_state = message->counted_on_state;

    status = check(tei_ros2_date_read, adapter, &result, &reason, &about);
    if (status != TEI_OK) {
        return TEI_UNDECIDED;
    }
    return result;
}

static void fill_fields(const char *moved, const char *counted,
                        tei_value_state *state, const char **text)
{
    if (moved[0] == '-' && moved[1] == '\0') {
        *state = TEI_NULL;
        *text = NULL;
    } else if (moved[0] == '?' && moved[1] == '\0') {
        *state = TEI_NOT_FETCHED;
        *text = NULL;
    } else {
        *state = TEI_PRESENT;
        *text = moved;
    }
    (void)counted;
}

int main(void)
{
    char line[512];
    test_message message;

    tei_stub_reset();

    while (fgets(line, sizeof line, stdin) != NULL) {
        char *fields[3];
        char *cursor = line;
        size_t index;
        tei_result strict_result;
        tei_result lenient_result;

        line[strcspn(line, "\r\n")] = '\0';
        fields[0] = cursor;
        for (index = 1; index < 3; ++index) {
            char *separator = strchr(cursor, '|');
            if (separator == NULL) {
                return 4;
            }
            *separator = '\0';
            cursor = separator + 1;
            fields[index] = cursor;
        }
        /* "-" is a date the message read and found empty; "?" is one the
           message did not carry at all. The rules tell them apart. Both carry
           no text, so the field's text is NULL either way. */
        fill_fields(fields[1], fields[2], &message.moved_on_state, &message.moved_on);
        fill_fields(fields[2], fields[1], &message.counted_on_state, &message.counted_on);

        strict_result = judge(&message, &strict_adapter,
                              tei_rules_stock_movement_moved_on_not_after_counted_on_check);
        lenient_result = judge(&message, &lenient_adapter,
                               tei_rules_stock_movement_moved_on_not_after_counted_on_if_present_check);
        printf("%s|%s\n", result_name(strict_result), result_name(lenient_result));
    }
    return 0;
}
