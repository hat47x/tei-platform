/* The node fixture for a mixed bundle through the ROS 2 delivery: two rules
 * of different kinds — the stock-ledger's on_hand_non_negative (a decimal
 * reader) and its moved_on_not_after_counted_on (a date reader) — are both
 * subscribed through tei_ros2_subscribe, and the same message is judged by
 * both through the stub's subscriptions array.
 *
 * Input line:  <name>|<on-hand>|<moved-on>|<counted-on>
 * A value is decimal or date text, "-" for one the message read and found
 * empty, "?" for one the message did not carry.
 *
 * Output line: <on-hand decision>|<date decision>
 */

#include "tei_rules.h"

#include <stdio.h>
#include <string.h>

#include "adapter.h"
#include "ros2_rule_adapter.h"
#include "ros2_date_adapter.h"

#include <rclc/rclc.h>

typedef struct {
    const char *on_hand;
    tei_value_state on_hand_state;
    const char *moved_on;
    tei_value_state moved_on_state;
    const char *counted_on;
    tei_value_state counted_on_state;
} test_message;

static tei_ros2_rule on_hand_rule;
static tei_ros2_rule date_rule;
static tei_ros2_date_adapter date_adapter;
static const char *last_on_hand = "";
static const char *last_date = "";

static bool extract_number(void *context, tei_ros2_field * fields, size_t capacity, size_t * count)
{
    const test_message *message = context;

    (void)capacity;
    if (message == NULL || count == NULL) {
        return false;
    }
    fields[0].attribute = TEI_ATTR_STOCK_STOCK_ITEM_ON_HAND;
    fields[0].text = message->on_hand;
    fields[0].length = message->on_hand == NULL ? 0u : strlen(message->on_hand);
    fields[0].absent_state = message->on_hand_state;
    *count = 1u;
    return true;
}

static bool extract_date(void *context, tei_ros2_field * fields, size_t capacity, size_t * count)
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

static void decide_on_hand(void *context, const tei_adapter_outcome * outcome)
{
    (void)context;
    if (outcome->status != TEI_OK) {
        last_on_hand = "";
        return;
    }
    switch (outcome->result) {
    case TEI_SATISFIED: last_on_hand = "satisfied"; break;
    case TEI_NOT_SATISFIED: last_on_hand = "not-satisfied"; break;
    case TEI_UNDECIDED: last_on_hand = "undecided"; break;
    }
}

static void decide_date(void *context, const tei_adapter_outcome * outcome)
{
    (void)context;
    if (outcome->status != TEI_OK) {
        last_date = "";
        return;
    }
    switch (outcome->result) {
    case TEI_SATISFIED: last_date = "satisfied"; break;
    case TEI_NOT_SATISFIED: last_date = "not-satisfied"; break;
    case TEI_UNDECIDED: last_date = "undecided"; break;
    }
}

/* The node's own plumbing, as a real node would write it. */
typedef struct {
    rcl_subscription_t on_hand_subscription;
    rcl_subscription_t date_subscription;
    rclc_executor_t executor;
} tei_ros2_node;

extern rcl_ret_t tei_ros2_subscribe(tei_ros2_node * node,
                                    rcl_node_t * rcl_node,
                                    rclc_executor_t * executor,
                                    const rosidl_message_type_support_t * type_support,
                                    const char * topic_name,
                                    const rmw_qos_profile_t * qos_profile,
                                    void * message, tei_ros2_rule * rule);

/* The date rule's check takes a date reader, so its callback calls the check
   directly through the wrapper after the adapter has filled the fields. */
static void date_callback(const void *message, void *context)
{
    const test_message *record = message;
    tei_ros2_rule *rule = context;
    tei_result result = TEI_UNDECIDED;
    tei_reason reason = TEI_REASON_NONE;
    uint32_t about = 0;
    tei_status status;

    (void)rule;
    date_adapter.fields.start.attribute = TEI_ATTR_STOCK_MOVEMENT_MOVED_ON;
    date_adapter.fields.start.text = record->moved_on;
    date_adapter.fields.start.absent_state = record->moved_on_state;
    date_adapter.fields.end.attribute = TEI_ATTR_STOCK_MOVEMENT_COUNTED_ON;
    date_adapter.fields.end.text = record->counted_on;
    date_adapter.fields.end.absent_state = record->counted_on_state;
    status = tei_rules_stock_movement_moved_on_not_after_counted_on_check(
        tei_ros2_date_read, &date_adapter, &result, &reason, &about);
    if (status != TEI_OK) {
        last_date = "";
        return;
    }
    switch (result) {
    case TEI_SATISFIED: last_date = "satisfied"; break;
    case TEI_NOT_SATISFIED: last_date = "not-satisfied"; break;
    case TEI_UNDECIDED: last_date = "undecided"; break;
    }
}

