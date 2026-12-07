/* The driver for the ROS 2 adapter test: it stands in for a node and a
 * message.
 *
 * It reads one line per case, fills a message of the test's own type, and
 * calls the callback the node registered with rclc. The expectations are not
 * here: the Go test holds them.
 *
 * The message type is the node's business, so this file uses a plain struct
 * with the two decimal fields as text. A real node would use its own message
 * type and would read the fields in its extract function.
 */

#include "ros2_rule_adapter.h"

#include <rclc/rclc.h>

#include <stdio.h>
#include <string.h>

/* The message type this test node uses. Its fields are decimal text, so no
   floating point rounding happens on the way to the rule. A field's text is
   NULL when the message does not carry it, and the state says whether the
   message read it and found it empty or did not carry it at all. */
typedef struct {
    const char *quantity;
    tei_value_state quantity_state;
    const char *max_quantity;
    tei_value_state max_quantity_state;
} test_message;

/* The node's state, as the test drives it. */
static tei_ros2_rule rule;
static const char *last_decision = "";
static int decisions;

static bool extract(void *context, tei_ros2_field * fields, size_t capacity, size_t * count)
{
    const test_message *message = context;
    const uint32_t quantity = TEI_ATTR_SALES_ORDER_LINE_QUANTITY;
    const uint32_t maximum = TEI_ATTR_SALES_ORDER_LINE_MAX_QUANTITY;

    (void)capacity;
    if (message == NULL || count == NULL) {
        return false;
    }
    fields[0].attribute = quantity;
    fields[0].text = message->quantity;
    fields[0].length = message->quantity == NULL ? 0u : strlen(message->quantity);
    fields[0].absent_state = message->quantity_state;
    fields[1].attribute = maximum;
    fields[1].text = message->max_quantity;
    fields[1].length = message->max_quantity == NULL ? 0u : strlen(message->max_quantity);
    fields[1].absent_state = message->max_quantity_state;
    *count = 2u;
    return true;
}

static void decide(void *context, const tei_adapter_outcome * outcome)
{
    (void)context;
    decisions++;
    /* A failed evaluation has no result. It is reported as a status, and a
       status is not an answer: saying "undecided" would tell the host that
       the rule could not decide, which is a different thing from the rule
       having failed. */
    if (outcome->status != TEI_OK) {
        last_decision = "";
        return;
    }
    switch (outcome->result) {
    case TEI_SATISFIED:
        last_decision = "satisfied";
        break;
    case TEI_NOT_SATISFIED:
        last_decision = "not-satisfied";
        break;
    case TEI_UNDECIDED:
        last_decision = "undecided";
        break;
    }
}

/* The node's own plumbing, as a real node would write it. The node type and
   the subscription are the node's; the rule is what TEI supplies. */
typedef struct {
    rcl_subscription_t subscription;
    rclc_executor_t executor;
} test_node;

extern rcl_ret_t tei_ros2_subscribe(test_node * node, rcl_node_t * rcl_node,
                                     rclc_executor_t * executor,
                                     const rosidl_message_type_support_t * type_support,
                                     const char * topic_name,
                                     const rmw_qos_profile_t * qos_profile,
                                     void * message, tei_ros2_rule * rule);

/* The two rules the shared table uses: one that speaks only about records
   whose bound has a value, and one that does not. A node subscribes to one
   rule; the test drives both. */
static tei_check_fn check_of(const char * name)
{
    if (strcmp(name, "strict") == 0) {
        return tei_rules_sales_order_line_quantity_within_limit_strict_check;
    }
    return tei_rules_sales_order_line_quantity_within_limit_check;
}

int main(void)
{
    char line[512];
    test_node node;
    rcl_node_t rcl_node;
    rclc_support_t support;
    rclc_executor_t executor;
    rosidl_message_type_support_t type_support = {"test_msgs/msg/Quantity", NULL};
    rmw_qos_profile_t qos = {0, 10, 0};
    test_message message;

    memset(&node, 0, sizeof node);
    memset(&rcl_node, 0, sizeof rcl_node);
    memset(&support, 0, sizeof support);
    memset(&executor, 0, sizeof executor);
    tei_stub_reset();

    rule.check = tei_rules_sales_order_line_quantity_within_limit_check;
    rule.extract = extract;
    rule.extract_context = &message;
    rule.decide = decide;
    rule.decide_context = NULL;

    if (tei_ros2_subscribe(&node, &rcl_node, &executor, &type_support, "quantity",
                            &qos, &message, &rule) != RCL_RET_OK) {
        fprintf(stderr, "the node could not subscribe\n");
        return 2;
    }
    if (!tei_stub_last_subscription.added || tei_stub_last_subscription.callback == NULL) {
        fprintf(stderr, "the node did not register a callback\n");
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
        /* The rule follows the table: the strict one does not read a missing
           bound as zero. */
        rule.check = check_of(fields[1]);
        /* "-" is a value the message read and found empty; "?" is a value the
           message did not carry at all. The rule tells them apart. Both
           carry no text, so the field's text is NULL either way. */
        message.quantity = strcmp(fields[2], "-") == 0 || strcmp(fields[2], "?") == 0
                           ? NULL : fields[2];
        message.quantity_state = strcmp(fields[2], "-") == 0 ? TEI_NULL
                                  : strcmp(fields[2], "?") == 0 ? TEI_NOT_FETCHED : TEI_PRESENT;
        message.max_quantity = strcmp(fields[3], "-") == 0 || strcmp(fields[3], "?") == 0
                               ? NULL : fields[3];
        message.max_quantity_state = strcmp(fields[3], "-") == 0 ? TEI_NULL
                                    : strcmp(fields[3], "?") == 0 ? TEI_NOT_FETCHED : TEI_PRESENT;
        last_decision = "";
        decisions = 0;
        /* This is the call rclc's executor makes. */
        tei_stub_last_subscription.callback(&message, tei_stub_last_subscription.context);
        printf("%s|%d|%u|%u\n", last_decision, decisions,
               (unsigned)rule.last_status, (unsigned)rule.messages);
    }
    return 0;
}
