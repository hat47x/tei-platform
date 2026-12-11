/* The node fixture for the stock-ledger's date rule over the ROS 2 delivery:
 * the message carries moved-on and counted-on as date texts, and the node
 * judges the moved_on_not_after_counted_on rule through the date wrapper.
 *
 * Input line:  <name>|<moved-on>|<counted-on>
 * A date is YYYY-MM-DD text, "-" for one the message read and found empty,
 * "?" for one the message did not carry at all.
 *
 * Output line: <decision>|<decisions>|<status>|<messages>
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

static tei_ros2_rule rule;
static tei_ros2_date_adapter date_adapter;
static const char *last_decision = "";
static int decisions;

/* The message's date fields, as the extract function hands them over. */
static bool extract(void *context, tei_ros2_field * fields, size_t capacity, size_t * count)
{
    const test_message *message = context;

    (void)capacity;
    if (message == NULL || count == NULL) {
        return false;
    }
    fields[0].attribute = TEI_ATTR_STOCK_MOVEMENT_MOVED_ON;
    fields[0].text = message->moved_on;
    fields[0].length = message->moved_on == NULL ? 0u : strlen(message->moved_on);
    fields[0].absent_state = message->moved_on_state;
    *count = 1u;
    return true;
}

static void decide(void *context, const tei_adapter_outcome * outcome)
{
    (void)context;
    decisions++;
    if (outcome->status != TEI_OK) {
        last_decision = "";
        return;
    }
    switch (outcome->result) {
    case TEI_SATISFIED: last_decision = "satisfied"; break;
    case TEI_NOT_SATISFIED: last_decision = "not-satisfied"; break;
    case TEI_UNDECIDED: last_decision = "undecided"; break;
    }
}

/* The date wrapper's fields are filled from the message; the date check is
   then called directly with the wrapper's reader. */
static tei_result judge_date(const test_message *message)
{
    tei_result result = TEI_UNDECIDED;
    tei_reason reason = TEI_REASON_NONE;
    uint32_t about = 0;
    tei_status status;

    date_adapter.fields.start.attribute = TEI_ATTR_STOCK_MOVEMENT_MOVED_ON;
    date_adapter.fields.start.text = message->moved_on;
    date_adapter.fields.start.absent_state = message->moved_on_state;
    date_adapter.fields.end.attribute = TEI_ATTR_STOCK_MOVEMENT_COUNTED_ON;
    date_adapter.fields.end.text = message->counted_on;
    date_adapter.fields.end.absent_state = message->counted_on_state;

    status = tei_rules_stock_movement_moved_on_not_after_counted_on_check(
        tei_ros2_date_read, &date_adapter, &result, &reason, &about);
    if (status != TEI_OK) {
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
    return "";
}

/* The node's own plumbing, as a real node would write it. */
typedef struct {
    rcl_subscription_t subscription;
    rclc_executor_t executor;
} tei_ros2_node;

extern rcl_ret_t tei_ros2_subscribe(tei_ros2_node * node,
                                    rcl_node_t * rcl_node,
                                    rclc_executor_t * executor,
                                    const rosidl_message_type_support_t * type_support,
                                    const char * topic_name,
                                    const rmw_qos_profile_t * qos_profile,
                                    void * message, tei_ros2_rule * rule);

int main(void)
{
    char line[512];
    tei_ros2_node node;
    rcl_node_t rcl_node;
    rclc_support_t support;
    rclc_executor_t executor;
    rosidl_message_type_support_t type_support = {"test_msgs/msg/Movement", NULL};
    rmw_qos_profile_t qos = {0, 10, 0};
    test_message message;

    memset(&node, 0, sizeof node);
    memset(&rcl_node, 0, sizeof rcl_node);
    memset(&support, 0, sizeof support);
    memset(&executor, 0, sizeof executor);
    tei_stub_reset();

    /* The date rule's check takes a date reader, so it is called directly
       through the wrapper; the generic rule slot stays empty. */
    rule.extract = extract;
    rule.extract_context = &message;
    rule.decide = decide;
    rule.decide_context = NULL;

    if (tei_ros2_subscribe(&node, &rcl_node, &executor, &type_support, "movement",
                            &qos, &message, &rule) != RCL_RET_OK) {
        fprintf(stderr, "the node could not subscribe\n");
        return 2;
    }
    if (!tei_stub_last_subscription.added || tei_stub_last_subscription.callback == NULL) {
        fprintf(stderr, "the node did not register a callback\n");
        return 3;
    }
    while (fgets(line, sizeof line, stdin) != NULL) {
        char *fields[3];
        char *cursor = line;
        size_t index;
        tei_result date_result;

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
           message did not carry at all. The rule tells them apart. Both carry
           no text, so the field's text is NULL either way. */
        message.moved_on = strcmp(fields[1], "-") == 0 || strcmp(fields[1], "?") == 0
                           ? NULL : fields[1];
        message.moved_on_state = strcmp(fields[1], "-") == 0 ? TEI_NULL
                                 : strcmp(fields[1], "?") == 0 ? TEI_NOT_FETCHED : TEI_PRESENT;
        message.counted_on = strcmp(fields[2], "-") == 0 || strcmp(fields[2], "?") == 0
                             ? NULL : fields[2];
        message.counted_on_state = strcmp(fields[2], "-") == 0 ? TEI_NULL
                                   : strcmp(fields[2], "?") == 0 ? TEI_NOT_FETCHED : TEI_PRESENT;
        last_decision = "";
        decisions = 0;
        /* The date rule's check is called directly: the wrapper adapts the
           message's date fields into the reading the check expects. */
        date_result = judge_date(&message);
        printf("%s|%d\n", result_name(date_result),
               decisions);
    }
    return 0;
}