static void set_value(const char *text, tei_value_state *state, const char **stored)
{
    if (text[0] == '-' && text[1] == '\0') {
        *state = TEI_NULL;
        *stored = NULL;
    } else if (text[0] == '?' && text[1] == '\0') {
        *state = TEI_NOT_FETCHED;
        *stored = NULL;
    } else {
        *state = TEI_PRESENT;
        *stored = text;
    }
}

int main(void)
{
    char line[512];
    tei_ros2_node node;
    rcl_node_t rcl_node;
    rclc_support_t support;
    rclc_executor_t executor;
    rosidl_message_type_support_t type_support = {"test_msgs/msg/StockRecord", NULL};
    rmw_qos_profile_t qos = {0, 10, 0};
    test_message message;
    size_t on_hand_slot;
    size_t date_slot;

    memset(&node, 0, sizeof node);
    memset(&rcl_node, 0, sizeof rcl_node);
    memset(&support, 0, sizeof support);
    memset(&executor, 0, sizeof executor);
    tei_stub_reset();

    on_hand_rule.check = tei_rules_stock_stock_item_on_hand_non_negative_check;
    on_hand_rule.extract = extract_number;
    on_hand_rule.extract_context = &message;
    on_hand_rule.decide = decide_on_hand;
    on_hand_rule.decide_context = NULL;

    date_rule.extract = extract_date;
    date_rule.extract_context = &message;
    date_rule.decide = decide_date;
    date_rule.decide_context = NULL;

    if (tei_ros2_subscribe(&node, &rcl_node, &executor, &type_support, "on_hand",
                            &qos, &message, &on_hand_rule) != RCL_RET_OK) {
        fprintf(stderr, "the node could not subscribe to on_hand\n");
        return 2;
    }
    on_hand_slot = tei_stub_subscription_count - 1;
    if (tei_ros2_subscribe(&node, &rcl_node, &executor, &type_support, "movement",
                            &qos, &message, &date_rule) != RCL_RET_OK) {
        fprintf(stderr, "the node could not subscribe to movement\n");
        return 2;
    }
    date_slot = tei_stub_subscription_count - 1;
    if (!tei_stub_subscriptions[on_hand_slot].added ||
        !tei_stub_subscriptions[date_slot].added) {
        fprintf(stderr, "the node did not register both subscriptions\n");
        return 3;
    }
    while (fgets(line, sizeof line, stdin) != NULL) {
        char *fields[4];
        char *cursor = line;
        size_t index;

        line[strcspn(line, "\r\n")] = '\0';
        fields[0] = cursor;
        for (index = 1; index < 4; ++index) {
            char *separator = strchr(cursor, '|');
            if (separator == NULL) {
                return 4;
            }
            *separator = '\0';
            cursor = separator + 1;
            fields[index] = cursor;
        }
        set_value(fields[1], &message.on_hand_state, &message.on_hand);
        set_value(fields[2], &message.moved_on_state, &message.moved_on);
        set_value(fields[3], &message.counted_on_state, &message.counted_on);
        last_on_hand = "";
        last_date = "";
        /* The on-hand rule's check has the generic shape, so this is the call
           rclc's executor makes: the stub delivers the message to the
           registered callback and the adapter evaluates. The date rule's
           check takes a date reader, so its subscription runs its own
           callback, which fills the wrapper and calls the check directly. */
        tei_stub_subscriptions[on_hand_slot].callback(
            tei_stub_subscriptions[on_hand_slot].message,
            tei_stub_subscriptions[on_hand_slot].context);
        date_callback(&message, tei_stub_subscriptions[date_slot].context);
        printf("%s|%s\n", last_on_hand, last_date);
    }
    return 0;
}
