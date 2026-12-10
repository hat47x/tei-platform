# 型付きの述語

`tei.authoring/v1` の演算子宣言と、その意味を述べる例。**例は宣言の近くに置き、`tei validate` が実装と照合する。**

```tei
namespace sales

operator sales.code_non_empty:
  takes value: text

operator sales.code_non_empty_rows:
  takes value: text of each row
  refutes on some rows

operator sales.settled_is_false:
  takes value: truth

operator sales.settled_is_false_rows:
  takes value: truth of each row
  refutes on some rows

operator sales.line_is_absent:
  takes value: presence

operator sales.line_is_absent_rows:
  takes value: presence of each row
  refutes on some rows

operator sales.code_differs:
  takes value: any
  takes other: any

operator sales.code_differs_rows:
  takes value: any of each row
  takes other: any
  refutes on some rows

operator sales.code_at_most_length:
  takes value: text
  takes limit: number
```

<!-- tei: cases of sales.code_non_empty -->
| value | expect |
| --- | --- |
| "A-100" | satisfied |
| "" | not-satisfied |

<!-- tei: cases of sales.settled_is_false -->
| value | expect |
| --- | --- |
| true | not-satisfied |
| false | satisfied |

<!-- tei: cases of sales.line_is_absent -->
| value | expect |
| --- | --- |
| present | not-satisfied |
| absent | satisfied |

<!-- tei: cases of sales.code_differs -->
| value | other | expect |
| --- | --- | --- |
| 100 | "100" | satisfied |
| "A-100" | "A-100" | not-satisfied |

<!-- tei: cases of sales.code_at_most_length -->
| value | limit | expect |
| --- | --- | --- |
| "" | 0 | satisfied |
| "A-100" | 5 | satisfied |
| "A-100" | 3 | not-satisfied |
| "あいう" | 3 | satisfied |
| "あいうえ" | 3 | not-satisfied |
| "😀😀" | 2 | satisfied |

<!-- tei: cases of sales.code_non_empty_rows expecting satisfied -->
| value |
| --- |
| "A-100" |
| " " |

<!-- tei: cases of sales.code_non_empty_rows expecting not-satisfied -->
| value |
| --- |
| "" |

<!-- tei: cases of sales.settled_is_false_rows expecting satisfied -->
| value |
| --- |
| false |
| false |

<!-- tei: cases of sales.settled_is_false_rows expecting not-satisfied -->
| value |
| --- |
| true |

<!-- tei: cases of sales.line_is_absent_rows expecting satisfied -->
| value |
| --- |
| absent |
| absent |

<!-- tei: cases of sales.line_is_absent_rows expecting not-satisfied -->
| value |
| --- |
| present |

<!-- tei: cases of sales.code_differs_rows expecting satisfied -->
| value | other |
| --- | --- |
| 100 | "100" |
| "A-100" | 100 |

<!-- tei: cases of sales.code_differs_rows expecting not-satisfied -->
| value | other |
| --- | --- |
| "A-100" | "A-100" |

