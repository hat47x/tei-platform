/* The node fixture for a one-field rule: the shop-catalog's price rule. It
 * carries the same plumbing the two-field node does — subscribe, extract one
 * field, decide — with a message whose only field is the price as text.
 *
 * Input line:  <name>|<unused>|<value>|<unused>
 * A value is decimal text, "-" for one the message read and found empty, "?"
 * for one the message did not carry.
 *
 * Output line: <decision>|<decisions>|<status>|<messages>
 */

#include "tei_rules.h"

#include <stdio.h>
#include <string.h>

#include "adapter.h"
#include "ros2_rule_adapter.h"

#include <rclc/rclc.h>

#include <stdio.h>
#include <string.h>

typedef struct {
    const char *price;
    tei_value_state price_state;
} test_message;

static tei_ros2_rule rule;
static const char *last_decision = "";
static int decisions;

static bool extract(void *context, tei_ros2_field * fields, size_t capacity, size_t * count)
{
    const test_message *message = context;

    (void)capacity;
    if (message == NULL || count == NULL) {
        return false;
    }
    fields[0].attribute = TEI_ATTR_SHOP_PRODUCT_PRICE;
    fields[0].text = message->price;
    fields[0].length = message->price == NULL ? 0u : strlen(message->price);
    fields[0].absent_state = message->price_state;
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

/* The node's own plumbing, as a real node would write it. The node type is
   the one tei_ros2_subscribe takes; the rule is what TEI supplies. */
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
    rosidl_message_type_support_t type_support = {"test_msgs/msg/Price", NULL};
    rmw_qos_profile_t qos = {0, 10, 0};
    test_message message;

    memset(&node, 0, sizeof node);
    memset(&rcl_node, 0, sizeof rcl_node);
    memset(&support, 0, sizeof support);
    memset(&executor, 0, sizeof executor);
    tei_stub_reset();

    rule.check = tei_rules_shop_product_price_non_negative_check;
    rule.extract = extract;
    rule.extract_context = &message;
    rule.decide = decide;
    rule.decide_context = NULL;

    if (tei_ros2_subscribe(&node, &rcl_node, &executor, &type_support, "price",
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
        /* "-" is a value the message read and found empty; "?" is a value the
           message did not carry at all. The rule tells them apart. Both
           carry no text, so the field's text is NULL either way. */
        message.price = strcmp(fields[2], "-") == 0 || strcmp(fields[2], "?") == 0
                        ? NULL : fields[2];
        message.price_state = strcmp(fields[2], "-") == 0 ? TEI_NULL
                              : strcmp(fields[2], "?") == 0 ? TEI_NOT_FETCHED : TEI_PRESENT;
        last_decision = "";
        decisions = 0;
        /* This is the call rclc's executor makes. */
        tei_stub_last_subscription.callback(&message, tei_stub_last_subscription.context);
        printf("%s|%d|%u|%u\n", last_decision, decisions,
               (unsigned)rule.last_status, (unsigned)rule.messages);
    }
    return 0;
}
