/* The driver a host would write for a Cortex-M build of a relation-unique
 * rule: it reads the authored case inputs from a generated header, calls
 * the generated check, and writes the answers into a fixed RAM buffer.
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

#include "order_rules.h"

#define SLOT_SIZE 32
#define MAGIC 0x54454934u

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

/* The emulator reads one slot per case with a fixed stride. The assertion
   makes a layout drift a compile error here rather than a shifted answer
   there. */
typedef char slot_result_must_match_slot_size[(sizeof(slot_result) == SLOT_SIZE) ? 1 : -1];

typedef struct {
    const tei_unique_key *keys;
    size_t count;
    bool complete;
} emulator_case;

#include "cortex_m_unique_cases.h"

slot_result tei_results[SLOT_COUNT];
volatile uint32_t tei_magic;

typedef struct {
    const emulator_case *input;
    size_t offset;
    bool wrong_scope;
} relation_reader;

static tei_unique_read_state read_relation(void *ctx, uint32_t relation,
                                           uint32_t attribute,
                                           tei_unique_key *out, bool *coverage)
{
    relation_reader *reader = ctx;
    const tei_unique_key *key;

    *coverage = reader->input->complete;
    if (relation != TEI_ATTR_SALES_ORDER_LINES ||
        attribute != TEI_ATTR_SALES_ORDER_LINE_LINE_NUMBER) {
        reader->wrong_scope = true;
        return TEI_UNIQUE_DONE_KEYS;
    }
    if (reader->offset == reader->input->count) {
        return TEI_UNIQUE_DONE_KEYS;
    }
    key = &reader->input->keys[reader->offset++];
    out->state = key->state;
    out->text = key->text;
    out->length = key->length;
    return TEI_UNIQUE_MORE_KEYS;
}

void tei_driver_entry(void)
{
    size_t index;

    for (index = 0; index < SLOT_COUNT; ++index) {
        relation_reader reader;
        tei_result result = TEI_UNDECIDED;
        tei_reason reason = TEI_REASON_NONE;
        uint32_t about = 0;
        tei_status status;

        reader.input = &cases[index];
        reader.offset = 0u;
        reader.wrong_scope = false;
        status = order_rules_sales_order_lines_line_number_unique_check(
            read_relation, &reader, TEI_ATTR_SALES_ORDER_LINES,
            TEI_ATTR_SALES_ORDER_LINE_LINE_NUMBER, &result, &reason, &about);
        tei_results[index].result = (uint32_t)result;
        tei_results[index].reason = (uint32_t)reason;
        tei_results[index].status = reader.wrong_scope ? (uint32_t)TEI_RANGE_INVALID : (uint32_t)status;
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
