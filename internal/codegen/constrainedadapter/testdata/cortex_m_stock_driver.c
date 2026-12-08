/* The driver a host would write for a Cortex-M build of the stock-ledger's
 * three rules: on_hand_non_negative (within the decimal reader), the
 * movement's moved_on_not_after_counted_on (the two-date reader), and
 * counted_quantity_non_negative. Each record carries the three attributes
 * together; each rule answers from its own reading.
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

#include "stock_rules.h"

#define SLOT_COUNT 5
#define SLOT_SIZE 32
#define MAGIC 0x54454938u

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

typedef char slot_result_must_match_slot_size[(sizeof(slot_result) == SLOT_SIZE) ? 1 : -1];

slot_result tei_results[SLOT_COUNT];
volatile uint32_t tei_magic;

/* One record: on-hand, movement quantity, moved-on, counted-on, and the
 * count's quantity. The dates are 2026-04-01..2026-04-09, whose day-of-April
 * orders as the dates do. */
typedef struct {
    const char *on_hand;     /* decimal text, "N" or "?" */
    const char *quantity;    /* decimal text, "N" or "?" */
    const char *moved_on;    /* day digit 1..9, "N" or "?" */
    const char *counted_on;  /* day digit 1..9, "N" or "?" */
    const char *counted;     /* decimal text, "N" or "?" */
} record_case;

#define TEI_DATE_EMPTY 0u

static const record_case cases[SLOT_COUNT] = {
    {"120", "5", "1", "3", "135"},   /* every reading present, all satisfied */
    {"0", "0", "3", "3", "0"},       /* zeros: on_hand, movement, count satisfied */
    {"-1", "2", "4", "3", "135"},    /* negative on-hand; moved_on after counted_on */
    {"N", "N", "N", "N", "N"},       /* every value of the record is not there */
    {"?", "?", "?", "?", "?"},       /* every value of the record was not read */
};

static tei_value_state current_state;
static const char *current_text;
static uint32_t current_attribute;

/* The two date readings of the movement record, each with its own state:
   the reader reports the one the check asks for. */
static tei_value_state moved_state;
static const char *moved_text;
static tei_value_state counted_state;
static const char *counted_text;

static tei_status read_number(void *ctx, uint32_t attribute, tei_reading *out)
{
    (void)ctx;
    if (attribute != current_attribute) {
        return TEI_READER_ERROR;
    }
    out->attempt = 0u;
    out->attempt_known = true;
    out->state = current_state;
    if (current_state == TEI_PRESENT) {
        size_t length = 0u;
        while (current_text[length] != '\0') {
            ++length;
        }
        return tei_decimal_from_text(current_text, length, &out->value);
    }
    return TEI_OK;
}

static tei_status read_date(void *ctx, uint32_t attribute, tei_date_reading *out)
{
    (void)ctx;
    /* The check reads moved_on first and counted_on second; each carries its
       own state from the record table. */
    if (attribute == TEI_ATTR_STOCK_MOVEMENT_MOVED_ON) {
        out->state = moved_state;
        if (moved_state == TEI_PRESENT) {
            out->value.year = 2026u;
            out->value.month = 4u;
            out->value.day = (uint8_t)(moved_text[0] - '0');
        }
        return TEI_OK;
    }
    if (attribute == TEI_ATTR_STOCK_MOVEMENT_COUNTED_ON) {
        out->state = counted_state;
        if (counted_state == TEI_PRESENT) {
            out->value.year = 2026u;
            out->value.month = 4u;
            out->value.day = (uint8_t)(counted_text[0] - '0');
        }
        return TEI_OK;
    }
    return TEI_READER_ERROR;
}

/* set_date_state parses one date case text into a state and a day digit. */
static void set_date_state(const char *text, tei_value_state *state, const char **digit)
{
    if (text[0] == 'N' && text[1] == '\0') {
        *state = TEI_NULL;
        *digit = NULL;
    } else if (text[0] == '?' && text[1] == '\0') {
        *state = TEI_NOT_FETCHED;
        *digit = NULL;
    } else {
        *state = TEI_PRESENT;
        *digit = text;
    }
}

void tei_driver_entry(void)
{
    size_t index;

    for (index = 0; index < SLOT_COUNT; ++index) {
        const record_case *item = &cases[index];
        tei_result on_hand_result = TEI_UNDECIDED;
        tei_result moved_result = TEI_UNDECIDED;
        tei_result count_result = TEI_UNDECIDED;
        tei_reason on_hand_reason = TEI_REASON_NONE;
        tei_reason moved_reason = TEI_REASON_NONE;
        tei_reason count_reason = TEI_REASON_NONE;
        tei_status status;

        /* on_hand_non_negative: one number read. */
        if (item->on_hand[0] == 'N' && item->on_hand[1] == '\0') {
            current_state = TEI_NULL;
            current_text = NULL;
        } else if (item->on_hand[0] == '?' && item->on_hand[1] == '\0') {
            current_state = TEI_NOT_FETCHED;
            current_text = NULL;
        } else {
            current_state = TEI_PRESENT;
            current_text = item->on_hand;
        }
        current_attribute = TEI_ATTR_STOCK_STOCK_ITEM_ON_HAND;
        status = stock_rules_stock_stock_item_on_hand_non_negative_check(
            read_number, NULL, &on_hand_result, &on_hand_reason);
        if (status != TEI_OK) {
            on_hand_result = TEI_UNDECIDED;
        }

        /* moved_on_not_after_counted_on: two date reads, each with its own
           state from the record table. */
        set_date_state(item->moved_on, &moved_state, &moved_text);
        set_date_state(item->counted_on, &counted_state, &counted_text);
        uint32_t moved_about = 0u;
        status = stock_rules_stock_movement_moved_on_not_after_counted_on_check(
            read_date, NULL, &moved_result, &moved_reason, &moved_about);

        /* counted_quantity_non_negative: one number read. */
        if (item->counted[0] == 'N' && item->counted[1] == '\0') {
            current_state = TEI_NULL;
            current_text = NULL;
        } else if (item->counted[0] == '?' && item->counted[1] == '\0') {
            current_state = TEI_NOT_FETCHED;
            current_text = NULL;
        } else {
            current_state = TEI_PRESENT;
            current_text = item->counted;
        }
        current_attribute = TEI_ATTR_STOCK_STOCK_COUNT_COUNTED_QUANTITY;
        status = stock_rules_stock_stock_count_counted_quantity_non_negative_check(
            read_number, NULL, &count_result, &count_reason);
        if (status != TEI_OK) {
            count_result = TEI_UNDECIDED;
        }

        tei_results[index].result = (uint32_t)on_hand_result;
        tei_results[index].reason = (uint32_t)moved_result;
        tei_results[index].status = (uint32_t)count_result;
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
