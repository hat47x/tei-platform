/* The probe for the ROS 2 attempt rule: it records the attempt numbers the
 * node gives the two Attributes of a message.
 *
 * One message is one read, so both Attributes carry the same attempt. Two
 * messages are two reads, so the attempt differs between them. A rule that
 * compares two Attributes refuses a message whose two values came from
 * different reads, which is why this is worth holding down.
 *
 * The probe answers "same=1|different=1": the two Attributes of one message
 * share an attempt, and the second message's attempt differs from the first.
 */

#include "ros2_rule_adapter.h"

#include <stdio.h>
#include <string.h>

static uint32_t seen_attempts[8];
static size_t seen_count;

static bool extract(void *context, tei_ros2_field * fields, size_t capacity, size_t * count)
{
    (void)context;
    (void)capacity;
    fields[0].attribute = TEI_ATTR_SALES_ORDER_LINE_QUANTITY;
    fields[0].text = "1";
    fields[0].length = 1u;
    fields[0].absent_state = TEI_PRESENT;
    fields[1].attribute = TEI_ATTR_SALES_ORDER_LINE_MAX_QUANTITY;
    fields[1].text = "2";
    fields[1].length = 1u;
    fields[1].absent_state = TEI_PRESENT;
    *count = 2u;
    return true;
}

/* The rule is a stand-in: it records the attempt number of each Attribute it
 * is asked about, and always answers satisfied, so the probe reads the
 * attempts rather than the judgement. Its shape is the one a generated check
 * has.
 *
 * The Attributes are read once each, in the order the rule names them. A
 * within rule reads its value first and its bound second, and both must come
 * from the same read. */
static tei_status recording_check(tei_read_fn read, void *context,
                                  tei_result *result, tei_reason *reason)
{
    tei_reading value;

    if (read == NULL) {
        *result = TEI_UNDECIDED;
        *reason = TEI_REASON_NONE;
        return TEI_READER_ERROR;
    }
    /* The context is the reader's own state. Passing NULL would make the
       adapter refuse every read, and the probe would see nothing. */
    if (read(context, TEI_ATTR_SALES_ORDER_LINE_QUANTITY, &value) == TEI_OK &&
        seen_count < 8u) {
        seen_attempts[seen_count++] = value.attempt;
    }
    if (read(context, TEI_ATTR_SALES_ORDER_LINE_MAX_QUANTITY, &value) == TEI_OK &&
        seen_count < 8u) {
        seen_attempts[seen_count++] = value.attempt;
    }
    *result = TEI_SATISFIED;
    *reason = TEI_REASON_NONE;
    return TEI_OK;
}

int main(void)
{
    tei_ros2_rule rule;
    const char *message = "message";

    memset(&rule, 0, sizeof rule);
    rule.check = recording_check;
    rule.extract = extract;
    rule.extract_context = NULL;

    /* One message: the two Attributes must carry the same attempt. */
    tei_ros2_on_message(message, &rule);
    /* A second message: its attempt must differ from the first. */
    tei_ros2_on_message(message, &rule);

    printf("same=%d|different=%d\n",
           seen_attempts[0] == seen_attempts[1] ? 1 : 0,
           seen_attempts[1] != seen_attempts[2] ? 1 : 0);
    return 0;
}
