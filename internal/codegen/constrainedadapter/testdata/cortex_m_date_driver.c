/* The driver a host would write for a Cortex-M build of a date rule: it holds
 * the inputs of the authored cases in read-only tables, calls the generated
 * check, and writes the answers into a fixed RAM buffer.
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

#include "period_rules.h"

#define SLOT_COUNT 13
#define SLOT_SIZE 32
#define MAGIC 0x54454932u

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
 * result, reason, status, read count, then up to four read attributes. A date
 * rule has one more output than a decimal rule — the attribute the undecided
 * reason is about — and it goes in reads[0], where the script already reports
 * an attribute number. */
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

/* Each case is the two date fields as text: a date, "-" for null, "?" for not
   fetched. The order is the shared table's order. */
typedef struct {
    const char *start;
    const char *end;
    uint8_t if_present;
} emulator_case;

static const emulator_case cases[SLOT_COUNT] = {
    {"2026-04-01", "2026-09-30", 0},
    {"2026-04-01", "2026-04-01", 0},
    {"2026-09-30", "2026-04-01", 0},
    {"2026-09-30", "2026-04-01", 1},
    {"2026-04-01", "-", 1},
    {"2026-04-01", "-", 0},
    {"-", "2026-09-30", 1},
    {"-", "-", 1},
    {"?", "-", 1},
    {"2026-04-01", "?", 1},
    {"?", "2026-09-30", 0},
    {"?", "?", 1},
    {"-", "?", 1},
};

typedef struct {
    const char *start;
    const char *end;
} date_source;

static tei_status read_date(void *ctx, uint32_t attribute, tei_date_reading *out)
{
    const date_source *source = ctx;
    const char *text;

    out->state = TEI_NOT_FETCHED;
    out->value.year = 0u;
    out->value.month = 0u;
    out->value.day = 0u;
    if (attribute == TEI_ATTR_ORGANIZATION_MEMBERSHIP_STARTS_ON) {
        text = source->start;
    } else if (attribute == TEI_ATTR_ORGANIZATION_MEMBERSHIP_ENDS_ON) {
        text = source->end;
    } else {
        return TEI_READER_ERROR;
    }
    if (text[0] == '-' && text[1] == '\0') {
        out->state = TEI_NULL;
        return TEI_OK;
    }
    if (text[0] == '?' && text[1] == '\0') {
        out->state = TEI_NOT_FETCHED;
        return TEI_OK;
    }
    out->state = TEI_PRESENT;
    if (tei_date_from_text(text, 10u, &out->value) != TEI_DATE_OK) {
        return TEI_INVALID_READING;
    }
    return TEI_OK;
}

void tei_driver_entry(void)
{
    size_t index;

    for (index = 0; index < SLOT_COUNT; ++index) {
        const emulator_case *item = &cases[index];
        date_source source = {item->start, item->end};
        tei_result result = TEI_UNDECIDED;
        tei_reason reason = TEI_REASON_NONE;
        uint32_t about = 0;
        tei_status status;
        tei_date_check_fn check;

        /* The table has a record for each declaration: the rule that speaks
           only about records whose end has a value, and the one that does
           not. The case says which. */
        check = item->if_present
                    ? period_rules_organization_membership_period_in_order_check
                    : period_rules_organization_membership_period_in_order_strict_check;
        status = check(read_date, &source, &result, &reason, &about);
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