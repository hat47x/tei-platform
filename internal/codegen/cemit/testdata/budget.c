#include "tei_rules.h"
#include <stdio.h>

/* The probe reports sizes the compiler assigned, not sizes this file assumed. */
int main(void)
{
    printf("decimal=%d\n", (int)sizeof(tei_decimal));
    printf("reading=%d\n", (int)sizeof(tei_reading));
    printf("result=%d\n", (int)sizeof(tei_result));
    printf("status=%d\n", (int)sizeof(tei_status));
    printf("ruleText=%d\n", (int)sizeof
           ("tei_rules_sales_order_line_quantity_within_limit_check"));
    return 0;
}