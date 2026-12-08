/* The no-overlap rule: the periods of the rows of a relation do not overlap.
 *
 * A period is the days from its first day to its last day, both included. Two
 * periods overlap when they share a day: each starts on or before the last
 * day of the other. A row without a last day is a period that never ends only
 * when the rule says so (OpenEnded). With GroupBy, two rows are compared only
 * when they hold the same value for it.
 *
 * The algebra is the Kleene three-valued one: certain answers are yes and no,
 * and "not known yet" stays unknown until a certain answer settles it. The
 * rule answers as the evaluator answers (the Go table in
 * internal/codegen/overlapexpectations is the shared authority):
 *
 *   - an overlap that was certainly seen settles the rule as not satisfied
 *     whatever else is unknown;
 *   - an unread date that could still produce an overlap leaves the rule
 *     undecided, reported before what reading more could not settle;
 *   - a group value that was not read, at a time where a pair might overlap,
 *     leaves the rule undecided;
 *   - a relation of which only a part was read leaves the rule undecided;
 *   - a row whose period is not stated (a date that is not there) leaves the
 *     rule undecided, because the rule speaks about periods;
 *   - a pair whose group membership is not stated leaves the rule undecided;
 *   - otherwise the rule is satisfied.
 *
 * The rows are remembered in an array whose length is the generation's
 * declared limit. Deciding the rule needs every pair, so every row must be
 * held; a relation with more rows than the limit holds is not readable by
 * this bundle, and the rule says so with TEI_RANGE_INVALID instead of
 * guessing an answer.
 */

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

/* The three-valued answers of one comparison. The algebra is the Kleene one:
   one certain counterexample settles it, it is certain only when both sides
   are certain, and "not known yet" stays unknown. */
typedef enum {
    OVERLAP_NO = 0,
    OVERLAP_YES = 1,
    OVERLAP_MAYBE = 2
} overlap_tri;

static overlap_tri overlap_and(overlap_tri a, overlap_tri b)
{
    if (a == OVERLAP_NO || b == OVERLAP_NO) {
        return OVERLAP_NO;
    }
    if (a == OVERLAP_YES && b == OVERLAP_YES) {
        return OVERLAP_YES;
    }
    return OVERLAP_MAYBE;
}

/* overlap_date_compare compares two present days, -1, 0 or 1. The dates are
   year, month and day, so the comparison is lexicographic, the same one the
   Go evaluator performs. */
static int overlap_date_compare(const tei_overlap_date *a, const tei_overlap_date *b)
{
    if (a->day != b->day) {
        return a->day < b->day ? -1 : 1;
    }
    return 0;
}

static bool overlap_date_is_present(const tei_overlap_date *d)
{
    return d->state == TEI_PRESENT;
}

/* does_a_start_by_b_end answers whether a's first day is on or before b's
   last day. A period without a last day is reached by every first day when
   the rule calls it open; when the rule does not, the row states no period.
   A date that was not read leaves the answer unknown. */
static overlap_tri overlap_starts_by_end(const tei_overlap_row *a, const tei_overlap_row *b,
                                         bool open_ended, uint32_t start, uint32_t end,
                                         uint32_t *date_not_fetched)
{
    if (b->end.state == TEI_NULL) {
        return open_ended ? OVERLAP_YES : OVERLAP_NO;
    }
    if (b->end.state == TEI_NOT_FETCHED) {
        if (*date_not_fetched == 0u) {
            *date_not_fetched = end;
        }
        return OVERLAP_MAYBE;
    }
    if (a->start.state == TEI_NOT_FETCHED) {
        if (*date_not_fetched == 0u) {
            *date_not_fetched = start;
        }
        return OVERLAP_MAYBE;
    }
    return overlap_date_compare(&a->start, &b->end) <= 0 ? OVERLAP_YES : OVERLAP_NO;
}

static bool overlap_group_equal(const tei_overlap_row *a, const tei_overlap_row *b)
{
    if (a->group_length != b->group_length) {
        return false;
    }
    for (size_t i = 0; i < a->group_length; ++i) {
        if (a->group_text[i] != b->group_text[i]) {
            return false;
        }
    }
    return true;
}

