/* The driver a host would write for a Cortex-M build of a non-negative rule:
 * it holds the inputs of the authored cases in read-only tables, calls the
 * generated check, and writes the answers into a fixed RAM buffer.
 *
 * It holds no expectations. What each case should answer is written in the Go
 * test, so a driver that computed its own expectation could not agree with
 * itself and pass.
 *
 * No C library is linked. The program writes its results and sets a magic
 * word, which the emulator script polls; there is no way to print from here,
 * and adding one (semihosting or a UART) would add a dependency the decision
 * path does not have.
 */

#include "sales_rules.h"

#define SLOT_COUNT 9
#define SLOT_SIZE 32
#define MAGIC 0x54454936u

/* The core reads the initial stack pointer and the reset handler from these
 * two words; the linker script puts them first in the image. */
extern uint32_t tei_emulator_stack_top;
extern void tei_driver_entry(void);
__attribute__((section(".vectors"), used))
const uint32_t tei_vectors[2] = {
    (uint32_t)&tei_emulator_stack_top,
    (uint32_t)&tei_driver_entry,
};

/* The slot keeps the shape the emulator script reads for every driver:
   result, reason, status, read count, then up to four read attributes. */
typedef struct {
    uint32_t result;
    uint32_t reason;
    uint32_t status;
    uint32_t read_count;
    uint32_t reads[4];
} slot_result;

typedef char slot_result_must_match_slot_size[(sizeof(slot_result) == SLOT_SIZE) ? 1 : -1];

slot_result tei_results[SLOT_COUNT];
volatile uint32_t tei_magic;

/* Each case is one reading: "300" and the rest are decimal text the reader
   converts strictly, "N" is a value that is not there, "?" is a value that
   was not read. The order is the shared table's order. */
static const char *const cases[SLOT_COUNT] = {
    "300",
    "0",
    "-0.01",
    "0.00",
    "-1",
    "-0.001",
    "12345.6789",
    "N",
    "?",
};

#define PRESENT_TEXT 0
#define NULL_VALUE 1
#define NOT_FETCHED 2

static tei_value_state current_state;
static const char *current_text;

static tei_status read_value(void *ctx, uint32_t attribute, tei_reading *out)
{
    (void)ctx;
    if (attribute != TEI_ATTR_SALES_ORDER_LINE_DISCOUNT) {
        return TEI_READER_ERROR;
    }
    out->attempt = 0u;
    out->attempt_known = true;
    out->state = current_state;
    if (current_state == TEI_PRESENT) {
        /* The length is the case table's own: every case text is written
           here, so the reader counts the bytes instead of calling the
           library strlen a freestanding link does not carry. */
        size_t length = 0u;
        while (current_text[length] != '\0') {
            ++length;
        }
        return tei_decimal_from_text(current_text, length, &out->value);
    }
    return TEI_OK;
}

void tei_driver_entry(void)
{
    size_t index;

    for (index = 0; index < SLOT_COUNT; ++index) {
        const char *item = cases[index];
        tei_result result = TEI_UNDECIDED;
        tei_reason reason = TEI_REASON_NONE;
        tei_status status;

        if (item[0] == 'N' && item[1] == '\0') {
            current_state = TEI_NULL;
            current_text = NULL;
        } else if (item[0] == '?' && item[1] == '\0') {
            current_state = TEI_NOT_FETCHED;
            current_text = NULL;
        } else {
            current_state = TEI_PRESENT;
            current_text = item;
        }
        status = sales_rules_sales_order_line_discount_non_negative_check(
            read_value, NULL, &result, &reason);
        tei_results[index].result = (uint32_t)result;
        tei_results[index].reason = (uint32_t)reason;
        tei_results[index].status = (uint32_t)status;
        tei_results[index].read_count = 0u;
        tei_results[index].reads[0] = 0u;
        tei_results[index].reads[1] = 0u;
        tei_results[index].reads[2] = 0u;
        tei_results[index].reads[3] = 0u;
    }
    tei_magic = MAGIC;
    for (;;) {
        /* The emulator script stops the core once it sees the magic word. */
    }
}
