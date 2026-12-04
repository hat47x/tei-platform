/* The driver a host would write for a Cortex-M build: it holds the inputs of
 * the authored cases in read-only tables, calls one generated check per case
 * through the adapter, and writes the answers into a fixed RAM buffer.
 *
 * It holds no expectations. What each case should answer is written in the Go
 * test, so a driver that computed its own expectation could not agree with
 * itself and pass.
 *
 * No C library is linked. The program writes its results and sets a magic word,
 * which the emulator script polls; there is no way to print from here, and
 * adding one (semihosting or a UART) would add a dependency the decision path
 * does not have.
 */

#include "adapter.h"
#include "tei_rules.h"

#define SLOT_COUNT 24
#define SLOT_SIZE 32
#define MAGIC 0x54454931u

/* The core reads the initial stack pointer and the reset handler from these
 * two words; the linker script puts them first in the image. */
extern uint32_t tei_emulator_stack_top;
extern void tei_driver_entry(void);
__attribute__((section(".vectors"), used))
const uint32_t tei_vectors[2] = {
    (uint32_t)&tei_emulator_stack_top,
    (uint32_t)&tei_driver_entry,
};

typedef struct {
    uint32_t result;
    uint32_t reason;
    uint32_t status;
    uint32_t read_count;
    uint32_t reads[4];
} slot_result;

/* The emulator reads one slot per case with a fixed stride. The assertion makes
   a layout drift a compile error here rather than a shifted answer there. */
typedef char slot_result_must_match_slot_size[(sizeof(slot_result) == SLOT_SIZE) ? 1 : -1];

slot_result tei_results[SLOT_COUNT];
volatile uint32_t tei_magic;

typedef struct {
    const char *value;
    uint8_t value_state;
    const char *high;
    uint8_t high_state;
    uint8_t attempts_differ;
    uint8_t unread_high_attempt;
    uint8_t rule; /* 0 = within, 1 = within strict, 2 = positive */
} emulator_case;

static const emulator_case cases[SLOT_COUNT] = {
    /* 0-10: the authored within cases, in the order of the shared table. */
    {"0", TEI_PRESENT, "2.5", TEI_PRESENT, 0, 0, 0},
    {"2.5", TEI_PRESENT, "2.5", TEI_PRESENT, 0, 0, 0},
    {"2.5000000000000000001", TEI_PRESENT, "2.5", TEI_PRESENT, 0, 0, 0},
    {"-1", TEI_PRESENT, "2.5", TEI_PRESENT, 0, 0, 0},
    {"0", TEI_PRESENT, NULL, TEI_NULL, 0, 0, 0},
    {"0.1", TEI_PRESENT, NULL, TEI_NULL, 0, 0, 0},
    {"0", TEI_PRESENT, NULL, TEI_NULL, 0, 0, 1},
    {"0", TEI_PRESENT, NULL, TEI_NOT_FETCHED, 0, 0, 0},
    {"0", TEI_PRESENT, "-1", TEI_PRESENT, 0, 0, 0},
    {"0", TEI_PRESENT, "2.5", TEI_PRESENT, 0, 1, 0},
    {"0", TEI_PRESENT, "2.5", TEI_PRESENT, 1, 0, 0},
    /* 11-17: the positive cases. */
    {"2.5", TEI_PRESENT, NULL, TEI_PRESENT, 0, 0, 2},
    {"0", TEI_PRESENT, NULL, TEI_PRESENT, 0, 0, 2},
    {"-0", TEI_PRESENT, NULL, TEI_PRESENT, 0, 0, 2},
    {"-1", TEI_PRESENT, NULL, TEI_PRESENT, 0, 0, 2},
    {NULL, TEI_NULL, NULL, TEI_PRESENT, 0, 0, 2},
    {NULL, TEI_NOT_FETCHED, NULL, TEI_PRESENT, 0, 0, 2},
    {"300", TEI_PRESENT, NULL, TEI_PRESENT, 0, 0, 2},
    /* 18-23: the limits of the fixed-point representation and the bounds. */
    {"7922816251.4264337593543950335", TEI_PRESENT, NULL, TEI_PRESENT, 0, 0, 2},
    {"7922816251.4264337593543950336", TEI_PRESENT, NULL, TEI_PRESENT, 0, 0, 2},
    {"0.00000000000000000001", TEI_PRESENT, NULL, TEI_PRESENT, 0, 0, 2},
    {"0", TEI_PRESENT, "0", TEI_PRESENT, 0, 0, 0},
    {"0.000000000000000002", TEI_PRESENT, "0.000000000000000002", TEI_PRESENT, 0, 0, 0},
    {"0.000000000000000003", TEI_PRESENT, "0.000000000000000002", TEI_PRESENT, 0, 0, 0},
};

static tei_adapter_field fields[2];
static tei_adapter_outcome outcome;

static size_t text_length(const char *text)
{
    size_t length = 0;

    if (text == NULL) {
        return 0;
    }
    while (text[length] != '\0') {
        ++length;
    }
    return length;
}

void tei_driver_entry(void)
{
    size_t index;

    for (index = 0; index < SLOT_COUNT; ++index) {
        const emulator_case *item = &cases[index];
        tei_adapter_record record = {fields, 2};
        tei_check_fn check = tei_rules_sales_order_line_quantity_within_limit_check;
        tei_status status;
        size_t read;

        fields[0].attribute = TEI_ATTR_SALES_ORDER_LINE_QUANTITY;
        fields[0].text = item->value;
        fields[0].length = text_length(item->value);
        fields[0].absent_state = (tei_value_state)item->value_state;
        fields[0].attempt = 1;
        fields[0].attempt_known = true;
        fields[1].attribute = TEI_ATTR_SALES_ORDER_LINE_MAX_QUANTITY;
        fields[1].text = item->high;
        fields[1].length = text_length(item->high);
        fields[1].absent_state = (tei_value_state)item->high_state;
        fields[1].attempt = item->attempts_differ ? 2u : 1u;
        fields[1].attempt_known = item->unread_high_attempt == 0;

        if (item->rule == 1) {
            check = tei_rules_sales_order_line_quantity_within_limit_strict_check;
        } else if (item->rule == 2) {
            check = tei_rules_sales_order_line_quantity_positive_check;
            record.count = 1;
        }
        status = tei_adapter_evaluate(check, &record, &outcome);
        tei_results[index].result = (uint32_t)outcome.result;
        tei_results[index].reason = (uint32_t)outcome.reason;
        tei_results[index].status = (uint32_t)status;
        tei_results[index].read_count = (uint32_t)outcome.read_count;
        for (read = 0; read < outcome.read_count && read < 4; ++read) {
            tei_results[index].reads[read] = outcome.reads[read];
        }
    }
    tei_magic = MAGIC;
    for (;;) {
        /* The emulator script stops the core once it sees the magic word. */
    }
}
