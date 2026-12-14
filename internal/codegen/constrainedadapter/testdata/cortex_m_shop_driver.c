/* The driver a host would write for a Cortex-M build of the shop-catalog's
 * two non-negative rules: it holds the inputs of the authored cases in
 * read-only tables, calls the generated checks, and writes the answers into a
 * fixed RAM buffer.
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

#include "shop_rules.h"

#include <string.h>

#define SLOT_COUNT 6
#define SLOT_SIZE 32
#define MAGIC 0x54454937u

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
   result, reason, status, read count, then up to four read attributes. The
   price rule's answer goes in result, the stock rule's in reason; the two
   rules read different attributes of the same record. */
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

/* Each case is the two values of one record: price, stock. A value is a
   decimal text, "N" for one that is not there, or "?" for one that was not
   read. The order is the Go test's order. */
static const char *const price_cases[SLOT_COUNT] = {
    "1200", "0", "-1", "N", "N", "?",
};
static const char *const stock_cases[SLOT_COUNT] = {
    "3", "0", "5", "0", "?", "?",
};
/* The quantity of the record, for the shipped domain's positive rule. The
   positive rule reads its own attribute; it shares the value texts of the
   record so one case drives all three rules. */
static const char *const quantity_cases[SLOT_COUNT] = {
    "1", "0", "-2", "N", "?", "?",
};

#define ATTRIBUTE_PRICE TEI_ATTR_SHOP_PRODUCT_PRICE
#define ATTRIBUTE_STOCK TEI_ATTR_SHOP_PRODUCT_STOCK
#define ATTRIBUTE_QUANTITY TEI_ATTR_SHOP_ORDER_LINE_QUANTITY

static tei_value_state current_state;
static const char *current_text;
static uint32_t current_attribute;

static tei_status read_value(void *ctx, uint32_t attribute, tei_reading *out)
{
    (void)ctx;
    if (attribute != current_attribute) {
        return TEI_READER_ERROR;
    }
    out->attempt = 0u;
    out->attempt_known = true;
    out->state = current_state;
    if (current_state == TEI_PRESENT) {
        /* The length is the case table's own: the reader counts the bytes
           instead of calling the library strlen a freestanding link does not
           carry. */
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
        tei_result price_result = TEI_UNDECIDED;
        tei_result stock_result = TEI_UNDECIDED;
        tei_reason price_reason = TEI_REASON_NONE;
        tei_reason stock_reason = TEI_REASON_NONE;
        tei_status price_status;
        tei_status stock_status;
        const char *price = price_cases[index];
        const char *stock = stock_cases[index];

        /* The price read: one state serves both rules of the record. */
        if (price[0] == 'N' && price[1] == '\0') {
            current_state = TEI_NULL;
            current_text = NULL;
        } else if (price[0] == '?' && price[1] == '\0') {
            current_state = TEI_NOT_FETCHED;
            current_text = NULL;
        } else {
            current_state = TEI_PRESENT;
            current_text = price;
        }
        current_attribute = ATTRIBUTE_PRICE;
        price_status = shop_rules_shop_product_price_non_negative_check(
            read_value, NULL, &price_result, &price_reason);

        /* The stock read: the same record, the other attribute. */
        if (stock[0] == 'N' && stock[1] == '\0') {
            current_state = TEI_NULL;
            current_text = NULL;
        } else if (stock[0] == '?' && stock[1] == '\0') {
            current_state = TEI_NOT_FETCHED;
            current_text = NULL;
        } else {
            current_state = TEI_PRESENT;
            current_text = stock;
        }
        current_attribute = ATTRIBUTE_STOCK;
        stock_status = shop_rules_shop_product_stock_non_negative_check(
            read_value, NULL, &stock_result, &stock_reason);

        /* The quantity read: the shipped domain's positive rule. */
        if (quantity_cases[index][0] == 'N' && quantity_cases[index][1] == '\0') {
            current_state = TEI_NULL;
            current_text = NULL;
        } else if (quantity_cases[index][0] == '?' && quantity_cases[index][1] == '\0') {
            current_state = TEI_NOT_FETCHED;
            current_text = NULL;
        } else {
            current_state = TEI_PRESENT;
            current_text = quantity_cases[index];
        }
        current_attribute = ATTRIBUTE_QUANTITY;
        {
            tei_result quantity_result = TEI_UNDECIDED;
            tei_reason quantity_reason = TEI_REASON_NONE;
            tei_status quantity_status = shop_rules_shop_order_line_quantity_positive_check(
                read_value, NULL, &quantity_result, &quantity_reason);
            if (quantity_status != TEI_OK && stock_status == TEI_OK && price_status == TEI_OK) {
                tei_results[index].status = (uint32_t)quantity_status;
            }
            tei_results[index].reads[0] = (uint32_t)quantity_result;
        }

        tei_results[index].result = (uint32_t)price_result;
        tei_results[index].reason = (uint32_t)stock_result;
        tei_results[index].status = (uint32_t)(price_status != TEI_OK ? price_status : stock_status);
        tei_results[index].read_count = 1u;
        /* reads[0] already carries the quantity rule's answer; the rest of
           the read slots stay empty. */
        tei_results[index].reads[1] = 0u;
        tei_results[index].reads[2] = 0u;
        tei_results[index].reads[3] = 0u;
    }
    tei_magic = MAGIC;
    for (;;) {
        /* The emulator script stops the core once it sees the magic word. */
    }
}