tei_status tei_check_no_overlap(tei_overlap_read_fn read, void *ctx,
                                uint32_t relation, uint32_t start, uint32_t end,
                                uint32_t group, bool open_ended, bool grouped,
                                tei_result *result, tei_reason *reason,
                                uint32_t *about)
{
    static tei_overlap_row rows[TEI_OVERLAP_MAX_ROWS];
    /* The final reader call still needs a writable row when rows is full. */
    tei_overlap_row extra;
    size_t row_count = 0;
    bool coverage = true;
    tei_overlap_read_state state;
    uint32_t date_not_fetched = 0u;
    uint32_t date_null = 0u;
    bool overlap_seen = false;
    bool date_maybe = false;
    bool group_not_fetched = false;
    bool group_null = false;
    bool any_unsure = false;
    bool any_silent = false;

    if (result == NULL || reason == NULL || about == NULL) {
        return TEI_RANGE_INVALID;
    }
    if (read == NULL) {
        return TEI_READER_ERROR;
    }

    for (;;) {
        tei_overlap_row *row = row_count < TEI_OVERLAP_MAX_ROWS ? &rows[row_count] : &extra;
        state = read(ctx, relation, start, end, group, row, &coverage);
        if (state != TEI_OVERLAP_MORE_ROWS) {
            break;
        }
        if (row_count == TEI_OVERLAP_MAX_ROWS) {
            return TEI_RANGE_INVALID;
        }
        /* A reading that contradicts itself is refused, not decided. */
        if ((row->start.state == TEI_PRESENT && overlap_date_is_present(&row->start) == false) ||
            (row->end.state == TEI_PRESENT && overlap_date_is_present(&row->end) == false)) {
            return TEI_INVALID_READING;
        }
        if (row->start.state == TEI_NULL) {
            any_silent = true;
            if (date_null == 0u) {
                date_null = start;
            }
        }
        if (row->start.state == TEI_NOT_FETCHED) {
            any_unsure = true;
            if (date_not_fetched == 0u) {
                date_not_fetched = start;
            }
        }
        if (!open_ended) {
            if (row->end.state == TEI_NULL) {
                any_silent = true;
                if (date_null == 0u) {
                    date_null = end;
                }
            }
            if (row->end.state == TEI_NOT_FETCHED) {
                any_unsure = true;
                if (date_not_fetched == 0u) {
                    date_not_fetched = end;
                }
            }
        }
        ++row_count;
    }
    if (state != TEI_OVERLAP_DONE_ROWS) {
        return TEI_READER_ERROR;
    }

    /* Every pair of rows that both state a period. A duplicate that was seen
       settles the rule before anything else is reported. */
    for (size_t i = 0; i < row_count && !overlap_seen; ++i) {
        if (any_silent && (rows[i].start.state == TEI_NULL ||
                           (!open_ended && rows[i].end.state == TEI_NULL))) {
            continue;
        }
        for (size_t j = i + 1; j < row_count; ++j) {
            if (any_silent && (rows[j].start.state == TEI_NULL ||
                               (!open_ended && rows[j].end.state == TEI_NULL))) {
                continue;
            }
            const tei_overlap_row *a = &rows[i];
            const tei_overlap_row *b = &rows[j];
            overlap_tri same_group = OVERLAP_YES;
            bool unstated = false;
            if (grouped) {
                if (a->group_state == TEI_NOT_FETCHED || b->group_state == TEI_NOT_FETCHED) {
                    same_group = OVERLAP_MAYBE;
                } else if (a->group_state == TEI_NULL && b->group_state == TEI_NULL) {
                    same_group = OVERLAP_MAYBE;
                    unstated = true;
                } else if (a->group_state == TEI_NULL || b->group_state == TEI_NULL ||
                           !overlap_group_equal(a, b)) {
                    same_group = OVERLAP_NO;
                }
            }
            if (same_group == OVERLAP_NO) {
                continue;
            }
            /* Keep a note only when the paired date comparisons are still
               inconclusive. Evaluate them in the same order as the evaluator. */
            uint32_t previous = date_not_fetched;
            overlap_tri first = overlap_starts_by_end(a, b, open_ended, start, end, &date_not_fetched);
            overlap_tri second = overlap_starts_by_end(b, a, open_ended, start, end, &date_not_fetched);
            overlap_tri share = overlap_and(first, second);
            if (share != OVERLAP_MAYBE) {
                date_not_fetched = previous;
            }
            if (share == OVERLAP_NO) {
                continue;
            }
            if (share == OVERLAP_YES && same_group == OVERLAP_YES &&
                !(a->start.state == TEI_NOT_FETCHED || a->end.state == TEI_NOT_FETCHED ||
                  b->start.state == TEI_NOT_FETCHED || b->end.state == TEI_NOT_FETCHED)) {
                overlap_seen = true;
                break;
            }
            if (unstated) {
                group_null = true;
            } else if (same_group == OVERLAP_MAYBE) {
                group_not_fetched = true;
                date_maybe = date_maybe || share == OVERLAP_MAYBE;
            } else {
                date_maybe = date_maybe || share == OVERLAP_MAYBE;
            }
        }
    }

    /* No certain overlap. Now the undecided reasons, in the order the
       evaluator reports them: what reading more could settle before what it
       could not. */
    if (overlap_seen) {
        *result = TEI_NOT_SATISFIED;
        *reason = TEI_REASON_NONE;
        *about = relation;
        return TEI_OK;
    }
    if (any_unsure || date_maybe) {
        *result = TEI_UNDECIDED;
        *reason = TEI_REASON_VALUE_NOT_FETCHED;
        *about = date_not_fetched;
        return TEI_OK;
    }
    if (group_not_fetched) {
        *result = TEI_UNDECIDED;
        *reason = TEI_REASON_RELATION_KEY_NOT_FETCHED;
        *about = group;
        return TEI_OK;
    }
    if (!coverage) {
        *result = TEI_UNDECIDED;
        *reason = TEI_REASON_RELATION_PARTIALLY_READ;
        *about = start;
        return TEI_OK;
    }
    if (any_silent) {
        *result = TEI_UNDECIDED;
        *reason = TEI_REASON_VALUE_NULL;
        *about = date_null;
        return TEI_OK;
    }
    if (group_null) {
        *result = TEI_UNDECIDED;
        *reason = TEI_REASON_RELATION_KEY_NULL;
        *about = group;
        return TEI_OK;
    }
    *result = TEI_SATISFIED;
    *reason = TEI_REASON_NONE;
    *about = relation;
    return TEI_OK;
}
