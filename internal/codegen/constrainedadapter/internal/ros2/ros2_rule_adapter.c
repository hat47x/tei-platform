#include "ros2_rule_adapter.h"

/* The callback rclc calls. It does four things, in this order:
 *
 *   1. reads the message's fields, so a message that cannot be read is
 *      reported as a failed evaluation rather than as a rule that said no;
 *   2. gives every field the same attempt number, because one message is one
 *      read and a rule that compares two Attributes needs both from it;
 *   3. asks the rule;
 *   4. hands the answer to the node.
 *
 * The rule's own answers are not reinterpreted here. A satisfied, a
 * not-satisfied, an undecided with its reason, and an error stay what they
 * are; what the node does about them is the node's business.
 */

void tei_ros2_on_message(const void *message, void *context)
{
    tei_ros2_rule *rule = context;
    tei_ros2_field fields[TEI_ROS2_MAX_FIELDS];
    tei_adapter_record record;
    tei_adapter_outcome outcome;
    size_t count = 0;
    size_t index;
    tei_status status;

    /* The message is read by the extract function, which knows the node's
       message type; this callback only carries it. */
    (void)message;
    if (rule == NULL || rule->check == NULL) {
        return;
    }
    rule->messages++;
    for (index = 0; index < TEI_ROS2_MAX_FIELDS; ++index) {
        fields[index].attribute = 0u;
        fields[index].text = NULL;
        fields[index].length = 0u;
        fields[index].absent_state = TEI_NOT_FETCHED;
        fields[index].attempt = rule->messages;
        fields[index].attempt_known = true;
    }
    if (rule->extract == NULL ||
        !rule->extract(rule->extract_context, fields, TEI_ROS2_MAX_FIELDS, &count)) {
        /* The message could not be read. The rule did not decide anything, so
           the outcome says that rather than reporting a rule answer. */
        rule->last_status = TEI_READER_ERROR;
        rule->last.result = TEI_UNDECIDED;
        rule->last.reason = TEI_REASON_NONE;
        rule->last.read_count = 0u;
        if (rule->decide != NULL) {
            rule->decide(rule->decide_context, &rule->last);
        }
        return;
    }
    if (count > TEI_ROS2_MAX_FIELDS) {
        rule->last_status = TEI_RANGE_INVALID;
        rule->last.result = TEI_UNDECIDED;
        rule->last.reason = TEI_REASON_NONE;
        rule->last.read_count = 0u;
        if (rule->decide != NULL) {
            rule->decide(rule->decide_context, &rule->last);
        }
        return;
    }
    /* Every field of this message belongs to this message's attempt. */
    for (index = 0; index < count; ++index) {
        fields[index].attempt = rule->messages;
        fields[index].attempt_known = true;
    }

    record.fields = fields;
    record.count = count;
    outcome.result = TEI_UNDECIDED;
    outcome.reason = TEI_REASON_NONE;
    outcome.status = TEI_OK;
    outcome.read_count = 0u;
    status = tei_adapter_evaluate(rule->check, &record, &outcome);
    rule->last = outcome;
    rule->last_status = status;
    if (rule->decide != NULL) {
        rule->decide(rule->decide_context, &rule->last);
    }
}
