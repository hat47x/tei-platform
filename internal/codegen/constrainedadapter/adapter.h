#ifndef TEI_CONSTRAINED_ADAPTER_H
#define TEI_CONSTRAINED_ADAPTER_H

/* An adapter from a message a host already holds to the reader callback the
   generated C expects.

   The generated rules take a `tei_read_fn` and ask for an Attribute by number.
   A host such as a ROS 2 callback, a PLC cycle or an Arduino loop holds values
   in its own message shape and must not know that numbering. This adapter
   holds the translation in one place: the host fills a small record, the
   adapter converts the decimal text and answers the rule's reads.

   Nothing here allocates, prints or reads a clock. All storage is in the
   caller's record and in the outcome.

   Why text and not a float: a C `double` cannot represent every decimal the
   rules speak about, and the conversion from a binary float to a decimal is a
   rounding decision. The generated decision refuses values it cannot represent
   exactly (TEI_DECIMAL_INEXACT) precisely so that no rounding happens behind
   the rule's back. A host whose transport carries `float64` must therefore
   decide the rounding itself, before this adapter, and record that it did. */

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

#include "tei_rules.h"

/* The adapter is C, but an Arduino sketch includes this header from C++. The
   guard keeps the declarations looking like C to both compilers. */
#ifdef __cplusplus
extern "C" {
#endif

/* The most Attributes one record may carry. A rule reads at most two; the
   margin lets a host pass the whole message without filtering it first. */
#define TEI_ADAPTER_MAX_FIELDS 4

/* The most reads one evaluation may cause. A within rule reads two; a rule
   that short-circuits reads one. */
#define TEI_ADAPTER_MAX_READS 8

/* One Attribute's value as the host holds it. `text` is NULL when the message
   does not carry the value; `absent_state` then says whether the host read the
   record and found no value (TEI_NULL) or did not read that Attribute at all
   (TEI_NOT_FETCHED). Those two are different answers for a rule and are never
   collapsed. */
typedef struct {
    uint32_t attribute;
    const char *text;
    size_t length;
    tei_value_state absent_state;
    uint32_t attempt;
    bool attempt_known;
} tei_adapter_field;

typedef struct {
    const tei_adapter_field *fields;
    size_t count;
} tei_adapter_record;

/* The outcome of one evaluation, including the order of the reads, which is
   part of the rule's meaning: a value that is missing stops the rule before it
   reads the bound. */
typedef struct {
    tei_result result;
    tei_reason reason;
    tei_status status;
    uint32_t reads[TEI_ADAPTER_MAX_READS];
    size_t read_count;
} tei_adapter_outcome;

/* tei_adapter_evaluate converts the record's values and calls check. It returns
   what the check returned, except that a conversion failure is reported as the
   conversion's own status (TEI_DECIMAL_INVALID, TEI_DECIMAL_INEXACT or
   TEI_DECIMAL_OVERFLOW) rather than being folded into TEI_READER_ERROR, so a
   host can tell "the rule could not evaluate this message" from "the reader
   was not wired". On any non-TEI_OK return, outcome->result and
   outcome->reason are untouched.

   Everything is converted before the check runs. That is not an optimisation:
   it is what keeps a refusal visible. If conversion happened lazily inside the
   reader, a rule that stops at the value would never convert the bound and a
   broken bound would go unreported. */
tei_status tei_adapter_evaluate(tei_check_fn check, const tei_adapter_record *record,
                                tei_adapter_outcome *outcome);

/* tei_adapter_evaluate_decision is the same for a decision function, which
   takes an already-converted value and answers satisfied or not-satisfied. It
   is used when the host has the value in hand and does not need the absent /
   unread distinctions. */
typedef tei_result (*tei_decision_fn)(tei_decimal value);
tei_result tei_adapter_evaluate_decision(tei_decision_fn decision, tei_decimal value);

#ifdef __cplusplus
}
#endif

#endif