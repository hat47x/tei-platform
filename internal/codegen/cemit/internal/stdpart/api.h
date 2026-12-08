#include <stdbool.h>
#include <stdint.h>
#include <stddef.h>

/* Unsigned coefficient limbs, most significant first, at TEI_DECIMAL_SCALE. */
typedef struct {
    uint32_t hi, mid, lo;
    bool negative;
} tei_decimal;

typedef enum { TEI_PRESENT, TEI_NULL, TEI_NOT_FETCHED } tei_value_state;

/* A present reading supplies a decimal, with no sign on zero.
   An absent reading may leave its decimal unset. */
typedef struct {
    tei_value_state state;
    tei_decimal value;
    uint32_t attempt;
    bool attempt_known;
} tei_reading;

typedef enum { TEI_SATISFIED, TEI_NOT_SATISFIED, TEI_UNDECIDED } tei_result;
typedef enum {
    TEI_REASON_NONE, TEI_REASON_VALUE_NULL, TEI_REASON_VALUE_NOT_FETCHED,
    TEI_REASON_READ_ATTEMPT_UNKNOWN,
    /* The reasons of a relation rule. The undecided reason is about the
       relation, so the about output names the relation number. */
    TEI_REASON_RELATION_KEY_NOT_FETCHED, TEI_REASON_RELATION_PARTIALLY_READ,
    TEI_REASON_RELATION_KEY_NULL
} tei_reason;

typedef enum {
    TEI_OK, TEI_REVERSED_BOUNDS, TEI_MIXED_READ_ATTEMPTS, TEI_READER_ERROR,
    TEI_INVALID_READING, TEI_DECIMAL_INVALID, TEI_DECIMAL_INEXACT,
    TEI_DECIMAL_OVERFLOW, TEI_RANGE_INVALID
} tei_status;

typedef tei_status (*tei_read_fn)(void *context, uint32_t attribute, tei_reading *out);

/* A presence reading says whether an Attribute holds a value, not what it is.
   A rule about presence has its own reader, so answering it never needs a
   value conversion that could fail for an unrelated reason. */
typedef struct {
    tei_value_state state;
    uint32_t attempt;
    bool attempt_known;
} tei_presence_reading;

typedef tei_status (*tei_presence_read_fn)(void *context, uint32_t attribute,
                                           tei_presence_reading *out);

/* The shape of every generated check function. A host that wants to call a
   rule it chose at run time passes one of these rather than naming the symbol,
   so an adapter does not have to be regenerated per rule. */
typedef tei_status (*tei_check_fn)(tei_read_fn read, void *context,
                                   tei_result *result, tei_reason *reason);

/* A presence rule's check has one more output than a number rule's: the
   attribute the undecided reason is about. Both of the rule's attributes can
   be the one that stopped it. */
typedef tei_status (*tei_presence_check_fn)(tei_presence_read_fn read, void *context,
                                            tei_result *result, tei_reason *reason,
                                            uint32_t *about);

tei_status tei_decimal_from_text(const char *text, size_t length, tei_decimal *out);
int tei_decimal_compare(tei_decimal a, tei_decimal b);
bool tei_decimal_is_positive(tei_decimal v);
tei_decimal tei_decimal_zero(void);

/* On check errors, the caller's result and reason are left untouched. */
