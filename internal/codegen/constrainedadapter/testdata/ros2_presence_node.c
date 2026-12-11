/* The node fixture for a presence rule over the ROS 2 delivery: the message
 * carries the required attribute and the trigger attribute as texts, and the
 * node judges the required-if rule through the presence wrapper.
 *
 * Input line:  <name>|<required>|<trigger>
 * A value is text ("5"), "-" for one the message read and found empty, "?"
 * for one the message did not carry.
 *
 * Output line: <decision>|<about>   about is "required", "trigger" or "-"
 */

#include "tei_rules.h"

#include <stdio.h>
#include <string.h>

#include "adapter.h"
#include "ros2_rule_adapter.h"
#include "ros2_presence_adapter.h"

#include <rclc/rclc.h>

typedef struct {
    const char *required_text;
    tei_value_state required_state;
    const char *trigger_text;
    tei_value_state trigger_state;
} test_message;

static tei_ros2_rule rule;
static tei_ros2_presence_adapter presence_adapter;
static const char *last_decision = "";
static const char *last_about = "";

static bool extract(void *context, tei_ros2_field * fields, size_t capacity, size_t * count)
{
    const test_message *message = context;

    (void)capacity;
    if (message == NULL || count == NULL) {
        return false;
    }
    fields[0].attribute = TEI_ATTR_SALES_ORDER_LINE_DISCOUNT_REASON;
    fields[0].text = message->required_text;
    fields[0].length = message->required_text == NULL ? 0u : strlen(message->required_text);
    fields[0].absent_state = message->required_state;
    *count = 1u;
    return true;
}

/* The presence rule's check takes a presence reader, so the subscription runs
   its own callback: it fills the wrapper and calls the check directly. */
static void presence_callback(const void *message, void *context)
{
    const test_message *record = message;
    tei_result result = TEI_UNDECIDED;
    tei_reason reason = TEI_REASON_NONE;
    uint32_t about = 0;
    tei_status status;

    (void)context;
    presence_adapter.fields.required.attribute = TEI_ATTR_SALES_ORDER_LINE_DISCOUNT_REASON;
    presence_adapter.fields.required.text = record->required_text;
    presence_adapter.fields.required.absent_state = record->required_state;
    presence_adapter.fields.compared.attribute = TEI_ATTR_SALES_ORDER_LINE_DISCOUNT;
    presence_adapter.fields.compared.text = record->trigger_text;
    presence_adapter.fields.compared.absent_state = record->trigger_state;

    status = tei_rules_sales_order_line_discount_reason_required_check(
        tei_ros2_presence_read, &presence_adapter, &result, &reason, &about);
    if (status != TEI_OK) {
        last_decision = "";
        last_about = "";
        return;
    }
    switch (result) {
    case TEI_SATISFIED: last_decision = "satisfied"; break;
    case TEI_NOT_SATISFIED: last_decision = "not-satisfied"; break;
    case TEI_UNDECIDED: last_decision = "undecided"; break;
    }
    if (about == TEI_ATTR_SALES_ORDER_LINE_DISCOUNT) {
        last_about = "trigger";
    } else if (about == TEI_ATTR_SALES_ORDER_LINE_DISCOUNT_REASON) {
        last_about = "required";
    } else {
        last_about = "-";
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
    rosidl_message_type_support_t type_support = {"test_msgs/msg/Discount", NULL};
    rmw_qos_profile_t qos = {0, 10, 0};
    test_message message;

    memset(&node, 0, sizeof node);
    memset(&rcl_node, 0, sizeof rcl_node);
    memset(&support, 0, sizeof support);
    memset(&executor, 0, sizeof executor);
    tei_stub_reset();

    rule.extract = extract;
    rule.extract_context = &message;
    rule.decide = NULL;
    rule.decide_context = NULL;

    if (tei_ros2_subscribe(&node, &rcl_node, &executor, &type_support, "discount",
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
        /* "-" is a value the message read and found empty; "?" is one the
           message did not carry at all. The rule tells them apart. Both carry
           no text, so the field's text is NULL either way. */
        set_value(fields[1], &message.required_state, &message.required_text);
        set_value(fields[2], &message.trigger_state, &message.trigger_text);
        last_decision = "";
        last_about = "";
        /* This is the call rclc's executor makes. */
        presence_callback(&message, tei_stub_last_subscription.context);
        printf("%s|%s\n", last_decision, last_about);
    }
    return 0;
}
