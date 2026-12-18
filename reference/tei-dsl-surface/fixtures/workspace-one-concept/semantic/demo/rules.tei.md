# rules

```tei
namespace demo

operator demo.qty_positive:
  takes value: number

rule demo.pair.qty_positive:
  demo.pair.qty is demo.qty_positive
```
