/* The driver a host would write for a Cortex-M build of a presence rule: it
 * holds the inputs of the authored cases in read-only tables, calls the
 * generated check, and writes the answers into a fixed RAM buffer.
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

#include "staff_rules.h"

#define SLOT_COUNT 9
#define SLOT_SIZE 32
#define MAGIC 0x54454933u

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
   result, reason, status, read count, then up to four read attributes. A
   presence rule has one more output than a decimal rule — the attribute the
   undecided reason is about — and it goes in reads[0], where the script
   already reports an attribute number. */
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

/* Each case is the state of the two attributes: "present", "null" or "?" for
   a value that was not read. The order is the shared table's order. */
typedef struct {
    uint8_t trigger;
    uint8_t required;
} emulator_case;

#define PRESENT 0u
#define NULL_VALUE 1u
#define NOT_FETCHED 2u

static const emulator_case cases[SLOT_COUNT] = {
    {PRESENT, PRESENT},
    {PRESENT, NULL_VALUE},
    {NULL_VALUE, NULL_VALUE},
    {NULL_VALUE, PRESENT},
    {NOT_FETCHED, NOT_FETCHED},
    {NOT_FETCHED, PRESENT},
    {NOT_FETCHED, NULL_VALUE},
    {PRESENT, NOT_FETCHED},
    {NULL_VALUE, NOT_FETCHED},
};

static tei_value_state current_trigger;
static tei_value_state current_required;

static tei_status read_presence(void *ctx, uint32_t attribute, tei_presence_reading *out)
{
    (void)ctx;
    out->state = (tei_value_state)-1;
    out->attempt = 0u;
    out->attempt_known = false;
    if (attribute == TEI_ATTR_SALES_ORDER_LINE_DISCOUNT) {
        out->state = current_trigger;
    } else if (attribute == TEI_ATTR_SALES_ORDER_LINE_DISCOUNT_REASON) {
        out->state = current_required;
    } else {
        return TEI_READER_ERROR;
    }
    return TEI_OK;
}

void tei_driver_entry(void)
{
    size_t index;

    for (index = 0; index < SLOT_COUNT; ++index) {
        const emulator_case *item = &cases[index];
        tei_result result = TEI_UNDECIDED;
        tei_reason reason = TEI_REASON_NONE;
        uint32_t about = 0;
        tei_status status;

        current_trigger = (tei_value_state)item->trigger;
        current_required = (tei_value_state)item->required;
        status = staff_rules_sales_order_line_discount_reason_required_check(
            read_presence, NULL, &result, &reason, &about);
        tei_results[index].result = (uint32_t)result;
        tei_results[index].reason = (uint32_t)reason;
        tei_results[index].status = (uint32_t)status;
        /* The attribute the undecided reason is about, or zero when the rule
           decided. It is reported where the decimal driver reports its first
           read, so one script reads both drivers. */
        tei_results[index].read_count = result == TEI_UNDECIDED ? 1u : 0u;
        tei_results[index].reads[0] = about;
        tei_results[index].reads[1] = 0u;
        tei_results[index].reads[2] = 0u;
        tei_results[index].reads[3] = 0u;
    }
    tei_magic = MAGIC;
    for (;;) {
        /* The emulator script stops the core once it sees the magic word. */
    }
}
